package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	ErrNoStock     = errors.New("stock insuficiente o lote vencido")
	ErrConflict409 = errors.New("conflicto 409: mismo operation_id con carga distinta")
	ErrResNotFound = errors.New("reserva no encontrada")
)

type Lot struct {
	LotID       string    `json:"lot_id"`
	RegCode     string    `json:"reg_code"`
	SKU         string    `json:"sku"`
	SiteID      string    `json:"site_id"`
	QtyPhysical int       `json:"qty_physical"`
	QtyReserved int       `json:"qty_reserved"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func (l *Lot) Available(now time.Time) int {
	if !l.ExpiresAt.After(now) {
		return 0
	}
	avail := l.QtyPhysical - l.QtyReserved
	if avail < 0 {
		return 0
	}
	return avail
}

type Reservation struct {
	ReservationID string    `json:"reservation_id"`
	OperationID   string    `json:"operation_id"`
	SiteID        string    `json:"site_id"`
	SKU           string    `json:"sku"`
	LotID         string    `json:"lot_id"`
	Qty           int       `json:"qty"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

type Movement struct {
	MovementID  string    `json:"movement_id"`
	OperationID string    `json:"operation_id"`
	SiteID      string    `json:"site_id"`
	LotID       string    `json:"lot_id"`
	Type        string    `json:"type"`
	Qty         int       `json:"qty"`
	OccurredAt  time.Time `json:"occurred_at"`
}

type IdemEntry struct {
	PayloadHash string
	StatusCode  int
	RawPayload  []byte
}

type StockEngine struct {
	mu           sync.Mutex
	DedupEnabled bool
	Lots         map[string]*Lot
	Reservations map[string]*Reservation
	Movements    []Movement
	IdemStore    map[string]IdemEntry
	Duplicates   int
	InvalidStock int
}

func NewStockEngine(lots []*Lot, dedup bool) *StockEngine {
	m := make(map[string]*Lot, len(lots))
	for _, l := range lots {
		cp := *l
		m[l.LotID] = &cp
	}
	return &StockEngine{
		DedupEnabled: dedup,
		Lots:         m,
		Reservations: make(map[string]*Reservation),
		IdemStore:    make(map[string]IdemEntry),
	}
}

func hashObj(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func pickFEFO(lots map[string]*Lot, siteID, sku string, qty int, now time.Time) *Lot {
	var valid []*Lot
	for _, l := range lots {
		if l.SiteID == siteID && l.SKU == sku && l.Available(now) >= qty {
			valid = append(valid, l)
		}
	}
	sort.Slice(valid, func(i, j int) bool {
		return valid[i].ExpiresAt.Before(valid[j].ExpiresAt)
	})
	if len(valid) == 0 {
		return nil
	}
	return valid[0]
}

func (e *StockEngine) Reserve(now time.Time, opID, siteID, sku string, qty int) (Reservation, int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if qty <= 0 {
		return Reservation{}, 400, errors.New("cantidad invalida")
	}

	req := struct {
		OpID   string `json:"operation_id"`
		SiteID string `json:"site_id"`
		SKU    string `json:"sku"`
		Qty    int    `json:"qty"`
	}{opID, siteID, sku, qty}

	h, err := hashObj(req)
	if err != nil {
		return Reservation{}, 500, err
	}

	key := siteID + ":" + opID
	if e.DedupEnabled {
		if prev, ok := e.IdemStore[key]; ok {
			if prev.PayloadHash != h {
				return Reservation{}, 409, ErrConflict409
			}
			e.Duplicates++
			var cached Reservation
			_ = json.Unmarshal(prev.RawPayload, &cached)
			return cached, 200, nil
		}
	} else {
		if _, ok := e.IdemStore[key]; ok {
			e.Duplicates++
		}
	}

	lot := pickFEFO(e.Lots, siteID, sku, qty, now)
	if lot == nil {
		return Reservation{}, 409, ErrNoStock
	}

	lot.QtyReserved += qty
	if lot.QtyPhysical-lot.QtyReserved < 0 {
		e.InvalidStock++
	}

	res := Reservation{
		ReservationID: "RES-" + opID,
		OperationID:   opID,
		SiteID:        siteID,
		SKU:           sku,
		LotID:         lot.LotID,
		Qty:           qty,
		Status:        "RESERVED",
		CreatedAt:     now.UTC(),
	}
	e.Reservations[res.ReservationID] = &res

	raw, _ := json.Marshal(res)
	e.IdemStore[key] = IdemEntry{PayloadHash: h, StatusCode: 201, RawPayload: raw}
	return res, 201, nil
}

func (e *StockEngine) Consume(now time.Time, opID, resID string, qty int) (Movement, int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	res, ok := e.Reservations[resID]
	if !ok {
		return Movement{}, 404, ErrResNotFound
	}

	req := struct {
		OpID  string `json:"operation_id"`
		ResID string `json:"reservation_id"`
		Qty   int    `json:"qty"`
	}{opID, resID, qty}

	h, err := hashObj(req)
	if err != nil {
		return Movement{}, 500, err
	}

	key := res.SiteID + ":" + opID
	if e.DedupEnabled {
		if prev, ok := e.IdemStore[key]; ok {
			if prev.PayloadHash != h {
				return Movement{}, 409, ErrConflict409
			}
			e.Duplicates++
			var cached Movement
			_ = json.Unmarshal(prev.RawPayload, &cached)
			return cached, 200, nil
		}
	} else {
		if _, ok := e.IdemStore[key]; ok {
			e.Duplicates++
		}
	}

	lot := e.Lots[res.LotID]
	if lot == nil || !lot.ExpiresAt.After(now) || lot.QtyPhysical < qty || qty <= 0 {
		return Movement{}, 409, ErrNoStock
	}

	lot.QtyPhysical -= qty
	if res.Qty >= qty {
		res.Qty -= qty
	} else {
		res.Qty = 0
	}
	if res.Qty == 0 {
		res.Status = "CONSUMED"
	}
	if lot.QtyPhysical < 0 {
		e.InvalidStock++
	}

	mov := Movement{
		MovementID:  "MOV-" + opID,
		OperationID: opID,
		SiteID:      res.SiteID,
		LotID:       lot.LotID,
		Type:        "CONSUME",
		Qty:         qty,
		OccurredAt:  now.UTC(),
	}
	e.Movements = append(e.Movements, mov)

	raw, _ := json.Marshal(mov)
	e.IdemStore[key] = IdemEntry{PayloadHash: h, StatusCode: 201, RawPayload: raw}
	return mov, 201, nil
}

type ExperimentRow struct {
	RunID            string
	Seed             int
	Treatment        string
	GroupID          string
	OutageS          int
	LoadRPS          float64
	Requested        int
	Completed        int
	DuplicateEffects int
	InvalidStock     int
	LatencyP95MS     float64
	SyncS            float64
	GitCommit        string
	EnvHash          string
}

func WriteCSVRows(path string, rows []ExperimentRow) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	_ = w.Write([]string{
		"run_id", "seed", "treatment", "group", "outage_s", "load_rps",
		"requested", "completed", "duplicate_effects", "invalid_stock",
		"latency_p95_ms", "sync_s", "git_commit", "env_hash",
	})
	for _, r := range rows {
		_ = w.Write([]string{
			r.RunID,
			strconv.Itoa(r.Seed),
			r.Treatment,
			r.GroupID,
			strconv.Itoa(r.OutageS),
			fmt.Sprintf("%.2f", r.LoadRPS),
			strconv.Itoa(r.Requested),
			strconv.Itoa(r.Completed),
			strconv.Itoa(r.DuplicateEffects),
			strconv.Itoa(r.InvalidStock),
			fmt.Sprintf("%.2f", r.LatencyP95MS),
			fmt.Sprintf("%.2f", r.SyncS),
			r.GitCommit,
			r.EnvHash,
		})
	}
	w.Flush()
	return w.Error()
}

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrNoStock     = errors.New("stock insuficiente o lote vencido")
	ErrConflict409 = errors.New("conflicto 409: mismo operation_id con carga distinta")
	ErrResNotFound = errors.New("reserva no encontrada")
	ErrQty         = errors.New("cantidad invalida")
	ErrExceedsRes  = errors.New("la cantidad supera lo reservado")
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
	AppointmentID string    `json:"appointment_id"`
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
		if valid[i].ExpiresAt.Equal(valid[j].ExpiresAt) {
			return valid[i].LotID < valid[j].LotID
		}
		return valid[i].ExpiresAt.Before(valid[j].ExpiresAt)
	})
	if len(valid) == 0 {
		return nil
	}
	return valid[0]
}

func (e *StockEngine) Reserve(now time.Time, opID, appointmentID, siteID, sku string, qty int) (Reservation, int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if qty <= 0 {
		return Reservation{}, 400, ErrQty
	}

	req := struct {
		OpID          string `json:"operation_id"`
		AppointmentID string `json:"appointment_id"`
		SiteID        string `json:"site_id"`
		SKU           string `json:"sku"`
		Qty           int    `json:"qty"`
	}{opID, appointmentID, siteID, sku, qty}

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
			var cached Reservation
			_ = json.Unmarshal(prev.RawPayload, &cached)
			return cached, 200, nil
		}
	}

	lot := pickFEFO(e.Lots, siteID, sku, qty, now)
	if lot == nil {
		return Reservation{}, 409, ErrNoStock
	}

	lot.QtyReserved += qty

	res := Reservation{
		ReservationID: "RES-" + siteID + "-" + opID,
		OperationID:   opID,
		AppointmentID: appointmentID,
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

	if qty <= 0 {
		return Movement{}, 400, ErrQty
	}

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
			var cached Movement
			_ = json.Unmarshal(prev.RawPayload, &cached)
			return cached, 200, nil
		}
	}

	lot := e.Lots[res.LotID]
	if lot == nil || !lot.ExpiresAt.After(now) || lot.QtyPhysical < qty {
		return Movement{}, 409, ErrNoStock
	}
	if e.DedupEnabled && qty > res.Qty {
		return Movement{}, 409, ErrExceedsRes
	}

	released := min(qty, res.Qty)
	lot.QtyPhysical -= qty
	lot.QtyReserved -= released
	res.Qty -= released
	if res.Qty == 0 {
		res.Status = "CONSUMED"
	}
	if lot.QtyPhysical < lot.QtyReserved {
		e.InvalidStock++
	}

	mov := Movement{
		MovementID:  fmt.Sprintf("MOV-%s-%06d", res.SiteID, len(e.Movements)+1),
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

func (e *StockEngine) SitePhysical(siteID string) int {
	e.mu.Lock()
	defer e.mu.Unlock()

	total := 0
	for _, l := range e.Lots {
		if l.SiteID == siteID {
			total += l.QtyPhysical
		}
	}
	return total
}

func CountDuplicateEffects(movements []Movement) int {
	seen := make(map[string]bool)
	duplicates := 0
	for _, m := range movements {
		if m.Type != "CONSUME" {
			continue
		}
		key := m.SiteID + ":" + m.OperationID
		if seen[key] {
			duplicates++
		}
		seen[key] = true
	}
	return duplicates
}

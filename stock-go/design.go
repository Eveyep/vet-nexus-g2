package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

const (
	seedDraw        = 20261224
	mainOrderSeed   = 20261225
	minMainSeed     = 1000
	maxMainSeed     = 9999
	runsPerSession  = 16
	initialStateID  = "EI-01"
	designDays      = 90
	openingLots     = 3
	lotIntervalDays = 5
	minLotUnits     = 18
	maxLotUnits     = 28
	minShelfDays    = 7
	maxShelfDays    = 45
	maxDailyDemand  = 10
)

var mainSummaryHeader = []string{
	"run_id", "pair_id", "seed", "group", "treatment",
	"run_order", "outage_s", "outage_real_s", "window_s", "load_rps",
	"requested", "completed", "denied", "rejected_ok", "no_response",
	"timeouts", "retries", "duplicate_effects", "invalid_stock", "stock_diff_units",
	"latency_p95_ms", "sync_s", "missing_reason", "run_status", "protocol_version",
	"workload_sha256", "initial_state_sha256", "git_commit", "env_hash", "started_at_utc",
}

var mainDetailHeader = []string{
	"run_id", "request_seq", "site_id", "operation_id", "attempt",
	"qty", "payload_hash", "loss_type", "sent_at_utc", "response_at_utc",
	"http_status", "latency_ms", "timed_out", "movement_id", "stock_before",
	"stock_after",
}

var errorHeader = []string{
	"run_id", "request_seq", "operation_id", "occurred_at_utc", "expected_result",
	"error_type", "description", "decision", "reason", "evidence",
	"reviewed_by",
}

type InitialState struct {
	ID           string `json:"initial_state_id"`
	SKU          string `json:"sku"`
	Lots         []*Lot `json:"lots"`
	Reservations string `json:"reservations"`
}

type StockEvent struct {
	Day        int
	Kind       string
	LotID      string
	Units      int
	ExpiresDay int
}

func MainSeeds() []int {
	rng := rand.New(rand.NewSource(seedDraw))
	seeds := make([]int, 0, SeedCount)
	for _, offset := range rng.Perm(maxMainSeed - minMainSeed + 1)[:SeedCount] {
		seeds = append(seeds, minMainSeed+offset)
	}
	sort.Ints(seeds)
	return seeds
}

func WorkloadID(seed, outageS int) string {
	return fmt.Sprintf("L-%d-%03d", seed, outageS)
}

func WorkloadRecords(seed, outageS int) [][]string {
	workload := BuildWorkload(seed, outageS)
	records := make([][]string, 0, len(workload))
	for _, r := range workload {
		records = append(records, []string{
			WorkloadID(seed, outageS), strconv.Itoa(r.Seq), strconv.Itoa(r.SentAtS), r.SiteID,
			r.OperationID, "CITA-" + r.OperationID, SKU, strconv.Itoa(r.Attempt), strconv.Itoa(r.Qty), r.Loss,
		})
	}
	return records
}

func hashRecords(records [][]string) (string, error) {
	var buffer bytes.Buffer
	if err := csv.NewWriter(&buffer).WriteAll(records); err != nil {
		return "", err
	}
	sum := sha256.Sum256(buffer.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

func MatrixRecords(plan []RunPlan, workloadHashes map[string]string, stateHash string) [][]string {
	records := make([][]string, 0, len(plan))
	for i, run := range plan {
		workloadID := WorkloadID(run.Seed, run.OutageS)
		records = append(records, []string{
			strconv.Itoa(run.Order), strconv.Itoa(i/runsPerSession + 1), run.PairID(), run.RunID(),
			strconv.Itoa(run.Seed), strconv.Itoa(run.OutageS), strconv.Itoa(i%2 + 1), run.Policy,
			workloadID, workloadHashes[workloadID], initialStateID, stateHash,
			strconv.Itoa(OutageStartS), strconv.Itoa(WindowS), strconv.Itoa(RequestsPerRun), "PENDIENTE",
		})
	}
	return records
}

func BuildStockScenario(seed int) []StockEvent {
	rng := rand.New(rand.NewSource(int64(seed)))
	var events []StockEvent
	lots := 0
	addLot := func(day int) {
		lots++
		units := minLotUnits + rng.Intn(maxLotUnits-minLotUnits+1)
		shelf := minShelfDays + rng.Intn(maxShelfDays-minShelfDays+1)
		events = append(events, StockEvent{
			Day: day, Kind: "INGRESO", LotID: fmt.Sprintf("LOTE-%d-%02d", seed, lots), Units: units, ExpiresDay: day + shelf,
		})
	}

	for day := 0; day < designDays; day++ {
		arrivals := 0
		if day == 0 {
			arrivals = openingLots
		} else if day%lotIntervalDays == 0 {
			arrivals = 1
		}
		for i := 0; i < arrivals; i++ {
			addLot(day)
		}
		events = append(events, StockEvent{Day: day, Kind: "DEMANDA", Units: rng.Intn(maxDailyDemand + 1)})
	}
	return events
}

func StockScenarioRecords(seeds []int) [][]string {
	var records [][]string
	for _, seed := range seeds {
		for _, e := range BuildStockScenario(seed) {
			lotID, expires := e.LotID, strconv.Itoa(e.ExpiresDay)
			if e.Kind == "DEMANDA" {
				lotID, expires = NotAvailable, NotAvailable
			}
			records = append(records, []string{
				fmt.Sprintf("V-%d", seed), strconv.Itoa(seed), strconv.Itoa(e.Day), e.Kind, lotID, strconv.Itoa(e.Units), expires,
			})
		}
	}
	return records
}

func WriteDesign(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	seeds := MainSeeds()

	state, err := json.MarshalIndent(InitialState{
		ID: initialStateID, SKU: SKU, Lots: labLots(),
		Reservations: "Una reserva por operacion de la carga, creada antes del segundo 0",
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "estado_inicial.json"), state, 0o644); err != nil {
		return err
	}
	stateSum := sha256.Sum256(state)

	var workloadRecords [][]string
	workloadHashes := make(map[string]string)
	for _, seed := range seeds {
		for _, outage := range Outages {
			records := WorkloadRecords(seed, outage)
			if workloadHashes[WorkloadID(seed, outage)], err = hashRecords(records); err != nil {
				return err
			}
			workloadRecords = append(workloadRecords, records...)
		}
	}
	plan := BuildPlan(mainOrderSeed, seeds)

	files := []struct {
		name    string
		header  []string
		records [][]string
	}{
		{"matriz_ejecuciones.csv", []string{
			"run_order", "session", "pair_id", "run_id", "seed", "outage_s", "order_in_pair", "treatment",
			"workload_id", "workload_sha256", "initial_state_id", "initial_state_sha256",
			"outage_start_s", "window_s", "requested_planned", "status",
		}, MatrixRecords(plan, workloadHashes, hex.EncodeToString(stateSum[:]))},
		{"workload.csv", []string{
			"workload_id", "request_seq", "planned_s", "site_id", "operation_id",
			"appointment_id", "sku", "attempt", "qty", "loss_type",
		}, workloadRecords},
		{"escenarios_fifo_fefo.csv", []string{
			"scenario_id", "seed", "day", "event", "lot_id", "units", "expires_day",
		}, StockScenarioRecords(seeds)},
	}
	for _, f := range files {
		path := filepath.Join(outDir, f.name)
		if err := WriteCSV(path, f.header, f.records); err != nil {
			return err
		}
		fmt.Printf("Generado %s con %d filas.\n", path, len(f.records))
	}

	templates := []struct {
		name   string
		header []string
	}{
		{"resumen_ejecuciones.csv", mainSummaryHeader},
		{"detalle_solicitudes.csv", mainDetailHeader},
		{"errores.csv", errorHeader},
	}
	for _, t := range templates {
		path := filepath.Join(outDir, t.name)
		if _, err := os.Stat(path); err == nil {
			fmt.Printf("Se conserva %s, ya existe.\n", path)
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := WriteCSV(path, t.header, nil); err != nil {
			return err
		}
		fmt.Printf("Generado %s, solo cabecera.\n", path)
	}
	return nil
}

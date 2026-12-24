package main

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"time"
)

const (
	PolicyBase       = "BASE"
	PolicyIdempotent = "IDEMPOTENT"
	NotAvailable     = "NA"
	ReasonNotMeasure = "NO_MEDIDO"
)

var (
	Outages = []int{0, 30, 120, 300}
	simBase = time.Date(2027, 1, 4, 14, 0, 0, 0, time.UTC)
)

const SeedCount = 12

type RunPlan struct {
	Seed    int
	OutageS int
	Policy  string
	Order   int
}

type RunSummary struct {
	Plan             RunPlan
	Requested        int
	Completed        int
	Denied           int
	NoResponse       int
	Retries          int
	DuplicateEffects int
	InvalidStock     int
	StockDiffUnits   int
	WorkloadSHA256   string
	StartedAt        time.Time
}

type RequestDetail struct {
	RunID       string
	Request     Request
	PayloadHash string
	HTTPStatus  string
	MovementID  string
	StockBefore string
	StockAfter  string
}

func (p RunPlan) PairID() string {
	return fmt.Sprintf("G2-%02d-%03d", p.Seed, p.OutageS)
}

func (p RunPlan) RunID() string {
	return p.PairID() + "-" + p.Policy[:1]
}

func PilotSeeds() []int {
	seeds := make([]int, SeedCount)
	for i := range seeds {
		seeds[i] = i + 1
	}
	return seeds
}

func BuildPlan(shuffleSeed int64, seeds []int) []RunPlan {
	rng := rand.New(rand.NewSource(shuffleSeed))
	var pairs [][2]RunPlan
	for _, outage := range Outages {
		for i, idx := range rng.Perm(len(seeds)) {
			first, second := PolicyBase, PolicyIdempotent
			if i >= len(seeds)/2 {
				first, second = second, first
			}
			pairs = append(pairs, [2]RunPlan{
				{Seed: seeds[idx], OutageS: outage, Policy: first},
				{Seed: seeds[idx], OutageS: outage, Policy: second},
			})
		}
	}
	rng.Shuffle(len(pairs), func(i, j int) { pairs[i], pairs[j] = pairs[j], pairs[i] })

	plan := make([]RunPlan, 0, len(pairs)*2)
	for _, pair := range pairs {
		for _, run := range pair {
			run.Order = len(plan) + 1
			plan = append(plan, run)
		}
	}
	return plan
}

func labLots() []*Lot {
	lots := make([]*Lot, 0, len(Sites))
	for _, site := range Sites {
		lots = append(lots, &Lot{
			LotID: "LOT-" + site, RegCode: "REG-" + site, SKU: SKU, SiteID: site,
			QtyPhysical: InitialPerSite, ExpiresAt: simBase.AddDate(0, 6, 0),
		})
	}
	return lots
}

func ExecuteRun(plan RunPlan, workload []Request) (RunSummary, []RequestDetail, error) {
	summary := RunSummary{Plan: plan, StartedAt: time.Now().UTC()}
	hash, err := hashObj(workload)
	if err != nil {
		return summary, nil, err
	}
	summary.WorkloadSHA256 = hash

	eng := NewStockEngine(labLots(), plan.Policy == PolicyIdempotent)
	reservations := make(map[string]string)
	for _, r := range workload {
		key := r.SiteID + ":" + r.OperationID
		if _, ok := reservations[key]; ok {
			continue
		}
		res, _, err := eng.Reserve(simBase, "RSV-"+r.OperationID, "CITA-"+r.OperationID, r.SiteID, SKU, r.Qty)
		if err != nil {
			return summary, nil, fmt.Errorf("%s: reserva inicial: %w", plan.RunID(), err)
		}
		reservations[key] = res.ReservationID
	}

	expected := InitialPerSite * len(Sites)
	processed := make(map[string]bool)
	details := make([]RequestDetail, 0, len(workload))

	for _, r := range workload {
		key := r.SiteID + ":" + r.OperationID
		payloadHash, err := hashObj([]any{r.OperationID, r.SiteID, reservations[key], r.Qty})
		if err != nil {
			return summary, nil, err
		}
		detail := RequestDetail{
			RunID: plan.RunID(), Request: r, PayloadHash: payloadHash,
			HTTPStatus: NotAvailable, StockBefore: NotAvailable, StockAfter: NotAvailable,
		}
		summary.Requested++
		if r.Attempt > 1 {
			summary.Retries++
		}
		if r.Loss != LossNone {
			summary.NoResponse++
		}
		if r.Loss != LossRequest {
			before, movementsBefore := eng.SitePhysical(r.SiteID), len(eng.Movements)
			now := simBase.Add(time.Duration(r.SentAtS) * time.Second)
			mov, code, err := eng.Consume(now, r.OperationID, reservations[key], r.Qty)
			if err != nil {
				return summary, nil, fmt.Errorf("%s solicitud %d: %w", plan.RunID(), r.Seq, err)
			}
			summary.Completed++
			if !processed[key] {
				processed[key] = true
				expected -= r.Qty
			}
			detail.HTTPStatus = strconv.Itoa(code)
			detail.StockBefore = strconv.Itoa(before)
			detail.StockAfter = strconv.Itoa(eng.SitePhysical(r.SiteID))
			if len(eng.Movements) > movementsBefore {
				detail.MovementID = mov.MovementID
			}
		}
		details = append(details, detail)
	}

	final := 0
	for _, site := range Sites {
		final += eng.SitePhysical(site)
	}
	summary.DuplicateEffects = CountDuplicateEffects(eng.Movements)
	summary.InvalidStock = eng.InvalidStock
	summary.StockDiffUnits = final - expected
	return summary, details, nil
}

var summaryHeader = []string{
	"run_id", "pair_id", "seed", "group", "treatment", "run_order", "outage_s", "load_rps",
	"requested", "completed", "denied", "no_response", "retries", "duplicate_effects",
	"invalid_stock", "stock_diff_units", "latency_p95_ms", "sync_s", "missing_reason",
	"protocol_version", "workload_sha256", "git_commit", "env_hash", "started_at_utc",
}

var detailHeader = []string{
	"run_id", "request_seq", "site_id", "operation_id", "attempt", "qty", "payload_hash",
	"loss_type", "sent_at_utc", "response_at_utc", "http_status", "latency_ms",
	"movement_id", "stock_before", "stock_after",
}

func SummaryRecords(rows []RunSummary, commit, envHash string) [][]string {
	records := make([][]string, 0, len(rows))
	for _, s := range rows {
		records = append(records, []string{
			s.Plan.RunID(), s.Plan.PairID(), strconv.Itoa(s.Plan.Seed), "G2", s.Plan.Policy,
			strconv.Itoa(s.Plan.Order), strconv.Itoa(s.Plan.OutageS), fmt.Sprintf("%.2f", LoadRPS),
			strconv.Itoa(s.Requested), strconv.Itoa(s.Completed), strconv.Itoa(s.Denied),
			strconv.Itoa(s.NoResponse), strconv.Itoa(s.Retries), strconv.Itoa(s.DuplicateEffects),
			strconv.Itoa(s.InvalidStock), strconv.Itoa(s.StockDiffUnits),
			NotAvailable, NotAvailable, ReasonNotMeasure, ProtocolVersion, s.WorkloadSHA256,
			commit, envHash, s.StartedAt.Format(time.RFC3339),
		})
	}
	return records
}

func DetailRecords(rows []RequestDetail) [][]string {
	records := make([][]string, 0, len(rows))
	for _, d := range rows {
		r := d.Request
		sentAt := simBase.Add(time.Duration(r.SentAtS) * time.Second)
		records = append(records, []string{
			d.RunID, strconv.Itoa(r.Seq), r.SiteID, r.OperationID, strconv.Itoa(r.Attempt),
			strconv.Itoa(r.Qty), d.PayloadHash, r.Loss, sentAt.Format("2006-01-02T15:04:05.000Z"),
			NotAvailable, d.HTTPStatus, NotAvailable, d.MovementID, d.StockBefore, d.StockAfter,
		})
	}
	return records
}

func WriteCSV(path string, header []string, records [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	if err := w.Write(header); err != nil {
		return err
	}
	return w.WriteAll(records)
}

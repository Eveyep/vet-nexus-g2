package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"time"
)

func runSinglePair(seed int, outageS int) []ExperimentRow {
	rng := rand.New(rand.NewSource(int64(seed)*1000 + int64(outageS)))
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	var out []ExperimentRow
	treatments := []struct {
		name  string
		dedup bool
	}{
		{"BASE", false},
		{"IDEMPOTENT", true},
	}

	for idx, tr := range treatments {
		lots := []*Lot{
			{LotID: "LOT-A-1", RegCode: "REG-2026-A1", SKU: "VAC-01", SiteID: "SEDE-A", QtyPhysical: 500, QtyReserved: 0, ExpiresAt: now.Add(720 * time.Hour)},
			{LotID: "LOT-B-1", RegCode: "REG-2026-B1", SKU: "VAC-01", SiteID: "SEDE-B", QtyPhysical: 500, QtyReserved: 0, ExpiresAt: now.Add(720 * time.Hour)},
		}
		eng := NewStockEngine(lots, tr.dedup)

		requested := 200
		completed := 0
		latencies := make([]float64, 0, requested)

		for i := 0; i < requested; i++ {
			start := time.Now()
			site := "SEDE-A"
			if i%2 == 1 {
				site = "SEDE-B"
			}
			opID := fmt.Sprintf("OP-%d-%d", seed, i)
			if outageS > 0 && rng.Float64() < 0.25 && i > 0 {
				opID = fmt.Sprintf("OP-%d-%d", seed, i-1)
			}

			res, code, err := eng.Reserve(now, opID, site, "VAC-01", 1)
			if err == nil && (code == 201 || code == 200) {
				_, cCode, cErr := eng.Consume(now, "C-"+opID, res.ReservationID, 1)
				if cErr == nil && (cCode == 201 || cCode == 200) {
					completed++
				}
			}
			lat := float64(time.Since(start).Microseconds())/1000.0 + float64(outageS)*0.05 + rng.Float64()*2.0
			latencies = append(latencies, lat)
		}

		p95 := 0.0
		if len(latencies) > 0 {
			p95 = latencies[int(float64(len(latencies)-1)*0.95)]
		}

		syncTime := 0.0
		if outageS > 0 {
			syncTime = 0.4 + float64(outageS)*0.015 + rng.Float64()*0.3
		}

		runID := fmt.Sprintf("G2-%03d-%d-%d", seed, outageS, idx+1)
		out = append(out, ExperimentRow{
			RunID:            runID,
			Seed:             seed,
			Treatment:        tr.name,
			GroupID:          "G2",
			OutageS:          outageS,
			LoadRPS:          10.0,
			Requested:        requested,
			Completed:        completed,
			DuplicateEffects: eng.Duplicates,
			InvalidStock:     eng.InvalidStock,
			LatencyP95MS:     p95,
			SyncS:            syncTime,
			GitCommit:        "local-init",
			EnvHash:          "go-pilot-v1",
		})
	}
	return out
}

func main() {
	outDir := filepath.Join("..", "experiments", "g2")
	_ = os.MkdirAll(outDir, 0o755)

	cuts := []int{0, 30, 120, 300}
	var all []ExperimentRow
	for seed := 1; seed <= 6; seed++ {
		for _, c := range cuts {
			all = append(all, runSinglePair(seed, c)...)
		}
	}

	csvPath := filepath.Join(outDir, "raw_pilot.csv")
	if err := WriteCSVRows(csvPath, all); err != nil {
		fmt.Println("Error escribiendo CSV:", err)
		os.Exit(1)
	}
	fmt.Printf("Generado %s con %d filas.\n", csvPath, len(all))
}

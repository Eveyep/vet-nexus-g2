package main

import (
	"reflect"
	"testing"
)

func TestReintentoConservaLaOperacion(t *testing.T) {
	retries := 0
	for seed := 1; seed <= SeedCount; seed++ {
		original := make(map[string]Request)
		workload := BuildWorkload(seed, 300)
		if len(workload) != RequestsPerRun {
			t.Fatalf("semilla %d: %d solicitudes", seed, len(workload))
		}
		for _, r := range workload {
			if r.Attempt == 1 {
				original[r.OperationID] = r
				continue
			}
			retries++
			o, ok := original[r.OperationID]
			if !ok || o.SiteID != r.SiteID || o.Qty != r.Qty {
				t.Fatalf("el reintento %+v no coincide con %+v", r, o)
			}
		}
	}
	if retries == 0 {
		t.Fatal("la carga no genero reintentos")
	}
}

func TestCargaRepetible(t *testing.T) {
	if !reflect.DeepEqual(BuildWorkload(7, 120), BuildWorkload(7, 120)) {
		t.Fatal("la misma semilla dio cargas distintas")
	}
	if reflect.DeepEqual(BuildWorkload(7, 120), BuildWorkload(8, 120)) {
		t.Fatal("dos semillas dieron la misma carga")
	}
}

func TestPlanBalanceado(t *testing.T) {
	plan := BuildPlan(orderSeed, PilotSeeds())
	if len(plan) != SeedCount*len(Outages)*2 {
		t.Fatalf("%d ejecuciones", len(plan))
	}
	baseFirst := make(map[int]int)
	ids := make(map[string]bool)
	for i := 0; i < len(plan); i += 2 {
		a, b := plan[i], plan[i+1]
		if a.PairID() != b.PairID() || a.Policy == b.Policy {
			t.Fatalf("par mal formado: %+v y %+v", a, b)
		}
		ids[a.RunID()], ids[b.RunID()] = true, true
		if a.Policy == PolicyBase {
			baseFirst[a.OutageS]++
		}
	}
	if len(ids) != len(plan) {
		t.Fatal("hay run_id repetidos")
	}
	for _, outage := range Outages {
		if baseFirst[outage] != SeedCount/2 {
			t.Fatalf("corte %d: BASE empieza %d veces", outage, baseFirst[outage])
		}
	}
}

func TestResumenCoincideConElDetalle(t *testing.T) {
	for _, plan := range BuildPlan(orderSeed, PilotSeeds()) {
		summary, details, err := ExecuteRun(plan, BuildWorkload(plan.Seed, plan.OutageS))
		if err != nil {
			t.Fatal(err)
		}
		movements := make(map[string]int)
		excess := 0
		for _, d := range details {
			if d.MovementID == "" {
				continue
			}
			key := d.Request.SiteID + ":" + d.Request.OperationID
			movements[key]++
			if movements[key] > 1 {
				excess += d.Request.Qty
			}
		}
		duplicates := 0
		for _, n := range movements {
			duplicates += n - 1
		}
		if summary.DuplicateEffects != duplicates || summary.StockDiffUnits != -excess {
			t.Fatalf("%s: resumen %d y %d, detalle %d y %d", plan.RunID(),
				summary.DuplicateEffects, summary.StockDiffUnits, duplicates, -excess)
		}
		if plan.Policy == PolicyIdempotent && duplicates != 0 {
			t.Fatalf("%s dejo %d duplicados", plan.RunID(), duplicates)
		}
	}
}

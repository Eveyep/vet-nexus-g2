package main

import (
	"reflect"
	"testing"
)

func TestSemillasDelEnsayo(t *testing.T) {
	seeds := MainSeeds()
	if len(seeds) != SeedCount || !reflect.DeepEqual(seeds, MainSeeds()) {
		t.Fatalf("el sorteo no es repetible: %v", seeds)
	}
	seen := make(map[int]bool)
	for _, s := range seeds {
		if s < minMainSeed || s > maxMainSeed || seen[s] {
			t.Fatalf("semilla no valida: %d", s)
		}
		seen[s] = true
	}
}

func TestMatrizCompleta(t *testing.T) {
	plan := BuildPlan(mainOrderSeed, MainSeeds())
	if len(plan) != 96 {
		t.Fatalf("%d ejecuciones", len(plan))
	}
	first := make(map[int]int)
	runs := make(map[string]bool)
	pairs := make(map[string]int)
	for i, run := range plan {
		runs[run.RunID()] = true
		pairs[run.PairID()]++
		if i%2 == 0 && run.Policy == PolicyBase {
			first[run.OutageS]++
		}
	}
	if len(runs) != 96 || len(pairs) != 48 {
		t.Fatalf("%d ejecuciones y %d pares distintos", len(runs), len(pairs))
	}
	for _, outage := range Outages {
		if first[outage] != 6 {
			t.Fatalf("corte %d: BASE empieza %d veces", outage, first[outage])
		}
	}
}

func TestCargaDelEnsayo(t *testing.T) {
	for _, seed := range MainSeeds() {
		for _, outage := range Outages {
			records := WorkloadRecords(seed, outage)
			units := make(map[string]int)
			for _, r := range BuildWorkload(seed, outage) {
				units[r.SiteID] += r.Qty
			}
			if len(records) != RequestsPerRun || units["SEDE-A"] > InitialPerSite || units["SEDE-B"] > InitialPerSite {
				t.Fatalf("%s: %d solicitudes, unidades %v", WorkloadID(seed, outage), len(records), units)
			}
		}
	}
}

func TestEscenarioFIFOFEFO(t *testing.T) {
	events := BuildStockScenario(7)
	if !reflect.DeepEqual(events, BuildStockScenario(7)) {
		t.Fatal("la misma semilla dio escenarios distintos")
	}
	lots, demand := 0, 0
	for _, e := range events {
		switch e.Kind {
		case "INGRESO":
			lots++
			if e.ExpiresDay <= e.Day {
				t.Fatalf("lote vencido al ingresar: %+v", e)
			}
		case "DEMANDA":
			demand++
		}
	}
	if lots != openingLots+(designDays-1)/lotIntervalDays || demand != designDays {
		t.Fatalf("%d lotes y %d dias de demanda", lots, demand)
	}
}

package main

import (
	"sync"
	"testing"
	"time"
)

func TestReserveAndIdempotency(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	eng := NewStockEngine([]*Lot{
		{
			LotID: "LOT-A-01", RegCode: "REG-01", SKU: "VAC-RAB-01",
			SiteID: "SEDE-A", QtyPhysical: 10, QtyReserved: 0,
			ExpiresAt: now.Add(48 * time.Hour),
		},
	}, true)

	res, code, err := eng.Reserve(now, "OP-1", "SEDE-A", "VAC-RAB-01", 2)
	if err != nil || code != 201 {
		t.Fatalf("esperaba 201, obtuve %d (%v)", code, err)
	}
	if eng.Lots["LOT-A-01"].QtyPhysical != 10 || eng.Lots["LOT-A-01"].Available(now) != 8 {
		t.Fatalf("cantidades inesperadas tras reserva")
	}

	_, code2, err2 := eng.Reserve(now, "OP-1", "SEDE-A", "VAC-RAB-01", 2)
	if err2 != nil || code2 != 200 {
		t.Fatalf("esperaba 200 en reintento identico, obtuve %d (%v)", code2, err2)
	}

	_, code3, _ := eng.Reserve(now, "OP-1", "SEDE-A", "VAC-RAB-01", 5)
	if code3 != 409 {
		t.Fatalf("esperaba 409 en conflicto de carga, obtuve %d", code3)
	}

	_ = res
}

func TestConcurrentLastUnits(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	eng := NewStockEngine([]*Lot{
		{
			LotID: "LOT-A-01", RegCode: "REG-01", SKU: "VAC-RAB-01",
			SiteID: "SEDE-A", QtyPhysical: 3, QtyReserved: 0,
			ExpiresAt: now.Add(48 * time.Hour),
		},
	}, true)

	var wg sync.WaitGroup
	success := 0
	var mu sync.Mutex

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, code, err := eng.Reserve(now, "OP-RACE-"+string(rune('A'+idx)), "SEDE-A", "VAC-RAB-01", 2)
			if err == nil && code == 201 {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	if success != 1 {
		t.Fatalf("esperaba exactamente 1 reserva exitosa, hubo %d", success)
	}
}

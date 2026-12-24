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

	res, code, err := eng.Reserve(now, "OP-1", "CITA-1", "SEDE-A", "VAC-RAB-01", 2)
	if err != nil || code != 201 {
		t.Fatalf("esperaba 201, obtuve %d (%v)", code, err)
	}
	if eng.Lots["LOT-A-01"].QtyPhysical != 10 || eng.Lots["LOT-A-01"].Available(now) != 8 {
		t.Fatalf("cantidades inesperadas tras reserva")
	}

	_, code2, err2 := eng.Reserve(now, "OP-1", "CITA-1", "SEDE-A", "VAC-RAB-01", 2)
	if err2 != nil || code2 != 200 {
		t.Fatalf("esperaba 200 en reintento identico, obtuve %d (%v)", code2, err2)
	}

	_, code3, _ := eng.Reserve(now, "OP-1", "CITA-1", "SEDE-A", "VAC-RAB-01", 5)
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
			_, code, err := eng.Reserve(now, "OP-RACE-"+string(rune('A'+idx)), "CITA-1", "SEDE-A", "VAC-RAB-01", 2)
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

func newU01Engine(t *testing.T, dedup bool) (*StockEngine, string, string, time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	eng := newU01Lots(now, dedup)
	resA, _, errA := eng.Reserve(now, "R01", "CITA-A", "SEDE-A", "VAC-RAB-01", 2)
	resB, _, errB := eng.Reserve(now, "R02", "CITA-B", "SEDE-B", "VAC-RAB-01", 3)
	if errA != nil || errB != nil {
		t.Fatalf("no se pudo reservar: %v, %v", errA, errB)
	}
	return eng, resA.ReservationID, resB.ReservationID, now
}

func TestCasoU01(t *testing.T) {
	cases := []struct {
		name                       string
		dedup                      bool
		retryCode, stockA, repeats int
	}{
		{"IDEMPOTENT", true, 200, 8, 0},
		{"BASE", false, 201, 6, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			eng, resA, resB, now := newU01Engine(t, c.dedup)
			first, code, err := eng.Consume(now, "U01", resA, 2)
			if err != nil || code != 201 {
				t.Fatalf("primer consumo: %d (%v)", code, err)
			}
			second, code, err := eng.Consume(now, "U01", resA, 2)
			if err != nil || code != c.retryCode {
				t.Fatalf("reintento: esperaba %d, obtuve %d (%v)", c.retryCode, code, err)
			}
			if same := first.MovementID == second.MovementID; same != c.dedup {
				t.Fatalf("movimientos %s y %s", first.MovementID, second.MovementID)
			}
			if _, code, err := eng.Consume(now, "U02", resB, 3); err != nil || code != 201 {
				t.Fatalf("consumo en B: %d (%v)", code, err)
			}
			if a, b := eng.SitePhysical("SEDE-A"), eng.SitePhysical("SEDE-B"); a != c.stockA || b != 4 {
				t.Fatalf("esperaba A=%d y B=4, obtuve A=%d y B=%d", c.stockA, a, b)
			}
			if d := CountDuplicateEffects(eng.Movements); d != c.repeats {
				t.Fatalf("esperaba %d duplicados, obtuve %d", c.repeats, d)
			}
		})
	}
}

func TestConsumoLiberaReserva(t *testing.T) {
	eng, resA, _, now := newU01Engine(t, true)
	if _, _, err := eng.Consume(now, "U01", resA, 2); err != nil {
		t.Fatal(err)
	}
	lot := eng.Lots["LOT-A-01"]
	if lot.QtyPhysical != 8 || lot.QtyReserved != 0 || lot.Available(now) != 8 {
		t.Fatalf("fisico %d, reservado %d, disponible %d", lot.QtyPhysical, lot.QtyReserved, lot.Available(now))
	}
}

func TestConsumosRechazados(t *testing.T) {
	cases := []struct {
		name, opID, resID string
		qty, code         int
	}{
		{"mismo id con otra cantidad", "U01", "", 1, 409},
		{"mas de lo reservado", "U03", "", 1, 409},
		{"cantidad cero", "U04", "", 0, 400},
		{"cantidad negativa", "U05", "", -2, 400},
		{"reserva inexistente", "U06", "RES-X", 1, 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			eng, resA, _, now := newU01Engine(t, true)
			if _, _, err := eng.Consume(now, "U01", resA, 2); err != nil {
				t.Fatal(err)
			}
			resID := c.resID
			if resID == "" {
				resID = resA
			}
			_, code, err := eng.Consume(now, c.opID, resID, c.qty)
			if err == nil || code != c.code {
				t.Fatalf("esperaba %d, obtuve %d (%v)", c.code, code, err)
			}
			if eng.SitePhysical("SEDE-A") != 8 || len(eng.Movements) != 1 {
				t.Fatal("un rechazo cambio el inventario")
			}
		})
	}
}

func TestMismoIDEnDosSedes(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	eng := newU01Lots(now, true)
	a, _, errA := eng.Reserve(now, "R01", "CITA-A", "SEDE-A", "VAC-RAB-01", 2)
	b, _, errB := eng.Reserve(now, "R01", "CITA-B", "SEDE-B", "VAC-RAB-01", 3)
	if errA != nil || errB != nil || a.ReservationID == b.ReservationID || len(eng.Reservations) != 2 {
		t.Fatalf("las reservas chocan entre sedes: %s y %s", a.ReservationID, b.ReservationID)
	}
}

func newU01Lots(now time.Time, dedup bool) *StockEngine {
	return NewStockEngine([]*Lot{
		{LotID: "LOT-A-01", SKU: "VAC-RAB-01", SiteID: "SEDE-A", QtyPhysical: 10, ExpiresAt: now.Add(48 * time.Hour)},
		{LotID: "LOT-B-01", SKU: "VAC-RAB-01", SiteID: "SEDE-B", QtyPhysical: 7, ExpiresAt: now.Add(48 * time.Hour)},
	}, dedup)
}

func TestFEFOIgnoraVencidos(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	eng := NewStockEngine([]*Lot{
		{LotID: "VENCIDO", SKU: "VAC-RAB-01", SiteID: "SEDE-A", QtyPhysical: 5, ExpiresAt: now.Add(-time.Hour)},
		{LotID: "LEJANO", SKU: "VAC-RAB-01", SiteID: "SEDE-A", QtyPhysical: 5, ExpiresAt: now.Add(72 * time.Hour)},
		{LotID: "CERCANO", SKU: "VAC-RAB-01", SiteID: "SEDE-A", QtyPhysical: 5, ExpiresAt: now.Add(24 * time.Hour)},
	}, true)
	res, _, err := eng.Reserve(now, "R01", "CITA-1", "SEDE-A", "VAC-RAB-01", 2)
	if err != nil || res.LotID != "CERCANO" {
		t.Fatalf("esperaba el lote CERCANO, obtuve %s (%v)", res.LotID, err)
	}
}

func TestReintentosSimultaneos(t *testing.T) {
	eng, resA, _, now := newU01Engine(t, true)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			eng.Consume(now, "U01", resA, 2)
		}()
	}
	wg.Wait()
	if len(eng.Movements) != 1 || eng.SitePhysical("SEDE-A") != 8 {
		t.Fatalf("%d movimientos y saldo %d", len(eng.Movements), eng.SitePhysical("SEDE-A"))
	}
}

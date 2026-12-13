package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func at(min int) time.Time {
	return time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
}
func ptr(t time.Time) *time.Time { return &t }

func crossBorder() *Payment {
	return &Payment{ID: uuid.New(), CorridorID: "c-1", Amount: 3_000_000, Currency: "ETB", SettlementCurrency: "KES", FxRate: "0.84452"}
}

func TestMeasure_ConvertsSettlementCostsAtTheLockedRate(t *testing.T) {
	legs := []PaymentLeg{
		{Leg: LegCollection, Status: LegCompleted, Amount: 3_000_000, Currency: "ETB", CostAmount: 30_000, CostCurrency: "ETB", StartedAt: at(0), CompletedAt: ptr(at(3))},
		{Leg: LegFX, Status: LegCompleted, Amount: 2_533_560, Currency: "KES", CostAmount: 46_440, CostCurrency: "KES", StartedAt: at(0), CompletedAt: ptr(at(3))},
	}
	m, ok := MeasureCorridorPayment(crossBorder(), legs)
	if !ok || !m.CostKnown {
		t.Fatalf("want a measured cost, got ok=%v %+v", ok, m)
	}
	// 30000 ETB + 46440 KES / 0.84452 = 84989.94 ETB minor of 3,000,000 = 28329.94 ppm → 28330.
	if m.CostPPM != 28_330 {
		t.Errorf("cost ppm = %d, want 28330", m.CostPPM)
	}
	if m.PaidOut {
		t.Error("no payout leg: not paid out")
	}

	legs = append(legs, PaymentLeg{Leg: LegPayout, Status: LegCompleted, StartedAt: at(10), CompletedAt: ptr(at(95))})
	m, _ = MeasureCorridorPayment(crossBorder(), legs)
	if !m.PaidOut || m.SettlementSeconds != 95*60 {
		t.Errorf("settlement = %v %ds, want paid out after 5700s", m.PaidOut, m.SettlementSeconds)
	}
}

func TestMeasure_FailsClosed(t *testing.T) {
	collected := PaymentLeg{Leg: LegCollection, Status: LegCompleted, CostAmount: 100, CostCurrency: "ETB", StartedAt: at(0)}

	if _, ok := MeasureCorridorPayment(crossBorder(), []PaymentLeg{{Leg: LegCollection, Status: LegPending}}); ok {
		t.Error("an uncollected payment is not measured")
	}
	if m, _ := MeasureCorridorPayment(crossBorder(), []PaymentLeg{collected, {Leg: LegFX, CostAmount: 5, CostCurrency: "USD"}}); m.CostKnown {
		t.Error("a cost in a third currency is unknown, not guessed")
	}
	p := crossBorder()
	p.FxRate = ""
	if m, _ := MeasureCorridorPayment(p, []PaymentLeg{collected, {Leg: LegFX, CostAmount: 5, CostCurrency: "KES"}}); m.CostKnown {
		t.Error("a settlement-currency cost without a rate is unknown")
	}
	if m, _ := MeasureCorridorPayment(crossBorder(), []PaymentLeg{collected, {Leg: LegPayout, Status: LegFailed, CompletedAt: ptr(at(5))}}); m.PaidOut {
		t.Error("a failed payout is not paid out")
	}
}

func TestMeasure_ExponentsDiffer(t *testing.T) {
	// 1 ETB = 0.25 TND (3 decimals): 750 TND minor = 0.750 TND = 3 ETB = 300 ETB minor, 1% of 30000.
	p := &Payment{ID: uuid.New(), Amount: 30_000, Currency: "ETB", SettlementCurrency: "TND", FxRate: "0.25"}
	m, _ := MeasureCorridorPayment(p, []PaymentLeg{{Leg: LegCollection, Status: LegCompleted}, {Leg: LegFX, CostAmount: 750, CostCurrency: "TND"}})
	if !m.CostKnown || m.CostPPM != 10_000 {
		t.Errorf("cost ppm = %d (%v), want 10000", m.CostPPM, m.CostKnown)
	}
}

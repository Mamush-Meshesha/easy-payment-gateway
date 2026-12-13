package domain

import (
	"math/big"
	"time"
)

// CorridorPayment is one collected cross-border payment, measured for the
// corridor KPIs: all-in cost from its legs and, once paid out, settlement time.
type CorridorPayment struct {
	PaymentID         string
	CorridorID        string
	Amount            int64
	Currency          string
	CostKnown         bool
	CostPPM           int64
	CostBasis         string // see costBasis
	Margin            *int64 // expected, see Economics
	PaidOut           bool
	SettlementSeconds int64
	CreatedAt         time.Time
}

const ppm = 1_000_000

// MeasureCorridorPayment measures a payment from its legs. ok is false when the
// payment has not been collected. A cost in a currency other than the payment's
// or its settlement currency, or one that needs a missing rate, makes the cost
// unknown rather than guessed.
func MeasureCorridorPayment(p *Payment, legs []PaymentLeg) (m CorridorPayment, ok bool) {
	byLeg := make(map[string]*PaymentLeg, len(legs))
	for i := range legs {
		byLeg[legs[i].Leg] = &legs[i]
	}
	collection := byLeg[LegCollection]
	if collection == nil || collection.Status != LegCompleted || p.Amount <= 0 {
		return m, false
	}
	m = CorridorPayment{PaymentID: p.ID.String(), CorridorID: p.CorridorID, Amount: p.Amount, Currency: p.Currency, CreatedAt: p.CreatedAt, CostBasis: costBasis(legs), Margin: p.Margin}

	if total, known := costInPaymentCurrency(p, legs); known {
		share := new(big.Rat).Quo(new(big.Rat).Mul(total, big.NewRat(ppm, 1)), big.NewRat(p.Amount, 1))
		m.CostKnown, m.CostPPM = true, roundHalfUp(share)
	}
	if payout := byLeg[LegPayout]; payout != nil && payout.Status == LegCompleted && payout.CompletedAt != nil {
		m.PaidOut = true
		m.SettlementSeconds = int64(payout.CompletedAt.Sub(collection.StartedAt) / time.Second)
	}
	return m, true
}

// Bases of a payment's cost.
const (
	BasisActual  = "ACTUAL"  // every leg's cost is what the partner charged
	BasisModel   = "MODEL"   // at least one is the expected cost
	BasisPartial = "PARTIAL" // at least one is missing
)

func costBasis(legs []PaymentLeg) string {
	basis := BasisActual
	for _, l := range legs {
		if l.Leg == LegFX || l.Leg == LegReturn || l.Status != LegCompleted {
			continue
		}
		switch l.CostSource {
		case CostActual:
		case CostModel:
			basis = BasisModel
		default:
			return BasisPartial
		}
	}
	return basis
}

// costInPaymentCurrency sums the legs' costs in minor units of the payment's
// currency, converting settlement-currency costs at the payment's locked rate.
func costInPaymentCurrency(p *Payment, legs []PaymentLeg) (*big.Rat, bool) {
	total := new(big.Rat)
	for _, l := range legs {
		if l.CostAmount == 0 {
			continue
		}
		cost, ok := inPaymentCurrency(p, l.CostAmount, l.CostCurrency)
		if !ok {
			return nil, false
		}
		total.Add(total, cost)
	}
	return total, true
}

func pow10(n int) *big.Rat {
	r := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(n))), nil))
	if n < 0 {
		r.Inv(r)
	}
	return r
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// roundHalfUp rounds a non-negative rational to the nearest integer, halves up.
func roundHalfUp(r *big.Rat) int64 {
	n := new(big.Int).Mul(r.Num(), big.NewInt(2))
	n.Add(n, r.Denom())
	d := new(big.Int).Mul(r.Denom(), big.NewInt(2))
	return n.Quo(n, d).Int64()
}

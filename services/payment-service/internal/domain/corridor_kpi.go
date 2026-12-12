package domain

import (
	"math/big"
	"time"

	money "payment-gateway/go-money"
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
	m = CorridorPayment{PaymentID: p.ID.String(), CorridorID: p.CorridorID, Amount: p.Amount, Currency: p.Currency, CreatedAt: p.CreatedAt}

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

// costInPaymentCurrency sums the legs' costs in minor units of the payment's
// currency, converting settlement-currency costs at the payment's locked rate.
func costInPaymentCurrency(p *Payment, legs []PaymentLeg) (*big.Rat, bool) {
	total := new(big.Rat)
	for _, l := range legs {
		if l.CostAmount == 0 {
			continue
		}
		cost := big.NewRat(l.CostAmount, 1)
		switch {
		case l.CostCurrency == p.Currency:
			total.Add(total, cost)
		case l.CostCurrency != "" && l.CostCurrency == p.SettlementCurrency:
			rate, ok := new(big.Rat).SetString(p.FxRate)
			es, err1 := money.Exponent(p.Currency)
			ed, err2 := money.Exponent(p.SettlementCurrency)
			if !ok || rate.Sign() <= 0 || err1 != nil || err2 != nil {
				return nil, false
			}
			// cost_dst_minor / 10^ed = cost in major units; ÷ rate = source major; × 10^es = source minor.
			converted := new(big.Rat).Quo(cost, rate)
			converted.Mul(converted, pow10(es-ed))
			total.Add(total, converted)
		default:
			return nil, false
		}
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

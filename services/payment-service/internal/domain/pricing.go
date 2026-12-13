package domain

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"

	money "payment-gateway/go-money"
)

// FeeRequest is what decides the fee of a payment.
type FeeRequest struct {
	MerchantID    uuid.UUID
	CorridorID    string // cross-border only
	PaymentMethod string
	Amount        int64
	Currency      string
	RollingVolume int64  // selects the merchant's volume tier (see SucceededVolume)
	TaxCountry    string // the merchant's country, whose taxes the fee carries
}

type PricingResponse struct {
	TotalFee       int64 // what the merchant pays, with Tax
	Tax            int64
	AllowBelowCost bool // the price may be sold below what the payment costs us
}

// LegCost is what one leg of a payment is expected to cost us, in Currency.
type LegCost struct {
	Leg      string `json:"leg"`
	Partner  string `json:"partner,omitempty"` // empty in a question: not known yet
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"` // in a question: what the leg moves
}

// PartnerShare is a partner's part of a payment's fee.
type PartnerShare struct {
	Party  string
	Amount int64
}

type PricingClient interface {
	// CalculateFee: ErrNoPrice when no fee is configured.
	CalculateFee(ctx context.Context, r FeeRequest) (*PricingResponse, error)
	// EstimateCosts answers with one cost per leg, or nil for a leg whose cost is
	// not configured.
	EstimateCosts(ctx context.Context, legs []LegCost) ([]*LegCost, error)
	// SplitRevenue returns what the corridor's partners get of a fee without tax.
	SplitRevenue(ctx context.Context, corridorID string, fee int64) ([]PartnerShare, error)
}

// RevenueRepository finds the payments whose fee is still to be shared.
type RevenueRepository interface {
	// ListRevenueDue returns paid-out payments with a fee, by ID after the given one.
	ListRevenueDue(ctx context.Context, after uuid.UUID, limit int) ([]Payment, error)
	MarkRevenueShared(ctx context.Context, paymentID uuid.UUID, at time.Time) error
}

var (
	// ErrBelowCost: the payment would cost us more than it earns.
	ErrBelowCost = errors.New("the fee of this payment does not cover what it costs to process")
	// ErrCostUnknown: a partner's cost is not configured, so a LIVE cross-border
	// payment cannot be priced safely.
	ErrCostUnknown = errors.New("the cost of this route is not configured")
)

// Economics is what a payment is expected to cost and leave us. Merchants do not see it.
type Economics struct {
	ExpectedCosts []LegCost `json:"-" gorm:"type:text;serializer:json"`
	// Margin is the fee without tax plus the FX margin less the expected costs, in
	// the payer's currency and before the partners' shares. nil = a cost is not known.
	Margin *int64 `json:"-"`
}

// CostsColumn is how ExpectedCosts is stored, for updates that name their columns.
func CostsColumn(costs []LegCost) string {
	b, _ := json.Marshal(costs) // plain strings and numbers: cannot fail
	return string(b)
}

// CostOf is the expected cost of a leg, 0 when not known.
func (e *Economics) CostOf(leg string) int64 {
	for _, c := range e.ExpectedCosts {
		if c.Leg == leg {
			return c.Amount
		}
	}
	return 0
}

// SetMargin works out the margin of p from what each leg costs. fxMargin is in
// the settlement currency.
func (p *Payment) SetMargin(costs []LegCost, fxMargin int64) error {
	total := new(big.Rat).SetInt64(p.FeeAmount - p.TaxAmount)
	add := func(amount int64, currency string, sign int64) error {
		v, ok := inPaymentCurrency(p, amount, currency)
		if !ok {
			return ErrCostUnknown
		}
		total.Add(total, v.Mul(v, big.NewRat(sign, 1)))
		return nil
	}
	if fxMargin != 0 {
		if err := add(fxMargin, p.SettlementCurrency, 1); err != nil {
			return err
		}
	}
	for _, c := range costs {
		if err := add(c.Amount, c.Currency, -1); err != nil {
			return err
		}
	}
	// Rounded down, so a margin is never shown too high.
	margin := new(big.Int).Div(total.Num(), total.Denom()).Int64()
	p.ExpectedCosts, p.Margin = costs, &margin
	return nil
}

// inPaymentCurrency converts an amount in the payment's or its settlement
// currency to minor units of the payment's currency, at the locked rate.
func inPaymentCurrency(p *Payment, amount int64, currency string) (*big.Rat, bool) {
	v := big.NewRat(amount, 1)
	if currency == p.Currency {
		return v, true
	}
	if currency == "" || currency != p.SettlementCurrency {
		return nil, false
	}
	rate, ok := new(big.Rat).SetString(p.FxRate)
	es, err1 := money.Exponent(p.Currency)
	ed, err2 := money.Exponent(p.SettlementCurrency)
	if !ok || rate.Sign() <= 0 || err1 != nil || err2 != nil {
		return nil, false
	}
	// amount / 10^ed = major units; ÷ rate = source major; × 10^es = source minor.
	v.Quo(v, rate)
	return v.Mul(v, pow10(es-ed)), true
}

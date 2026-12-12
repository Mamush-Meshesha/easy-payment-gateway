package domain

import (
	"errors"
	"fmt"
	"math/big"

	"payment-gateway/go-money"

	"github.com/google/uuid"
)

var (
	// ErrRefundAmount: more than what is left to refund, or not positive.
	ErrRefundAmount = errors.New("invalid refund amount")
	// ErrRefundNotCovered: the merchant's free balance does not cover the refund.
	ErrRefundNotCovered = errors.New("your balance does not cover this refund")
	// ErrRefundCost: the refund costs the merchant more than it allowed.
	ErrRefundCost = errors.New("the refund costs more than the maximum you set")
	// ErrInsufficientBalance: the ledger refused; nothing was posted.
	ErrInsufficientBalance = errors.New("insufficient merchant balance")
)

// RefundQuote is what a refund costs the merchant now.
type RefundQuote struct {
	MerchantAmount   int64
	MerchantCurrency string
	FxRate           string // empty for a domestic payment
	Covered          bool   // by the merchant's free balance
}

// CrossBorder reports whether the refund is paid for in another currency.
func (r *Refund) CrossBorder() bool { return r.MerchantCurrency != "" }

// DisputeTerms are the facts of a disputed payment and what to hold for it.
type DisputeTerms struct {
	Payment *Payment
	Hold    RefundQuote
}

// CostInMerchantCurrency is the least amount of merchantCurrency that buys
// amount of currency at rate (1 merchantCurrency = rate currency). It is rounded
// up, so the platform never pays the difference.
func CostInMerchantCurrency(amount int64, currency, merchantCurrency, rate string) (int64, error) {
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() <= 0 || amount <= 0 {
		return 0, fmt.Errorf("%w: rate %q", ErrFXQuote, rate)
	}
	from, err := money.Exponent(currency)
	if err != nil {
		return 0, err
	}
	to, err := money.Exponent(merchantCurrency)
	if err != nil {
		return 0, err
	}
	pow := func(n int) *big.Rat {
		return new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
	}
	cost := new(big.Rat).SetInt64(amount)
	cost.Mul(cost, pow(to)).Quo(cost, pow(from)).Quo(cost, r)
	q, rem := new(big.Int).QuoRem(cost.Num(), cost.Denom(), new(big.Int))
	if rem.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	if !q.IsInt64() {
		return 0, fmt.Errorf("%w: amount too large", ErrFXQuote)
	}
	return q.Int64(), nil
}

// RefundID makes the refund row's ID, time ordered like every other.
func RefundID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// PayoutDue is a settled cross-border payment the merchant was not paid for yet.
type PayoutDue struct {
	PaymentID  uuid.UUID
	MerchantID uuid.UUID
	Amount     int64 // what the merchant was credited, after the fee
	Currency   string
	Attempt    int32      // 1 for the first payout
	RetryAt    *time.Time // later attempts: when to try again without a new destination; nil = not by itself
	Timeout    time.Duration
}

// Statuses of a payment's PAYOUT leg.
const (
	LegPending   = "PENDING"
	LegCompleted = "COMPLETED"
	LegFailed    = "FAILED"
)

// LegStatus is the status of the PAYOUT leg while the payout is in this state.
func (s PayoutState) LegStatus() string {
	switch s {
	case StateCompleted:
		return LegCompleted
	case StateFailed, StateReleased:
		return LegFailed
	}
	return LegPending
}

// HoldsFunds: the payout's money has left the merchant's available balance.
func (s PayoutState) HoldsFunds() bool {
	switch s {
	case StateFundsReserved, StateSubmitting, StateProcessing, StateUnknown:
		return true
	}
	return false
}

// ErrOwedToPayments: the amount would take money that cross-border payouts
// still have to pay. Those are created from their payments, never by hand.
var ErrOwedToPayments = errors.New("the amount is more than the balance free for a manual withdrawal")

// ErrPayoutNotWanted: the payment is not waiting for this payout (any more),
// e.g. it is going back to its payer. Nothing may be sent.
var ErrPayoutNotWanted = errors.New("the payment is not waiting for this payout")

// PaymentClient is payment-service, which owns the cross-border payments.
type PaymentClient interface {
	// ListPayoutsDue returns a page of settled payments that need a first or another payout, by payment ID after the given one.
	ListPayoutsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]PayoutDue, error)
	// UnpaidAmount is the merchant's credit for cross-border payments not paid out yet.
	UnpaidAmount(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error)
	// RecordPayout writes the PAYOUT leg of the payout's payment. Repeating it is
	// harmless. It must succeed before the money of a new payout moves.
	RecordPayout(ctx context.Context, p *Payout) error
}

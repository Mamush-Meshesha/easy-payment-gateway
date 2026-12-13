package domain

import (
	"context"
	"time"

	"payment-gateway/go-money"

	"github.com/google/uuid"
)

// PayoutDue is a settled cross-border payment the merchant still has to be paid for.
type PayoutDue struct {
	PaymentID  uuid.UUID
	MerchantID uuid.UUID
	Amount     int64 // what the merchant was credited, after the fee
	Currency   string
	Attempt    int32      // 1 for the first payout
	RetryAt    *time.Time // later attempts: when to try again without a new destination; nil = not by itself
	TimeoutMin int32
}

// PayoutUpdate is settlement-service's news about a payment's PAYOUT leg.
type PayoutUpdate struct {
	PaymentID    uuid.UUID
	Attempt      int32
	Status       string // LegPending, LegCompleted or LegFailed
	ProviderCode string
	ExternalRef  string
	Fee          int64 // minor units of the settlement currency
	FundsHeld    bool  // the money has left the merchant's available balance
}

// SettlementDue is a collected payment that waits for money in the merchant's country.
type SettlementDue struct {
	PaymentID      uuid.UUID
	CorridorID     string
	SourceCurrency string
	SourceAmount   int64 // collected less the platform's fee
	TargetCurrency string
	TargetAmount   int64 // what the payout needs
}

// PayoutOutcome is what became of a settled payment.
type PayoutOutcome struct {
	PaymentID        uuid.UUID
	SettlementStatus string
	PaidAt           *time.Time
}

// LiquidityRepository is the settlement side, for liquidity-service.
type LiquidityRepository interface {
	// ListSettlementsDue returns payments whose SETTLEMENT leg is pending, by ID after the given one.
	ListSettlementsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]SettlementDue, error)
	// CompleteSettlement lets the payment's payout start. ErrInvalidState: nothing is pending.
	CompleteSettlement(ctx context.Context, paymentID uuid.UUID, partner, reference string) error
	// ExpectSettlement notes on a pending SETTLEMENT leg when its money can next come.
	ExpectSettlement(ctx context.Context, paymentID uuid.UUID, at time.Time) error
	PayoutOutcomes(ctx context.Context, paymentIDs []uuid.UUID) ([]PayoutOutcome, error)
}

// SettlementRepository is the payout side of cross-border payments.
type SettlementRepository interface {
	// ListPayoutsDue returns settled payments that need a first or another payout, by payment ID, after the given one.
	ListPayoutsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]PayoutDue, error)
	// UnpaidAmount sums what the merchant was credited for cross-border payments that are not paid out.
	UnpaidAmount(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error)
	// OwedInBalance is the part of UnpaidAmount still in the merchant's available
	// balance, where nothing else may spend it.
	OwedInBalance(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error)
	// RecordPayout writes the PAYOUT leg and the payment's settlement status together.
	// ErrInvalidState: the payment is not waiting for this payout.
	RecordPayout(ctx context.Context, u PayoutUpdate) error
	// ListReturnsDue returns payments whose return to the payer has to start or go on,
	// by ID after the given one.
	ListReturnsDue(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error)
}

// settlementStatusFor is the payment's settlement status while its PAYOUT leg has the given status.
var settlementStatusFor = map[string]string{
	LegPending:   SettlementSettled,
	LegCompleted: SettlementPaidOut,
	LegFailed:    SettlementFailed,
}

// SettlementStatusForPayout returns false for a status a PAYOUT leg cannot have.
func SettlementStatusForPayout(legStatus string) (string, bool) {
	s, ok := settlementStatusFor[legStatus]
	return s, ok
}

// RetrySpacing spreads the corridor's retries evenly over the time until the return.
func (p *Payment) RetrySpacing() time.Duration {
	return time.Duration(p.ReturnAfterMin) * time.Minute / time.Duration(p.PayoutRetries+1)
}

// PayoutFailed plans what follows a failed payout: a retry while there are any
// left, and the return to the payer, counted from the first failure.
func (p *Payment) PayoutFailed(now time.Time) {
	p.RetryAt = nil
	if p.ReturnAfterMin <= 0 {
		return
	}
	if p.ReturnAt == nil {
		at := now.Add(time.Duration(p.ReturnAfterMin) * time.Minute)
		p.ReturnAt = &at
	}
	if at := now.Add(p.RetrySpacing()); p.PayoutAttempt <= p.PayoutRetries && at.Before(*p.ReturnAt) {
		p.RetryAt = &at
	}
}

// FXResultOfReturn is what the platform would gain (+) or lose (-) by changing
// the merchant's credit back at today's rate, in minor units of the payer's
// currency: the books return both amounts unchanged, so treasury carries it.
func (p *Payment) FXResultOfReturn(convertedBack int64) int64 {
	return convertedBack - (p.Amount - p.FeeAmount)
}

// Webhook event types of a cross-border payment's way to the merchant.
const (
	EventCollected    = "payment.collected"     // the payer's money is in
	EventFXBooked     = "payment.fx_booked"     // converted at the locked rate
	EventSettled      = "payment.settled"       // the money is in the merchant's country
	EventPaidOut      = "payment.paid_out"      // the merchant has it
	EventPayoutFailed = "payment.payout_failed" // one payout failed; another may follow
	EventReturned     = "payment.returned"      // the payer got it back
)

// eventSettlementStatus is the settlement status each event stands for. Several
// events can be written at once, so it is not the payment's latest one.
var eventSettlementStatus = map[string]string{
	EventCollected:    SettlementPending,
	EventFXBooked:     SettlementPending,
	EventSettled:      SettlementSettled,
	EventPaidOut:      SettlementPaidOut,
	EventPayoutFailed: SettlementFailed,
	EventReturned:     SettlementReturned,
}

// SettlementEvent tells the merchant about a step on the payment's way out. Its
// fields are those of a status change, with the event's own type.
func (p *Payment) SettlementEvent(eventType string) *OutboxEvent {
	e := &OutboxEvent{ID: uuid.Must(uuid.NewV7()), AggregateType: "Payment", AggregateID: p.ID.String(), EventType: eventType}
	e.SetPayload(map[string]interface{}{
		"eventType": eventType, "paymentId": p.ID, "merchantId": p.MerchantID, "merchantReference": p.MerchantReference,
		"environment": p.Environment, "status": p.Status, "amount": p.Amount, "currency": p.Currency,
		"timestamp":          time.Now().Format(time.RFC3339),
		"settlementCurrency": p.SettlementCurrency, "settlementAmount": p.SettlementAmount, "fxRate": p.FxRate,
		"settlementStatus": eventSettlementStatus[eventType],
		"merchantAmount":   money.AfterFee(p.SettlementAmount, p.Amount, p.FeeAmount), // as credited by the ledger
	})
	return e
}

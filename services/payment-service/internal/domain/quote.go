package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Quote is the full price of one payment, fixed until ExpiresAt. It funds one
// payment with the same terms. Amounts are minor units.
type Quote struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	MerchantID  uuid.UUID `gorm:"type:uuid;not null;index"`
	Environment string    `gorm:"type:varchar(10);not null"`

	PayerAmount      int64  `gorm:"not null"`
	PayerCurrency    string `gorm:"type:varchar(3);not null"`
	PayerCountry     string `gorm:"type:varchar(2);not null"` // "" when not given (domestic)
	PaymentMethod    string `gorm:"type:varchar(100);not null"`
	MerchantAmount   int64  `gorm:"not null"` // credited to the merchant, after the fee
	MerchantCurrency string `gorm:"type:varchar(3);not null"`
	FeeAmount        int64  `gorm:"not null"` // in PayerCurrency, with TaxAmount
	TaxAmount        int64  `gorm:"not null;default:0"`
	TaxCountry       string `gorm:"type:varchar(2);not null;default:''"`
	Economics        `gorm:"embedded"`

	// Cross-border only.
	CorridorID string `gorm:"type:varchar(36);not null"`
	// PayerDetails are what the payment must say about its payer.
	PayerDetails []string `gorm:"type:text;serializer:json"`
	FxRate       string   `gorm:"type:varchar(40);not null"`
	FxPivot      string   `gorm:"type:varchar(3);not null;default:''"` // the currency it was priced through, if any
	FxMargin     int64    `gorm:"not null"`                            // in MerchantCurrency, already taken out of MerchantAmount
	FxLockID     string   `gorm:"type:varchar(64);not null"`
	// OfficialRates are shown where the law wants them; they do not change the price.
	OfficialRates []OfficialRate `gorm:"type:text;serializer:json"`

	// Made for a hosted checkout; only its payer can use it.
	CheckoutSessionID *uuid.UUID `gorm:"type:uuid"`
	Scheme            string     `gorm:"type:varchar(50);not null;default:''"`

	ExpiresAt time.Time  `gorm:"not null;index"`
	PaymentID *uuid.UUID `gorm:"type:uuid"` // the payment it funds; set once
	// ExpiredEventAt is when the merchant was told that it expired unused.
	ExpiredEventAt *time.Time
	CreatedAt      time.Time
}

func (Quote) TableName() string { return "payment_quotes" }

// EventQuoteExpired: a quote ended without a payment.
const EventQuoteExpired = "quote.expired"

// ExpiredEvent tells the merchant that the quote can no longer be used.
func (q *Quote) ExpiredEvent() *OutboxEvent {
	e := &OutboxEvent{ID: uuid.Must(uuid.NewV7()), AggregateType: "Quote", AggregateID: q.ID.String(), EventType: EventQuoteExpired}
	e.SetPayload(map[string]interface{}{
		"eventType": EventQuoteExpired, "quoteId": q.ID, "merchantId": q.MerchantID, "environment": q.Environment,
		"amount": q.PayerAmount, "currency": q.PayerCurrency, "merchantAmount": q.MerchantAmount,
		"settlementCurrency": q.MerchantCurrency, "fxRate": q.FxRate, "timestamp": q.ExpiresAt.Format(time.RFC3339),
	})
	return e
}

// Status of the quote for its merchant.
func (q *Quote) Status(now time.Time) string {
	switch {
	case q.PaymentID != nil:
		return "USED"
	case now.Before(q.ExpiresAt):
		return "OPEN"
	}
	return "EXPIRED"
}

func (q *Quote) CrossBorder() bool { return q.CorridorID != "" }

type QuoteRequest struct {
	APIKey             string
	Amount             int64
	Currency           string
	PaymentMethod      string // domestic
	PayerCountry       string // required for cross-border
	SettlementCurrency string // cross-border
	// From a hosted checkout. Receive, instead of Amount, is what the merchant
	// asks for in SettlementCurrency, before the fee.
	SessionID *uuid.UUID
	Scheme    string
	Receive   int64
}

type QuoteRepository interface {
	CreateQuote(ctx context.Context, q *Quote) error
	// GetQuote returns nil when the merchant has no such quote in the environment.
	GetQuote(ctx context.Context, id, merchantID uuid.UUID, environment string) (*Quote, error)
	// ListQuotes returns a merchant's quotes, newest first, and how many there are.
	ListQuotes(ctx context.Context, merchantID uuid.UUID, environment string, limit, offset int) ([]Quote, int64, error)
	// UseQuote binds an unexpired, unused quote to one payment; ErrQuoteInvalid otherwise.
	UseQuote(ctx context.Context, id, paymentID uuid.UUID, now time.Time) error
	// AnnounceExpired writes the event of up to limit unused quotes of the API that expired in
	// [since, now), once each, and returns how many.
	AnnounceExpired(ctx context.Context, since, now time.Time, limit int) (int, error)
	// PruneQuotes deletes unused quotes that expired before the given time.
	PruneQuotes(ctx context.Context, expiredBefore time.Time) (int64, error)
}

var (
	ErrQuoteInvalid  = errors.New("quote not found, expired or already used")
	ErrQuoteMismatch = errors.New("the payment does not match its quote")
	// ErrNoPrice: no fee is configured for the payment, so it cannot be made.
	ErrNoPrice = errors.New("no price is configured for this payment")
	// ErrAmountTooSmall: the fee would take the whole amount.
	ErrAmountTooSmall = errors.New("the amount does not cover the fee")
	// ErrMethodNotEnabled: the method is not switched on for the merchant.
	ErrMethodNotEnabled = errors.New("payment method is not enabled for this merchant")
)

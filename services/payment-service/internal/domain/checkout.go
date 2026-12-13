package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"payment-gateway/go-msisdn"
)

// CheckoutSession is a hosted checkout: what a merchant asks for, in its own
// currency. The payer picks the country to pay from and pays in its currency.
// A failed payment can be followed by another one; a session is paid once.
type CheckoutSession struct {
	ID                uuid.UUID `gorm:"type:uuid;primaryKey"`
	MerchantID        uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_checkout_key"`
	IdempotencyKey    string    `gorm:"type:varchar(255);not null;uniqueIndex:idx_checkout_key"`
	Environment       string    `gorm:"type:varchar(10);not null"`
	Amount            int64     `gorm:"not null"` // minor units
	Currency          string    `gorm:"type:varchar(3);not null"`
	MerchantReference string    `gorm:"type:varchar(255);not null"`
	CustomerID        string    `gorm:"type:varchar(255);not null"`
	ReturnURL         string    `gorm:"type:varchar(1024);not null"`
	CancelURL         string    `gorm:"type:varchar(1024);not null"`
	ExpiresAt         time.Time `gorm:"not null"`
	CreatedAt         time.Time
}

func (CheckoutSession) TableName() string { return "checkout_sessions" }

// CheckoutSessionRequest comes from a merchant (APIKey), or from a payer who
// scanned the merchant's QR code (MerchantID).
type CheckoutSessionRequest struct {
	APIKey            string
	MerchantID        uuid.UUID
	IdempotencyKey    string
	Amount            int64
	Currency          string
	MerchantReference string
	CustomerID        string
	ReturnURL         string
	CancelURL         string
}

// PayerOptionsRequest asks routing-service where payers can pay from.
type PayerOptionsRequest struct {
	MerchantID  uuid.UUID
	HomeCountry string
	Currency    string // what the merchant is paid in
	Environment string
	KycTier     int32
}

// PayerMethod is one way to pay. Code is sent back to choose it.
type PayerMethod struct {
	Code     string   `json:"code"`
	Name     string   `json:"name,omitempty"`
	Type     string   `json:"type,omitempty"`
	Prefixes []string `json:"prefixes,omitempty"` // national numbers that usually have it
	Scheme   string   `json:"-"`
	Rails    []string `json:"-"`
}

// PayerOption is a country, with one of its currencies, to pay from.
type PayerOption struct {
	Country   string        `json:"country"` // ISO 3166-1 alpha-2
	Name      string        `json:"name"`
	Currency  string        `json:"currency"`
	Languages []string      `json:"languages"`
	Phone     msisdn.Format `json:"phone"`
	Methods   []PayerMethod `json:"methods"`
	Corridor  string        `json:"-"` // empty in the merchant's own country
}

// CheckoutView is what the payer's page shows.
type CheckoutView struct {
	Session      *CheckoutSession
	MerchantName string
	Options      []PayerOption // empty when nothing can be paid now
	Payment      *Payment      // the last one; nil before the first
	Ended        bool          // it can no longer be paid
	Attempts     int           // payments made so far
}

// PayerChoice is where and how the payer wants to pay.
type PayerChoice struct {
	Country  string
	Currency string
	Method   string
}

type CheckoutPayment struct {
	QuoteID   uuid.UUID
	Phone     string
	Payer     PayerDetails
	IPAddress string
}

type CheckoutRepository interface {
	// Create stores a session, or returns the one with the same key.
	Create(ctx context.Context, s *CheckoutSession) (*CheckoutSession, error)
	Get(ctx context.Context, id uuid.UUID) (*CheckoutSession, error)
	// Payments returns the session's payments, the last one first.
	Payments(ctx context.Context, sessionID uuid.UUID) ([]Payment, error)
}

var (
	ErrCheckoutNotFound = errors.New("there is no such checkout")
	ErrCheckoutEnded    = errors.New("this checkout has ended")
	ErrPayerOption      = errors.New("it is not possible to pay from there this way")
	ErrPhone            = errors.New("this is not a mobile number of the country")
)

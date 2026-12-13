package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

type PayoutRepository interface {
	CreatePayout(ctx context.Context, payout *Payout) error
	GetPayoutByID(ctx context.Context, id uuid.UUID) (*Payout, error)
	GetPayoutByIdempotencyKey(ctx context.Context, merchantID uuid.UUID, idempotencyKey string) (*Payout, error)
	UpdatePayoutState(ctx context.Context, id uuid.UUID, expectedState PayoutState, newState PayoutState, providerRef *string) error
	// SetPayoutRail stores the provider a SUBMITTING payout is about to be sent to.
	SetPayoutRail(ctx context.Context, id uuid.UUID, rail string) error
	// SetPayoutFee stores what the rail charged.
	SetPayoutFee(ctx context.Context, id uuid.UUID, fee int64) error
	// HeldForPayments sums the payouts of cross-border payments whose money has
	// left the merchant's balance and whose completion is not reported yet.
	HeldForPayments(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error)
	// GetPaymentPayout returns a payment's payout by attempt, or nil.
	GetPaymentPayout(ctx context.Context, paymentID uuid.UUID, attempt int32) (*Payout, error)
	// ListNewPaymentPayouts returns CREATED payouts of payments, by ID after the given one.
	ListNewPaymentPayouts(ctx context.Context, after uuid.UUID, limit int) ([]*Payout, error)
	// ListUnreportedPayouts returns payouts of payments whose state
	// payment-service was not told yet, by ID after the given one.
	ListUnreportedPayouts(ctx context.Context, after uuid.UUID, limit int) ([]*Payout, error)
	SetReportedState(ctx context.Context, id uuid.UUID, state PayoutState) error
	GetPayoutsPaginated(ctx context.Context, merchantID uuid.UUID, limit int, offset int) ([]*Payout, error)
	CountPayouts(ctx context.Context, merchantID uuid.UUID) (int64, error)
	// ListMerchantPayouts returns one environment's payouts, newest first, and their total.
	ListMerchantPayouts(ctx context.Context, merchantID uuid.UUID, environment string, limit, offset int) ([]*Payout, int64, error)
	// ListPayoutsToResolve returns payouts in the given states last updated before
	// notAfter, by ID after the given one, and still worth asking about: until their
	// ResolveUntil, or without one if updated since notBefore. A release is
	// always worth finishing.
	ListPayoutsToResolve(ctx context.Context, states []PayoutState, notBefore, notAfter time.Time, after uuid.UUID, limit int) ([]*Payout, error)
	// ListEndedPayouts returns payouts that were paid or finally failed, changed
	// after the given place and before a time, oldest first.
	ListEndedPayouts(ctx context.Context, environment string, after time.Time, afterID string, before time.Time, limit int) ([]*Payout, error)
	// TaxRateFor returns the VAT row for a country in force on the given day, or nil.
	TaxRateFor(ctx context.Context, country string, on time.Time) (*TaxRate, error)
}

// ErrLedgerRefused: the ledger answered and refused (e.g. insufficient funds),
// so nothing was moved. Any other LedgerClient error leaves the outcome unknown.
var ErrLedgerRefused = errors.New("ledger refused")

// ErrNoTaxRate: no VAT row for the merchant's country, so no statement is
// produced rather than one with a guessed rate.
var ErrNoTaxRate = errors.New("no tax rate configured")

// ErrNoMerchantCountry: the merchant has no country to look VAT up for.
var ErrNoMerchantCountry = errors.New("merchant has no country")

// LedgerClient calls are idempotent by reference: repeating one that already
// succeeded returns nil.
type LedgerClient interface {
	ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error
	ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error
	CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error
	// GetMerchantStatement sums the merchant's ledger for [from, to).
	GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*LedgerStatement, error)
}

// PayoutDestination is where a merchant is paid in one currency (merchant-service).
type PayoutDestination struct {
	Method       string // MethodMobileMoney or MethodBank
	Country      string
	ProviderCode string // provider or scheme code; the bank scheme (bank_ke) for a bank account
	Account      string // payee MSISDN, or bank account number or IBAN
	Bank         string
	AccountName  string
}

type MerchantClient interface {
	// GetPayoutDestination fails when the merchant has no destination for the currency.
	GetPayoutDestination(ctx context.Context, merchantID uuid.UUID, currency string) (*PayoutDestination, error)
	// ValidateApiKey returns the merchant and environment (LIVE or TEST) of an
	// API key; ok is false for an unknown or revoked key.
	ValidateApiKey(ctx context.Context, apiKey string) (merchantID uuid.UUID, environment string, ok bool, err error)
	// GetMerchantCountry returns the business's ISO alpha-2 country ("" if unknown).
	GetMerchantCountry(ctx context.Context, merchantID uuid.UUID) (string, error)
}

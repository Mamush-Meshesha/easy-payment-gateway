package domain

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ProviderStatus string

const (
	ProviderStatusActive   ProviderStatus = "ACTIVE"
	ProviderStatusInactive ProviderStatus = "INACTIVE"
)

type Provider struct {
	ID           uuid.UUID            `json:"id" gorm:"type:uuid;primaryKey"`
	Code         string               `json:"code" gorm:"type:varchar(50);uniqueIndex;not null"`
	Name         string               `json:"name" gorm:"type:varchar(255);not null"`
	Country      string               `json:"country" gorm:"type:varchar(2)"` // ISO 3166-1 alpha-2; empty = international
	Status       ProviderStatus       `json:"status" gorm:"type:varchar(20);not null"`
	CreatedAt    time.Time            `json:"createdAt" gorm:"autoCreateTime"`
	Capabilities []ProviderCapability `json:"capabilities" gorm:"foreignKey:ProviderID"`
	// The last pause or resume: why, when and by whom (an admin user id).
	StatusReason    string     `json:"statusReason,omitempty" gorm:"type:varchar(500)"`
	StatusChangedAt *time.Time `json:"statusChangedAt,omitempty"`
	StatusChangedBy string     `json:"statusChangedBy,omitempty" gorm:"type:varchar(64)"`
}

// StatusChange is one pause or resume of a provider.
type StatusChange struct {
	From, To ProviderStatus
	Reason   string
	ActorID  string
	At       time.Time
}

type ProviderCapability struct {
	ID             uuid.UUID `json:"id" gorm:"type:uuid;primaryKey"`
	ProviderID     uuid.UUID `json:"providerId" gorm:"type:uuid;not null"`
	Operation      string    `json:"operation" gorm:"type:varchar(50);not null"` // e.g. PAYMENT, REFUND
	Currency       string    `json:"currency" gorm:"type:varchar(3);not null"`
	SupportsRefund bool      `json:"supportsRefund" gorm:"not null"`
}

// Payer identifies who pays, for providers that push a prompt to the payer's phone.
type Payer struct {
	Msisdn  string // as entered; adapters normalise it for their scheme
	Country string // ISO 3166-1 alpha-2
}

// ProviderIDForCode is the one rule for a provider's ID: a name-based UUID of its
// code. payment-service and reconciliation-service derive the same ID, so the ID
// is stable across databases and environments.
func ProviderIDForCode(code string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte("provider."+strings.ToLower(code)))
}

// Repository Interface
type ProviderRepository interface {
	CreateProvider(ctx context.Context, provider *Provider) error
	GetProviderByID(ctx context.Context, id uuid.UUID) (*Provider, error)
	GetProviderByCode(ctx context.Context, code string) (*Provider, error)
	ListProviders(ctx context.Context) ([]Provider, error)
	// SetStatus applies c only if the provider is still in c.From; false means it changed meanwhile.
	SetStatus(ctx context.Context, id uuid.UUID, c StatusChange) (bool, error)
}

// Outcome of a provider call. SUCCESS only when the provider confirmed it;
// PENDING when accepted and the final state arrives later; UNKNOWN when we
// cannot tell (timeout) and a status query must decide.
const (
	StatusSuccess = "SUCCESS"
	StatusPending = "PENDING"
	StatusFailed  = "FAILED"
	StatusUnknown = "UNKNOWN"
	// StatusNotFound answers a query by our own reference: the partner is certain
	// that it has no such operation. The request may still be on its way, so it is
	// for the caller to say when that has become a failure.
	StatusNotFound = "NOT_FOUND"
)

// Result is what every adapter call returns.
type Result struct {
	Status      string
	ExternalRef string // the provider's reference for this operation (for QueryStatus, refunds, reconciliation)
	Fee         int64  // provider cost in minor units of the request currency, when the provider reports it
	RedirectURL string // hosted page the payer must open, for redirect schemes
	// TryAnotherRail is set by the service on a FAILED payment or payout that
	// another rail may still carry out.
	TryAnotherRail bool
}

// Party is a payer or payee identified by mobile number.
type Party = Payer

type CollectRequest struct {
	Ref         string // our payment ID
	Amount      int64  // minor units
	Currency    string
	Environment string
	Payer       Payer
	Scheme      string // scheme code of the routing catalog; a rail that serves several needs it
}

type PayoutRequest struct {
	Ref         string // our payout ID
	Amount      int64
	Currency    string
	Environment string
	Payee       Party
	Scheme      string // scheme code of the routing catalog, e.g. mtn_momo_gh or bank_ke
	Account     string // bank payouts: account number or IBAN, instead of Payee.Msisdn
	BankCode    string // bank payouts: SWIFT or national bank code; empty with an IBAN
	PayeeName   string // account holder we expect; checked first when the provider can (NameChecker)
}

type RefundRequest struct {
	Ref                 string // our refund ID
	OriginalExternalRef string // the provider's reference of the collected payment (e.g. M-Pesa receipt)
	Amount              int64
	Currency            string
	Environment         string
}

// Operations. A status query is about one of the first three; all of them are the
// names used in Capabilities and in routing-service's scheme catalog.
const (
	OpCollect   = "COLLECT"
	OpPayout    = "PAYOUT"
	OpRefund    = "REFUND"
	OpQuery     = "QUERY"
	OpNameCheck = "NAME_CHECK"
	OpBalance   = "BALANCE"
)

type QueryRequest struct {
	Operation   string // OpCollect, OpPayout or OpRefund
	Ref         string // our ID
	ExternalRef string // the provider's reference returned by the original call
	Environment string
}

// Service Interface
type ProviderService interface {
	CreateProvider(ctx context.Context, code, name string, capabilities []ProviderCapability) (*Provider, error)
	GetProvider(ctx context.Context, id string) (*Provider, error)
	ListProviders(ctx context.Context) ([]Provider, error)
	Collect(ctx context.Context, providerID string, req CollectRequest) (Result, error)
	Payout(ctx context.Context, providerID string, req PayoutRequest) (Result, error)
	Refund(ctx context.Context, providerID string, req RefundRequest) (Result, error)
	QueryStatus(ctx context.Context, providerID string, req QueryRequest) (Result, error)
	// Balance reads the partner's float for us; ErrNotSupported when its API has none.
	Balance(ctx context.Context, providerID, environment string) ([]Balance, error)
	// Statement reads our account's bookings in [from, to); ErrNotSupported when its API has none.
	Statement(ctx context.Context, providerID, environment, currency string, from, to time.Time) (Statement, error)
	// VerifyCallback authenticates a LIVE callback with the provider's own adapter.
	// ack is the JSON body the provider expects for an accepted or refused callback;
	// it is also returned when verification fails.
	VerifyCallback(ctx context.Context, providerID string, req CallbackRequest) (ev CallbackEvent, ack CallbackAck, err error)
	// Capabilities reports what the provider can do: LIVE, else its sandbox, else nothing.
	Capabilities(code string) Capabilities
	// Serving reports whether the provider takes LIVE payments and whether TEST goes to its own sandbox.
	Serving(code string) (live, sandbox bool)
	SetStatus(ctx context.Context, providerID string, to ProviderStatus, reason, actorID string) (*Provider, error)
}

// ProviderAdapter is one external scheme (contract v2.1). An adapter owns
// everything specific to its provider: requests, callback verification and the
// answer the provider expects. It may also implement NameChecker and
// BalanceReporter, and then lists OpNameCheck and OpBalance in Capabilities.
type ProviderAdapter interface {
	Collect(ctx context.Context, req CollectRequest) (Result, error)
	Payout(ctx context.Context, req PayoutRequest) (Result, error)
	Refund(ctx context.Context, req RefundRequest) (Result, error)
	QueryStatus(ctx context.Context, req QueryRequest) (Result, error)
	// VerifyCallback authenticates a payment callback BEFORE reading its body.
	// Errors: callbackauth's (no key, missing or invalid signature),
	// ErrMalformedCallback, ErrNotSupported.
	VerifyCallback(ctx context.Context, req CallbackRequest) (CallbackEvent, error)
	CallbackAck() CallbackAck
	Capabilities() Capabilities
}

// AsyncResult is a provider's final answer for an operation it completes
// asynchronously (M-Pesa B2C payouts and reversals post it to a result URL).
// QueryStatus reads it; the first result received for a reference is kept.
type AsyncResult struct {
	Ref         string    `gorm:"primaryKey;size:64"` // our payout or refund ID
	Provider    string    `gorm:"size:50;not null"`
	Operation   string    `gorm:"size:10;not null"`
	ExternalRef string    `gorm:"size:100"` // provider's request reference (M-Pesa ConversationID)
	Status      string    `gorm:"size:10;not null"`
	ReceiptRef  string    `gorm:"size:100"` // provider's transaction ID, when successful
	ResultCode  string    `gorm:"size:20"`
	ResultDesc  string    `gorm:"size:255"`
	ReceivedAt  time.Time `gorm:"not null"`
	// The sandbox writes its statements from these.
	Amount   int64  `gorm:"not null;default:0"`
	Fee      int64  `gorm:"not null;default:0"`
	Currency string `gorm:"size:3;not null;default:''"`
}

func (AsyncResult) TableName() string { return "provider_async_results" }

type AsyncResultStore interface {
	// Save keeps the first result for a reference; later ones are ignored.
	Save(ctx context.Context, r *AsyncResult) error
	// Get returns nil, nil when no result has arrived yet.
	Get(ctx context.Context, ref string) (*AsyncResult, error)
	// Booked returns the successful operations of a provider in a currency, received
	// before a time, oldest first.
	Booked(ctx context.Context, provider, currency string, before time.Time) ([]AsyncResult, error)
}

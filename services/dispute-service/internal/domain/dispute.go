package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type DisputeStatus string

const (
	DisputeStatusNeedsResponse DisputeStatus = "NEEDS_RESPONSE"
	DisputeStatusUnderReview   DisputeStatus = "UNDER_REVIEW"
	DisputeStatusWon           DisputeStatus = "WON"
	DisputeStatusLost          DisputeStatus = "LOST"
	DisputeStatusAccepted      DisputeStatus = "ACCEPTED" // Merchant explicitly accepted it
)

// Open reports whether the dispute is not decided yet.
func (s DisputeStatus) Open() bool {
	return s == DisputeStatusNeedsResponse || s == DisputeStatusUnderReview
}

// OpenStatuses are the statuses a decision can be made from.
var OpenStatuses = []DisputeStatus{DisputeStatusNeedsResponse, DisputeStatusUnderReview}

// MoneyState is where the disputed money is.
type MoneyState string

const (
	MoneyPending MoneyState = "PENDING" // to be held; nothing was posted
	MoneyHolding MoneyState = "HOLDING" // hold asked, no answer: it may be posted
	MoneyHeld    MoneyState = "HELD"
	MoneyClosed  MoneyState = "CLOSED" // released to the merchant, or paid back to the payer
	// MoneyLegacy marks disputes from before this was tracked. Their hold counts
	// as made when they are decided.
	MoneyLegacy MoneyState = "LEGACY"
)

var (
	// ErrNotDisputable: no such payment, not the merchant's, or not for this amount.
	ErrNotDisputable = errors.New("the payment cannot be disputed")
	// ErrNoSchemeRules: the payment's scheme is not in the catalog.
	ErrNoSchemeRules = errors.New("no dispute rules for this payment's scheme")
	// ErrInsufficientFunds: the merchant's balance does not cover the hold; nothing was posted.
	ErrInsufficientFunds = errors.New("the merchant's balance does not cover the hold")
)

var (
	ErrDisputeNotFound = errors.New("dispute not found")
	// ErrInvalidState: the dispute is not in a state that allows this action
	// (e.g. it was already accepted, or decided).
	ErrInvalidState = errors.New("dispute cannot change from its current state")
	// ErrNotLive: chargebacks exist only for real payments, and the ledger
	// postings for disputes are LIVE, so a TEST dispute would move LIVE money.
	ErrNotLive = errors.New("disputes exist only for LIVE payments")
)

// ValidEnvironment reports whether env is TEST or LIVE.
func ValidEnvironment(env string) bool { return env == "TEST" || env == "LIVE" }

type DisputeReason string

const (
	DisputeReasonFraud               DisputeReason = "FRAUD"
	DisputeReasonProductUnacceptable DisputeReason = "PRODUCT_UNACCEPTABLE"
	DisputeReasonUnrecognized        DisputeReason = "UNRECOGNIZED"
	DisputeReasonDuplicate           DisputeReason = "DUPLICATE"
)

type Dispute struct {
	ID         uuid.UUID     `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	PaymentID  uuid.UUID     `gorm:"type:uuid;not null;index" json:"paymentId"`
	MerchantID uuid.UUID     `gorm:"type:uuid;not null;index" json:"merchantId"`
	Amount     int64         `gorm:"not null" json:"amount"`
	Currency   string        `gorm:"type:varchar(3);not null" json:"currency"`
	Reason     DisputeReason `gorm:"type:varchar(50);not null" json:"reason"`
	Status     DisputeStatus `gorm:"type:varchar(50);not null" json:"status"`
	DueBy      time.Time     `gorm:"not null" json:"dueBy"` // The deadline for the merchant to submit evidence
	CreatedAt  time.Time     `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt  time.Time     `gorm:"autoUpdateTime" json:"updatedAt"`

	// Always LIVE today (see ErrNotLive); kept so listings never mix environments.
	Environment string `gorm:"type:varchar(10);not null;default:'LIVE';index" json:"environment"`

	Scheme string `gorm:"type:varchar(50)" json:"scheme,omitempty"` // whose rules set DueBy; empty = the default

	// What is held from the merchant: the disputed amount, or for a cross-border
	// payment what it costs in the merchant's settlement currency at FxRate
	// (1 HoldCurrency = FxRate of Currency).
	HoldAmount   int64      `gorm:"not null;default:0" json:"holdAmount"`
	HoldCurrency string     `gorm:"type:varchar(3)" json:"holdCurrency,omitempty"`
	FxRate       string     `gorm:"type:varchar(40)" json:"fxRate,omitempty"`
	MoneyState   MoneyState `gorm:"type:varchar(10);not null;default:'LEGACY';index" json:"moneyState"`
}

// CrossBorder reports whether the hold is in another currency than the payment.
func (d *Dispute) CrossBorder() bool { return d.HoldCurrency != d.Currency }

// Terms are payment-service's facts about a disputed payment.
type Terms struct {
	MerchantID   uuid.UUID
	Environment  string
	Currency     string
	Method       string
	ProviderID   string
	PayerCountry string
	HoldAmount   int64
	HoldCurrency string
	FxRate       string
	Covered      bool // by the merchant's free balance
}

// PaymentClient is payment-service.
type PaymentClient interface {
	// DisputeTerms returns ErrNotDisputable when the payment cannot be disputed
	// for the amount; any other error may go away.
	DisputeTerms(paymentID uuid.UUID, amount int64) (*Terms, error)
}

// SchemeClient is routing-service's scheme catalog.
type SchemeClient interface {
	// DisputeRules returns ErrNoSchemeRules when the scheme is not in the catalog.
	DisputeRules(t *Terms) (scheme string, responseDays int, err error)
}

type Evidence struct {
	ID        uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	DisputeID uuid.UUID `gorm:"type:uuid;not null;index" json:"disputeId"`
	FileName  string    `gorm:"type:varchar(255);not null" json:"fileName"`
	S3Key     string    `gorm:"type:varchar(255);not null" json:"s3Key"` // e.g. "disputes/{dispute_id}/{file_name}"
	MimeType  string    `gorm:"type:varchar(100);not null" json:"mimeType"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`

	Dispute Dispute `gorm:"foreignKey:DisputeID" json:"dispute,omitempty"`
}

type DisputeRepository interface {
	CreateDispute(dispute *Dispute) error
	GetDispute(id uuid.UUID) (*Dispute, error)
	// ListDisputes returns one merchant's disputes in one environment, newest first, and their total.
	ListDisputes(merchantID uuid.UUID, environment string, limit, offset int) ([]*Dispute, int64, error)
	// TransitionStatus moves the dispute to `to` only if it is in one of `from`,
	// atomically; it reports whether it moved.
	TransitionStatus(id uuid.UUID, from []DisputeStatus, to DisputeStatus) (bool, error)
	// UpdateMoney stores the dispute's hold and money state.
	UpdateMoney(d *Dispute) error
	// ListUnsettled returns disputes whose money still has to move: not held yet,
	// or decided and still held.
	ListUnsettled(limit int) ([]*Dispute, error)
	GetDisputesByStatus(status DisputeStatus) ([]*Dispute, error)

	AddEvidence(evidence *Evidence) error
	ListEvidence(disputeID uuid.UUID) ([]*Evidence, error)
}

// LedgerClient moves the disputed money. Every call is idempotent by dispute.
type LedgerClient interface {
	// Hold takes the hold from the merchant's balance (ErrInsufficientFunds: nothing was posted).
	Hold(d *Dispute) error
	// Release gives the hold back to the merchant (won).
	Release(d *Dispute) error
	// Reverse pays the disputed amount back through the provider (lost or accepted).
	Reverse(d *Dispute) error
}

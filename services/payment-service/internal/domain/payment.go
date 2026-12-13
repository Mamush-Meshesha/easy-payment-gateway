package domain

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

type PaymentState string

// StartWithin is longer than any request lives. A payment that is still CREATED
// after it was left by a service that stopped or lost its database, before a
// provider was asked.
const StartWithin = 5 * time.Minute

const (
	StateCreated           PaymentState = "CREATED"
	StateInitiated         PaymentState = "INITIATED"
	StateProcessing        PaymentState = "PROCESSING"
	StateInReview          PaymentState = "IN_REVIEW" // held for a compliance check, before anything is collected
	StateRequiresAction    PaymentState = "REQUIRES_ACTION"
	StatePending           PaymentState = "PENDING"
	StateUnknown           PaymentState = "UNKNOWN"
	StateCompletionPending PaymentState = "COMPLETION_PENDING"
	StateSucceeded         PaymentState = "SUCCEEDED"
	StateFailed            PaymentState = "FAILED"
	StateCancelled         PaymentState = "CANCELLED"
	StateExpired           PaymentState = "EXPIRED"
)

type Payment struct {
	ID                uuid.UUID    `json:"id" gorm:"type:uuid;primary_key"`
	MerchantID        uuid.UUID    `json:"merchantId" gorm:"type:uuid;index;index:idx_payments_merchant_env_created,priority:1"`
	Environment       string       `json:"environment" gorm:"type:varchar(10);not null;default:'LIVE';index:idx_payments_merchant_env_created,priority:2"`
	MerchantReference string       `json:"merchantReference" gorm:"type:varchar(255);index"`
	Amount            int64        `json:"amount" gorm:"not null"` // in lowest denomination
	RefundedAmount    int64        `json:"refundedAmount" gorm:"not null;default:0"`
	Currency          string       `json:"currency" gorm:"type:varchar(3);not null"`
	Status            PaymentState `json:"status" gorm:"type:varchar(30);not null;index"`
	ProviderID        *uuid.UUID   `json:"providerId" gorm:"type:uuid;index"`
	CustomerID        string       `json:"customerId" gorm:"type:varchar(255)"`
	IPAddress         string       `json:"ipAddress" gorm:"type:varchar(45)"`
	PaymentMethod     string       `json:"paymentMethod" gorm:"type:varchar(100)"`
	ReturnURL         string       `json:"returnUrl" gorm:"type:varchar(1024)"`
	CancelURL         string       `json:"cancelUrl" gorm:"type:varchar(1024)"`
	ProviderTxID      string       `json:"providerTransactionId,omitempty" gorm:"type:varchar(255);index"` // provider's reference, for ledger + reconciliation
	ProviderRef       string       `json:"-" gorm:"type:varchar(255)"`                                     // provider's reference returned when the payment was initiated (status queries)
	PayerMsisdn       Msisdn       `json:"-" gorm:"type:varchar(255)"`                                     // never serialised: personal data
	CheckoutURL       string       `json:"checkoutUrl,omitempty" gorm:"type:varchar(2048)"`                // where the payer finishes it, while that is needed
	PayerCountry      string       `json:"payerCountry,omitempty" gorm:"type:varchar(2)"`
	Scheme            string       `json:"scheme,omitempty" gorm:"type:varchar(50);not null;default:''"` // what the payer picked on a hosted checkout, e.g. mpesa_ke
	CheckoutSessionID *uuid.UUID   `json:"checkoutSessionId,omitempty" gorm:"type:uuid;index"`

	// Cross-border (empty for domestic payments). Status SUCCEEDED still means
	// "collected"; SettlementStatus tracks the money's way to the merchant.
	IsCrossBorder      bool   `json:"isCrossBorder" gorm:"not null;default:false"`
	CorridorID         string `json:"corridorId,omitempty" gorm:"type:varchar(36)"` // routing-service corridor
	SettlementCurrency string `json:"settlementCurrency,omitempty" gorm:"type:varchar(3)"`
	SettlementAmount   int64  `json:"settlementAmount,omitempty"` // minor units of SettlementCurrency, at the locked rate
	FxLockID           string `json:"fxLockId,omitempty" gorm:"type:varchar(64)"`
	FxRate             string `json:"fxRate,omitempty" gorm:"type:varchar(40)"`
	FeeAmount          int64  `json:"feeAmount,omitempty"`                           // platform fee with tax, minor units of Currency; set before collecting, 0 when FAILED
	TaxAmount          int64  `json:"taxAmount,omitempty" gorm:"not null;default:0"` // the part of FeeAmount that is tax
	TaxCountry         string `json:"-" gorm:"type:varchar(2);not null;default:''"`
	Economics          `gorm:"embedded"`
	// RevenueSharedAt: when the partners' parts of the fee were booked.
	RevenueSharedAt *time.Time `json:"-"`
	// PricedAt: when FeeAmount was fixed. Empty on payments made before fees were fixed at creation.
	PricedAt         *time.Time `json:"-"`
	QuoteID          *uuid.UUID `json:"quoteId,omitempty" gorm:"type:uuid"`
	SettlementStatus string     `json:"settlementStatus,omitempty" gorm:"type:varchar(20);index:idx_payments_return_failed,where:settlement_status = 'RETURN_FAILED'"`

	// legChanges are written in the same transaction as the next state change.
	// Cross-border recovery. The limits are the corridor's when the payment was made.
	CollectUntil     *time.Time `json:"-"`                               // the provider is asked for an outcome until then
	PayoutTimeoutMin int32      `json:"-" gorm:"not null;default:0"`     // the same for each payout
	PayoutRetries    int32      `json:"-" gorm:"not null;default:0"`     // automatic retries of a failed payout
	ReturnAfterMin   int32      `json:"-" gorm:"not null;default:0"`     // from the first failed payout; 0 = never returned automatically
	PayoutAttempt    int32      `json:"-" gorm:"not null;default:0"`     // payouts made so far
	RetryAt          *time.Time `json:"-"`                               // next automatic payout retry
	ReturnAt         *time.Time `json:"-" gorm:"index"`                  // when the return to the payer starts, or is tried again
	PayoutHeld       bool       `json:"-" gorm:"not null;default:false"` // the payout's money has left the merchant's balance
	ReturnAttempt    int32      `json:"-" gorm:"not null;default:0"`     // refunds asked of the provider for the return
	ReturnFxResult   *int64     `json:"-"`                               // see FXResultOfReturn; nil = no rate was available

	legChanges []PaymentLeg   `gorm:"-"`
	events     []*OutboxEvent `gorm:"-"`

	// PayoutProvider is the corridor's, while the payment is being priced.
	PayoutProvider string `json:"-" gorm:"-"`
	// OfficialRates are the ones its corridor wants when the rate is locked.
	OfficialRates []OfficialRate `json:"-" gorm:"-"`

	Version int64 `json:"version" gorm:"not null;default:1"` // OCC
	// ReconciledAt: when every leg was found on the providers' statements.
	ReconciledAt *time.Time `json:"reconciledAt,omitempty"`

	CreatedAt time.Time `json:"createdAt" gorm:"index:idx_payments_merchant_env_created,priority:3,sort:desc"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"index"`
}

// Payer identifies who pays, for providers that push a prompt to the payer's phone.
type Payer struct {
	Msisdn  string // as entered by the payer; the provider normalises it
	Country string // ISO 3166-1 alpha-2
}

type PaymentStateHistory struct {
	ID         uuid.UUID    `gorm:"type:uuid;primaryKey"`
	PaymentID  uuid.UUID    `gorm:"type:uuid;index"`
	FromStatus PaymentState `gorm:"type:varchar(30)"`
	ToStatus   PaymentState `gorm:"type:varchar(30);not null"`
	Reason     string       `gorm:"type:varchar(255)"`
	CreatedAt  time.Time    `gorm:"primaryKey;not null"`
}

type RefundState string

const (
	RefundStateRequested RefundState = "REQUESTED" // not sent to the provider yet
	RefundStatePending   RefundState = "PENDING"   // sent; never sent again
	RefundStateRefunded  RefundState = "REFUNDED"
	RefundStateFailed    RefundState = "FAILED"
	RefundStateUnknown   RefundState = "UNKNOWN"
)

type Refund struct {
	ID          uuid.UUID `json:"id" gorm:"type:uuid;primary_key"`
	PaymentID   uuid.UUID `json:"paymentId" gorm:"type:uuid;index;not null"`
	MerchantID  uuid.UUID `json:"merchantId" gorm:"type:uuid;index;not null"`
	Environment string    `json:"environment" gorm:"type:varchar(10);not null;default:'LIVE'"`
	Amount      int64     `json:"amount" gorm:"not null"`
	Currency    string    `json:"currency" gorm:"type:varchar(3);not null"`
	// Cross-border refunds: what it costs the merchant, in its settlement
	// currency at FxRate (1 MerchantCurrency = FxRate of Currency).
	MerchantAmount   int64       `json:"merchantAmount,omitempty" gorm:"not null;default:0"`
	MerchantCurrency string      `json:"merchantCurrency,omitempty" gorm:"type:varchar(3)"`
	FxRate           string      `json:"fxRate,omitempty" gorm:"type:varchar(40)"`
	Status           RefundState `json:"status" gorm:"type:varchar(30);not null"`
	Reason           string      `json:"reason" gorm:"type:varchar(255)"`
	IdempotencyKey   string      `json:"idempotencyKey" gorm:"type:varchar(255);not null;uniqueIndex:idx_refund_idem"`
	ProviderRefundID *string     `json:"providerRefundId" gorm:"type:varchar(255)"`
	Version          int64       `json:"version" gorm:"not null;default:1"` // OCC
	CreatedAt        time.Time   `json:"createdAt"`
	UpdatedAt        time.Time   `json:"updatedAt"`
}

type RefundStateHistory struct {
	ID         uuid.UUID   `gorm:"type:uuid;primary_key"`
	RefundID   uuid.UUID   `gorm:"type:uuid;index"`
	FromStatus RefundState `gorm:"type:varchar(30)"`
	ToStatus   RefundState `gorm:"type:varchar(30);not null"`
	Reason     string      `gorm:"type:varchar(255)"`
	CreatedAt  time.Time
}

type IdempotencyKey struct {
	ID             uuid.UUID  `gorm:"type:uuid;primary_key"`
	MerchantID     uuid.UUID  `gorm:"type:uuid;uniqueIndex:idx_merchant_idem"`
	IdempotencyKey string     `gorm:"type:varchar(255);uniqueIndex:idx_merchant_idem"`
	PaymentID      *uuid.UUID `gorm:"type:uuid"`
	Status         string     `gorm:"type:varchar(20)"`
	PayloadHash    string     `gorm:"type:varchar(255)"` // to verify the request payload hasn't changed
	CreatedAt      time.Time
}

type OutboxEvent struct {
	ID            uuid.UUID `gorm:"type:uuid;primary_key"`
	AggregateType string    `gorm:"type:varchar(100);not null"`
	AggregateID   string    `gorm:"type:varchar(255);not null"`
	EventType     string    `gorm:"type:varchar(100);not null"`
	Payload       string    `gorm:"type:jsonb;not null"`
	Status        string    `gorm:"type:varchar(20);not null;default:'PENDING'"`
	CreatedAt     time.Time `gorm:"index:idx_payment_outbox_waiting,where:status = 'PENDING'"`
}

// TableName overrides the default GORM table name
func (OutboxEvent) TableName() string {
	return "payment_outbox_events"
}

// Helper to serialize event payloads
func (o *OutboxEvent) SetPayload(v interface{}) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	o.Payload = string(b)
	return nil
}

// Settlement status of a cross-border payment.
const (
	SettlementPending = "PENDING"
	SettlementSettled = "SETTLED"
	SettlementPaidOut = "PAID_OUT"
	SettlementFailed  = "FAILED" // not collected, or the payout failed and may be tried again
	// After a payout failed for good:
	SettlementReturn        = "RETURN"         // only to ask for: any of the next three
	SettlementReturnPending = "RETURN_PENDING" // going back to the payer
	SettlementReturned      = "RETURNED"
	SettlementReturnFailed  = "RETURN_FAILED" // the provider refused every refund; needs a person
)

// Legs of a cross-border payment.
const (
	LegCollection = "COLLECTION"
	LegFX         = "FX"
	LegSettlement = "SETTLEMENT"
	LegPayout     = "PAYOUT"
	LegReturn     = "RETURN" // back to the payer, instead of a payout
)

// Leg statuses.
const (
	LegPending   = "PENDING"
	LegCompleted = "COMPLETED"
	LegFailed    = "FAILED"
)

// PaymentLeg is one step of a cross-border payment. Settlement time is the
// payout leg's CompletedAt minus the collection leg's StartedAt; total cost is
// the sum of CostAmount (converted per CostCurrency).
type PaymentLeg struct {
	ID           uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey"`
	PaymentID    uuid.UUID  `json:"paymentId" gorm:"type:uuid;not null;uniqueIndex:idx_payment_leg"`
	Leg          string     `json:"leg" gorm:"type:varchar(20);not null;uniqueIndex:idx_payment_leg"`
	Status       string     `json:"status" gorm:"type:varchar(20);not null"`
	ProviderCode string     `json:"providerCode,omitempty" gorm:"type:varchar(50)"`
	ExternalRef  string     `json:"externalRef,omitempty" gorm:"type:varchar(255);index"`
	Amount       int64      `json:"amount"`
	Currency     string     `json:"currency" gorm:"type:varchar(3)"`
	CostAmount   int64      `json:"costAmount"`
	CostCurrency string     `json:"costCurrency,omitempty" gorm:"type:varchar(3)"`
	CostSource   string     `json:"costSource,omitempty" gorm:"type:varchar(10);not null;default:''"`
	StartedAt    time.Time  `json:"startedAt" gorm:"index:idx_payment_legs_open,where:status = 'PENDING'"`
	CompletedAt  *time.Time `json:"completedAt,omitempty"`
	// ExpectedAt is when a settlement that missed the banks' cut-off can next go on.
	ExpectedAt *time.Time `json:"expectedAt,omitempty"`
	// NewAttempt forgets the reference and end of the failed attempt before this one.
	NewAttempt bool `json:"-" gorm:"-"`
}

// Where a leg's cost comes from.
const (
	CostModel  = "MODEL"  // expected, from the partner's price list
	CostActual = "ACTUAL" // charged: told by the partner or on its statement
)

// modelCost puts the expected cost on a leg that starts.
func (p *Payment) modelCost(l PaymentLeg, currency string) PaymentLeg {
	if cost := p.CostOf(l.Leg); cost > 0 {
		l.CostAmount, l.CostCurrency, l.CostSource = cost, currency, CostModel
	}
	return l
}

// StartLeg is RecordLeg for a leg that starts: until its partner says what it
// charged, the leg carries the expected cost, in the leg's currency.
func (p *Payment) StartLeg(l PaymentLeg) { p.RecordLeg(p.modelCost(l, costCurrency(p, l))) }

// costCurrency: a settlement is paid from the payer's country, so its bank
// charges in the payment's currency.
func costCurrency(p *Payment, l PaymentLeg) string {
	if l.Leg == LegSettlement {
		return p.Currency
	}
	return l.Currency
}

// PayoutLeg is the payout's leg with what it cost: the partner's own figure, or
// the expected one for a payout that starts.
func (p *Payment) PayoutLeg(l PaymentLeg, fee int64, starts bool) PaymentLeg {
	if fee > 0 {
		l.CostAmount, l.CostCurrency, l.CostSource = fee, l.Currency, CostActual
		return l
	}
	if starts {
		return p.modelCost(l, l.Currency)
	}
	return l
}

// CollectionRef is the provider's own reference of the collection (e.g. the
// M-Pesa receipt from the callback), or else the one it gave at the start.
func (p *Payment) CollectionRef() string {
	if p.ProviderTxID != "" {
		return p.ProviderTxID
	}
	return p.ProviderRef
}

// RecordLeg queues a leg change; the next UpdatePaymentState writes it in the
// same transaction as the payment's state.
func (p *Payment) RecordLeg(l PaymentLeg) {
	l.PaymentID = p.ID
	p.legChanges = append(p.legChanges, l)
}

// QueueEvent queues a webhook event; the next UpdatePaymentState writes it in
// the same transaction as the payment's state.
func (p *Payment) QueueEvent(e *OutboxEvent) { p.events = append(p.events, e) }

// TakeEvents returns and clears the queued events (repository use).
func (p *Payment) TakeEvents() []*OutboxEvent {
	e := p.events
	p.events = nil
	return e
}

// TakeLegChanges returns and clears the queued leg changes (repository use).
func (p *Payment) TakeLegChanges() []PaymentLeg {
	l := p.legChanges
	p.legChanges = nil
	return l
}

// ProviderIDForCode is the canonical provider ID for a provider code; it
// matches provider-service's catalogue.
func ProviderIDForCode(code string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte("provider."+strings.ToLower(code)))
}

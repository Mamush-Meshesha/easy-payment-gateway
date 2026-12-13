package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type WebhookState string

const (
	StatePending      WebhookState = "PENDING"
	StateDelivering   WebhookState = "DELIVERING"
	StateDelivered    WebhookState = "DELIVERED"
	StateRetryWait    WebhookState = "RETRY_WAIT"
	StateDeadLettered WebhookState = "DEAD_LETTERED"
)

type Delivery struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey"` // This maps 1:1 to Kafka eventId
	Environment  string       `gorm:"type:varchar(10);not null;default:'LIVE'"`
	EventType    string       `gorm:"type:varchar(100);not null"`
	EventVersion int          `gorm:"not null;default:1"`
	PaymentID    uuid.UUID    `gorm:"type:uuid;not null"` // zero for an event that is not about a payment
	MerchantID   uuid.UUID    `gorm:"type:uuid;not null"`
	URL          string       `gorm:"type:varchar(255);not null"`
	Payload      string       `gorm:"type:jsonb;not null"`
	Status       WebhookState `gorm:"type:varchar(20);not null"`
	AttemptCount int          `gorm:"not null;default:0"`
	NextRetryAt  time.Time
	LockedAt     *time.Time
	LockedBy     *string `gorm:"type:varchar(255)"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
	LastError    *string
}

func (d *Delivery) SetPayload(v interface{}) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	d.Payload = string(b)
	return nil
}

type Attempt struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey"`
	DeliveryID     uuid.UUID `gorm:"type:uuid;not null;index"`
	AttemptNumber  int       `gorm:"not null"`
	StartedAt      time.Time `gorm:"not null"`
	CompletedAt    *time.Time
	HTTPStatus     *int
	ResponseTimeMs *int64
	ErrorCode      *string `gorm:"type:varchar(50)"`
	ErrorMessage   *string
	CreatedAt      time.Time
}

func (Delivery) TableName() string {
	return "webhook.deliveries"
}

func (Attempt) TableName() string {
	return "webhook.attempts"
}

// PaymentStatusChangedEvent is the expected Kafka input from Payment Service
type PaymentStatusChangedEvent struct {
	EventType         string `json:"eventType,omitempty"` // empty for a status change
	PaymentID         string `json:"paymentId"`           // empty when the event is about a quote
	QuoteID           string `json:"quoteId,omitempty"`
	MerchantID        string `json:"merchantId"`
	Environment       string `json:"environment"` // TEST or LIVE
	MerchantReference string `json:"merchantReference"`
	PreviousStatus    string `json:"previousStatus"`
	NewStatus         string `json:"status"` // The payload usually maps "status" instead of "newStatus", matching our orchestrator's outbox.
	Amount            int64  `json:"amount"`
	Currency          string `json:"currency"`
	Timestamp         string `json:"timestamp"`
	// Cross-border payments only
	SettlementCurrency string `json:"settlementCurrency,omitempty"`
	SettlementAmount   int64  `json:"settlementAmount,omitempty"`
	FxRate             string `json:"fxRate,omitempty"`
	SettlementStatus   string `json:"settlementStatus,omitempty"` // events about the way out only
	MerchantAmount     int64  `json:"merchantAmount,omitempty"`   // what the merchant gets, after the fee; not on status changes
}

// EventStatusChanged is the event type of every payment status change.
const EventStatusChanged = "payment.status.changed"

// CanonicalDeliveryEnvelope is the structure we send to the merchant
type CanonicalDeliveryEnvelope struct {
	EventID           string `json:"eventId"`
	EventType         string `json:"eventType"`
	EventVersion      int    `json:"eventVersion"`
	PaymentID         string `json:"paymentId,omitempty"`
	QuoteID           string `json:"quoteId,omitempty"` // quote.expired: instead of the payment fields
	MerchantReference string `json:"merchantReference,omitempty"`
	Status            string `json:"status,omitempty"`
	Amount            int64  `json:"amount"`
	Currency          string `json:"currency"`
	OccurredAt        string `json:"occurredAt"`
	// Cross-border payments only: what the merchant is settled in, at the locked rate.
	SettlementCurrency string `json:"settlementCurrency,omitempty"`
	SettlementAmount   int64  `json:"settlementAmount,omitempty"`
	FxRate             string `json:"fxRate,omitempty"`
	SettlementStatus   string `json:"settlementStatus,omitempty"` // events about the way out only
	MerchantAmount     int64  `json:"merchantAmount,omitempty"`   // what the merchant gets, after the fee; not on status changes
}

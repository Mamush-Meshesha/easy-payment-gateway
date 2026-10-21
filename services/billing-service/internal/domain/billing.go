package domain

import (
	"time"

	"github.com/google/uuid"
)

type Plan struct {
	ID              uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	MerchantID      uuid.UUID `gorm:"type:uuid;not null;index" json:"merchantId"`
	Name            string    `gorm:"type:varchar(255);not null" json:"name"`
	Description     string    `gorm:"type:text" json:"description,omitempty"`
	Amount          int64     `gorm:"not null" json:"amount"`
	Currency        string    `gorm:"type:varchar(3);not null" json:"currency"`
	Interval        string    `gorm:"type:varchar(50);not null" json:"interval"` // e.g., "DAY", "WEEK", "MONTH", "YEAR"
	IntervalCount   int       `gorm:"default:1" json:"intervalCount"`
	TrialPeriodDays int       `gorm:"default:0" json:"trialPeriodDays"`
	IsActive        bool      `gorm:"default:true" json:"isActive"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

type SubscriptionStatus string

const (
	SubscriptionStatusTrialing SubscriptionStatus = "TRIALING"
	SubscriptionStatusActive   SubscriptionStatus = "ACTIVE"
	SubscriptionStatusPastDue  SubscriptionStatus = "PAST_DUE"
	SubscriptionStatusCanceled SubscriptionStatus = "CANCELED"
)

type Subscription struct {
	ID                     uuid.UUID          `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	PlanID                 uuid.UUID          `gorm:"type:uuid;not null;index" json:"planId"`
	CustomerID             string             `gorm:"type:varchar(255);not null;index" json:"customerId"` // External customer reference
	MerchantID             uuid.UUID          `gorm:"type:uuid;not null;index" json:"merchantId"`
	DefaultPaymentMethodID uuid.UUID          `gorm:"type:uuid" json:"defaultPaymentMethodId"`
	Status                 SubscriptionStatus `gorm:"type:varchar(50);not null" json:"status"`
	CurrentPeriodStart     time.Time          `gorm:"not null" json:"currentPeriodStart"`
	CurrentPeriodEnd       time.Time          `gorm:"not null" json:"currentPeriodEnd"`
	TrialEndsAt            *time.Time         `json:"trialEndsAt,omitempty"`
	NextBillingAt          *time.Time         `json:"nextBillingAt,omitempty"`
	CancelAt               *time.Time         `json:"cancelAt,omitempty"`
	CreatedAt              time.Time          `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt              time.Time          `gorm:"autoUpdateTime" json:"updatedAt"`

	// Associations
	Plan Plan `gorm:"foreignKey:PlanID" json:"plan,omitempty"`
}

type InvoiceStatus string

const (
	InvoiceStatusDraft         InvoiceStatus = "DRAFT"
	InvoiceStatusOpen          InvoiceStatus = "OPEN"
	InvoiceStatusPaid          InvoiceStatus = "PAID"
	InvoiceStatusVoid          InvoiceStatus = "VOID"
	InvoiceStatusUncollectible InvoiceStatus = "UNCOLLECTIBLE"
)

type Invoice struct {
	ID             uuid.UUID     `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	SubscriptionID uuid.UUID     `gorm:"type:uuid;not null;index" json:"subscriptionId"`
	MerchantID     uuid.UUID     `gorm:"type:uuid;not null;index" json:"merchantId"`
	CustomerID     string        `gorm:"type:varchar(255);not null" json:"customerId"`
	Amount         int64         `gorm:"not null" json:"amount"`
	TaxAmount      int64         `gorm:"default:0" json:"taxAmount"`
	Currency       string        `gorm:"type:varchar(3);not null" json:"currency"`
	Status         InvoiceStatus `gorm:"type:varchar(50);not null" json:"status"`
	PaymentID      *uuid.UUID    `gorm:"type:uuid" json:"paymentId"` // Links to payment-service payment
	AttemptCount   int           `gorm:"default:0" json:"attemptCount"`
	DueDate        time.Time     `gorm:"not null" json:"dueDate"`
	NextRetryAt    *time.Time    `json:"nextRetryAt,omitempty"`
	PaidAt         *time.Time    `json:"paidAt,omitempty"`
	CreatedAt      time.Time     `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time     `gorm:"autoUpdateTime" json:"updatedAt"`

	Subscription Subscription `gorm:"foreignKey:SubscriptionID" json:"subscription,omitempty"`
}

type ProrationQuote struct {
	PlanID         uuid.UUID `json:"planId"`
	PlanAmount     int64     `json:"planAmount"`
	DaysUsed       int       `json:"daysUsed"`
	TotalDays      int       `json:"totalDays"`
	DaysRemaining  int       `json:"daysRemaining"`
	ProratedAmount int64     `json:"proratedAmount"`
	Currency       string    `json:"currency"`
}

type BillingRepository interface {
	CreatePlan(plan *Plan) error
	GetPlan(id uuid.UUID) (*Plan, error)
	ListPlans(merchantID uuid.UUID) ([]*Plan, error)

	CreateSubscription(sub *Subscription) error
	GetSubscription(id uuid.UUID) (*Subscription, error)
	ListSubscriptions(merchantID uuid.UUID) ([]*Subscription, error)
	UpdateSubscriptionStatus(id uuid.UUID, status SubscriptionStatus) error
	GetDueSubscriptions(currentTime time.Time) ([]*Subscription, error)
	UpdateSubscriptionPeriod(id uuid.UUID, newStart, newEnd time.Time) error

	CreateInvoice(invoice *Invoice) error
	UpdateInvoiceStatus(id uuid.UUID, status InvoiceStatus, paymentID *uuid.UUID) error
	GetInvoiceByPaymentID(paymentID uuid.UUID) (*Invoice, error)
	GetInvoice(id uuid.UUID) (*Invoice, error)
	ListInvoices(merchantID uuid.UUID, limit, offset int) ([]*Invoice, int64, error)
	RecordInvoiceAttempt(invoiceID uuid.UUID, attemptCount int, nextRetryAt *time.Time, status InvoiceStatus) error
}

type PaymentClient interface {
	ExecutePayment(merchantID, paymentMethodID uuid.UUID, amount int64, currency string, idempotencyKey string) (*uuid.UUID, error)
}

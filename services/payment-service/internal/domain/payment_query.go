package domain

import (
	"time"

	"github.com/google/uuid"
)

// PaymentQuery selects a page of one merchant's payments, newest first.
// Empty fields do not filter.
type PaymentQuery struct {
	MerchantID    uuid.UUID // uuid.Nil only for a platform admin listing all merchants
	Environment   string
	Status        string
	Currency      string
	PaymentMethod string
	// Reference matches the payment id exactly when it is a UUID, otherwise the merchant reference.
	Reference string
	// SettlementStatus of a cross-border payment; SettlementReturn means any of a return.
	SettlementStatus string
	CreatedFrom      *time.Time
	CreatedTo        *time.Time
	Limit            int
	After            *PaymentCursor
}

// PaymentCursor is the position after the last payment of a page. Payments
// are ordered by (created_at, id) descending, so the pair is unique and stable.
type PaymentCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// PaymentStats are totals over a time range for one merchant (dashboard home) or,
// with no merchant, for the platform (admin overview).
type PaymentStats struct {
	Currencies []CurrencyStats
	Statuses   []StatusCount
	Daily      []DailyVolume
	Methods    []MethodStats
	Providers  []ProviderStats
}

// ProviderStats are outcomes per provider, for routed payments only.
type ProviderStats struct {
	ProviderID     string
	TotalCount     int64
	SucceededCount int64
	FailedCount    int64
}

// MethodStats are outcomes per payment method, the method in canonical form.
type MethodStats struct {
	Method         string
	TotalCount     int64
	SucceededCount int64
	FailedCount    int64
}

type CurrencyStats struct {
	Currency        string
	SucceededAmount int64
	SucceededCount  int64
	RefundedAmount  int64
	FeeAmount       int64
}

type StatusCount struct {
	Status string
	Count  int64
}

type DailyVolume struct {
	Date            time.Time // UTC day
	Currency        string
	SucceededAmount int64
	SucceededCount  int64
	TotalCount      int64
}

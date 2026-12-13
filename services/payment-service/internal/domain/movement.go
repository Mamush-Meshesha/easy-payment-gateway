package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Kinds of movements at a provider.
const (
	MovementCollection = "COLLECTION"
	MovementRefund     = "REFUND"
	MovementReturn     = "RETURN"
)

// Movement is a payment, refund or return that ended, for reconciliation-service
// to find on the provider's statement.
type Movement struct {
	ID         string
	Kind       string
	PaymentID  uuid.UUID
	CorridorID string
	Partner    string // provider code or ID
	Amount     int64
	Currency   string
	Ref1       string // what the provider may call it, besides our own ID
	Ref2       string
	Failed     bool
	At         time.Time
	ChangedAt  time.Time
}

// ReconciledPayment is one whose every leg is on the providers' statements.
type ReconciledPayment struct {
	PaymentID uuid.UUID
	At        time.Time
	Costs     []LegCost // what the statements say the legs cost
}

type MovementRepository interface {
	// ListMovements returns what changed after the given place and before a time, oldest first.
	ListMovements(ctx context.Context, environment string, after time.Time, afterID string, before time.Time, limit int) ([]Movement, error)
	MarkReconciled(ctx context.Context, payments []ReconciledPayment) error
}

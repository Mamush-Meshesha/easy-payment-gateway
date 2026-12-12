package domain

import (
	"errors"
	"time"
)

// ErrNoPrice: no price row covers the currency. A payment is never charged a
// made-up fee: the caller keeps it pending until a price is configured.
var ErrNoPrice = errors.New("no price configured")

// ErrInvalidRequest: the fee request itself is unusable (e.g. amount <= 0).
var ErrInvalidRequest = errors.New("invalid fee request")

// Price list administration errors.
var (
	ErrPriceNotFound = errors.New("price not found")
	ErrPriceExists   = errors.New("a price already exists for this scope")
)

// Price is one row of the price list, in integers only.
//
// Scope: MerchantID "" is the platform default for the currency; a merchant
// row overrides it. PaymentMethod "" applies to every method; a named method
// overrides it. MinVolume makes volume tiers: the row applies when the
// merchant's rolling volume in that currency is at least MinVolume (minor
// units). Each scope that has tiers should have a MinVolume 0 row; otherwise
// a merchant below its first tier falls back to the next scope.
type Price struct {
	ID            string    `gorm:"primaryKey;type:uuid;default:gen_random_uuid()"`
	MerchantID    string    `gorm:"type:varchar(36);not null;default:'';uniqueIndex:idx_price_scope"`
	Currency      string    `gorm:"type:varchar(3);not null;uniqueIndex:idx_price_scope"`
	PaymentMethod string    `gorm:"type:varchar(50);not null;default:'';uniqueIndex:idx_price_scope"`
	MinVolume     int64     `gorm:"not null;default:0;uniqueIndex:idx_price_scope"`
	RateBps       int64     `gorm:"not null;check:rate_bps >= 0 AND rate_bps <= 10000"` // 1 bp = 0.01%
	FixedFee      int64     `gorm:"not null;check:fixed_fee >= 0"`                      // minor units of Currency
	CreatedAt     time.Time `gorm:"not null;default:now()"`
	UpdatedAt     time.Time `gorm:"not null;default:now()"`
	UpdatedBy     string    `gorm:"type:varchar(64);not null;default:''"` // admin user id; '' for seeded rows
}

// Price change actions recorded in the history.
const (
	PriceCreated = "CREATE"
	PriceUpdated = "UPDATE"
	PriceDeleted = "DELETE"
)

// PriceChange is one entry of the price history, written in the same
// transaction as the change itself. Before is nil for a create, After for a
// delete. Rows are never updated or deleted.
type PriceChange struct {
	ID        string    `gorm:"primaryKey;type:uuid;default:gen_random_uuid()"`
	PriceID   string    `gorm:"type:uuid;not null;index"`
	Currency  string    `gorm:"type:varchar(3);not null;index"`
	Action    string    `gorm:"type:varchar(10);not null"`
	Before    *Price    `gorm:"type:jsonb;serializer:json"`
	After     *Price    `gorm:"type:jsonb;serializer:json"`
	ActorID   string    `gorm:"type:varchar(64);not null"`
	Reason    string    `gorm:"type:text;not null;default:''"`
	ChangedAt time.Time `gorm:"not null;default:now();index"`
}

// PriceFilter narrows a price list; empty fields match everything.
type PriceFilter struct {
	Currency   string
	MerchantID string
}

type CalculateFeeRequest struct {
	MerchantID    string
	PaymentMethod string
	Amount        int64
	Currency      string
	// RollingVolume: the merchant's succeeded volume in Currency over the
	// caller's window (minor units), used to pick a volume tier.
	RollingVolume int64
}

type CalculateFeeResponse struct {
	TotalFee     int64
	PlatformCut  int64
	MerchantCut  int64
	AppliedRules []string
}

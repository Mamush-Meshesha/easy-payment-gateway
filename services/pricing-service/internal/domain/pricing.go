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
// row overrides it. CorridorID "" applies to every payment in the currency; a
// corridor's own row overrides it. PaymentMethod "" applies to every method; a named method
// overrides it. MinVolume makes volume tiers: the row applies when the
// merchant's rolling volume in that currency is at least MinVolume (minor
// units). Each scope that has tiers should have a MinVolume 0 row; otherwise
// a merchant below its first tier falls back to the next scope.
type Price struct {
	ID            string `gorm:"primaryKey;type:uuid;default:gen_random_uuid()"`
	MerchantID    string `gorm:"type:varchar(36);not null;default:'';uniqueIndex:idx_price_key"`
	CorridorID    string `gorm:"type:varchar(36);not null;default:'';uniqueIndex:idx_price_key"`
	Currency      string `gorm:"type:varchar(3);not null;uniqueIndex:idx_price_key"`
	PaymentMethod string `gorm:"type:varchar(50);not null;default:'';uniqueIndex:idx_price_key"`
	MinVolume     int64  `gorm:"not null;default:0;uniqueIndex:idx_price_key"`
	RateBps       int64  `gorm:"not null;check:rate_bps >= 0 AND rate_bps <= 10000"` // 1 bp = 0.01%
	FixedFee      int64  `gorm:"not null;check:fixed_fee >= 0"`                      // minor units of Currency
	MinFee        int64  `gorm:"not null;default:0;check:min_fee >= 0"`              // 0 = none
	MaxFee        int64  `gorm:"not null;default:0;check:max_fee >= 0"`              // 0 = none
	// AllowBelowCost: sell at this price even when the payment costs us more.
	AllowBelowCost bool      `gorm:"not null;default:false"`
	CreatedAt      time.Time `gorm:"not null;default:now()"`
	UpdatedAt      time.Time `gorm:"not null;default:now()"`
	UpdatedBy      string    `gorm:"type:varchar(64);not null;default:''"` // admin user id; '' for seeded rows
}

// Charges is the part of a price that can change.
type Charges struct {
	RateBps, FixedFee, MinFee, MaxFee int64
	AllowBelowCost                    bool
}

func (p *Price) SetCharges(c Charges) {
	p.RateBps, p.FixedFee, p.MinFee, p.MaxFee, p.AllowBelowCost = c.RateBps, c.FixedFee, c.MinFee, c.MaxFee, c.AllowBelowCost
}

func (p *Price) Charges() Charges {
	return Charges{p.RateBps, p.FixedFee, p.MinFee, p.MaxFee, p.AllowBelowCost}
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
	CorridorID    string // cross-border only
	TaxCountry    string // the merchant's country; "" = no tax
	PaymentMethod string
	Amount        int64
	Currency      string
	// RollingVolume: the merchant's succeeded volume in Currency over the
	// caller's window (minor units), used to pick a volume tier.
	RollingVolume int64
}

type CalculateFeeResponse struct {
	TotalFee       int64 // PlatformCut + Tax
	PlatformCut    int64
	Tax            int64
	MerchantCut    int64
	AllowBelowCost bool
	AppliedRules   []string
}

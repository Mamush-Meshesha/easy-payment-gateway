package engine

import (
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Spread is the platform's margin on one corridor's conversions: SpreadBps of
// the converted amount, at least MinMargin and at most MaxMargin. A corridor
// without one cannot be quoted.
type Spread struct {
	CorridorID     string    `gorm:"primaryKey;size:36"`
	SourceCurrency string    `gorm:"size:3;not null"` // the corridor's: what the payer pays
	TargetCurrency string    `gorm:"size:3;not null"`
	SpreadBps      int64     `gorm:"not null"`
	MinMargin      int64     `gorm:"not null"` // minor units of TargetCurrency; 0 = none
	MaxMargin      int64     `gorm:"not null"`
	UpdatedBy      string    `gorm:"size:64;not null"` // admin user id
	UpdatedAt      time.Time `gorm:"not null"`
}

func (Spread) TableName() string { return "corridor_fx_spreads" }

const fullBps = 10000

// SetSpread saves a corridor's margin. It applies to new locks only.
func (e *FXEngine) SetSpread(s Spread) (*Spread, error) {
	id, err := uuid.Parse(s.CorridorID)
	if err != nil {
		return nil, fmt.Errorf("%w: corridor ID", ErrInvalidSpread)
	}
	s.CorridorID = id.String()
	if s.SourceCurrency, s.TargetCurrency, err = normalizePair(s.SourceCurrency, s.TargetCurrency); err != nil {
		return nil, err
	}
	switch {
	case s.SourceCurrency == s.TargetCurrency:
		return nil, fmt.Errorf("%w: the corridor converts nothing", ErrInvalidSpread)
	case s.SpreadBps < 0 || s.SpreadBps >= fullBps:
		return nil, fmt.Errorf("%w: 0 to %d basis points", ErrInvalidSpread, fullBps-1)
	case s.MinMargin < 0 || s.MaxMargin < 0 || (s.MaxMargin > 0 && s.MinMargin > s.MaxMargin):
		return nil, fmt.Errorf("%w: the margins must not be negative, and min <= max", ErrInvalidSpread)
	}
	s.UpdatedAt = e.now().UTC()
	if err := e.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

// ListSpreads returns every corridor's margin.
func (e *FXEngine) ListSpreads() ([]Spread, error) {
	var out []Spread
	err := e.db.Order("corridor_id").Find(&out).Error
	return out, err
}

func (e *FXEngine) spreadOf(corridorID string) (*Spread, error) {
	var s Spread
	err := e.db.Where("corridor_id = ?", corridorID).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: %q", ErrNoSpread, corridorID)
	}
	return &s, err
}

// apply takes the margin from a conversion worth atBase at the base rate, and
// returns what is left and the rate that stands for. The limits are amounts of
// the corridor's target currency, so they count in its direction only.
func (s *Spread) apply(amount, atBase int64, src, tgt string, base *big.Rat) (int64, *big.Rat, error) {
	forward := src == s.SourceCurrency && tgt == s.TargetCurrency
	if !forward && !(src == s.TargetCurrency && tgt == s.SourceCurrency) {
		return 0, nil, fmt.Errorf("%w: the corridor converts %s to %s", ErrRateLockMismatch, s.SourceCurrency, s.TargetCurrency)
	}
	effective := new(big.Rat).Mul(base, big.NewRat(fullBps-s.SpreadBps, fullBps))
	converted, err := Convert(amount, src, tgt, effective)
	if err != nil {
		return 0, nil, err
	}
	if forward {
		margin := max(atBase-converted, s.MinMargin)
		if s.MaxMargin > 0 {
			margin = min(margin, s.MaxMargin)
		}
		if limited := atBase - margin; limited != converted {
			converted = limited
			if atBase > 0 {
				effective = new(big.Rat).Mul(base, big.NewRat(max(converted, 0), atBase))
			}
		}
	}
	if converted <= 0 {
		return 0, nil, fmt.Errorf("%w: the margin takes all of it", ErrAmountTooSmall)
	}
	return converted, effective, nil
}

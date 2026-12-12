package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm/clause"

	"payment-gateway/go-money"
)

var (
	ErrPositionLimit   = errors.New("the currency is at its position limit")
	ErrNoPositionLimit = errors.New("the currency has no position limit")
	ErrInvalidLimit    = errors.New("invalid position limit")
)

// Positions is the platform's open position per currency, from the ledger:
// positive = long (collected and not exchanged yet), negative = short (paid
// for and not bought yet). Minor units.
type Positions interface {
	Positions(ctx context.Context, environment string) (map[string]int64, error)
}

// PositionLimit is how exposed the platform may get in a currency, in either direction.
type PositionLimit struct {
	Environment string    `gorm:"primaryKey;size:4"`
	Currency    string    `gorm:"primaryKey;size:3"`
	Limit       int64     `gorm:"column:limit_minor;not null"`
	UpdatedBy   string    `gorm:"size:64;not null"` // admin user id
	UpdatedAt   time.Time `gorm:"not null"`
}

func (PositionLimit) TableName() string { return "fx_position_limits" }

const (
	environmentTest = "TEST"
	environmentLive = "LIVE"
	// nearPercent of the limit is worth a warning.
	nearPercent = 80
)

// SetPositions connects the ledger.
func (e *FXEngine) SetPositions(p Positions) { e.positions = p }

// SetPositionLimit saves a currency's limit.
func (e *FXEngine) SetPositionLimit(environment, currency string, limit int64, actor string) error {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	switch {
	case environment != environmentTest && environment != environmentLive:
		return fmt.Errorf("%w: environment must be TEST or LIVE", ErrInvalidLimit)
	case !money.IsSupported(currency):
		return ErrUnsupportedCurrencyPair
	case limit <= 0:
		return fmt.Errorf("%w: it must be above zero", ErrInvalidLimit)
	}
	return e.db.Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&PositionLimit{Environment: environment, Currency: currency, Limit: limit, UpdatedBy: actor, UpdatedAt: e.now().UTC()}).Error
}

func (e *FXEngine) limits(environment string) (map[string]PositionLimit, error) {
	var rows []PositionLimit
	if err := e.db.Where("environment = ?", environment).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]PositionLimit, len(rows))
	for _, l := range rows {
		out[l.Currency] = l
	}
	return out, nil
}

// checkPositions refuses a conversion that moves a currency further from zero
// and past its limit; one that brings it back always passes. LIVE currencies
// need a limit, TEST money needs none. Locks that are not paid yet are not in
// the ledger, so a position can pass its limit by what is locked at that moment.
func (e *FXEngine) checkPositions(ctx context.Context, environment string, change map[string]int64) error {
	if !strings.EqualFold(environment, environmentTest) {
		environment = environmentLive
	} else {
		environment = environmentTest
	}
	limits, err := e.limits(environment)
	if err != nil {
		return err
	}
	limited := false
	for currency := range change {
		if _, ok := limits[currency]; ok {
			limited = true
		} else if environment == environmentLive {
			return fmt.Errorf("%w: %s", ErrNoPositionLimit, currency)
		}
	}
	if !limited {
		return nil
	}
	if e.positions == nil {
		return errors.New("positions are not connected")
	}
	open, err := e.positions.Positions(ctx, environment)
	if err != nil {
		return fmt.Errorf("positions: %w", err)
	}
	for currency, delta := range change {
		l, ok := limits[currency]
		if !ok {
			continue
		}
		now := open[currency]
		if after := now + delta; abs64(after) > l.Limit && abs64(after) > abs64(now) {
			log.Printf("[FX] ALERT %s %s is paused: position %d, with this conversion %d, limit %d", environment, currency, now, after, l.Limit)
			return fmt.Errorf("%w: %s", ErrPositionLimit, currency)
		}
	}
	return nil
}

func abs64(n int64) int64 { return max(n, -n) }

// States of a position.
const (
	PositionOK      = "OK"
	PositionNear    = "NEAR"
	PositionOver    = "OVER"
	PositionNoLimit = "NO_LIMIT"
)

type PositionView struct {
	Currency  string
	Position  int64
	Limit     int64 // 0 = none
	State     string
	UpdatedBy string
}

// ListPositions returns every currency with a position or a limit.
func (e *FXEngine) ListPositions(ctx context.Context, environment string) ([]PositionView, error) {
	if environment != environmentTest && environment != environmentLive {
		return nil, fmt.Errorf("%w: environment must be TEST or LIVE", ErrInvalidLimit)
	}
	if e.positions == nil {
		return nil, errors.New("positions are not connected")
	}
	limits, err := e.limits(environment)
	if err != nil {
		return nil, err
	}
	open, err := e.positions.Positions(ctx, environment)
	if err != nil {
		return nil, fmt.Errorf("positions: %w", err)
	}
	for currency := range limits {
		if _, ok := open[currency]; !ok {
			open[currency] = 0
		}
	}
	out := make([]PositionView, 0, len(open))
	for currency, position := range open {
		l, has := limits[currency]
		v := PositionView{Currency: currency, Position: position, Limit: l.Limit, State: PositionOK, UpdatedBy: l.UpdatedBy}
		switch size := abs64(position); {
		case !has:
			v.State = PositionNoLimit
		case size >= l.Limit:
			v.State = PositionOver
		case size >= l.Limit/100*nearPercent+l.Limit%100*nearPercent/100:
			v.State = PositionNear
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b PositionView) int { return strings.Compare(a.Currency, b.Currency) })
	return out, nil
}

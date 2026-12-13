package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/go-money"
)

// States of a pool.
const (
	PoolOK    = "OK"
	PoolLow   = "LOW"   // below its minimum: treasury has to add money
	PoolHigh  = "HIGH"  // above its maximum: money lies idle
	PoolStale = "STALE" // no recent balance: it pays nothing
	PoolOff   = "OFF"
)

type PoolView struct {
	Pool
	Committed int64
	Available int64
	State     string
}

var (
	countryRe = regexp.MustCompile(`^[A-Z]{2}$`)
	partnerRe = regexp.MustCompile(`^[a-z0-9_]{2,50}$`)
)

func validEnvironment(env string) error {
	if env != Test && env != Live {
		return fmt.Errorf("%w: environment must be TEST or LIVE", ErrInvalid)
	}
	return nil
}

// SavePool creates a pool or changes its thresholds and switch. The balance is
// not part of it.
func (e *Engine) SavePool(ctx context.Context, p Pool) (*PoolView, error) {
	p.Country, p.Currency = strings.ToUpper(strings.TrimSpace(p.Country)), strings.ToUpper(strings.TrimSpace(p.Currency))
	p.Partner = strings.ToLower(strings.TrimSpace(p.Partner))
	if err := validEnvironment(p.Environment); err != nil {
		return nil, err
	}
	switch {
	case !countryRe.MatchString(p.Country):
		return nil, fmt.Errorf("%w: the country is ISO 3166-1 alpha-2", ErrInvalid)
	case !money.IsSupported(p.Currency):
		return nil, fmt.Errorf("%w: unknown currency", ErrInvalid)
	case !partnerRe.MatchString(p.Partner):
		return nil, fmt.Errorf("%w: the partner is a provider code", ErrInvalid)
	case p.MinBalance < 0 || p.TargetBalance < p.MinBalance || p.MaxBalance < 0 || (p.MaxBalance > 0 && p.MaxBalance < p.TargetBalance):
		return nil, fmt.Errorf("%w: the thresholds must be min <= target <= max", ErrInvalid)
	}
	p.ID, p.UpdatedAt = PoolID(p.Environment, p.Country, p.Currency, p.Partner), e.now().UTC()
	// A partner that reports its balance is read at once; the answer decides who enters it.
	balances, err := e.partners.Balances(ctx, p.Partner, p.Environment)
	p.ReportsBalance = !errors.Is(err, ErrNoBalance)
	if err != nil && p.ReportsBalance {
		log.Printf("[LIQUIDITY] balance of %s: %v", p.Partner, err)
	}
	if err != nil {
		balances = nil
	}
	columns := []string{"min_balance", "target_balance", "max_balance", "enabled", "reports_balance", "updated_by", "updated_at"}
	if b, ok := balances[p.Currency]; ok {
		p.Balance, p.BalanceAt = b, &p.UpdatedAt
		columns = append(columns, "balance", "balance_at")
	}
	if err := e.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns(columns)}).
		Create(&p).Error; err != nil {
		return nil, err
	}
	return e.pool(ctx, p.ID)
}

// RecordBalance stores the balance of a partner that does not report it, as of now.
func (e *Engine) RecordBalance(ctx context.Context, id uuid.UUID, balance int64, actor string) (*PoolView, error) {
	v, err := e.pool(ctx, id)
	if err != nil {
		return nil, err
	}
	if v.ReportsBalance {
		return nil, ErrReportsBalance
	}
	now := e.now().UTC()
	if err := e.db.WithContext(ctx).Model(&Pool{}).Where("id = ?", id).
		Updates(map[string]any{"balance": balance, "balance_at": now, "updated_by": actor}).Error; err != nil {
		return nil, err
	}
	return e.pool(ctx, id)
}

func (e *Engine) pool(ctx context.Context, id uuid.UUID) (*PoolView, error) {
	var p Pool
	err := e.db.WithContext(ctx).Take(&p, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPoolNotFound
	}
	if err != nil {
		return nil, err
	}
	return e.view(e.db.WithContext(ctx), p)
}

// ListPools returns the pools of an environment, by place.
func (e *Engine) ListPools(ctx context.Context, environment string) ([]PoolView, error) {
	if err := validEnvironment(environment); err != nil {
		return nil, err
	}
	var pools []Pool
	if err := e.db.WithContext(ctx).Where("environment = ?", environment).Order("country, currency, partner").Find(&pools).Error; err != nil {
		return nil, err
	}
	out := make([]PoolView, 0, len(pools))
	for _, p := range pools {
		v, err := e.view(e.db.WithContext(ctx), p)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}

// view works out what a pool can still promise: its balance less the payments
// that are not in it yet. Those are the ones not paid out, and the ones paid out
// after the balance was read. A returned payment took nothing.
func (e *Engine) view(tx *gorm.DB, p Pool) (*PoolView, error) {
	v := &PoolView{Pool: p}
	q := tx.Model(&Payment{}).Where("pool_id = ? AND NOT returned", p.ID)
	if p.BalanceAt != nil {
		q = q.Where("ended_at IS NULL OR ended_at > ?", *p.BalanceAt)
	}
	if err := q.Select("COALESCE(SUM(dst_amount), 0)").Scan(&v.Committed).Error; err != nil {
		return nil, err
	}
	v.Available = p.Balance - v.Committed
	switch {
	case !p.Enabled:
		v.State = PoolOff
	case p.BalanceAt == nil || e.now().Sub(*p.BalanceAt) > e.cfg.MaxBalanceAge:
		v.State = PoolStale
	case v.Available < p.MinBalance:
		v.State = PoolLow
	case p.MaxBalance > 0 && v.Available > p.MaxBalance:
		v.State = PoolHigh
	default:
		v.State = PoolOK
	}
	return v, nil
}

// pays reports whether the pool may pay this amount out.
func (v *PoolView) pays(amount int64) bool {
	return v.State != PoolOff && v.State != PoolStale && v.Available >= amount
}

// RefreshBalances asks every partner that reports its balance for it, and alerts
// once when a pool falls below its minimum.
func (e *Engine) RefreshBalances(ctx context.Context) {
	var pools []Pool
	if err := e.db.WithContext(ctx).Where("enabled").Find(&pools).Error; err != nil {
		log.Printf("[LIQUIDITY] pools: %v", err)
		return
	}
	read := map[string]map[string]int64{}
	for _, p := range pools {
		if p.ReportsBalance {
			key := p.Environment + "." + p.Partner
			balances, done := read[key]
			at := e.now().UTC() // before asking: a payout made meanwhile is still deducted
			if !done {
				var err error
				if balances, err = e.partners.Balances(ctx, p.Partner, p.Environment); err != nil {
					log.Printf("[LIQUIDITY] balance of %s (%s): %v", p.Partner, p.Environment, err)
					balances = nil
				}
				read[key] = balances
			}
			if b, ok := balances[p.Currency]; ok {
				if err := e.db.WithContext(ctx).Model(&Pool{}).Where("id = ?", p.ID).Updates(map[string]any{"balance": b, "balance_at": at}).Error; err != nil {
					log.Printf("[LIQUIDITY] store balance of %s: %v", p.Partner, err)
				}
			}
		}
		v, err := e.pool(ctx, p.ID)
		if err != nil {
			log.Printf("[LIQUIDITY] pool %s: %v", p.ID, err)
			continue
		}
		bad := v.State == PoolLow || v.State == PoolStale
		if bad && !e.low[p.ID.String()] {
			log.Printf("[LIQUIDITY] ALERT %s %s %s at %s is %s: available %d, minimum %d; add %d to reach the target",
				p.Environment, p.Country, p.Currency, p.Partner, v.State, v.Available, p.MinBalance, max(p.TargetBalance-v.Available, 0))
		}
		e.low[p.ID.String()] = bad
	}
}

// Waiting sums the payments of one currency that no pool can pay yet.
type Waiting struct {
	DstCountry  string
	DstCurrency string
	Amount      int64
	Payments    int64
	Oldest      time.Time
}

func (e *Engine) ListWaiting(ctx context.Context, environment string) ([]Waiting, error) {
	if err := validEnvironment(environment); err != nil {
		return nil, err
	}
	var rows []Payment
	if err := e.db.WithContext(ctx).Where("environment = ? AND covered_at IS NULL", environment).Order("created_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	var out []Waiting
	at := map[string]int{}
	for _, p := range rows {
		key := p.DstCountry + p.DstCurrency
		i, ok := at[key]
		if !ok {
			i = len(out)
			at[key] = i
			out = append(out, Waiting{DstCountry: p.DstCountry, DstCurrency: p.DstCurrency, Oldest: p.CreatedAt})
		}
		out[i].Amount += p.DstAmount
		out[i].Payments++
	}
	return out, nil
}

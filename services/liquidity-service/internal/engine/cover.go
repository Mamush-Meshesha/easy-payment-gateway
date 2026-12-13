package engine

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const pageSize = 100

// RunCover takes in new payments, covers the waiting ones, tells payment-service,
// and follows what became of their payouts. Every step can be repeated.
func (e *Engine) RunCover(ctx context.Context) {
	for _, env := range Environments {
		if err := e.intake(ctx, env); err != nil {
			log.Printf("[LIQUIDITY] %s: new payments: %v", env, err)
		}
		if err := e.coverWaiting(ctx, env); err != nil {
			log.Printf("[LIQUIDITY] %s: cover: %v", env, err)
		}
	}
	if err := e.tellSettled(ctx); err != nil {
		log.Printf("[LIQUIDITY] settled payments: %v", err)
	}
	if err := e.followPayouts(ctx); err != nil {
		log.Printf("[LIQUIDITY] payouts: %v", err)
	}
}

// intake stores the payments that wait for money.
func (e *Engine) intake(ctx context.Context, env string) error {
	var corridors map[string]Corridor
	after := uuid.Nil
	for {
		due, err := e.payments.SettlementsDue(ctx, env, after, pageSize)
		if err != nil || len(due) == 0 {
			return err
		}
		if corridors == nil {
			if corridors, err = e.network.Corridors(ctx); err != nil {
				return err
			}
		}
		rows := make([]Payment, 0, len(due))
		for _, d := range due {
			c, ok := corridors[d.CorridorID]
			if !ok {
				log.Printf("[LIQUIDITY] payment %s waits: its corridor %s is unknown", d.PaymentID, d.CorridorID)
				continue
			}
			rows = append(rows, Payment{
				ID: d.PaymentID, Environment: env, SrcCountry: c.SrcCountry, SrcCurrency: d.SourceCurrency, SrcAmount: d.SourceAmount,
				DstCountry: c.DstCountry, DstCurrency: d.TargetCurrency, DstAmount: d.TargetAmount,
				Partner: c.PayoutProvider, Netting: c.Netting, CreatedAt: e.now().UTC(),
			})
		}
		if len(rows) > 0 {
			if err := e.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
				return err
			}
		}
		if len(due) < pageSize || due[len(due)-1].PaymentID == after {
			return nil
		}
		after = due[len(due)-1].PaymentID
	}
}

// coverWaiting covers what it can, oldest first. A payment too big for what
// there is does not hold up the smaller ones behind it.
func (e *Engine) coverWaiting(ctx context.Context, env string) error {
	var waiting []Payment
	if err := e.db.WithContext(ctx).Where("environment = ? AND covered_at IS NULL", env).Order("id").Limit(1000).Find(&waiting).Error; err != nil {
		return err
	}
	short := waiting[:0]
	for _, p := range waiting {
		covered, err := e.cover(ctx, p)
		if err != nil {
			return fmt.Errorf("payment %s: %w", p.ID, err)
		}
		if !covered {
			short = append(short, p)
		}
	}
	return e.expect(ctx, env, short)
}

// expect tells the payments that still wait when money can next come to their
// country. While the banks work that can be any time, and nothing is said.
func (e *Engine) expect(ctx context.Context, env string, waiting []Payment) error {
	if len(waiting) == 0 {
		return nil
	}
	countries, err := e.network.Countries(ctx)
	if err != nil {
		return err
	}
	now, known := e.now().UTC(), map[[2]end]time.Time{}
	for _, p := range waiting {
		from, to := end{p.SrcCountry, p.SrcCurrency}, end{p.DstCountry, p.DstCurrency}
		at, ok := known[[2]end{from, to}]
		if !ok {
			if at, err = e.next(e.db.WithContext(ctx), now, env, countries, from, to); err != nil {
				log.Printf("[LIQUIDITY] %s: next settlement: %v", env, err)
			}
			known[[2]end{from, to}] = at
		}
		if !at.After(now) || (p.ExpectedAt != nil && p.ExpectedAt.Equal(at)) {
			continue
		}
		if err := e.payments.ExpectSettlement(ctx, p.ID, at); err != nil {
			return fmt.Errorf("payment %s: next settlement: %w", p.ID, err)
		}
		if err := e.db.WithContext(ctx).Model(&Payment{}).Where("id = ?", p.ID).Update("expected_at", at).Error; err != nil {
			return err
		}
	}
	return nil
}

// cover promises a pool's money to the payment, and reports whether there was
// enough. The pools are locked, so two
// payments cannot get the same money.
func (e *Engine) cover(ctx context.Context, p Payment) (covered bool, err error) {
	err = e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pools []Pool
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("environment = ? AND country = ? AND currency = ?", p.Environment, p.DstCountry, p.DstCurrency).
			Order("id").Find(&pools).Error; err != nil {
			return err
		}
		now := e.now().UTC()
		set := map[string]any{"covered_at": now}
		if len(pools) == 0 {
			if p.Environment != Test {
				return nil // LIVE money has to be somewhere
			}
			// TEST money is simulated: without a pool it counts as there.
		} else {
			views := make([]*PoolView, 0, len(pools))
			for _, pool := range pools {
				v, err := e.view(tx, pool)
				if err != nil {
					return err
				}
				if v.pays(p.DstAmount) {
					views = append(views, v)
				}
			}
			if len(views) == 0 {
				return nil // waits
			}
			// The corridor's own payout partner first, then whoever has most.
			slices.SortStableFunc(views, func(a, b *PoolView) int {
				if x, y := a.Partner == p.Partner, b.Partner == p.Partner; x != y {
					if x {
						return -1
					}
					return 1
				}
				switch {
				case a.Available > b.Available:
					return -1
				case a.Available < b.Available:
					return 1
				}
				return 0
			})
			set["pool_id"] = views[0].ID
		}
		covered = true
		return tx.Model(&Payment{}).Where("id = ? AND covered_at IS NULL", p.ID).Updates(set).Error
	})
	return covered && err == nil, err
}

// tellSettled lets the payouts of covered payments start.
func (e *Engine) tellSettled(ctx context.Context) error {
	var covered []Payment
	if err := e.db.WithContext(ctx).Where("covered_at IS NOT NULL AND settled_at IS NULL").Order("id").Limit(1000).Find(&covered).Error; err != nil || len(covered) == 0 {
		return err
	}
	partners, err := e.partnerNames(ctx)
	if err != nil {
		return err
	}
	for _, p := range covered {
		partner, reference := "", ""
		if p.PoolID != nil {
			partner, reference = partners[*p.PoolID], p.PoolID.String()
		}
		if err := e.payments.CompleteSettlement(ctx, p.ID, partner, reference); err != nil {
			log.Printf("[LIQUIDITY] payment %s is covered, but not settled yet: %v", p.ID, err)
			continue
		}
		if err := e.db.WithContext(ctx).Model(&Payment{}).Where("id = ?", p.ID).Update("settled_at", e.now().UTC()).Error; err != nil {
			return err
		}
	}
	return nil
}

// partnerNames returns the partner of every pool.
func (e *Engine) partnerNames(ctx context.Context) (map[uuid.UUID]string, error) {
	var pools []Pool
	if err := e.db.WithContext(ctx).Find(&pools).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(pools))
	for _, p := range pools {
		out[p.ID] = p.Partner
	}
	return out, nil
}

// followPayouts frees the pools of payments that are over.
func (e *Engine) followPayouts(ctx context.Context) error {
	after := uuid.Nil
	for {
		var open []Payment
		if err := e.db.WithContext(ctx).Where("settled_at IS NOT NULL AND ended_at IS NULL AND id > ?", after).Order("id").Limit(pageSize).Find(&open).Error; err != nil || len(open) == 0 {
			return err
		}
		ids := make([]uuid.UUID, 0, len(open))
		for _, p := range open {
			ids = append(ids, p.ID)
		}
		outcomes, err := e.payments.Outcomes(ctx, ids)
		if err != nil {
			return err
		}
		for _, o := range outcomes {
			var set map[string]any
			switch {
			case o.PaidAt != nil:
				set = map[string]any{"ended_at": o.PaidAt.UTC()}
			case o.Returned:
				set = map[string]any{"ended_at": e.now().UTC(), "returned": true}
			default:
				continue
			}
			if err := e.db.WithContext(ctx).Model(&Payment{}).Where("id = ?", o.PaymentID).Updates(set).Error; err != nil {
				return err
			}
		}
		if len(open) < pageSize {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

package engine

import (
	"context"
	"fmt"
	"time"

	"payment-gateway/reconciliation-service/internal/statement"
)

// AccountView is an account and how it stands today.
type AccountView struct {
	Account
	OpenBreaks, Waiting int64
	Oldest              *time.Time
}

const maxLateHours = 30 * 24

func (e *Engine) Accounts(ctx context.Context, env string) ([]AccountView, error) {
	if env != Live && env != Test {
		return nil, fmt.Errorf("%w: the environment is TEST or LIVE", ErrInvalid)
	}
	db := e.db.WithContext(ctx)
	var all []Account
	if err := db.Where("environment = ?", env).Order("partner, currency").Find(&all).Error; err != nil {
		return nil, err
	}
	out := make([]AccountView, len(all))
	for i, a := range all {
		v := &out[i]
		v.Account = a
		if err := a.Key.of(db.Model(&Break{})).Where("status <> ?", StatusResolved).Count(&v.OpenBreaks).Error; err != nil {
			return nil, err
		}
		waiting := a.Key.of(db.Model(&Movement{})).Where("state = ? AND NOT failed", Waiting)
		if a.StartsAt != nil {
			waiting = waiting.Where("at >= ?", *a.StartsAt)
		}
		if err := waiting.Count(&v.Waiting).Error; err != nil {
			return nil, err
		}
		if v.Waiting > 0 {
			var first Movement
			if err := waiting.Order("at").Limit(1).Find(&first).Error; err != nil {
				return nil, err
			}
			v.Oldest = &first.At
		}
	}
	return out, nil
}

// SaveAccount changes how an account's statements are read.
func (e *Engine) SaveAccount(ctx context.Context, a Account) (*AccountView, error) {
	if err := a.Key.valid(); err != nil {
		return nil, err
	}
	if a.UpdatedBy == "" || a.LateAfterHours < 0 || a.LateAfterHours > maxLateHours {
		return nil, fmt.Errorf("%w: a movement may be late for at most %d hours", ErrInvalid, maxLateHours)
	}
	if _, err := statement.ParseFormat(a.Format); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := e.ensure(e.db.WithContext(ctx), a.Key); err != nil {
		return nil, err
	}
	if err := a.Key.of(e.db.WithContext(ctx).Model(&Account{})).Updates(map[string]any{"format": a.Format, "late_after_hours": a.LateAfterHours,
		"pull": a.Pull, "problem": "", "updated_by": a.UpdatedBy}).Error; err != nil {
		return nil, err
	}
	all, err := e.Accounts(ctx, a.Environment)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Key == a.Key {
			return &all[i], nil
		}
	}
	return nil, ErrNotFound
}

type StatementView struct {
	Statement
	Breaks int64
}

func (e *Engine) Statements(ctx context.Context, env, partner, currency string, limit int) ([]StatementView, error) {
	if (env != Live && env != Test) || limit < 1 || limit > maxPage {
		return nil, fmt.Errorf("%w: an environment and a limit of 1 to %d are required", ErrInvalid, maxPage)
	}
	db := e.db.WithContext(ctx).Model(&Statement{}).Where("environment = ?", env)
	if partner != "" {
		db = db.Where("partner = ?", partner)
	}
	if currency != "" {
		db = db.Where("currency = ?", currency)
	}
	var out []StatementView
	err := db.Select("recon_statements.*, (SELECT COUNT(*) FROM recon_breaks b WHERE b.statement_id = recon_statements.id) AS breaks").
		Order("ends_at DESC, id DESC").Limit(limit).Scan(&out).Error
	return out, err
}

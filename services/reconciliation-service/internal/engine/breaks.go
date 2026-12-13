package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	maxText = 2000
	maxPage = 100
)

func (e *Engine) open(tx *gorm.DB, k Key, statement *uuid.UUID, b *Break) error {
	b.ID, b.Environment, b.Partner, b.Currency, b.Status = newID(), k.Environment, k.Partner, k.Currency, StatusOpen
	b.StatementID, b.CreatedAt = statement, e.now()
	if err := tx.Create(b).Error; err != nil {
		return err
	}
	return e.event(tx, b.ID, EventOpened, "", b.Summary)
}

func (e *Engine) event(tx *gorm.DB, id uuid.UUID, kind, actor, text string) error {
	return tx.Create(&BreakEvent{BreakID: id, Kind: kind, ActorID: actor, Text: text, At: e.now()}).Error
}

func (e *Engine) close(tx *gorm.DB, b *Break, resolution, actor, text string) error {
	now := e.now()
	b.Status, b.Resolution, b.ResolvedBy, b.ClosedAt = StatusResolved, resolution, actor, &now
	if err := tx.Save(b).Error; err != nil {
		return err
	}
	kind := EventDecided
	if actor == "" {
		kind = EventClosed
	}
	return e.event(tx, b.ID, kind, actor, text)
}

// Decisions are what can be decided about a break.
func (b *Break) Decisions() []string {
	switch {
	case b.Status == StatusResolved:
		return nil
	case b.Kind == Balance:
		return []string{Accept}
	case b.Kind == MissingAtPartner, b.Kind == AmountMismatch:
		return []string{Accept, Cost}
	}
	return []string{Accept, Cost, Float}
}

// Decide resolves a break. ACCEPT takes one person. COST and FLOAT are booked,
// so a second one has to decide the same.
func (e *Engine) Decide(ctx context.Context, id uuid.UUID, decision, reason, actor string) (*Break, error) {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 5 || len(reason) > maxText {
		return nil, fmt.Errorf("%w: give a reason of 5 to %d characters", ErrInvalid, maxText)
	}
	if _, err := e.change(ctx, id, actor, func(tx *gorm.DB, b *Break) error {
		if !slices.Contains(b.Decisions(), decision) {
			return fmt.Errorf("%w: this cannot be decided about it", ErrInvalid)
		}
		if decision != Accept {
			if b.Proposal != decision {
				b.Status, b.Proposal, b.ProposedBy = StatusProposed, decision, actor
				if err := tx.Save(b).Error; err != nil {
					return err
				}
				return e.event(tx, b.ID, EventProposed, actor, decision+": "+reason)
			}
			if b.ProposedBy == actor {
				return ErrSameOne
			}
			to := groupCost
			if decision == Float {
				to = groupFloat
			}
			from := groupSuspense
			if b.Kind == MissingAtPartner || b.Kind == AmountMismatch {
				from = groupOf(b.Movement)
			}
			// What is left over in `from`: what they have more than we do.
			if err := e.entry(tx, Key{b.Environment, b.Partner, b.Currency}, b.ID.String()+":decided", b.Theirs-b.Ours, b.Out, from, to); err != nil {
				return err
			}
		}
		if err := e.close(tx, b, decision, actor, decision+": "+reason); err != nil {
			return err
		}
		if b.Kind == MissingAtPartner || b.Kind == AmountMismatch {
			if err := tx.Model(&Movement{}).Where("id = ?", b.MovementID).Update("state", Settled).Error; err != nil {
				return err
			}
		}
		return e.judge(tx, b.Environment, map[string]bool{b.PaymentID: true})
	}); err != nil {
		return nil, err
	}
	e.finish(ctx)
	return e.Break(ctx, id)
}

func (e *Engine) Assign(ctx context.Context, id uuid.UUID, assignee, actor string) (*Break, error) {
	return e.change(ctx, id, actor, func(tx *gorm.DB, b *Break) error {
		if err := tx.Model(b).Update("assignee_id", assignee).Error; err != nil {
			return err
		}
		return e.event(tx, id, EventAssigned, actor, assignee)
	})
}

func (e *Engine) Note(ctx context.Context, id uuid.UUID, text, actor string) (*Break, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxText {
		return nil, fmt.Errorf("%w: a note is 1 to %d characters", ErrInvalid, maxText)
	}
	return e.change(ctx, id, actor, func(tx *gorm.DB, _ *Break) error { return e.event(tx, id, EventNote, actor, text) })
}

// change runs fn on an open break that nobody else changes meanwhile. The
// account is locked first, as when a statement is loaded.
func (e *Engine) change(ctx context.Context, id uuid.UUID, actor string, fn func(*gorm.DB, *Break) error) (*Break, error) {
	if actor == "" {
		return nil, fmt.Errorf("%w: who does it is required", ErrInvalid)
	}
	b, err := e.Break(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lock(tx, Key{b.Environment, b.Partner, b.Currency}); err != nil {
			return err
		}
		var now Break
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&now, "id = ?", id).Error; err != nil {
			return err
		}
		if now.Status == StatusResolved {
			return ErrDecided
		}
		return fn(tx, &now)
	}); err != nil {
		return nil, err
	}
	return e.Break(ctx, id)
}

func (e *Engine) Break(ctx context.Context, id uuid.UUID) (*Break, error) {
	var b Break
	err := e.db.WithContext(ctx).Take(&b, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: break", ErrNotFound)
	}
	return &b, err
}

func (e *Engine) Events(ctx context.Context, id uuid.UUID) ([]BreakEvent, error) {
	var out []BreakEvent
	err := e.db.WithContext(ctx).Where("break_id = ?", id).Order("id").Find(&out).Error
	return out, err
}

type BreakQuery struct {
	Environment, Status, Kind, Partner string
	Limit, Offset                      int
}

// Breaks lists the oldest first, as they are to be explained; closed ones the newest first.
func (e *Engine) Breaks(ctx context.Context, q BreakQuery) ([]Break, int64, error) {
	if (q.Environment != Live && q.Environment != Test) || q.Limit < 1 || q.Limit > maxPage || q.Offset < 0 {
		return nil, 0, fmt.Errorf("%w: an environment and a limit of 1 to %d are required", ErrInvalid, maxPage)
	}
	db := e.db.WithContext(ctx).Model(&Break{}).Where("environment = ?", q.Environment)
	order := "created_at DESC, id DESC"
	switch q.Status {
	case "":
	case StatusWaiting:
		db, order = db.Where("status <> ?", StatusResolved), "created_at, id"
	default:
		db = db.Where("status = ?", q.Status)
	}
	if q.Kind != "" {
		db = db.Where("kind = ?", q.Kind)
	}
	if q.Partner != "" {
		db = db.Where("partner = ?", q.Partner)
	}
	var n int64
	if err := db.Count(&n).Error; err != nil {
		return nil, 0, err
	}
	var out []Break
	err := db.Order(order).Limit(q.Limit).Offset(q.Offset).Find(&out).Error
	return out, n, err
}

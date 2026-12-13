package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	pageSize = 200
	// noPartner has movements that should say where the money is. Its account
	// gets no statements, so they stay visible as waiting.
	noPartner = "unknown"
)

// Sync reads what the services say has moved since the last time.
func (e *Engine) Sync(ctx context.Context) error {
	var failed []error
	for _, env := range Environments {
		for _, s := range e.sources {
			if err := e.syncFrom(ctx, s, env); err != nil {
				failed = append(failed, fmt.Errorf("%s %s: %w", env, s.Name(), err))
			}
		}
	}
	return errors.Join(failed...)
}

func (e *Engine) syncFrom(ctx context.Context, s Source, env string) error {
	for {
		c := Cursor{Source: s.Name(), Environment: env}
		if err := e.db.WithContext(ctx).Where("source = ? AND environment = ?", c.Source, env).Limit(1).Find(&c).Error; err != nil {
			return err
		}
		list, err := s.Movements(ctx, env, c.After, c.AfterID, pageSize)
		if err != nil || len(list) == 0 {
			return err
		}
		if err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			touched := map[string]bool{}
			for i := range list {
				if err := e.take(ctx, tx, env, &list[i]); err != nil {
					return fmt.Errorf("%s: %w", list[i].ID, err)
				}
				touched[list[i].PaymentID] = true
			}
			if err := e.judge(tx, env, touched); err != nil {
				return err
			}
			last := list[len(list)-1]
			c.After, c.AfterID = last.ChangedAt, last.SourceID
			return tx.Save(&c).Error
		}); err != nil {
			return err
		}
		if len(list) < pageSize {
			return nil
		}
	}
}

// take stores one movement. A line that waited for it is matched now.
func (e *Engine) take(ctx context.Context, tx *gorm.DB, env string, r *Reported) error {
	m := r.Movement
	m.Environment, m.State = env, Waiting
	var old Movement
	if err := tx.Where("id = ?", m.ID).Limit(1).Find(&old).Error; err != nil {
		return err
	}
	if old.ID != "" {
		if old.Failed == m.Failed && old.Amount == m.Amount {
			return nil // something else about it changed
		}
		if old.State != Waiting { // a break or a statement is about the old figures already
			return nil
		}
		m.CreatedAt = old.CreatedAt
	}
	if m.Kind == Settlement {
		m.State = Matched // the bank that carried it confirmed it to liquidity-service
		return tx.Save(&m).Error
	}
	code, err := e.partners.Code(ctx, m.Partner)
	if err != nil {
		return err
	}
	if m.Partner = code; code == "" {
		if m.Failed {
			return nil // it never got to a partner
		}
		m.Partner = noPartner
	}
	k := Key{env, m.Partner, m.Currency}
	if err := e.ensure(tx, k); err != nil {
		return err
	}
	// A statement that is loaded right now either sees this movement, or we see its breaks.
	if _, err := lock(tx, k); err != nil {
		return err
	}
	if err := tx.Save(&m).Error; err != nil {
		return err
	}
	for _, ref := range r.References {
		if len(ref) > 255 {
			continue
		}
		// The newest movement has the reference, e.g. a payout that was tried again.
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&Reference{Environment: env, Partner: m.Partner, Reference: ref, MovementID: m.ID}).Error; err != nil {
			return err
		}
	}
	if m.Failed || len(r.References) == 0 {
		return nil
	}
	return e.meet(tx, k, &m, r.References)
}

// meet closes the break of a line that was on a statement before we knew why.
func (e *Engine) meet(tx *gorm.DB, k Key, m *Movement, refs []string) error {
	var waiting []Break
	if err := k.of(tx).Where("status <> ? AND kind IN ? AND theirs = ? AND line_id IS NOT NULL", StatusResolved, []string{UnknownHere, StatusMismatch}, m.Amount).Find(&waiting).Error; err != nil {
		return err
	}
	for i := range waiting {
		b := &waiting[i]
		var l Line
		if err := tx.Take(&l, "id = ?", *b.LineID).Error; err != nil {
			return err
		}
		if b.Out != m.Out || !slices.ContainsFunc(l.References, func(r string) bool { return slices.Contains(refs, r) }) {
			continue
		}
		if err := e.entry(tx, k, b.ID.String()+":arrived", b.Theirs, b.Out, groupSuspense, groupOf(m.Kind)); err != nil {
			return err
		}
		if err := e.close(tx, b, Arrived, "", "We know of it now."); err != nil {
			return err
		}
		if err := tx.Model(&Line{}).Where("id = ?", *b.LineID).Update("movement_id", m.ID).Error; err != nil {
			return err
		}
		return tx.Model(&Movement{}).Where("id = ?", m.ID).Updates(map[string]any{"state": Matched, "line_id": *b.LineID}).Error
	}
	return nil
}

// groupOf is where the ledger has what a statement confirms.
func groupOf(kind string) string {
	switch kind {
	case Payout:
		return groupPayouts
	case Transfer:
		return groupFloat
	}
	return groupReceivable
}

// entry moves an amount that came in (or went out) from one group to another:
// in, `from` gives it and `to` is credited with it.
func (e *Engine) entry(tx *gorm.DB, k Key, id string, amount int64, out bool, from, to string) error {
	if amount < 0 {
		amount, out = -amount, !out
	}
	if amount == 0 {
		return nil
	}
	debit, credit := from, to
	if out {
		debit, credit = to, from
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Entry{ID: id, Environment: k.Environment, Partner: k.Partner, Currency: k.Currency,
		Amount: amount, Debit: debit, Credit: credit, CreatedAt: e.now()}).Error
}

// judge finds out how far payments are: reconciled when every leg is confirmed.
func (e *Engine) judge(tx *gorm.DB, env string, ids map[string]bool) error {
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		if id == "" {
			continue
		}
		// One at a time: two legs may be confirmed at the same moment.
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Payment{ID: id, Environment: env}).Error; err != nil {
			return err
		}
		var old Payment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&old, "id = ?", id).Error; err != nil {
			return err
		}
		var all []Movement
		if err := tx.Where("payment_id = ? AND NOT failed", id).Find(&all).Error; err != nil {
			return err
		}
		p := Payment{ID: id, Environment: env}
		confirmed, there := map[string]bool{}, map[string]bool{}
		for _, m := range all {
			there[m.Kind] = true
			confirmed[m.Kind] = m.State == Matched || m.State == Settled
			if m.Kind == Collection {
				p.CorridorID, p.CollectedAt = m.CorridorID, m.At
			}
		}
		if !there[Collection] {
			continue // nothing was collected, or we hear of it later
		}
		complete := confirmed[Collection]
		switch {
		case p.CorridorID == "": // domestic: paid out with others, on the payout's own line
		case there[Return]:
			complete = complete && confirmed[Return]
		default:
			complete = complete && confirmed[Payout] && confirmed[Settlement]
		}
		var breaks []Break
		if err := tx.Select("status", "resolution").Where("payment_id = ?", id).Find(&breaks).Error; err != nil {
			return err
		}
		for _, b := range breaks {
			p.Broken = p.Broken || b.Status != StatusResolved
			p.HadBreak = p.HadBreak || b.Resolution != Arrived
		}
		p.ReconciledAt, p.Told = old.ReconciledAt, old.Told
		if complete && !p.Broken && p.ReconciledAt == nil {
			now := e.now()
			p.ReconciledAt = &now
		}
		if err := tx.Save(&p).Error; err != nil {
			return err
		}
	}
	return nil
}

// tell lets payment-service know which payments are reconciled, and what their legs cost.
func (e *Engine) tell(ctx context.Context) error {
	for {
		var due []Payment
		if err := e.db.WithContext(ctx).Where("reconciled_at IS NOT NULL AND NOT told").Order("id").Limit(pageSize).Find(&due).Error; err != nil || len(due) == 0 {
			return err
		}
		ids := make([]string, len(due))
		done := make([]Done, len(due))
		at := map[string]int{}
		for i, p := range due {
			ids[i], done[i], at[p.ID] = p.ID, Done{PaymentID: p.ID, At: *p.ReconciledAt}, i
		}
		var fees []struct {
			PaymentID, Kind, Currency string
			Fee                       int64
		}
		if err := e.db.WithContext(ctx).Table("recon_movements m").Select("m.payment_id, m.kind, m.currency, l.fee").
			Joins("JOIN recon_lines l ON l.id = m.line_id").Where("m.payment_id IN ? AND m.kind IN ? AND l.has_fee", ids, []string{Collection, Payout}).Scan(&fees).Error; err != nil {
			return err
		}
		for _, f := range fees {
			d := &done[at[f.PaymentID]]
			d.Costs = append(d.Costs, LegCost{Leg: f.Kind, Amount: f.Fee, Currency: f.Currency})
		}
		if err := e.payments.MarkReconciled(ctx, done); err != nil {
			return err
		}
		if err := e.db.WithContext(ctx).Model(&Payment{}).Where("id IN ?", ids).Update("told", true).Error; err != nil {
			return err
		}
	}
}

// ProofRow is how the payments collected on one day in one corridor stand.
type ProofRow struct {
	Day                                            string
	CorridorID                                     string
	Payments, Reconciled, Clean, Broken, Unsettled int32
}

const maxProofDays = 93

// Proof counts payments by UTC day and corridor.
func (e *Engine) Proof(ctx context.Context, env string, from, to time.Time) ([]ProofRow, error) {
	if (env != Live && env != Test) || !from.Before(to) || to.Sub(from) > maxProofDays*24*time.Hour {
		return nil, fmt.Errorf("%w: an environment and at most %d days are required", ErrInvalid, maxProofDays)
	}
	day := "TO_CHAR(collected_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')"
	if e.db.Name() != "postgres" {
		day = "DATE(collected_at)"
	}
	var out []ProofRow
	err := e.db.WithContext(ctx).Model(&Payment{}).
		Select(day+" AS day, corridor_id, COUNT(*) AS payments, COUNT(reconciled_at) AS reconciled,"+
			" SUM(CASE WHEN reconciled_at IS NOT NULL AND NOT had_break THEN 1 ELSE 0 END) AS clean,"+
			" SUM(CASE WHEN broken THEN 1 ELSE 0 END) AS broken,"+
			" SUM(CASE WHEN reconciled_at IS NULL AND NOT broken THEN 1 ELSE 0 END) AS unsettled").
		Where("environment = ? AND collected_at >= ? AND collected_at < ?", env, from, to).
		Group("1, corridor_id").Order("1 DESC, corridor_id").Scan(&out).Error
	return out, err
}

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

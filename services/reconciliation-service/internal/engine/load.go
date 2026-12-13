package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/go-money"
	"payment-gateway/reconciliation-service/internal/statement"
)

// File is a statement somebody sends.
type File struct {
	Key
	Name             string
	Content          []byte
	From, To         time.Time // where the file does not say
	Opening, Closing string    // major units, likewise
	Actor            string
}

// Load reads a statement and compares it. Either all of it is used or nothing.
func (e *Engine) Load(ctx context.Context, f File) (*Statement, error) {
	if err := f.Key.valid(); err != nil {
		return nil, err
	}
	if f.Actor == "" {
		return nil, fmt.Errorf("%w: who sends it is required", ErrInvalid)
	}
	if err := e.ensure(e.db.WithContext(ctx), f.Key); err != nil {
		return nil, err
	}
	var a Account
	if err := f.Key.of(e.db.WithContext(ctx)).Take(&a).Error; err != nil {
		return nil, err
	}
	format, err := statement.ParseFormat(a.Format)
	if err != nil {
		return nil, err
	}
	st, err := statement.Parse(f.Content, f.Currency, format)
	if err != nil {
		return nil, err
	}
	if !f.From.IsZero() && !f.To.IsZero() {
		st.From, st.To = f.From, f.To
	}
	if err := given(f.Opening, f.Currency, &st.Opening); err != nil {
		return nil, err
	}
	if err := given(f.Closing, f.Currency, &st.Closing); err != nil {
		return nil, err
	}
	return e.load(ctx, f.Key, st, format.FeesBilled, Statement{Source: SourceFile, FileName: clip(f.Name, 255), ActorID: f.Actor})
}

// given reads a balance somebody typed; an empty one changes nothing.
func given(s, currency string, to **int64) error {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	n, err := money.ParseMajor(strings.TrimPrefix(s, "-"), currency)
	if err != nil {
		return fmt.Errorf("%w: balance %q", ErrInvalid, s)
	}
	if strings.HasPrefix(s, "-") {
		n = -n
	}
	*to = &n
	return nil
}

// Fetch asks the partner for everything since its last statement.
func (e *Engine) Fetch(ctx context.Context, k Key, until time.Time, actor string) (*Statement, error) {
	if err := k.valid(); err != nil {
		return nil, err
	}
	var a Account
	if err := k.of(e.db.WithContext(ctx)).Take(&a).Error; err != nil {
		return nil, fmt.Errorf("%w: account", ErrNotFound)
	}
	// The newest bookings may still be on their way into the partner's list.
	if latest := e.now().Add(-5 * time.Second); until.After(latest) {
		until = latest
	}
	until = until.UTC().Truncate(time.Second)
	from := until.Add(-time.Second).Truncate(24 * time.Hour)
	if a.CoveredTo != nil {
		from = *a.CoveredTo
	}
	if !from.Before(until) {
		return nil, ErrCovered
	}
	st, err := e.partners.Statement(ctx, k, from, until)
	if err != nil {
		return nil, err
	}
	st.From, st.To = from, until
	return e.load(ctx, k, st, false, Statement{Source: SourceAPI, ActorID: actor})
}

// PullDue fetches the statements of the days that ended. A partner that has
// none is not asked again until somebody switches it on.
func (e *Engine) PullDue(ctx context.Context) {
	today := e.now().UTC().Truncate(24 * time.Hour)
	var due []Account
	if err := e.db.WithContext(ctx).Where("pull AND (covered_to IS NULL OR covered_to < ?)", today).Find(&due).Error; err != nil {
		log.Printf("[ERROR] reconciliation: accounts: %v", err)
		return
	}
	for _, a := range due {
		_, err := e.Fetch(ctx, a.Key, today, "")
		set := map[string]any{"problem": ""}
		switch {
		case errors.Is(err, ErrNoPull):
			set["pull"] = false
		case err != nil && !errors.Is(err, ErrCovered):
			log.Printf("[ALERT] reconciliation: statement of %s %s %s: %v", a.Environment, a.Partner, a.Currency, err)
			set["problem"] = clip(err.Error(), 300)
		}
		if err := a.Key.of(e.db.WithContext(ctx).Model(&Account{})).UpdateColumns(set).Error; err != nil {
			log.Printf("[ERROR] reconciliation: accounts: %v", err)
		}
	}
}

func (e *Engine) load(ctx context.Context, k Key, st *statement.Statement, feesBilled bool, s Statement) (*Statement, error) {
	if !st.From.Before(st.To) {
		return nil, fmt.Errorf("%w: say from when until when the statement is", ErrInvalid)
	}
	if st.To.After(e.now().Add(48 * time.Hour)) {
		return nil, fmt.Errorf("%w: the statement ends in the future", ErrInvalid)
	}
	// What the services did meanwhile comes first, so that it is not unknown.
	if err := e.Sync(ctx); err != nil {
		return nil, fmt.Errorf("the payments could not be read: %w", err)
	}
	err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		a, err := lock(tx, k)
		if err != nil {
			return err
		}
		if a.StartsAt != nil && st.From.Before(*a.StartsAt) {
			return fmt.Errorf("%w: this account is reconciled from %s on", ErrInvalid, a.StartsAt.Format(time.RFC3339))
		}
		var overlap int64
		if err := k.of(tx.Model(&Statement{})).Where("starts_at < ? AND ends_at > ?", st.To, st.From).Count(&overlap).Error; err != nil {
			return err
		}
		if overlap > 0 {
			return ErrCovered
		}

		s.ID, s.Environment, s.Partner, s.Currency = newID(), k.Environment, k.Partner, k.Currency
		s.From, s.To, s.Closing, s.Lines, s.CreatedAt = st.From.UTC(), st.To.UTC(), st.Closing, len(st.Lines), e.now()
		touched := map[string]bool{}
		for i := range st.Lines {
			l := &st.Lines[i]
			s.Net += signed(l.Amount, l.Out)
			if !feesBilled {
				s.Net -= l.Fee
			}
			ok, payment, err := e.match(tx, k, &s, l, feesBilled)
			if err != nil {
				return err
			}
			if ok {
				s.Matched++
			}
			touched[payment] = true
		}
		// Where the balances are compared from.
		compare := s.From
		if !a.Opened {
			if err := e.begin(tx, a, &s, st.Opening); err != nil {
				return err
			}
			compare = *a.StartsAt
		}
		if err := tx.Create(&s).Error; err != nil {
			return err
		}
		a.Net += s.Net
		if a.CoveredTo == nil || a.CoveredTo.Before(s.To) {
			a.CoveredTo = &s.To
			if s.Closing != nil {
				a.Closing = s.Closing
			}
		}
		if err := k.of(tx.Model(&Account{})).Updates(map[string]any{"starts_at": a.StartsAt, "covered_to": a.CoveredTo, "opening": a.Opening, "opened": a.Opened, "net": a.Net,
			"closing": a.Closing, "problem": ""}).Error; err != nil {
			return err
		}
		if err := e.missing(tx, a, touched); err != nil {
			return err
		}
		if err := e.balance(tx, a, compare); err != nil {
			return err
		}
		if err := tx.Take(&s, "id = ?", s.ID).Error; err != nil { // with its difference
			return err
		}
		return e.judge(tx, k.Environment, touched)
	})
	if err != nil {
		return nil, err
	}
	log.Printf("Reconciliation: %s %s %s from %s to %s: %d of %d lines matched", k.Environment, k.Partner, k.Currency,
		s.From.Format(time.RFC3339), s.To.Format(time.RFC3339), s.Matched, s.Lines)
	e.finish(ctx)
	return &s, nil
}

// begin starts the account with its first statement, and finds out its opening
// balance from the first one that gives a balance.
func (e *Engine) begin(tx *gorm.DB, a *Account, s *Statement, opening *int64) error {
	if a.StartsAt == nil {
		a.StartsAt = &s.From
	}
	var before int64
	if err := a.Key.of(tx.Model(&Statement{})).Where("ends_at <= ?", s.From).Select("COALESCE(SUM(net), 0)").Scan(&before).Error; err != nil {
		return err
	}
	switch {
	case opening != nil:
		a.Opening = *opening - before
	case s.Closing != nil:
		a.Opening = *s.Closing - s.Net - before
	default:
		return nil
	}
	a.Opened = true
	return e.entry(tx, a.Key, s.ID.String()+":opening", a.Opening, false, groupPartner, groupOpening)
}

func signed(amount int64, out bool) int64 {
	if out {
		return -amount
	}
	return amount
}

// match finds the movement a line is about, books the line, and opens a break
// when something does not fit.
func (e *Engine) match(tx *gorm.DB, k Key, s *Statement, l *statement.Line, feesBilled bool) (ok bool, payment string, err error) {
	row := Line{ID: newID(), StatementID: s.ID, References: l.References, Out: l.Out, Amount: l.Amount, Fee: l.Fee, HasFee: l.HasFee, At: l.At.UTC(), Text: clip(l.Text, 500)}
	if row.References == nil {
		row.References = []string{}
	}
	if !feesBilled {
		if err := e.entry(tx, k, row.ID.String()+":fee", l.Fee, true, groupPartner, groupCost); err != nil {
			return false, "", err
		}
	}
	if l.Amount == 0 { // only a charge
		return true, "", tx.Create(&row).Error
	}
	m, err := find(tx, k, l.References)
	if err != nil {
		return false, "", err
	}
	b := Break{LineID: &row.ID, Out: l.Out, Theirs: l.Amount, OccurredAt: row.At}
	if len(l.References) > 0 {
		b.Reference = clip(l.References[0], 255)
	}
	from := groupSuspense
	lost := false
	if m != nil {
		if lost, err = writtenOff(tx, m); err != nil {
			return false, "", err
		}
	}
	switch {
	case m == nil:
		b.Kind, b.Summary = UnknownHere, "The statement has this, and we know nothing of it."
		if other, err := elsewhere(tx, k, l.References); err != nil {
			return false, "", err
		} else if other != nil {
			b.PaymentID = other.PaymentID
			b.Summary = fmt.Sprintf("The statement has this; we have it as a %s in %s by %s.", strings.ToLower(other.Kind), other.Currency, other.Partner)
		}
	case m.Failed:
		b.Kind, b.Summary = StatusMismatch, "The partner booked this; here it failed."
	case m.Out != l.Out:
		b.Kind, b.Summary = Duplicate, "The partner booked this the other way round, perhaps to take it back."
	case m.LineID != nil:
		b.Kind, b.Summary = Duplicate, "The partner booked this before already."
	case lost: // all or some of it came after all
		from = groupCost
	case m.Amount != l.Amount:
		b.Kind, b.Summary = AmountMismatch, "The partner booked another amount than we have."
		b.Ours, from = m.Amount, groupOf(m.Kind)
	default:
		from = groupOf(m.Kind)
	}
	if err := e.entry(tx, k, row.ID.String(), l.Amount, l.Out, groupPartner, from); err != nil {
		return false, "", err
	}
	if m != nil {
		b.MovementID, b.Movement, b.PaymentID = m.ID, m.Kind, m.PaymentID
		row.MovementID = m.ID
		// A line that is not the movement's own leaves it as it was.
		if b.Kind == "" || b.Kind == AmountMismatch {
			state := Matched
			if b.Kind != "" {
				state = Broken
			}
			if err := tx.Model(&Movement{}).Where("id = ?", m.ID).Updates(map[string]any{"state": state, "line_id": row.ID}).Error; err != nil {
				return false, "", err
			}
			if err := e.arrived(tx, k, m.ID); err != nil {
				return false, "", err
			}
		}
	}
	if err := tx.Create(&row).Error; err != nil {
		return false, "", err
	}
	if b.Kind == "" {
		return true, m.PaymentID, nil
	}
	return false, b.PaymentID, e.open(tx, k, &s.ID, &b)
}

// writtenOff: the movement was missing, and it was booked as a cost.
func writtenOff(tx *gorm.DB, m *Movement) (bool, error) {
	var n int64
	err := tx.Model(&Break{}).Where("movement_id = ? AND kind = ? AND resolution = ?", m.ID, MissingAtPartner, Cost).Count(&n).Error
	return n > 0, err
}

// find prefers a movement that still waits: a payment and its return may share a reference.
func find(tx *gorm.DB, k Key, refs []string) (*Movement, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var all []Movement
	err := tx.Where("id IN (?)", tx.Model(&Reference{}).Select("movement_id").Where("environment = ? AND partner = ? AND reference IN ?", k.Environment, k.Partner, refs)).
		Where("currency = ?", k.Currency).Order("id").Find(&all).Error
	if err != nil || len(all) == 0 {
		return nil, err
	}
	for i := range all {
		if all[i].LineID == nil && !all[i].Failed {
			return &all[i], nil
		}
	}
	return &all[0], nil
}

// elsewhere looks for the reference in our other accounts, to help who looks into it.
func elsewhere(tx *gorm.DB, k Key, refs []string) (*Movement, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var all []Movement
	err := tx.Where("id IN (?)", tx.Model(&Reference{}).Select("movement_id").Where("environment = ? AND reference IN ?", k.Environment, refs)).Limit(1).Find(&all).Error
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return &all[0], nil
}

// missing opens a break for every movement that should be on the statements by
// now. Those that moved before the first one are not looked for.
func (e *Engine) missing(tx *gorm.DB, a *Account, touched map[string]bool) error {
	before := a.CoveredTo.Add(-time.Duration(a.LateAfterHours) * time.Hour)
	var late []Movement
	if err := a.Key.of(tx).Where("state = ? AND NOT failed AND at >= ? AND at < ?", Waiting, *a.StartsAt, before).Order("at").Find(&late).Error; err != nil {
		return err
	}
	for _, m := range late {
		var ref Reference
		if err := tx.Where("environment = ? AND partner = ? AND movement_id = ?", m.Environment, m.Partner, m.ID).Order("LENGTH(reference) DESC").Limit(1).Find(&ref).Error; err != nil {
			return err
		}
		if err := e.open(tx, a.Key, nil, &Break{Kind: MissingAtPartner, MovementID: m.ID, Movement: m.Kind, PaymentID: m.PaymentID, Reference: ref.Reference, Out: m.Out, Ours: m.Amount,
			OccurredAt: m.At, Summary: "We have this, and it is on no statement of the partner."}); err != nil {
			return err
		}
		if err := tx.Model(&Movement{}).Where("id = ?", m.ID).Update("state", Broken).Error; err != nil {
			return err
		}
		touched[m.PaymentID] = true
	}
	return nil
}

// arrived closes the break of a movement that was missing so far.
func (e *Engine) arrived(tx *gorm.DB, k Key, movement string) error {
	var open []Break
	if err := tx.Where("movement_id = ? AND kind = ? AND status <> ?", movement, MissingAtPartner, StatusResolved).Find(&open).Error; err != nil {
		return err
	}
	for i := range open {
		if err := e.close(tx, &open[i], Arrived, "", "It is on a later statement."); err != nil {
			return err
		}
	}
	return nil
}

// balance compares the closing balances from a day on with our book: the first
// opening balance and every line since. A statement that was missing makes
// later ones right again.
func (e *Engine) balance(tx *gorm.DB, a *Account, from time.Time) error {
	var before int64
	if err := a.Key.of(tx.Model(&Statement{})).Where("ends_at <= ?", from).Select("COALESCE(SUM(net), 0)").Scan(&before).Error; err != nil {
		return err
	}
	book := a.Opening + before
	// A difference somebody accepted stays; only another one is new.
	var accepted []int64
	if err := tx.Model(&Break{}).Joins("JOIN recon_statements s ON s.id = recon_breaks.statement_id").
		Where("s.environment = ? AND s.partner = ? AND s.currency = ? AND s.ends_at <= ?", a.Environment, a.Partner, a.Currency, from).
		Where("recon_breaks.kind = ? AND recon_breaks.resolution = ?", Balance, Accept).Order("s.ends_at DESC").Limit(1).Pluck("s.difference", &accepted).Error; err != nil {
		return err
	}
	usual := int64(0)
	if len(accepted) > 0 {
		usual = accepted[0]
	}
	var list []Statement
	if err := a.Key.of(tx).Where("starts_at >= ?", from).Order("starts_at").Find(&list).Error; err != nil {
		return err
	}
	for _, s := range list {
		book += s.Net
		if s.Closing == nil {
			continue
		}
		diff := *s.Closing - book
		if err := tx.Model(&Statement{}).Where("id = ?", s.ID).Update("difference", diff).Error; err != nil {
			return err
		}
		var b Break
		if err := tx.Where("statement_id = ? AND kind = ? AND resolution <> ?", s.ID, Balance, Arrived).Limit(1).Find(&b).Error; err != nil {
			return err
		}
		switch known := b.ID != uuid.Nil; {
		case known && b.Status == StatusResolved:
			usual = diff
		case diff == usual && known:
			if err := e.close(tx, &b, Arrived, "", "The balances add up now."); err != nil {
				return err
			}
		case diff != usual && known:
			if err := tx.Model(&b).Updates(map[string]any{"ours": book, "theirs": *s.Closing}).Error; err != nil {
				return err
			}
		case diff != usual:
			if err := e.open(tx, a.Key, &s.ID, &Break{Kind: Balance, Ours: book, Theirs: *s.Closing, OccurredAt: s.To,
				Summary: "The closing balance is not the last one plus what is listed. A statement may be missing."}); err != nil {
				return err
			}
		}
	}
	return nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

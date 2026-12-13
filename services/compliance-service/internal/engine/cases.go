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
	"gorm.io/gorm/clause"
)

// Events of a case.
const (
	EventOpened   = "OPENED"
	EventViewed   = "VIEWED"
	EventAssigned = "ASSIGNED"
	EventNote     = "NOTE"
	EventProposed = "PROPOSED"
	EventDecided  = "DECIDED"
	EventApplied  = "APPLIED"
)

const minReason, maxText = 5, 2000

func openCase(tx *gorm.DB, k *Case) error {
	if err := tx.Create(k).Error; err != nil {
		return err
	}
	return event(tx, k.ID, EventOpened, "", k.Summary, k.CreatedAt)
}

func event(tx *gorm.DB, id uuid.UUID, kind, actor, text string, at time.Time) error {
	return tx.Create(&CaseEvent{CaseID: id, Kind: kind, ActorID: actor, Text: text, At: at}).Error
}

// CheckMerchant screens a merchant and the person who stands for it, unless
// that was done with these lists already. It is clear when no case about it is
// open or was decided against it.
func (e *Engine) CheckMerchant(ctx context.Context, m *Merchant) (bool, *uuid.UUID, error) {
	b := e.book.Load()
	if b == nil {
		return false, nil, errors.New("the lists are not loaded yet")
	}
	people := []Person{{Name: m.LegalName}}
	if m.DisplayName != "" && m.DisplayName != m.LegalName {
		people = append(people, Person{Name: m.DisplayName})
	}
	if m.Representative.Name != "" {
		people = append(people, m.Representative)
	}
	var who strings.Builder
	for _, p := range people {
		who.WriteString(e.identity(p) + " ")
	}
	hash := e.box.Hash(who.String())

	err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// One screening of a merchant at a time, so no case is opened twice.
		if tx.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "compliance-merchant-"+m.ID).Error; err != nil {
				return err
			}
		}
		var last MerchantCheck
		err := tx.First(&last, "merchant_id = ?", m.ID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if last.PersonHash == hash && last.Lists == b.key {
			return nil
		}
		for _, p := range people {
			matches, err := e.screen(tx, p, e.clearedAs(SubjectMerchant, Live, m.ID, p))
			if err != nil {
				return err
			}
			if len(matches) == 0 {
				continue
			}
			var known int64
			if err := tx.Model(&Case{}).Where("subject = ? AND merchant_id = ? AND person_hash = ? AND status <> ?", SubjectMerchant, m.ID, e.identity(p), StatusReleased).Count(&known).Error; err != nil {
				return err
			}
			if known > 0 {
				continue
			}
			k := &Case{ID: uuid.Must(uuid.NewV7()), Environment: Live, Kind: kindOf(matches), Subject: SubjectMerchant, MerchantID: m.ID,
				Country: m.Country, Status: StatusOpen, PersonHash: e.identity(p), CreatedAt: e.now(),
				Summary: "The name of the merchant or its representative is like " + listed(matches)}
			if k.Sealed, err = e.seal(ctx, m.Country, CaseFacts{Person: p, Matches: matches[:min(len(matches), maxMatches)]}); err != nil {
				return err
			}
			if err := openCase(tx, k); err != nil {
				return err
			}
			log.Printf("[ALERT] compliance: merchant %s: %s", m.ID, k.Summary)
		}
		return tx.Save(&MerchantCheck{MerchantID: m.ID, PersonHash: hash, Lists: b.key, At: e.now()}).Error
	})
	if err != nil {
		return false, nil, err
	}
	var against Case
	err = e.db.WithContext(ctx).Select("id").Where("subject = ? AND merchant_id = ? AND status <> ?", SubjectMerchant, m.ID, StatusReleased).Order("created_at DESC").First(&against).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return false, &against.ID, nil
}

// CheckMerchantID is CheckMerchant for one known by its id.
func (e *Engine) CheckMerchantID(ctx context.Context, id string) (bool, *uuid.UUID, error) {
	m, err := e.merchants.Get(ctx, id)
	if err != nil {
		return false, nil, fmt.Errorf("merchant: %w", err)
	}
	return e.CheckMerchant(ctx, m)
}

// CheckMerchants screens every merchant that was not since the lists changed.
func (e *Engine) CheckMerchants(ctx context.Context) {
	err := e.merchants.Each(ctx, func(m *Merchant) error {
		_, _, err := e.CheckMerchant(ctx, m)
		return err
	})
	if err != nil {
		log.Printf("[ERROR] compliance: merchants were not screened: %v", err)
	}
}

type CaseQuery struct {
	Environment string
	Status      string // "WAITING" = not decided yet
	AssigneeID  string
	Limit       int
	Offset      int
}

const Waiting = "WAITING"

func (e *Engine) Cases(ctx context.Context, q CaseQuery) ([]Case, int64, error) {
	if err := validEnvironment(q.Environment); err != nil {
		return nil, 0, err
	}
	find := e.db.WithContext(ctx).Model(&Case{}).Where("environment = ?", q.Environment)
	order := "created_at DESC, id"
	switch q.Status {
	case "":
	case Waiting:
		find, order = find.Where("status IN ?", []string{StatusOpen, StatusProposed}), "held DESC, created_at, id"
	default:
		find = find.Where("status = ?", q.Status)
	}
	if q.AssigneeID != "" {
		find = find.Where("assignee_id = ?", q.AssigneeID)
	}
	var total int64
	if err := find.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	var out []Case
	err := find.Omit("sealed").Order(order).Limit(q.Limit).Offset(max(q.Offset, 0)).Find(&out).Error
	return out, total, err
}

type CaseView struct {
	Case
	// NeedsSecond: releasing it takes two people.
	NeedsSecond bool
	Facts       CaseFacts
	Events      []CaseEvent
}

// Case returns everything about a case. Who looked at it is kept, as it has
// personal data.
func (e *Engine) Case(ctx context.Context, id uuid.UUID, actor string) (*CaseView, error) {
	var v CaseView
	if err := e.db.WithContext(ctx).First(&v.Case, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: case", ErrNotFound)
		}
		return nil, err
	}
	if err := e.open(ctx, v.Sealed, &v.Facts); err != nil {
		return nil, err
	}
	var err error
	if v.NeedsSecond, err = e.needsSecond(e.db.WithContext(ctx), &v.Case); err != nil {
		return nil, err
	}
	if err := e.db.WithContext(ctx).Where("case_id = ?", id).Order("id").Find(&v.Events).Error; err != nil {
		return nil, err
	}
	if last := len(v.Events) - 1; actor != "" && (last < 0 || v.Events[last].Kind != EventViewed || v.Events[last].ActorID != actor) {
		if err := event(e.db.WithContext(ctx), id, EventViewed, actor, "", e.now()); err != nil {
			return nil, err
		}
	}
	return &v, nil
}

func (e *Engine) Assign(ctx context.Context, id uuid.UUID, assignee, actor string) (*CaseView, error) {
	return e.change(ctx, id, actor, func(tx *gorm.DB, k *Case) error {
		if err := tx.Model(k).Update("assignee_id", assignee).Error; err != nil {
			return err
		}
		return event(tx, id, EventAssigned, actor, assignee, e.now())
	})
}

func (e *Engine) Note(ctx context.Context, id uuid.UUID, text, actor string) (*CaseView, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxText {
		return nil, fmt.Errorf("%w: a note is 1 to %d characters", ErrInvalid, maxText)
	}
	return e.change(ctx, id, actor, func(tx *gorm.DB, k *Case) error { return event(tx, id, EventNote, actor, text, e.now()) })
}

// change runs fn on a case that nobody else changes meanwhile.
func (e *Engine) change(ctx context.Context, id uuid.UUID, actor string, fn func(*gorm.DB, *Case) error) (*CaseView, error) {
	if actor == "" {
		return nil, fmt.Errorf("%w: who does it is required", ErrInvalid)
	}
	err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var k Case
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&k, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("%w: case", ErrNotFound)
			}
			return err
		}
		return fn(tx, &k)
	})
	if err != nil {
		return nil, err
	}
	return e.Case(ctx, id, "")
}

// needsSecond: releasing the case takes two people. So does everything about a
// merchant, and a LIVE payment from a country without a rule.
func (e *Engine) needsSecond(db *gorm.DB, k *Case) (bool, error) {
	if k.Subject == SubjectMerchant {
		return true, nil
	}
	rule, err := e.countryRule(db, k.Country)
	if err != nil {
		return true, err
	}
	if rule == nil || rule.Currency != k.Currency {
		return k.Environment == Live, nil
	}
	return k.Amount >= rule.SecondFrom, nil
}

// Decide closes a case. A release that takes two people first waits for the
// second; refusing never does.
func (e *Engine) Decide(ctx context.Context, id uuid.UUID, decision, reason, actor string) (*CaseView, error) {
	reason = strings.TrimSpace(reason)
	if !oneOf(decision, Release, Reject, Report) {
		return nil, fmt.Errorf("%w: the decision is RELEASE, REJECT or REPORT", ErrInvalid)
	}
	if len(reason) < minReason || len(reason) > maxText {
		return nil, fmt.Errorf("%w: give a reason of %d to %d characters", ErrInvalid, minReason, maxText)
	}
	return e.change(ctx, id, actor, func(tx *gorm.DB, k *Case) error {
		// A merchant refused by mistake can still be released.
		again := k.Subject == SubjectMerchant && decision == Release && oneOf(k.Status, StatusRejected, StatusReported)
		if !oneOf(k.Status, StatusOpen, StatusProposed) && !again {
			return ErrDecided
		}
		now := e.now()
		if decision == Release {
			second, err := e.needsSecond(tx, k)
			if err != nil {
				return err
			}
			if second && k.Status != StatusProposed {
				if err := tx.Model(k).Updates(map[string]any{"status": StatusProposed, "proposed": decision, "proposed_by": actor}).Error; err != nil {
					return err
				}
				return event(tx, id, EventProposed, actor, decision+": "+reason, now)
			}
			if second && k.ProposedBy == actor {
				return ErrSameOne
			}
		}
		status := map[string]string{Release: StatusReleased, Reject: StatusRejected, Report: StatusReported}[decision]
		to := map[string]any{"status": status, "closed_at": now, "applied_at": nil, "apply_error": ""}
		if k.Subject == SubjectPayment && !k.Held || k.Subject == SubjectMerchant && decision == Release {
			to["applied_at"] = now // nothing waits for it
		}
		if err := tx.Model(k).Updates(to).Error; err != nil {
			return err
		}
		if decision == Release {
			if err := e.clear(tx, k, now); err != nil {
				return err
			}
		}
		return event(tx, id, EventDecided, actor, decision+": "+reason, now)
	})
}

// clear remembers that the person is none of the listed ones, so the next
// payment is not held for the same reason (see clearedAs).
func (e *Engine) clear(tx *gorm.DB, k *Case, now time.Time) error {
	var facts CaseFacts
	if err := e.open(tx.Statement.Context, k.Sealed, &facts); err != nil {
		return err
	}
	who := e.clearedAs(k.Subject, k.Environment, k.MerchantID, facts.Person)
	if who == "" {
		return nil
	}
	for _, m := range e.book.Load().find(facts.Person) {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Clearance{PersonHash: who, ListCode: m.ListCode, EntryHash: m.Hash, CaseID: k.ID, At: now}).Error; err != nil {
			return err
		}
	}
	return nil
}

// Apply tells the other services what was decided, until they know.
func (e *Engine) Apply(ctx context.Context) {
	var due []Case
	err := e.db.WithContext(ctx).Omit("sealed").Where("applied_at IS NULL AND status IN ?", []string{StatusReleased, StatusRejected, StatusReported}).Order("closed_at").Limit(200).Find(&due).Error
	if err != nil {
		log.Printf("[ERROR] compliance decisions: %v", err)
		return
	}
	for i := range due {
		k := &due[i]
		if k.Subject == SubjectPayment {
			err = e.payments.Resolve(ctx, *k.PaymentID, k.Status == StatusReleased)
		} else {
			err = e.merchants.Suspend(ctx, k.MerchantID, "Compliance case "+k.ID.String())
		}
		if err != nil {
			log.Printf("[ERROR] compliance case %s is decided but not applied: %v", k.ID, err)
			_ = e.db.WithContext(ctx).Model(k).Update("apply_error", err.Error()).Error
			continue
		}
		now := e.now()
		err = e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(k).Updates(map[string]any{"applied_at": now, "apply_error": ""}).Error; err != nil {
				return err
			}
			return event(tx, k.ID, EventApplied, "", "", now)
		})
		if err != nil {
			log.Printf("[ERROR] compliance case %s: %v", k.ID, err)
		}
	}
}

// LearnOutcomes asks how the payments checked in the last days ended.
func (e *Engine) LearnOutcomes(ctx context.Context) {
	now := e.now()
	for after := uuid.Nil; ; {
		var ids []uuid.UUID
		err := e.db.WithContext(ctx).Model(&Check{}).
			Where("outcome = '' AND action <> ? AND payment_id > ? AND created_at > ? AND created_at < ?", Refuse, after, now.AddDate(0, 0, -outcomeDays), now.Add(-time.Minute)).
			Order("payment_id").Limit(500).Pluck("payment_id", &ids).Error
		if err != nil {
			log.Printf("[ERROR] compliance outcomes: %v", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		states, err := e.payments.Statuses(ctx, ids)
		if err != nil {
			log.Printf("[ERROR] compliance outcomes: %v", err)
			return
		}
		byState := map[string][]uuid.UUID{}
		for id, s := range states {
			if s == outcomePaid || oneOf(s, notPaid...) {
				byState[s] = append(byState[s], id)
			}
		}
		for s, list := range byState {
			if err := e.db.WithContext(ctx).Model(&Check{}).Where("payment_id IN ?", list).Update("outcome", s).Error; err != nil {
				log.Printf("[ERROR] compliance outcomes: %v", err)
				return
			}
		}
		after = ids[len(ids)-1]
	}
}

const (
	outcomePaid = "SUCCEEDED"
	outcomeDays = 30
)

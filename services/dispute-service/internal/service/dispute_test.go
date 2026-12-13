package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/dispute-service/internal/domain"
)

type mockDisputeRepo struct {
	disputes map[uuid.UUID]domain.Dispute
	evidence []*domain.Evidence
}

func (m *mockDisputeRepo) CreateDispute(d *domain.Dispute) error { m.disputes[d.ID] = *d; return nil }
func (m *mockDisputeRepo) GetDispute(id uuid.UUID) (*domain.Dispute, error) {
	d, ok := m.disputes[id]
	if !ok {
		return nil, domain.ErrDisputeNotFound
	}
	return &d, nil
}
func (m *mockDisputeRepo) ListDisputes(uuid.UUID, string, int, int) ([]*domain.Dispute, int64, error) {
	return nil, 0, nil
}
func (m *mockDisputeRepo) TransitionStatus(id uuid.UUID, from []domain.DisputeStatus, to domain.DisputeStatus) (bool, error) {
	d, ok := m.disputes[id]
	for _, f := range from {
		if ok && d.Status == f {
			d.Status = to
			m.disputes[id] = d
			return true, nil
		}
	}
	return false, nil
}
func (m *mockDisputeRepo) UpdateMoney(d *domain.Dispute) error {
	s := m.disputes[d.ID]
	s.HoldAmount, s.HoldCurrency, s.FxRate, s.MoneyState = d.HoldAmount, d.HoldCurrency, d.FxRate, d.MoneyState
	m.disputes[d.ID] = s
	return nil
}
func (m *mockDisputeRepo) ListUnsettled(int) ([]*domain.Dispute, error) {
	var out []*domain.Dispute
	for _, d := range m.disputes {
		if d.MoneyState == domain.MoneyPending || d.MoneyState == domain.MoneyHolding || (d.MoneyState == domain.MoneyHeld && !d.Status.Open()) {
			out = append(out, &d)
		}
	}
	return out, nil
}
func (m *mockDisputeRepo) GetDisputesByStatus(s domain.DisputeStatus) ([]*domain.Dispute, error) {
	var out []*domain.Dispute
	for _, d := range m.disputes {
		if d.Status == s {
			out = append(out, &d)
		}
	}
	return out, nil
}
func (m *mockDisputeRepo) AddEvidence(e *domain.Evidence) error {
	m.evidence = append(m.evidence, e)
	return nil
}
func (m *mockDisputeRepo) ListEvidence(uuid.UUID) ([]*domain.Evidence, error) { return m.evidence, nil }

type mockLedger struct {
	err                       error
	holds, releases, reverses int
	last                      domain.Dispute
}

func (m *mockLedger) count(n *int, d *domain.Dispute) error {
	if m.err != nil {
		return m.err
	}
	*n++
	m.last = *d
	return nil
}
func (m *mockLedger) Hold(d *domain.Dispute) error    { return m.count(&m.holds, d) }
func (m *mockLedger) Release(d *domain.Dispute) error { return m.count(&m.releases, d) }
func (m *mockLedger) Reverse(d *domain.Dispute) error { return m.count(&m.reverses, d) }

type mockPayments struct {
	terms domain.Terms
	err   error
}

func (m *mockPayments) DisputeTerms(uuid.UUID, int64) (*domain.Terms, error) {
	t := m.terms
	return &t, m.err
}

type mockSchemes struct {
	days int
	err  error
}

func (m *mockSchemes) DisputeRules(*domain.Terms) (string, int, error) {
	return "mpesa_ke", m.days, m.err
}

type world struct {
	repo    *mockDisputeRepo
	ledger  *mockLedger
	pay     *mockPayments
	schemes *mockSchemes
	orch    *DisputeOrchestrator
	m       uuid.UUID
}

// newWorld has a KES payment of a merchant settled in ETB.
func newWorld() *world {
	w := &world{repo: &mockDisputeRepo{disputes: map[uuid.UUID]domain.Dispute{}}, ledger: &mockLedger{}, schemes: &mockSchemes{days: 10}, m: uuid.New()}
	w.pay = &mockPayments{terms: domain.Terms{MerchantID: w.m, Environment: "LIVE", Currency: "KES", HoldAmount: 4750, HoldCurrency: "ETB", FxRate: "1.05", Covered: true}}
	w.orch = NewDisputeOrchestrator(w.repo, w.ledger, w.pay, w.schemes)
	return w
}

func (w *world) open(t *testing.T) uuid.UUID {
	t.Helper()
	d, err := w.orch.HandleIncomingDispute(w.m, uuid.New(), "LIVE", 5000, "KES", domain.DisputeReasonFraud)
	if err != nil {
		t.Fatal(err)
	}
	return d.ID
}

func (w *world) check(t *testing.T, id uuid.UUID, status domain.DisputeStatus, money domain.MoneyState, holds, releases, reverses int) {
	t.Helper()
	d := w.repo.disputes[id]
	if d.Status != status || d.MoneyState != money || w.ledger.holds != holds || w.ledger.releases != releases || w.ledger.reverses != reverses {
		t.Fatalf("%s money %s; %d holds %d releases %d reverses", d.Status, d.MoneyState, w.ledger.holds, w.ledger.releases, w.ledger.reverses)
	}
}

func TestDispute_HoldsInSettlementCurrencyForTheSchemesWindow(t *testing.T) {
	w := newWorld()
	id := w.open(t)
	w.check(t, id, domain.DisputeStatusNeedsResponse, domain.MoneyHeld, 1, 0, 0)
	d := w.repo.disputes[id]
	if w.ledger.last.HoldAmount != 4750 || w.ledger.last.HoldCurrency != "ETB" || d.Amount != 5000 || d.Currency != "KES" || !d.CrossBorder() {
		t.Fatalf("held %+v", w.ledger.last)
	}
	if days := time.Until(d.DueBy).Hours() / 24; days < 9.9 || days > 10.1 || d.Scheme != "mpesa_ke" {
		t.Fatalf("due in %.1f days by %s", days, d.Scheme)
	}
	// Not in the catalog, or no answer: the default time, never a lost dispute.
	w.schemes.err = domain.ErrNoSchemeRules
	if d = w.repo.disputes[w.open(t)]; time.Until(d.DueBy) > defaultResponseDays*24*time.Hour+time.Hour || d.Scheme != "" {
		t.Fatalf("due %s by %q", d.DueBy, d.Scheme)
	}
}

func TestDispute_OneDecision(t *testing.T) {
	for _, c := range []struct {
		name               string
		decide             func(o *DisputeOrchestrator, id uuid.UUID) error
		status             domain.DisputeStatus
		releases, reverses int
	}{
		{"won", func(o *DisputeOrchestrator, id uuid.UUID) error { return o.ResolveDispute(id, true) }, domain.DisputeStatusWon, 1, 0},
		{"lost", func(o *DisputeOrchestrator, id uuid.UUID) error { return o.ResolveDispute(id, false) }, domain.DisputeStatusLost, 0, 1},
		{"accepted", func(o *DisputeOrchestrator, id uuid.UUID) error { return o.AcceptDispute(id) }, domain.DisputeStatusAccepted, 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			id := w.open(t)
			if err := c.decide(w.orch, id); err != nil {
				t.Fatal(err)
			}
			w.check(t, id, c.status, domain.MoneyClosed, 1, c.releases, c.reverses)
			for _, again := range []error{w.orch.AcceptDispute(id), w.orch.ResolveDispute(id, true), w.orch.ResolveDispute(id, false)} {
				if !errors.Is(again, domain.ErrInvalidState) {
					t.Fatalf("decided twice: %v", again)
				}
			}
			if _, err := w.orch.SubmitEvidence(id, "a", "k", "m"); !errors.Is(err, domain.ErrInvalidState) || len(w.repo.evidence) != 0 {
				t.Fatalf("evidence after the decision: %v", err)
			}
			w.orch.SettleMoney(10)
			w.check(t, id, c.status, domain.MoneyClosed, 1, c.releases, c.reverses)
		})
	}
}

// The merchant cannot cover the hold yet: other payouts keep their money, and
// the hold is taken once it can be, also after the decision.
func TestDispute_HoldWaitsForTheMoney(t *testing.T) {
	w := newWorld()
	w.pay.terms.Covered = false
	id := w.open(t)
	w.check(t, id, domain.DisputeStatusNeedsResponse, domain.MoneyPending, 0, 0, 0)
	w.orch.ResolveDispute(id, false)
	w.check(t, id, domain.DisputeStatusLost, domain.MoneyPending, 0, 0, 0)
	w.pay.terms.Covered, w.pay.terms.HoldAmount = true, 4800 // at the new rate
	w.orch.SettleMoney(10)
	w.check(t, id, domain.DisputeStatusLost, domain.MoneyClosed, 1, 0, 1)
	if w.ledger.last.HoldAmount != 4800 {
		t.Fatalf("held %d", w.ledger.last.HoldAmount)
	}
}

func TestDispute_WonBeforeAnythingWasHeld(t *testing.T) {
	w := newWorld()
	w.pay.terms.Covered = false
	id := w.open(t)
	w.orch.ResolveDispute(id, true)
	w.check(t, id, domain.DisputeStatusWon, domain.MoneyClosed, 0, 0, 0)
}

// A hold without an answer may be posted, so it is settled before it is released.
func TestDispute_LedgerDownIsFinishedLater(t *testing.T) {
	w := newWorld()
	w.ledger.err = errors.New("timeout")
	id := w.open(t)
	w.check(t, id, domain.DisputeStatusNeedsResponse, domain.MoneyHolding, 0, 0, 0)
	w.orch.ResolveDispute(id, true)
	w.check(t, id, domain.DisputeStatusWon, domain.MoneyHolding, 0, 0, 0)
	w.ledger.err = domain.ErrInsufficientFunds // it was not posted, so there is nothing to release
	w.orch.SettleMoney(10)
	w.ledger.err = nil
	w.orch.SettleMoney(10)
	w.check(t, id, domain.DisputeStatusWon, domain.MoneyClosed, 0, 0, 0)
}

func TestHandleIncomingDispute_Refusals(t *testing.T) {
	w := newWorld()
	for _, env := range []string{"", "TEST", "live"} {
		if _, err := w.orch.HandleIncomingDispute(w.m, uuid.New(), env, 100, "KES", domain.DisputeReasonFraud); !errors.Is(err, domain.ErrNotLive) {
			t.Errorf("environment %q: got %v", env, err)
		}
	}
	if _, err := w.orch.HandleIncomingDispute(uuid.New(), uuid.New(), "LIVE", 100, "KES", domain.DisputeReasonFraud); !errors.Is(err, domain.ErrNotDisputable) {
		t.Errorf("another merchant's payment: %v", err)
	}
	if _, err := w.orch.HandleIncomingDispute(w.m, uuid.New(), "LIVE", 100, "ETB", domain.DisputeReasonFraud); !errors.Is(err, domain.ErrNotDisputable) {
		t.Errorf("another currency: %v", err)
	}
	w.pay.err = domain.ErrNotDisputable
	if _, err := w.orch.HandleIncomingDispute(w.m, uuid.New(), "LIVE", 100, "KES", domain.DisputeReasonFraud); !errors.Is(err, domain.ErrNotDisputable) {
		t.Errorf("got %v", err)
	}
	if len(w.repo.disputes) != 0 || w.ledger.holds != 0 {
		t.Fatal("a refused dispute leaves nothing behind")
	}
}

func TestExpireOverdueDisputes(t *testing.T) {
	w := newWorld()
	id, answered := w.open(t), w.open(t)
	w.orch.SubmitEvidence(answered, "proof.pdf", "k", "application/pdf")
	for _, x := range []uuid.UUID{id, answered} {
		d := w.repo.disputes[x]
		d.DueBy = time.Now().Add(-time.Hour)
		w.repo.disputes[x] = d
	}
	if n, err := w.orch.ExpireOverdueDisputes(context.Background()); err != nil || n != 1 {
		t.Fatalf("%d expired, %v", n, err)
	}
	w.check(t, id, domain.DisputeStatusLost, domain.MoneyClosed, 2, 0, 1)
	if s := w.repo.disputes[answered].Status; s != domain.DisputeStatusUnderReview {
		t.Fatalf("an answered dispute waits for the scheme's decision, got %s", s)
	}
}

// Disputes from before the money was tracked count as held when they are decided.
func TestDispute_LegacyHold(t *testing.T) {
	w := newWorld()
	d := domain.Dispute{ID: uuid.New(), MerchantID: w.m, PaymentID: uuid.New(), Amount: 100, Currency: "ETB", Status: domain.DisputeStatusUnderReview, MoneyState: domain.MoneyLegacy}
	w.repo.CreateDispute(&d)
	w.orch.SettleMoney(10)
	w.orch.ResolveDispute(d.ID, true)
	w.check(t, d.ID, domain.DisputeStatusWon, domain.MoneyClosed, 0, 1, 0)
	if w.ledger.last.HoldAmount != 100 || w.ledger.last.HoldCurrency != "ETB" {
		t.Fatalf("released %+v", w.ledger.last)
	}
}

func TestGenerateEvidenceUploadURL(t *testing.T) {
	if url, key, ttl := newWorld().orch.GenerateEvidenceUploadURL(uuid.New(), "delivery receipt.pdf", "application/pdf"); url == "" || key == "" || ttl != 900 {
		t.Fatalf("%q %q %d", url, key, ttl)
	}
}

package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"
)

type fakeRails struct {
	rails *domain.Rails
	err   error
	ok    []bool
}

func (f *fakeRails) ResolveRails(context.Context, *domain.Payout) (*domain.Rails, error) {
	return f.rails, f.err
}
func (f *fakeRails) RecordRailResult(_ context.Context, _, _ string, ok bool, _ time.Duration) {
	f.ok = append(f.ok, ok)
}

// railPayouts answers per rail and remembers who was called.
type railPayouts struct {
	mockProvider
	answers map[string]domain.PayoutResult
	err     error
	called  []string
}

func (p *railPayouts) InitiatePayout(_ context.Context, req domain.PayoutRequest) (domain.PayoutResult, error) {
	p.called = append(p.called, req.Rail)
	return p.answers[req.Rail], p.err
}

var bankKE = &domain.PayoutDestination{Method: domain.MethodBank, Country: "KE", ProviderCode: "bank_ke", Account: "0110123451", Bank: "KCB"}

func TestPayout_Failover(t *testing.T) {
	refused := domain.PayoutResult{Status: domain.ProviderStatusFailed, TryAnotherRail: true}
	pending := domain.PayoutResult{Status: domain.ProviderStatusPending}
	for name, c := range map[string]struct {
		first  domain.PayoutResult
		second domain.PayoutResult
		err    error
		calls  int
		status domain.PayoutState
		rail   string
	}{
		"refused: next rail":         {first: refused, second: pending, calls: 2, status: domain.StateProcessing, rail: "b"},
		"every rail refused":         {first: refused, second: refused, calls: 2, status: domain.StateReleased, rail: "b"},
		"accepted: stop":             {first: pending, calls: 1, status: domain.StateProcessing, rail: "a"},
		"other holder: stop":         {first: domain.PayoutResult{Status: domain.ProviderStatusFailed}, calls: 1, status: domain.StateReleased, rail: "a"},
		"no answer may have paid it": {first: domain.PayoutResult{Status: domain.ProviderStatusUnknown}, err: errors.New("timeout"), calls: 1, status: domain.StateUnknown, rail: "a"},
	} {
		repo, ledger := &mockPayoutRepo{payouts: map[uuid.UUID]*domain.Payout{}}, &mockLedger{}
		prov := &railPayouts{answers: map[string]domain.PayoutResult{"a": c.first, "b": c.second}, err: c.err}
		rails := &fakeRails{rails: &domain.Rails{Scheme: "bank_ke", Codes: []string{"a", "b"}}}
		svc := service.NewSettlementService(repo, ledger, &mockMerchant{dest: bankKE}, prov, "LIVE", service.WithRails(rails))
		p, err := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem")
		if err != nil {
			t.Fatal(err)
		}
		_ = svc.ProcessSettlement(context.Background(), p.ID)
		if len(prov.called) != c.calls || p.Status != c.status || p.Rail != c.rail || len(rails.ok) != c.calls {
			t.Errorf("%s: called %v, status %s, rail %q, reported %v", name, prov.called, p.Status, p.Rail, rails.ok)
		}
		if ledger.released != (c.status == domain.StateReleased) {
			t.Errorf("%s: released=%v", name, ledger.released)
		}
	}
}

func TestPayout_WithoutARail(t *testing.T) {
	down := errors.New("routing down")
	noRail := fmt.Errorf("%w: none", domain.ErrNoRail)
	refused := fmt.Errorf("%w: limit", domain.ErrRailRefused)
	for name, c := range map[string]struct {
		dest   *domain.PayoutDestination
		err    error
		called string
		status domain.PayoutState
	}{
		"mobile money, routing down":   {err: down, called: "mpesa", status: domain.StateProcessing},
		"mobile money, no rail":        {err: noRail, called: "mpesa", status: domain.StateProcessing},
		"mobile money, refused":        {err: refused, status: domain.StateReleased},
		"bank, no certified rail":      {dest: bankKE, err: noRail, status: domain.StateReleased},
		"bank, routing down: it waits": {dest: bankKE, err: down, status: domain.StateFundsReserved},
	} {
		repo := &mockPayoutRepo{payouts: map[uuid.UUID]*domain.Payout{}}
		prov := &railPayouts{answers: map[string]domain.PayoutResult{"mpesa": {Status: domain.ProviderStatusPending}, "r": {Status: domain.ProviderStatusPending}}}
		rails := &fakeRails{err: c.err}
		svc := service.NewSettlementService(repo, &mockLedger{}, &mockMerchant{dest: c.dest}, prov, "LIVE", service.WithRails(rails))
		p, err := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem")
		if err != nil {
			t.Fatal(err)
		}
		_ = svc.ProcessSettlement(context.Background(), p.ID)
		if fmt.Sprint(prov.called) != "["+c.called+"]" || p.Status != c.status {
			t.Errorf("%s: called %v, status %s", name, prov.called, p.Status)
		}
		if c.status == domain.StateFundsReserved { // the worker sends it once routing answers
			rails.err, rails.rails = nil, &domain.Rails{Scheme: "bank_ke", Codes: []string{"r"}}
			if err := svc.ResolvePayout(context.Background(), p.ID); err != nil || p.Status != domain.StateProcessing || p.Rail != "r" {
				t.Errorf("%s: later err=%v status=%s rail=%q", name, err, p.Status, p.Rail)
			}
		}
	}
}

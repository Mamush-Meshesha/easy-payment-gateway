package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

type railsRouting struct {
	rails   *domain.Rails
	err     error
	asked   domain.RailRequest
	results []domain.RailResult
}

func (r *railsRouting) ResolveCorridor(context.Context, domain.CorridorRequest) (*domain.Corridor, error) {
	return nil, errors.New("not used")
}
func (r *railsRouting) PayerOptions(context.Context, domain.PayerOptionsRequest) ([]domain.PayerOption, error) {
	return nil, errors.New("not used")
}
func (r *railsRouting) ResolveRails(_ context.Context, req domain.RailRequest) (*domain.Rails, error) {
	r.asked = req
	return r.rails, r.err
}
func (r *railsRouting) RecordRailResult(_ context.Context, res domain.RailResult) {
	r.results = append(r.results, res)
}

// railProvider answers per provider and remembers who was called.
type railProvider struct {
	MockProvider
	answers map[uuid.UUID]domain.ProviderResult
	err     error
	called  []uuid.UUID
	scheme  string
}

func (p *railProvider) InitiatePayment(_ context.Context, _, providerID uuid.UUID, _ int64, _, _ string, _ domain.Payer, scheme string) (domain.ProviderResult, error) {
	p.called, p.scheme = append(p.called, providerID), scheme
	return p.answers[providerID], p.err
}

func payWith(t *testing.T, prov *railProvider, routing *railsRouting, change func(*domain.Payment)) (*domain.Payment, *domain.PublicPaymentResponse, error) {
	t.Helper()
	named := domain.ProviderIDForCode("telebirr")
	p := &domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Status: domain.StateCreated, Amount: 1000, Currency: "ETB",
		Environment: "LIVE", ProviderID: &named, PaymentMethod: "telebirr"}
	if change != nil {
		change(p)
	}
	o := NewPaymentOrchestrator(&MockPaymentRepo{payment: p}, &methodsMerchant{enabled: []string{"telebirr", "mpesa"}}, &MockCache{},
		&MockRiskClient{action: "ALLOW"}, prov, &MockLedger{}, &MockPricing{}, WithRouting(routing), cleared())
	res, err := o.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: p.ID, PaymentMethod: p.PaymentMethod})
	return p, res, err
}

func TestCollect_Failover(t *testing.T) {
	a, b := domain.ProviderIDForCode("rail_a"), domain.ProviderIDForCode("rail_b")
	refused := domain.ProviderResult{Status: "FAILED", TryAnotherRail: true}
	pending := domain.ProviderResult{Status: "PENDING", ExternalRef: "ref"}
	for name, c := range map[string]struct {
		first  domain.ProviderResult
		err    error
		calls  int
		status domain.PaymentState
		used   uuid.UUID
		ok     bool // the first rail's reported health
	}{
		"refused: next rail":           {first: refused, calls: 2, status: domain.StatePending, used: b},
		"pending: stop":                {first: pending, calls: 1, status: domain.StatePending, used: a, ok: true},
		"final failure: stop":          {first: domain.ProviderResult{Status: "FAILED"}, calls: 1, status: domain.StateFailed, used: a, ok: true},
		"no answer may have debited":   {err: errors.New("timeout"), calls: 1, status: domain.StateUnknown, used: a},
		"error with a refusal: unsure": {first: refused, err: errors.New("broken"), calls: 1, status: domain.StateUnknown, used: a},
	} {
		prov := &railProvider{answers: map[uuid.UUID]domain.ProviderResult{a: c.first, b: pending}, err: c.err}
		routing := &railsRouting{rails: &domain.Rails{Scheme: "telebirr_et", Codes: []string{"rail_a", "rail_b"}}}
		p, _, err := payWith(t, prov, routing, nil)
		if err != nil || len(prov.called) != c.calls || p.Status != c.status || *p.ProviderID != c.used {
			t.Errorf("%s: err=%v calls=%d status=%s provider=%s", name, err, len(prov.called), p.Status, p.ProviderID)
			continue
		}
		if prov.scheme != "telebirr_et" || p.PaymentMethod != "telebirr" {
			t.Errorf("%s: scheme %q method %q", name, prov.scheme, p.PaymentMethod)
		}
		if len(routing.results) != c.calls || routing.results[0].OK != c.ok || routing.results[0].Rail != "rail_a" {
			t.Errorf("%s: reported %+v", name, routing.results)
		}
	}
}

func TestCollect_EveryRailRefused(t *testing.T) {
	refused := domain.ProviderResult{Status: "FAILED", TryAnotherRail: true}
	prov := &railProvider{answers: map[uuid.UUID]domain.ProviderResult{
		domain.ProviderIDForCode("rail_a"): refused, domain.ProviderIDForCode("rail_b"): refused}}
	p, _, err := payWith(t, prov, &railsRouting{rails: &domain.Rails{Codes: []string{"rail_a", "rail_b"}}}, nil)
	if err != nil || len(prov.called) != 2 || p.Status != domain.StateFailed {
		t.Errorf("err=%v calls=%d status=%s", err, len(prov.called), p.Status)
	}
}

func TestCollectionRails_WithoutAnAnswer(t *testing.T) {
	named := domain.ProviderIDForCode("telebirr")
	down := errors.New("routing down")
	refusal := fmt.Errorf("%w: limit", domain.ErrRailRefused)
	crossBorder := func(p *domain.Payment) { p.CorridorID = "c1" }
	for name, c := range map[string]struct {
		err    error
		change func(*domain.Payment)
		sent   bool
	}{
		"domestic keeps its provider": {err: down, sent: true},
		"refused by routing":          {err: refusal},
		"LIVE cross-border stops":     {err: down, change: crossBorder},
		"TEST cross-border goes on":   {err: down, change: func(p *domain.Payment) { crossBorder(p); p.Environment = "TEST" }, sent: true},
	} {
		prov := &railProvider{answers: map[uuid.UUID]domain.ProviderResult{named: {Status: "PENDING", TryAnotherRail: true}}}
		p, _, err := payWith(t, prov, &railsRouting{err: c.err}, c.change)
		if sent := len(prov.called) == 1 && prov.called[0] == named; sent != c.sent || (err == nil) != c.sent {
			t.Errorf("%s: err=%v called=%v", name, err, prov.called)
		}
		if !c.sent && p.Status != domain.StateCreated {
			t.Errorf("%s: a refused payment must stay payable, is %s", name, p.Status)
		}
	}
}

// The payer may choose another method than the one the payment was created with.
func TestProcessPublicPayment_ChosenMethodPicksTheProvider(t *testing.T) {
	mpesa := domain.ProviderIDForCode("mpesa")
	named := domain.ProviderIDForCode("telebirr")
	p := &domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Status: domain.StateCreated, Amount: 1000, Currency: "ETB", ProviderID: &named, PaymentMethod: "TELEBIRR"}
	prov := &railProvider{answers: map[uuid.UUID]domain.ProviderResult{mpesa: {Status: "PENDING"}}}
	o := NewPaymentOrchestrator(&MockPaymentRepo{payment: p}, &methodsMerchant{enabled: []string{"telebirr", "mpesa"}}, &MockCache{},
		&MockRiskClient{action: "ALLOW"}, prov, &MockLedger{}, &MockPricing{}, cleared())
	if _, err := o.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: p.ID, PaymentMethod: "mpesa"}); err != nil {
		t.Fatal(err)
	}
	if len(prov.called) != 1 || prov.called[0] != mpesa {
		t.Errorf("called %v, want mpesa", prov.called)
	}
}

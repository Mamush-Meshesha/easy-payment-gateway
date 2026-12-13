package service

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"net/url"
	"payment-gateway/go-callbackauth"
	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
	"testing"
)

type mockProviderRepository struct {
	providers map[string]*domain.Provider
}

func (m *mockProviderRepository) CreateProvider(ctx context.Context, provider *domain.Provider) error {
	m.providers[provider.Code] = provider
	return nil
}

func (m *mockProviderRepository) GetProviderByID(ctx context.Context, id uuid.UUID) (*domain.Provider, error) {
	for _, p := range m.providers {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, domain.ErrProviderNotFound
}

func (m *mockProviderRepository) GetProviderByCode(ctx context.Context, code string) (*domain.Provider, error) {
	if p, ok := m.providers[code]; ok {
		return p, nil
	}
	return nil, domain.ErrProviderNotFound
}

func (m *mockProviderRepository) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	return nil, nil
}

func (m *mockProviderRepository) SetStatus(ctx context.Context, id uuid.UUID, c domain.StatusChange) (bool, error) {
	for _, p := range m.providers {
		if p.ID == id {
			if p.Status != c.From {
				return false, nil
			}
			p.Status, p.StatusReason, p.StatusChangedBy, p.StatusChangedAt = c.To, c.Reason, c.ActorID, &c.At
			return true, nil
		}
	}
	return false, nil
}

func TestCreateProvider_Success(t *testing.T) {
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	svc := NewProviderService(repo, nil)

	caps := []domain.ProviderCapability{
		{Operation: "PAYMENT", Currency: "ETB", SupportsRefund: true},
	}

	provider, err := svc.CreateProvider(context.Background(), "TELEBIRR", "Telebirr Gateway", caps)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if provider.Code != "TELEBIRR" {
		t.Errorf("expected code TELEBIRR, got %s", provider.Code)
	}
	if len(provider.Capabilities) != 1 {
		t.Errorf("expected 1 capability, got %d", len(provider.Capabilities))
	}
}

func TestCreateProvider_Duplicate(t *testing.T) {
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	svc := NewProviderService(repo, nil)

	_, _ = svc.CreateProvider(context.Background(), "TELEBIRR", "Telebirr Gateway", nil)
	_, err := svc.CreateProvider(context.Background(), "TELEBIRR", "Telebirr Gateway 2", nil)

	if err != domain.ErrProviderAlreadyExists {
		t.Fatalf("expected ErrProviderAlreadyExists, got %v", err)
	}
}

func TestSeedCatalog_StableIDsAndIdempotent(t *testing.T) {
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	if err := SeedCatalog(context.Background(), repo); err != nil {
		t.Fatal(err)
	}
	tb := repo.providers["telebirr"]
	if tb == nil || tb.ID != domain.ProviderIDForCode("telebirr") || tb.Country != "ET" {
		t.Fatalf("telebirr seeded as %+v", tb)
	}
	// The ID rule must match what payment-service derives.
	if tb.ID != uuid.NewSHA1(uuid.NameSpaceDNS, []byte("provider.telebirr")) {
		t.Fatal("provider ID rule changed: payment-service would no longer match")
	}

	n := len(repo.providers)
	tb.Name = "Edited by admin"
	if err := SeedCatalog(context.Background(), repo); err != nil {
		t.Fatal(err)
	}
	if len(repo.providers) != n || repo.providers["telebirr"].Name != "Edited by admin" {
		t.Fatal("re-seeding must not duplicate or overwrite rows")
	}
}

func TestProviderService_UnknownProviderNotFound(t *testing.T) {
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	svc := NewProviderService(repo, nil)
	// No hard-coded fallback: an unseeded code is unknown.
	if _, err := svc.GetProvider(context.Background(), "telebirr"); err != domain.ErrProviderNotFound {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderService_LiveRefusedWhenNotEnabled(t *testing.T) {
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	_ = SeedCatalog(context.Background(), repo)
	svc := NewProviderService(repo, nil)

	id := domain.ProviderIDForCode("telebirr").String()
	if r, err := svc.Collect(context.Background(), id, domain.CollectRequest{Ref: "p1", Amount: 1000, Currency: "ETB", Environment: "LIVE"}); r.Status != "FAILED" || !errors.Is(err, domain.ErrProviderNotEnabled) {
		t.Fatalf("LIVE: status=%s err=%v", r.Status, err)
	}
	if r, err := svc.Collect(context.Background(), id, domain.CollectRequest{Ref: "p1", Amount: 1000, Currency: "ETB", Environment: "TEST"}); r.Status != "SUCCESS" || err != nil {
		t.Fatalf("TEST: status=%s err=%v", r.Status, err)
	}
}

func TestProviderService_PauseStopsNewMoneyOnly(t *testing.T) {
	ctx := context.Background()
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	_ = SeedCatalog(ctx, repo)
	svc := NewProviderService(repo, nil)
	id := domain.ProviderIDForCode("telebirr").String()

	p, err := svc.SetStatus(ctx, "telebirr", domain.ProviderStatusInactive, "  Provider outage  ", "admin-1")
	if err != nil || p.Status != domain.ProviderStatusInactive || p.StatusReason != "Provider outage" || p.StatusChangedBy != "admin-1" || p.StatusChangedAt == nil {
		t.Fatalf("pause: %+v, %v", p, err)
	}
	if r, err := svc.Collect(ctx, id, domain.CollectRequest{Ref: "p1", Amount: 1000, Currency: "ETB", Environment: "TEST"}); r.Status != domain.StatusFailed || !errors.Is(err, domain.ErrProviderInactive) {
		t.Fatalf("collect on a paused provider = %v, %v", r.Status, err)
	}
	if _, err := svc.Payout(ctx, id, domain.PayoutRequest{Ref: "o1", Amount: 1000, Currency: "ETB", Environment: "TEST"}); !errors.Is(err, domain.ErrProviderInactive) {
		t.Fatalf("payout on a paused provider: %v", err)
	}
	// Money owed back and pending outcomes still go through.
	if _, err := svc.Refund(ctx, id, domain.RefundRequest{Ref: "r1", Amount: 1000, Currency: "ETB", Environment: "TEST"}); errors.Is(err, domain.ErrProviderInactive) {
		t.Fatalf("refund was blocked by the pause")
	}
	if _, err := svc.QueryStatus(ctx, id, domain.QueryRequest{Ref: "p1", Environment: "TEST"}); errors.Is(err, domain.ErrProviderInactive) {
		t.Fatalf("status query was blocked by the pause")
	}
}

func TestProviderService_SetStatusRules(t *testing.T) {
	ctx := context.Background()
	repo := &mockProviderRepository{providers: make(map[string]*domain.Provider)}
	_ = SeedCatalog(ctx, repo)
	svc := NewProviderService(repo, nil)

	cases := []struct {
		name, code, reason, actor string
		to                        domain.ProviderStatus
		want                      error
	}{
		{"already active", "telebirr", "Resume it", "admin-1", domain.ProviderStatusActive, domain.ErrStatusConflict},
		{"short reason", "telebirr", "no", "admin-1", domain.ProviderStatusInactive, domain.ErrInvalidInput},
		{"no actor", "telebirr", "Provider outage", "", domain.ProviderStatusInactive, domain.ErrInvalidInput},
		{"unknown status", "telebirr", "Provider outage", "admin-1", "DELETED", domain.ErrInvalidInput},
		{"unknown provider", "nope", "Provider outage", "admin-1", domain.ProviderStatusInactive, domain.ErrProviderNotFound},
	}
	for _, c := range cases {
		if _, err := svc.SetStatus(ctx, c.code, c.to, c.reason, c.actor); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestPayout_ChecksPayeeNameFirst(t *testing.T) {
	ctx := context.Background()
	repo := &mockProviderRepository{providers: map[string]*domain.Provider{
		"sandbox_ke": {ID: domain.ProviderIDForCode("sandbox_ke"), Code: "sandbox_ke", Status: domain.ProviderStatusActive},
	}}
	reg := integration.NewRegistry(nil).WithSandboxes([]integration.SandboxProvider{{Code: "sandbox_ke", Country: "KE", Currency: "KES"}})
	svc := NewProviderService(repo, reg)
	pay := func(phone, name, currency string) (domain.Result, error) {
		return svc.Payout(ctx, "sandbox_ke", domain.PayoutRequest{Ref: "o-" + phone, Amount: 100, Currency: currency, Environment: "TEST",
			Payee: domain.Party{Msisdn: phone, Country: "KE"}, PayeeName: name})
	}
	if r, err := pay("0712345671", "Abebe Bikila", "KES"); err != nil || r.Status != domain.StatusPending {
		t.Errorf("matching name: %+v err=%v", r, err)
	}
	if r, err := pay("0712345678", "Abebe Bikila", "KES"); !errors.Is(err, domain.ErrPayeeNameMismatch) || r.Status != domain.StatusFailed || r.TryAnotherRail {
		t.Errorf("other holder: %+v err=%v", r, err)
	}
	if r, err := pay("0712345678", "", "KES"); err != nil || r.Status != domain.StatusPending {
		t.Errorf("no name given: %+v err=%v", r, err)
	}
	if r, err := pay("0712345671", "Abebe Bikila", "UGX"); !errors.Is(err, domain.ErrNotSupported) || r.Status != domain.StatusFailed {
		t.Errorf("currency the provider does not serve: %+v err=%v", r, err)
	}
}

// A paused provider must still complete the payments it already took.
func TestVerifyCallback_PausedProvider(t *testing.T) {
	ctx := context.Background()
	id := domain.ProviderIDForCode("mpesa")
	repo := &mockProviderRepository{providers: map[string]*domain.Provider{"mpesa": {ID: id, Code: "mpesa", Status: domain.ProviderStatusInactive}}}
	token, _ := callbackauth.Token("k", "p1")
	req := domain.CallbackRequest{Body: []byte(`{"Body":{"stkCallback":{"ResultCode":1032}}}`), Query: url.Values{"payment_id": {"p1"}, "token": {token}}}

	live := NewProviderService(repo, integration.NewRegistry(map[string]domain.ProviderAdapter{
		"mpesa": integration.NewMPesaAdapter(integration.MPesaConfig{CallbackTokenSecret: "k"}),
	}))
	ev, ack, err := live.VerifyCallback(ctx, "mpesa", req)
	if err != nil || ev.Ref != "p1" || ev.Status != domain.StatusFailed || ev.ProviderID != id.String() || ack.Accepted == nil {
		t.Fatalf("%+v %+v err=%v", ev, ack, err)
	}
	if _, _, err := NewProviderService(repo, nil).VerifyCallback(ctx, "mpesa", req); !errors.Is(err, domain.ErrProviderNotEnabled) {
		t.Errorf("not enabled: err=%v", err)
	}
	if _, _, err := live.VerifyCallback(ctx, "nobody", req); !errors.Is(err, domain.ErrProviderNotFound) {
		t.Errorf("unknown provider: err=%v", err)
	}
}

// Without a rail, TEST goes to the sandbox hub; LIVE is refused.
func TestNoProvider_IsTestOnly(t *testing.T) {
	ctx := context.Background()
	repo := &mockProviderRepository{providers: map[string]*domain.Provider{
		integration.SandboxHub: {ID: domain.ProviderIDForCode(integration.SandboxHub), Code: integration.SandboxHub, Status: domain.ProviderStatusActive},
	}}
	svc := NewProviderService(repo, nil)
	req := domain.PayoutRequest{Ref: "o", Amount: 100, Currency: "KES", Environment: "TEST", Scheme: "bank_ke", Account: "0110123451", BankCode: "KCB",
		Payee: domain.Party{Country: "KE"}, PayeeName: "Duka Ltd"}
	if r, err := svc.Payout(ctx, "", req); err != nil || r.Status != domain.StatusPending {
		t.Errorf("TEST: %+v err=%v", r, err)
	}
	other := req
	other.Ref, other.Account = "o2", "0110123458"
	other.Currency = "XXX" // this rail cannot, another may
	if r, err := svc.Payout(ctx, "", other); err == nil || r.Status != domain.StatusFailed || !r.TryAnotherRail {
		t.Errorf("unsupported currency: %+v err=%v", r, err)
	}
	other.Currency = req.Currency
	if r, err := svc.Payout(ctx, "", other); !errors.Is(err, domain.ErrPayeeNameMismatch) || r.Status != domain.StatusFailed {
		t.Errorf("another holder: %+v err=%v", r, err)
	}
	for _, env := range []string{"LIVE", ""} {
		req.Environment = env
		if r, err := svc.Payout(ctx, "", req); err == nil || r.Status != domain.StatusFailed {
			t.Errorf("%q without a provider: %+v err=%v", env, r, err)
		}
	}
}

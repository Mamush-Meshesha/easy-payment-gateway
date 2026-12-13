package grpcserver

import (
	"context"
	"testing"
	"time"

	grpcauth "payment-gateway/go-grpc-auth"
	authpb "payment-gateway/go-grpc-auth/proto"
	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// readRepo implements only what the read server uses; other methods panic via the nil interface.
type readRepo struct {
	domain.PaymentRepository
	payments []*domain.Payment
	history  []domain.PaymentStateHistory
	legs     []domain.PaymentLeg
	lastQ    domain.PaymentQuery
}

func (r *readRepo) ListPayments(_ context.Context, q domain.PaymentQuery) ([]*domain.Payment, error) {
	r.lastQ = q
	if len(r.payments) > q.Limit {
		return r.payments[:q.Limit], nil
	}
	return r.payments, nil
}

func (r *readRepo) GetPaymentByID(_ context.Context, id uuid.UUID, _ string) (*domain.Payment, error) {
	for _, p := range r.payments {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, domain.ErrPaymentNotFound
}

func (r *readRepo) GetPaymentLegs(context.Context, uuid.UUID) ([]domain.PaymentLeg, error) {
	return r.legs, nil
}

func (r *readRepo) GetPaymentStateHistory(context.Context, uuid.UUID) ([]domain.PaymentStateHistory, error) {
	return r.history, nil
}

func (r *readRepo) GetPaymentStats(_ context.Context, m uuid.UUID, env string, from, to time.Time) (*domain.PaymentStats, error) {
	r.lastQ = domain.PaymentQuery{MerchantID: m, Environment: env, CreatedFrom: &from, CreatedTo: &to}
	return &domain.PaymentStats{
		Currencies: []domain.CurrencyStats{{Currency: "ETB", SucceededAmount: 125050, SucceededCount: 2}},
		Daily:      []domain.DailyVolume{{Date: from, Currency: "ETB", SucceededAmount: 125050, SucceededCount: 2, TotalCount: 3}},
		Methods:    []domain.MethodStats{{Method: "TELEBIRR", TotalCount: 3, SucceededCount: 2, FailedCount: 1}},
	}, nil
}

func (r *readRepo) GetRefundsPaginated(_ context.Context, m uuid.UUID, env string, _ *uuid.UUID, limit, offset int) ([]*domain.Refund, error) {
	r.lastQ = domain.PaymentQuery{MerchantID: m, Environment: env, Limit: limit}
	return nil, nil
}

func (r *readRepo) CountRefunds(context.Context, uuid.UUID, string, *uuid.UUID) (int64, error) {
	return 0, nil
}

func merchantCtx(merchantID uuid.UUID) context.Context {
	return grpcauth.InjectRequestContext(context.Background(), &authpb.RequestContext{
		AuthType: "USER", MerchantId: merchantID.String(), Roles: []string{"MERCHANT_OWNER"}, Environment: "TEST",
	})
}

func payments(merchantID uuid.UUID, n int) []*domain.Payment {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	out := make([]*domain.Payment, n)
	for i := range out {
		out[i] = &domain.Payment{ID: uuid.New(), MerchantID: merchantID, Amount: 100, Currency: "ETB", Status: "SUCCEEDED", CreatedAt: base.Add(-time.Duration(i) * time.Minute)}
	}
	return out
}

func TestGetPayments_PagesWithOpaqueCursor(t *testing.T) {
	m := uuid.New()
	repo := &readRepo{payments: payments(m, 3)}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)

	res, err := srv.GetPayments(merchantCtx(m), &pb.GetPaymentsRequest{MerchantId: m.String(), Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Payments) != 2 || !res.HasMore || res.NextCursor == "" {
		t.Fatalf("want 2 payments and a next cursor, got %d has_more=%v cursor=%q", len(res.Payments), res.HasMore, res.NextCursor)
	}
	if repo.lastQ.Limit != 3 {
		t.Fatalf("should ask the repository for one extra row, asked %d", repo.lastQ.Limit)
	}

	c, err := decodeCursor(res.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	last := repo.payments[1]
	if c.ID != last.ID || !c.CreatedAt.Equal(last.CreatedAt) {
		t.Fatalf("cursor should point at the last returned payment, got %+v", c)
	}

	repo.payments = repo.payments[2:]
	res, err = srv.GetPayments(merchantCtx(m), &pb.GetPaymentsRequest{MerchantId: m.String(), Limit: 2, AfterCursor: res.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if repo.lastQ.After == nil || repo.lastQ.After.ID != last.ID {
		t.Fatal("second page must continue after the cursor")
	}
	if res.HasMore || res.NextCursor != "" {
		t.Fatal("last page must not offer a next cursor")
	}
}

func TestGetPayments_PassesFiltersAndRejectsBadInput(t *testing.T) {
	m := uuid.New()
	repo := &readRepo{}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)

	_, err := srv.GetPayments(merchantCtx(m), &pb.GetPaymentsRequest{MerchantId: m.String(), Filter: &pb.PaymentFilter{
		Status: "succeeded", Currency: "etb", PaymentMethod: "telebirr", Reference: " order-42 ",
		FromCreatedAt: "2026-12-01T00:00:00Z", ToCreatedAt: "2026-12-11T00:00:00Z",
	}})
	if err != nil {
		t.Fatal(err)
	}
	q := repo.lastQ
	if q.Status != "SUCCEEDED" || q.Currency != "ETB" || q.PaymentMethod != "TELEBIRR" || q.Reference != "order-42" || q.Environment != "TEST" {
		t.Fatalf("filters not normalised: %+v", q)
	}
	if q.CreatedFrom == nil || q.CreatedTo == nil || !q.CreatedTo.After(*q.CreatedFrom) {
		t.Fatalf("date range not passed: %+v", q)
	}

	for name, req := range map[string]*pb.GetPaymentsRequest{
		"bad date":   {MerchantId: m.String(), Filter: &pb.PaymentFilter{FromCreatedAt: "yesterday"}},
		"bad cursor": {MerchantId: m.String(), AfterCursor: "not-a-cursor!"},
	} {
		if _, err := srv.GetPayments(merchantCtx(m), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: want InvalidArgument, got %v", name, err)
		}
	}
}

func TestGetPayment_IncludesCrossBorderFieldsAndLegs(t *testing.T) {
	m := uuid.New()
	p := payments(m, 1)[0]
	p.IsCrossBorder, p.SettlementCurrency, p.SettlementAmount, p.FxRate = true, "KES", 2460061, "2.4600"
	done := p.CreatedAt.Add(time.Second)
	repo := &readRepo{payments: []*domain.Payment{p}, legs: []domain.PaymentLeg{
		{Leg: "COLLECTION", Status: "SUCCEEDED", Amount: 100, Currency: "ETB", StartedAt: p.CreatedAt, CompletedAt: &done, CostAmount: 3, CostCurrency: "ETB"},
		{Leg: "FX", Status: "COMPLETED", Amount: 2460061, Currency: "KES", StartedAt: done, CompletedAt: &done, CostAmount: 2, CostCurrency: "ETB"},
		{Leg: "PAYOUT", Status: "PENDING", Amount: 2460061, Currency: "KES", StartedAt: done},
	}}
	res, err := NewPaymentReadGrpcServer(repo, nil, nil, nil).GetPayment(merchantCtx(m), &pb.GetPaymentRequest{PaymentId: p.ID.String(), MerchantId: m.String()})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Payment.IsCrossBorder || res.Payment.SettlementCurrency != "KES" || res.Payment.FxRate != "2.4600" {
		t.Fatalf("cross-border fields missing: %+v", res.Payment)
	}
	if len(res.Legs) != 3 || res.Legs[0].CompletedAt == "" || res.Legs[2].CompletedAt != "" {
		t.Fatalf("legs wrong: %+v", res.Legs)
	}
	if res.Legs[0].CostAmount != 0 || res.Legs[0].CostCurrency != "" || res.Legs[1].CostAmount != 2 {
		t.Fatalf("a merchant must see the FX spread but not what partners charge us: %+v", res.Legs)
	}
}

type invoiceRepo struct {
	domain.InvoiceRepository
	merchant    uuid.UUID
	environment string
}

func (r *invoiceRepo) ListInvoices(_ context.Context, merchantID uuid.UUID, environment string, _ int) ([]domain.Invoice, error) {
	r.merchant, r.environment = merchantID, environment
	return []domain.Invoice{{MerchantID: merchantID, Environment: environment, Period: "2026-11", Year: 2026, Sequence: 7,
		Buyer: domain.InvoiceParty{Name: "Shop", TaxID: "P051"}, Lines: []domain.InvoiceLine{{Currency: "KES", Payments: 2, Volume: 1000, Fee: 29, Tax: 5}}}}, nil
}

func TestListInvoices_OnlyTheCallersMerchantAndEnvironment(t *testing.T) {
	m := uuid.New()
	repo := &invoiceRepo{}
	srv := NewPaymentReadGrpcServer(nil, repo, nil, nil)
	res, err := srv.ListInvoices(merchantCtx(m), &pb.ListInvoicesRequest{MerchantId: m.String()})
	if err != nil {
		t.Fatal(err)
	}
	if repo.merchant != m || len(res.Invoices) != 1 || res.Invoices[0].Number != "TEST-2026-000007" || res.Invoices[0].Buyer.TaxId != "P051" || res.Invoices[0].Lines[0].Tax != 5 {
		t.Fatalf("invoice wrong: %+v (asked %+v)", res.Invoices, repo)
	}
	if _, err := srv.ListInvoices(merchantCtx(m), &pb.ListInvoicesRequest{MerchantId: uuid.NewString()}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("another merchant's invoices: %v", err)
	}
}

type quoteRepo struct {
	domain.QuoteRepository
	environment string
}

func (r *quoteRepo) ListQuotes(_ context.Context, merchantID uuid.UUID, environment string, _, _ int) ([]domain.Quote, int64, error) {
	r.environment = environment
	paid, later := uuid.New(), time.Now().Add(time.Hour)
	return []domain.Quote{{MerchantID: merchantID, ExpiresAt: later}, {PaymentID: &paid, ExpiresAt: later}, {ExpiresAt: time.Now().Add(-time.Hour)}}, 9, nil
}

type payers struct{}

func (payers) PayerCountries(context.Context, uuid.UUID, string) (string, []domain.PayerOption, error) {
	return "ETB", []domain.PayerOption{{Country: "KE", Currency: "KES", Corridor: "ke-et", Methods: []domain.PayerMethod{{Code: "mpesa_ke", Name: "M-Pesa"}, {Code: "X"}}}}, nil
}

func TestQuotesAndPayerCountries(t *testing.T) {
	m := uuid.New()
	repo := &quoteRepo{}
	srv := NewPaymentReadGrpcServer(nil, nil, repo, payers{})
	res, err := srv.ListQuotes(merchantCtx(m), &pb.ListQuotesRequest{MerchantId: m.String()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 9 || repo.environment != "TEST" || res.Quotes[0].Status != "OPEN" || res.Quotes[1].Status != "USED" || res.Quotes[1].PaymentId == "" || res.Quotes[2].Status != "EXPIRED" {
		t.Fatalf("%+v", res)
	}
	c, err := srv.ListPayerCountries(merchantCtx(m), &pb.ListPayerCountriesRequest{MerchantId: m.String()})
	if err != nil || c.Currency != "ETB" || !c.Countries[0].CrossBorder || c.Countries[0].Methods[1] != "X" {
		t.Fatalf("%+v %v", c, err)
	}
	other := uuid.NewString()
	if _, err := srv.ListQuotes(merchantCtx(m), &pb.ListQuotesRequest{MerchantId: other}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("another merchant's quotes: %v", err)
	}
	if _, err := srv.ListPayerCountries(merchantCtx(m), &pb.ListPayerCountriesRequest{MerchantId: other}); status.Code(err) != codes.PermissionDenied {
		t.Errorf("another merchant's countries: %v", err)
	}
}

func TestGetPaymentStatusHistory_ChecksOwnership(t *testing.T) {
	m := uuid.New()
	p := payments(m, 1)[0]
	repo := &readRepo{payments: []*domain.Payment{p}, history: []domain.PaymentStateHistory{
		{ToStatus: "PENDING", CreatedAt: p.CreatedAt}, {ToStatus: "SUCCEEDED", Reason: "provider confirmed", CreatedAt: p.CreatedAt.Add(time.Second)},
	}}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)

	res, err := srv.GetPaymentStatusHistory(merchantCtx(m), &pb.GetPaymentStatusHistoryRequest{PaymentId: p.ID.String(), MerchantId: m.String()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Entries[1].Status != "SUCCEEDED" || res.Entries[1].Reason != "provider confirmed" {
		t.Fatalf("history wrong: %+v", res.Entries)
	}

	other := uuid.New()
	_, err = srv.GetPaymentStatusHistory(merchantCtx(other), &pb.GetPaymentStatusHistoryRequest{PaymentId: p.ID.String(), MerchantId: other.String()})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("another merchant must not read the history, got %v", err)
	}
}

func TestGetPaymentStats_ValidatesRangeAndScopesEnvironment(t *testing.T) {
	m := uuid.New()
	repo := &readRepo{}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)

	res, err := srv.GetPaymentStats(merchantCtx(m), &pb.GetPaymentStatsRequest{MerchantId: m.String(), FromCreatedAt: "2026-12-03T00:00:00Z", ToCreatedAt: "2026-12-10T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if repo.lastQ.Environment != "TEST" {
		t.Fatalf("stats must use the caller's environment, got %q", repo.lastQ.Environment)
	}
	if len(res.Currencies) != 1 || res.Currencies[0].SucceededAmount != 125050 || res.Daily[0].Date != "2026-12-03" {
		t.Fatalf("unexpected stats: %+v", res)
	}

	for name, r := range map[string][2]string{
		"missing to":   {"2026-12-03T00:00:00Z", ""},
		"reversed":     {"2026-12-10T00:00:00Z", "2026-12-03T00:00:00Z"},
		"over a year":  {"2025-01-01T00:00:00Z", "2026-12-03T00:00:00Z"},
		"not RFC 3339": {"3 Dec", "2026-12-10T00:00:00Z"},
	} {
		_, err := srv.GetPaymentStats(merchantCtx(m), &pb.GetPaymentStatsRequest{MerchantId: m.String(), FromCreatedAt: r[0], ToCreatedAt: r[1]})
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: want InvalidArgument, got %v", name, err)
		}
	}
}

func TestGetRefunds_FailsClosedAndCapsPageSize(t *testing.T) {
	m := uuid.New()
	repo := &readRepo{}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)

	if _, err := srv.GetRefunds(merchantCtx(m), &pb.GetRefundsRequest{MerchantId: m.String(), Limit: 5000}); err != nil {
		t.Fatal(err)
	}
	if repo.lastQ.Environment != "TEST" || repo.lastQ.MerchantID != m || repo.lastQ.Limit != maxPageSize {
		t.Fatalf("want TEST, merchant and limit %d, got %+v", maxPageSize, repo.lastQ)
	}

	if _, err := srv.GetRefunds(merchantCtx(m), &pb.GetRefundsRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("empty merchant: want InvalidArgument, got %v", err)
	}
	noEnv := grpcauth.InjectRequestContext(context.Background(), &authpb.RequestContext{AuthType: "USER", MerchantId: m.String(), Roles: []string{"MERCHANT_OWNER"}})
	if _, err := srv.GetRefunds(noEnv, &pb.GetRefundsRequest{MerchantId: m.String()}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("missing environment: want InvalidArgument, got %v", err)
	}
}

func TestGetPaymentStats_PlatformWideOnlyForSuperAdmin(t *testing.T) {
	repo := &readRepo{}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)
	req := &pb.GetPaymentStatsRequest{FromCreatedAt: "2026-12-03T00:00:00Z", ToCreatedAt: "2026-12-10T00:00:00Z"}

	if _, err := srv.GetPaymentStats(merchantCtx(uuid.New()), req); err == nil {
		t.Fatal("a merchant user read platform-wide stats")
	}

	admin := grpcauth.InjectRequestContext(context.Background(), &authpb.RequestContext{AuthType: "USER", Roles: []string{"SUPER_ADMIN"}, Environment: "LIVE"})
	res, err := srv.GetPaymentStats(admin, req)
	if err != nil {
		t.Fatal(err)
	}
	if repo.lastQ.MerchantID != uuid.Nil || repo.lastQ.Environment != "LIVE" {
		t.Fatalf("want all merchants in LIVE, got merchant %s env %q", repo.lastQ.MerchantID, repo.lastQ.Environment)
	}
	if len(res.Methods) != 1 || res.Methods[0].Method != "TELEBIRR" || res.Methods[0].FailedCount != 1 {
		t.Fatalf("methods not passed through: %+v", res.Methods)
	}
}

type corridorRepo struct {
	domain.PaymentRepository
	env       string
	limit     int
	truncated bool
}

func (r *corridorRepo) GetCorridorPayments(_ context.Context, env string, from, to time.Time, limit int) ([]domain.CorridorPayment, bool, error) {
	r.env, r.limit = env, limit
	return []domain.CorridorPayment{{PaymentID: "p-1", CorridorID: "c-1", Amount: 3_000_000, Currency: "ETB", CostKnown: true, CostPPM: 28_330, CreatedAt: from}}, r.truncated, nil
}

func TestGetCorridorPayments_SuperAdminsOnlyInTheirEnvironment(t *testing.T) {
	repo := &corridorRepo{truncated: true}
	srv := NewPaymentReadGrpcServer(repo, nil, nil, nil)
	req := &pb.GetCorridorPaymentsRequest{FromCreatedAt: "2026-12-01T00:00:00Z", ToCreatedAt: "2026-12-11T00:00:00Z"}

	if _, err := srv.GetCorridorPayments(merchantCtx(uuid.New()), req); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("merchant: want PermissionDenied, got %v", err)
	}
	admin := grpcauth.InjectRequestContext(context.Background(), &authpb.RequestContext{AuthType: "USER", Roles: []string{"SUPER_ADMIN"}, Environment: "TEST"})
	res, err := srv.GetCorridorPayments(admin, req)
	if err != nil {
		t.Fatal(err)
	}
	if repo.env != "TEST" || repo.limit != maxCorridorPayments || !res.Truncated || len(res.Payments) != 1 || res.Payments[0].CostPpm != 28_330 {
		t.Errorf("env=%s limit=%d res=%+v", repo.env, repo.limit, res)
	}
	bad := &pb.GetCorridorPaymentsRequest{FromCreatedAt: "2026-12-11T00:00:00Z", ToCreatedAt: "2026-12-01T00:00:00Z"}
	if _, err := srv.GetCorridorPayments(admin, bad); status.Code(err) != codes.InvalidArgument {
		t.Errorf("reversed range: want InvalidArgument, got %v", err)
	}
}

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"payment-gateway/payment-service/internal/domain"
	handler "payment-gateway/payment-service/internal/handler/http"
	"payment-gateway/payment-service/internal/infrastructure/router"
	"payment-gateway/payment-service/internal/infrastructure/workers"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// fakeFX mimics fx-service: KES→ETB at 0.95 effective (1.00 base), one payment per lock.
type fakeFX struct {
	mu    sync.Mutex
	locks map[string]*domain.FXQuote
	bound map[string]uuid.UUID
	down  bool
}

func newFakeFX() *fakeFX {
	return &fakeFX{locks: map[string]*domain.FXQuote{}, bound: map[string]uuid.UUID{}}
}

func (f *fakeFX) LockRate(ctx context.Context, req domain.FXRequest) (*domain.FXQuote, error) {
	corridorID, src, tgt, amount := req.CorridorID, req.Source, req.Target, req.Amount
	if f.down || corridorID != "corridor-ke-et" { // like fx-service without a spread
		return nil, fmt.Errorf("%w: fx down", domain.ErrFXQuote)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if req.Receive > 0 { // whole units, like fx-service
		amount = (req.Receive*100/95/100 + 1) * 100
	}
	q := &domain.FXQuote{LockID: "fxlock_" + uuid.NewString(), SourceCurrency: src, TargetCurrency: tgt, Amount: amount,
		Rate: "0.95", ConvertedAmount: amount * 95 / 100, SpreadCost: amount * 5 / 100, ExpiresAt: time.Now().Add(15 * time.Minute)}
	for _, o := range req.Official {
		o.Rate = "1.1"
		q.OfficialRates = append(q.OfficialRates, o)
	}
	f.locks[q.LockID] = q
	return q, nil
}

func (f *fakeFX) ConsumeLock(ctx context.Context, lockID, corridorID, src, tgt string, amount int64, paymentID uuid.UUID) (*domain.FXQuote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.locks[lockID]
	if !ok || corridorID != "corridor-ke-et" || q.SourceCurrency != src || q.TargetCurrency != tgt || q.Amount != amount {
		return nil, fmt.Errorf("%w: lock not found or mismatch", domain.ErrFXQuote)
	}
	if owner, used := f.bound[lockID]; used && owner != paymentID {
		return nil, fmt.Errorf("%w: lock already used", domain.ErrFXQuote)
	}
	f.bound[lockID] = paymentID
	return q, nil
}

// fakeRouting mimics routing-service: one KE→ETB corridor collected by mpesa.
type fakeRouting struct {
	mu       sync.Mutex
	refuse   error
	official []domain.OfficialRate
	requests []domain.CorridorRequest
}

func (f *fakeRouting) ResolveCorridor(ctx context.Context, req domain.CorridorRequest) (*domain.Corridor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, req)
	if f.refuse != nil {
		return nil, f.refuse
	}
	return &domain.Corridor{OfficialRates: f.official, ID: "corridor-ke-et", CollectProvider: "mpesa", PayoutProvider: "telebirr",
		CollectTimeoutMin: 60, PayoutTimeoutMin: 60, PayoutRetries: 1, ReturnAfterMin: 120}, nil
}

func (f *fakeRouting) PayerOptions(ctx context.Context, req domain.PayerOptionsRequest) ([]domain.PayerOption, error) {
	if f.refuse != nil {
		return nil, f.refuse
	}
	return []domain.PayerOption{
		{Country: "ET", Name: "Ethiopia", Currency: "ETB", Methods: []domain.PayerMethod{{Code: "telebirr_et", Scheme: "telebirr_et", Name: "telebirr", Type: "MOBILE_MONEY", Rails: []string{"telebirr"}}}},
		{Country: "KE", Name: "Kenya", Currency: "KES", Corridor: "corridor-ke-et", Methods: []domain.PayerMethod{{Code: "mpesa_ke", Scheme: "mpesa_ke", Name: "M-Pesa", Type: "MOBILE_MONEY", Rails: []string{"mpesa"}}}},
	}, nil
}

// ResolveRails answers with the corridor's own provider, as for a scheme with one rail.
func (f *fakeRouting) ResolveRails(ctx context.Context, req domain.RailRequest) (*domain.Rails, error) {
	return &domain.Rails{Scheme: "mpesa_ke", Codes: []string{"mpesa"}}, nil
}

func (f *fakeRouting) RecordRailResult(ctx context.Context, r domain.RailResult) {}

type xbApp struct {
	db      *gorm.DB
	r       *gin.Engine
	prov    *mockProvider
	fx      *fakeFX
	route   *fakeRouting
	orch    domain.PaymentOrchestrator
	ledgr   *recordingLedger
	pricing mockPricing
	merch   *mockMerchant
	comply  *fakeCompliance
	risk    mockRisk
}

// newXBApp builds the payment API; crossBorder enables both fx and routing.
func newXBApp(t *testing.T, prov *mockProvider, crossBorder bool) *xbApp {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// SQLite locks a whole table for each writer, where PostgreSQL waits for the row.
	conn, _ := db.DB()
	conn.SetMaxOpenConns(1)
	db.AutoMigrate(&domain.Payment{}, &domain.PaymentStateHistory{}, &domain.IdempotencyKey{}, &domain.OutboxEvent{}, &domain.PaymentLeg{}, &domain.Quote{}, &domain.CheckoutSession{})
	a := &xbApp{db: db, prov: prov, fx: newFakeFX(), route: &fakeRouting{}, ledgr: &recordingLedger{}, merch: &mockMerchant{valid: true}, risk: mockRisk{action: "ALLOW"}}
	opts := []service.Option{service.WithQuotes(repository.NewQuoteRepository(db), time.Minute), service.WithCheckout(repository.NewCheckoutRepository(db), time.Hour)}
	a.comply = &fakeCompliance{answer: domain.ComplianceAnswer{Action: domain.ComplianceAllow}}
	opts = append(opts, service.WithCompliance(a.comply, time.Hour))
	if crossBorder {
		opts = append(opts, service.WithFX(a.fx), service.WithRouting(a.route))
	}
	a.orch = service.NewPaymentOrchestrator(repository.NewPaymentRepository(db), a.merch, nil,
		&a.risk, prov, a.ledgr, &a.pricing, opts...)
	a.r = router.SetupRouter(handler.NewPaymentHandler(a.orch, testCallbackVerifier(t)), handler.NewCheckoutHandler(a.orch, "https://pay.test"))
	return a
}

func (a *xbApp) create(t *testing.T, key string, extra map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]interface{}{
		"merchantReference": "ref", "amount": 100000, "currency": "KES", "paymentMethod": "MPESA",
		"providerId": uuid.NewString(), "payerPhone": "0712345671", "payerCountry": "KE", "settlementCurrency": "ETB",
	}
	for k, v := range extra {
		body[k] = v
	}
	b, _ := json.Marshal(body)
	return post(a.r, "/api/v1/payments", b, map[string]string{"X-API-Key": "valid-key", "Idempotency-Key": key})
}

func (a *xbApp) only(t *testing.T) (domain.Payment, map[string]domain.PaymentLeg) {
	t.Helper()
	var p domain.Payment
	if err := a.db.First(&p).Error; err != nil {
		t.Fatal(err)
	}
	var legs []domain.PaymentLeg
	a.db.Where("payment_id = ?", p.ID).Find(&legs)
	m := map[string]domain.PaymentLeg{}
	for _, l := range legs {
		m[l.Leg] = l
	}
	return p, m
}

func TestCrossBorder_RefusedWithoutFX(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, false)
	if w := a.create(t, "k1", nil); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	var n int64
	a.db.Model(&domain.Payment{}).Count(&n)
	if n != 0 {
		t.Fatal("no payment may be created when cross-border is unavailable")
	}
}

func TestCrossBorder_CollectedPaymentRecordsLegs(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS", externalRef: "ws_CO_1"}, true)
	w := a.create(t, "k1", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["settlementCurrency"] != "ETB" || resp["settlementAmount"] != float64(95000) || resp["fxRate"] != "0.95" {
		t.Errorf("response %v", resp)
	}

	p, legs := a.only(t)
	if !p.IsCrossBorder || p.SettlementAmount != 95000 || p.SettlementStatus != domain.SettlementPending || p.FxLockID == "" || p.FeeAmount == 0 {
		t.Errorf("payment %+v", p)
	}
	col, fx := legs[domain.LegCollection], legs[domain.LegFX]
	if col.Status != domain.LegCompleted || col.CompletedAt == nil || col.ExternalRef != "ws_CO_1" || col.Currency != "KES" {
		t.Errorf("collection leg %+v", col)
	}
	if fx.Status != domain.LegCompleted || fx.Amount != 95000 || fx.Currency != "ETB" || fx.CostAmount != 5000 || fx.ExternalRef != p.FxLockID {
		t.Errorf("fx leg %+v", fx)
	}

	// The merchant's webhook carries what it will be settled in.
	var events []domain.OutboxEvent
	a.db.Find(&events)
	if len(events) == 0 {
		t.Fatal("no webhook event")
	}
	var ev map[string]interface{}
	json.Unmarshal([]byte(events[len(events)-1].Payload), &ev)
	if ev["status"] != "SUCCEEDED" || ev["environment"] != p.Environment || ev["environment"] == "" || ev["settlementCurrency"] != "ETB" || ev["settlementAmount"] != float64(95000) || ev["fxRate"] != "0.95" {
		t.Errorf("webhook payload %v", ev)
	}
}

// A pending collection resolved later keeps the reference and cost recorded at initiation.
func TestCrossBorder_PendingThenResolvedKeepsLegData(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "PENDING", externalRef: "ws_CO_9", queryStatus: "SUCCESS"}, true)
	if w := a.create(t, "k1", nil); w.Code != http.StatusAccepted {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	p, legs := a.only(t)
	if legs[domain.LegCollection].Status != domain.LegPending || legs[domain.LegCollection].ExternalRef != "ws_CO_9" {
		t.Fatalf("pending collection leg %+v", legs[domain.LegCollection])
	}
	a.db.Model(&domain.Payment{}).Where("id = ?", p.ID).UpdateColumn("updated_at", time.Now().Add(-5*time.Minute))
	workers.NewStatusQueryWorker(a.db, a.orch).RunOnce(context.Background())

	p, legs = a.only(t)
	col := legs[domain.LegCollection]
	if p.Status != domain.StateSucceeded || col.Status != domain.LegCompleted || col.ExternalRef != "ws_CO_9" || col.CompletedAt == nil {
		t.Errorf("status=%s collection=%+v", p.Status, col)
	}
	if !col.CompletedAt.After(col.StartedAt) && !col.CompletedAt.Equal(col.StartedAt) {
		t.Errorf("completed before started: %+v", col)
	}
	// Without it no statement could be matched to the ledger.
	if len(a.ledgr.crossBorder) != 1 || a.ledgr.crossBorder[0].ProviderTxID != "ws_CO_9" {
		t.Errorf("ledger posting %+v", a.ledgr.crossBorder)
	}
}

func TestCrossBorder_ProviderFailureFailsLegs(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "FAILED"}, true)
	a.create(t, "k1", nil)
	p, legs := a.only(t)
	if p.Status != domain.StateFailed || p.SettlementStatus != domain.SettlementFailed ||
		legs[domain.LegCollection].Status != domain.LegFailed || legs[domain.LegFX].Status != domain.LegFailed {
		t.Errorf("status=%s settlement=%s legs=%+v", p.Status, p.SettlementStatus, legs)
	}
}

// A quote funds exactly one payment; a reused or unknown quote fails the payment
// before the provider is called.
func TestCrossBorder_QuoteFundsOnePayment(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	req, _ := http.NewRequest("GET", "/api/v1/fx/quote?sourceCurrency=KES&targetCurrency=ETB&amount=100000&payerCountry=KE", nil)
	req.Header.Set("X-API-Key", "valid-key")
	w := httptest.NewRecorder()
	a.r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("quote: %d %s", w.Code, w.Body.String())
	}
	var q domain.FXQuote
	json.Unmarshal(w.Body.Bytes(), &q)
	if q.LockID == "" || q.ConvertedAmount != 95000 {
		t.Fatalf("quote %+v", q)
	}

	if w := a.create(t, "k1", map[string]interface{}{"fxLockId": q.LockID}); w.Code != http.StatusOK {
		t.Fatalf("first payment: %d %s", w.Code, w.Body.String())
	}
	a.prov.lastPayer = domain.Payer{}
	if w := a.create(t, "k2", map[string]interface{}{"fxLockId": q.LockID}); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("second payment with the same quote: %d %s", w.Code, w.Body.String())
	}
	if a.prov.lastPayer.Msisdn != "" {
		t.Error("provider must not be called when the quote is refused")
	}
	if w := a.create(t, "k3", map[string]interface{}{"fxLockId": "fxlock_unknown"}); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown quote: %d", w.Code)
	}
}

func TestCrossBorder_FXDownFailsBeforeProvider(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.fx.down = true
	if w := a.create(t, "k1", nil); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d", w.Code)
	}
	if a.prov.lastPayer.Msisdn != "" {
		t.Error("provider must not be called without an FX rate")
	}
}

func TestDomesticPayment_HasNoLegs(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.create(t, "k1", map[string]interface{}{"settlementCurrency": "KES"}) // same currency: domestic
	p, legs := a.only(t)
	if p.IsCrossBorder || len(legs) != 0 {
		t.Errorf("domestic payment got cross-border data: %+v legs=%v", p, legs)
	}
}

// The corridor, not the request, decides who collects.
func TestCrossBorder_CorridorPicksCollectionProvider(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	w := a.create(t, "k1", map[string]interface{}{"paymentMethod": "", "providerId": nil})
	if w.Code != http.StatusOK {
		t.Fatalf("cross-border needs no providerId/paymentMethod: %d %s", w.Code, w.Body.String())
	}
	p, legs := a.only(t)
	if p.CorridorID != "corridor-ke-et" || p.PaymentMethod != "mpesa" || *p.ProviderID != domain.ProviderIDForCode("mpesa") {
		t.Errorf("payment %+v", p)
	}
	if a.prov.lastProvID != domain.ProviderIDForCode("mpesa") || legs[domain.LegCollection].ProviderCode != "mpesa" {
		t.Errorf("collected via %s, leg %+v", a.prov.lastProvID, legs[domain.LegCollection])
	}
	r := a.route.requests[0]
	if r.PaymentID != p.ID || r.PayerCountry != "KE" || r.SourceCurrency != "KES" || r.SettlementCurrency != "ETB" || r.Amount != 100000 || r.Environment != p.Environment || r.Environment == "" {
		t.Errorf("routing request %+v", r)
	}
}

type liveMerchant struct{ mockMerchant }

func (m *liveMerchant) ValidateApiKey(context.Context, string) (bool, uuid.UUID, string, error) {
	return true, mockMerchantID, "LIVE", nil
}

func (m *liveMerchant) GetMerchantProfile(_ context.Context, id uuid.UUID) (*domain.MerchantProfile, error) {
	return &domain.MerchantProfile{ID: id, Status: "ACTIVE", LiveEnabled: true, KycTier: 2}, nil
}

// Routing decides on the merchant's KYC tier, so a LIVE payment must carry it.
func TestCrossBorder_LiveSendsKycTier(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(a.db), &liveMerchant{mockMerchant{valid: true}}, nil,
		&mockRisk{action: "ALLOW"}, a.prov, a.ledgr, &mockPricing{}, service.WithFX(a.fx), service.WithRouting(a.route), cleared())
	a.r = router.SetupRouter(handler.NewPaymentHandler(orch, testCallbackVerifier(t)), nil)
	w := a.create(t, "k1", nil)
	if len(a.route.requests) != 1 {
		t.Fatalf("routing not asked: %d %s", w.Code, w.Body.String())
	}
	if r := a.route.requests[0]; r.Environment != "LIVE" || r.KycTier != 2 {
		t.Fatalf("environment=%s tier=%d, want LIVE and 2", r.Environment, r.KycTier)
	}
}

func TestCrossBorder_RefusedCorridorFailsBeforeFXAndProvider(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.route.refuse = fmt.Errorf("%w: merchant is not enabled for this corridor", domain.ErrNoCorridor)
	if w := a.create(t, "k1", nil); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	p, _ := a.only(t)
	if p.Status != domain.StateFailed || len(a.fx.locks) != 0 || a.prov.lastPayer.Msisdn != "" {
		t.Errorf("status=%s locks=%d provider called=%v", p.Status, len(a.fx.locks), a.prov.lastPayer.Msisdn != "")
	}
}

func TestCrossBorder_NeedsRoutingAndPayerCountry(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, false)
	a.orch = service.NewPaymentOrchestrator(repository.NewPaymentRepository(a.db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, a.prov, a.ledgr, &mockPricing{}, service.WithFX(a.fx), cleared()) // FX but no routing
	a.r = router.SetupRouter(handler.NewPaymentHandler(a.orch, testCallbackVerifier(t)), handler.NewCheckoutHandler(a.orch, "https://pay.test"))
	if w := a.create(t, "k1", nil); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("without routing: %d %s", w.Code, w.Body.String())
	}

	b := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	if w := b.create(t, "k1", map[string]interface{}{"payerCountry": ""}); w.Code != http.StatusBadRequest {
		t.Fatalf("without payerCountry: %d %s", w.Code, w.Body.String())
	}
	var n int64
	a.db.Model(&domain.Payment{}).Count(&n)
	var m int64
	b.db.Model(&domain.Payment{}).Count(&m)
	if n+m != 0 {
		t.Fatal("no payment may be created")
	}
}

// A collected cross-border payment is posted once, as one two-currency ledger
// transaction, never as a domestic entry in the collection currency.
func TestCrossBorder_LedgerPostsBothCurrencies(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	if w := a.create(t, "k1", nil); w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	p, _ := a.only(t)
	if a.ledgr.posts != 0 || len(a.ledgr.crossBorder) != 1 {
		t.Fatalf("domestic posts=%d cross-border posts=%d", a.ledgr.posts, len(a.ledgr.crossBorder))
	}
	got := a.ledgr.crossBorder[0]
	if got.PaymentID != p.ID || got.SourceCurrency != "KES" || got.SourceAmount != 100000 || got.PlatformFee != p.FeeAmount ||
		got.TargetCurrency != "ETB" || got.TargetAmount != 95000 || got.FxLockID != p.FxLockID || got.Environment != p.Environment {
		t.Errorf("posting %+v", got)
	}
}

// Ledger unavailable: the money was collected, so the payment waits in
// COMPLETION_PENDING for the recovery worker instead of failing or succeeding.
func TestCrossBorder_LedgerDownKeepsCompletionPending(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.ledgr.err = fmt.Errorf("ledger down")
	a.create(t, "k1", nil)
	p, _ := a.only(t)
	if p.Status != domain.StateCompletionPending {
		t.Fatalf("status %s", p.Status)
	}
	a.ledgr.err = nil
	if err := a.orch.RetryCompletion(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ = a.only(t); p.Status != domain.StateSucceeded || len(a.ledgr.crossBorder) != 1 {
		t.Fatalf("after retry: %s posts=%d", p.Status, len(a.ledgr.crossBorder))
	}
}

// Refunding a cross-border payment needs a two-currency posting that does not
// exist yet, so it is refused before the provider is called.
func TestCrossBorder_RefundRefused(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.create(t, "k1", nil)
	p, _ := a.only(t)
	w := post(a.r, "/api/v1/payments/"+p.ID.String()+"/refund", []byte(`{"amount":1000}`),
		map[string]string{"X-API-Key": "valid-key", "Idempotency-Key": "r1"})
	if w.Code != http.StatusUnprocessableEntity || a.prov.lastOrigRef != "" {
		t.Fatalf("got %d %s (provider refund ref %q)", w.Code, w.Body.String(), a.prov.lastOrigRef)
	}
}

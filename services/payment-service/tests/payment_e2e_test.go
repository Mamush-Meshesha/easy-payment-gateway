package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"payment-gateway/payment-service/internal/domain"
	handler "payment-gateway/payment-service/internal/handler/http"
	"payment-gateway/payment-service/internal/infrastructure/router"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Mock Clients
var mockMerchantID = uuid.New()

type mockMerchant struct {
	valid   bool
	env     string // "" = test
	country string
}

func (m *mockMerchant) ValidateApiKey(ctx context.Context, apiKey string) (bool, uuid.UUID, string, error) {
	if m.valid {
		if m.env != "" {
			return true, mockMerchantID, m.env, nil
		}
		return true, mockMerchantID, "test", nil
	}
	return false, uuid.Nil, "", nil
}

func (m *mockMerchant) GetMerchantConfig(ctx context.Context, merchantID uuid.UUID) (domain.MerchantConfig, error) {
	return domain.MerchantConfig{
		FeeRouting:            "MERCHANT",
		EnabledPaymentMethods: []string{"TELEBIRR", "CBE_BIRR", "VISA", "MPESA"},
	}, nil
}

func (m *mockMerchant) GetMerchantName(ctx context.Context, merchantID uuid.UUID) (string, error) {
	return "Mock Merchant", nil
}

func (m *mockMerchant) GetMerchantProfile(ctx context.Context, merchantID uuid.UUID) (*domain.MerchantProfile, error) {
	return &domain.MerchantProfile{
		ID:        merchantID,
		LegalName: "Mock Merchant",
		Status:    "ACTIVE",
		Country:   m.country,
		// Verified, as a LIVE merchant is.
		LiveEnabled: m.env == "LIVE", KycTier: 1,
	}, nil
}

type mockRisk struct {
	action string
	err    error
}

func (m *mockRisk) CheckRisk(ctx context.Context, req *domain.Payment) (string, string, bool, error) {
	if m.err != nil {
		return "", "", false, m.err
	}
	return m.action, "mock", false, nil
}

type mockProvider struct {
	refunds     int
	status      string
	redirectURL string
	externalRef string
	err         error
	lastPayer   domain.Payer
	lastProvID  uuid.UUID // provider the last payment was sent to
	lastOrigRef string    // original reference sent with the last refund
	queryStatus string    // answer to status queries
	queries     int
}

func (m *mockProvider) InitiatePayment(ctx context.Context, paymentID uuid.UUID, providerID uuid.UUID, amount int64, currency string, environment string, payer domain.Payer, scheme string) (domain.ProviderResult, error) {
	m.lastPayer, m.lastProvID = payer, providerID
	if m.err != nil {
		return domain.ProviderResult{Status: "UNKNOWN"}, m.err // provider unavailable: outcome unknown
	}
	return domain.ProviderResult{Status: m.status, ExternalRef: m.externalRef, RedirectURL: m.redirectURL}, nil
}

func (m *mockProvider) InitiateRefund(ctx context.Context, refundID uuid.UUID, providerID uuid.UUID, amount int64, currency string, originalRef string, environment string) (domain.ProviderResult, error) {
	m.lastOrigRef = originalRef
	m.refunds++
	if m.err != nil {
		return domain.ProviderResult{Status: "UNKNOWN"}, m.err
	}
	return domain.ProviderResult{Status: m.status}, nil
}

func (m *mockProvider) QueryRefundStatus(ctx context.Context, refundID, providerID uuid.UUID, externalRef, environment string) (domain.ProviderResult, error) {
	return domain.ProviderResult{Status: m.queryStatus, ExternalRef: externalRef}, nil
}

func (m *mockProvider) QueryPaymentStatus(ctx context.Context, paymentID, providerID uuid.UUID, externalRef, environment string) (domain.ProviderResult, error) {
	m.queries++
	if externalRef == "" {
		externalRef = "found-" + paymentID.String()
	}
	return domain.ProviderResult{Status: m.queryStatus, ExternalRef: externalRef}, nil
}

type mockLedger struct {
	status string
	err    error
}

func (m *mockLedger) RecordJournalEntry(_ context.Context, p domain.DomesticPosting) (string, error) {
	if m.err != nil {
		return "TIMEOUT", m.err
	}
	return m.status, nil
}

func (m *mockLedger) RecordRefundJournalEntry(ctx context.Context, merchantID uuid.UUID, refundID uuid.UUID, paymentID uuid.UUID, amount int64, currency string, environment string) (string, error) {
	if m.err != nil {
		return "TIMEOUT", m.err
	}
	return m.status, nil
}

func (m *mockLedger) HoldRefund(context.Context, *domain.Refund) error   { return m.err }
func (m *mockLedger) PayRefund(context.Context, *domain.Refund) error    { return m.err }
func (m *mockLedger) CancelRefund(context.Context, *domain.Refund) error { return m.err }
func (m *mockLedger) ShareRevenue(context.Context, *domain.Payment, []domain.PartnerShare) error {
	return nil
}
func (m *mockLedger) RecordReturnOwed(context.Context, uuid.UUID) error { return m.err }
func (m *mockLedger) RecordReturnPaid(context.Context, uuid.UUID) error { return m.err }

func (m *mockLedger) RecordCrossBorderEntry(ctx context.Context, p domain.CrossBorderPosting) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	return p.TargetAmount, nil
}

func (m *mockLedger) GetBalances(ctx context.Context, merchantID uuid.UUID, env string, currency string) ([]domain.AccountBalance, error) {
	return []domain.AccountBalance{
		{AccountGroup: "MERCHANT_PAYABLE", Currency: "ETB", BalanceMinorUnits: 100000},
	}, nil
}

func (m *mockLedger) GetTransactions(ctx context.Context, merchantID uuid.UUID, env string, currency string, limit int, afterCursor string) ([]domain.LedgerTransaction, string, bool, error) {
	return nil, "", false, nil
}

type mockPricing struct {
	err        error
	lastVolume int64 // rolling volume sent with the last request
	last       domain.FeeRequest
	tax        int64
	belowCost  bool
	costs      map[string]int64 // by leg; none = not configured
	asked      []domain.LegCost
	shareBps   int64
}

func (m *mockPricing) CalculateFee(_ context.Context, r domain.FeeRequest) (*domain.PricingResponse, error) {
	m.lastVolume, m.last = r.RollingVolume, r
	if m.err != nil {
		return nil, m.err
	}
	return &domain.PricingResponse{TotalFee: int64(float64(r.Amount)*0.029) + 30 + m.tax, Tax: m.tax, AllowBelowCost: m.belowCost}, nil
}

func (m *mockPricing) EstimateCosts(_ context.Context, legs []domain.LegCost) ([]*domain.LegCost, error) {
	m.asked = legs
	out := make([]*domain.LegCost, len(legs))
	for i, l := range legs {
		if amount, ok := m.costs[l.Leg]; ok {
			out[i] = &domain.LegCost{Leg: l.Leg, Partner: l.Partner, Currency: l.Currency, Amount: amount}
		}
	}
	return out, m.err
}

func (m *mockPricing) SplitRevenue(_ context.Context, _ string, fee int64) ([]domain.PartnerShare, error) {
	if m.shareBps == 0 {
		return nil, m.err
	}
	return []domain.PartnerShare{{Party: "LICENSEE", Amount: fee * m.shareBps / 10000}}, m.err
}

func setupTestApp(t *testing.T, risk *mockRisk, prov *mockProvider, ledg *mockLedger) (*gorm.DB, *gin.Engine) {
	dbName := "file:" + uuid.New().String() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}
	db.AutoMigrate(&domain.Payment{}, &domain.PaymentStateHistory{}, &domain.IdempotencyKey{}, &domain.OutboxEvent{})

	repo := repository.NewPaymentRepository(db)
	merch := &mockMerchant{valid: true}
	pricing := &mockPricing{}

	orchestrator := service.NewPaymentOrchestrator(repo, merch, nil, risk, prov, ledg, pricing, cleared())
	paymentHandler := handler.NewPaymentHandler(orchestrator, testCallbackVerifier(t))
	r := router.SetupRouter(paymentHandler, nil)

	return db, r
}

// buildOrchestrator wires an orchestrator over db with permissive mocks.
func buildOrchestrator(db *gorm.DB) domain.PaymentOrchestrator {
	return service.NewPaymentOrchestrator(repository.NewPaymentRepository(db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, &mockProvider{status: "PENDING"}, &mockLedger{status: "COMMITTED"}, &mockPricing{}, cleared())
}

func routerFor(h *handler.PaymentHandler) *gin.Engine {
	return router.SetupRouter(h, nil)
}

func TestPayment_SuccessFlow(t *testing.T) {
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "SUCCESS"},
		&mockLedger{status: "COMMITTED"},
	)

	reqBody := map[string]interface{}{
		"merchantReference": "ref-123",
		"amount":            1000,
		"currency":          "ETB",
		"paymentMethod":     "TELEBIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", "idem-123")
	req.Header.Set("X-API-Key", "valid-key")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d. Body: %s", w.Code, w.Body.String())
	}

	var p domain.Payment
	db.First(&p)
	if p.Status != domain.StateSucceeded {
		t.Errorf("Expected SUCCEEDED state, got %s", p.Status)
	}

	var outbox domain.OutboxEvent
	db.First(&outbox)
	if outbox.EventType != "PaymentStatusChanged" {
		t.Errorf("Expected outbox event, got %s", outbox.EventType)
	}
}

func TestPayment_Idempotency(t *testing.T) {
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "SUCCESS"},
		&mockLedger{status: "COMMITTED"},
	)

	reqBody := map[string]interface{}{
		"merchantReference": "ref-123",
		"amount":            1000,
		"currency":          "ETB",
		"paymentMethod":     "TELEBIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	// First Request
	req1, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req1.Header.Set("Idempotency-Key", "idem-123")
	req1.Header.Set("X-API-Key", "valid-key")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("First request failed: %d", w1.Code)
	}

	var p1 domain.Payment
	db.First(&p1)

	// Second Request with SAME Idempotency Key
	req2, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req2.Header.Set("Idempotency-Key", "idem-123")
	req2.Header.Set("X-API-Key", "valid-key")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Fatalf("Second request failed: %d", w2.Code)
	}

	// Verify only 1 payment exists
	var count int64
	db.Model(&domain.Payment{}).Count(&count)
	if count != 1 {
		t.Errorf("Idempotency failed: expected 1 payment, found %d", count)
	}
}

func TestPayment_ProviderTimeout_Is_Unknown(t *testing.T) {
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "", err: errors.New("timeout")}, // Provider times out
		&mockLedger{status: "COMMITTED"},
	)

	reqBody := map[string]interface{}{
		"merchantReference": "ref-123",
		"amount":            1000,
		"currency":          "ETB",
		"paymentMethod":     "TELEBIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", "idem-timeout")
	req.Header.Set("X-API-Key", "valid-key")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// An UNKNOWN state returns 202 Accepted because the status isn't terminal
	if w.Code != http.StatusAccepted {
		t.Errorf("Expected 202 Accepted for UNKNOWN, got %d", w.Code)
	}

	var p domain.Payment
	db.First(&p)
	if p.Status != domain.StateUnknown {
		t.Errorf("Expected UNKNOWN state, got %s", p.Status)
	}
}

// The provider took the money, so a ledger timeout must leave the payment
// retryable (COMPLETION_PENDING), not UNKNOWN where no worker would pick it up.
func TestPayment_LedgerTimeout_StaysCompletionPending(t *testing.T) {
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "SUCCESS"},
		&mockLedger{status: "", err: errors.New("ledger timeout")}, // Ledger times out
	)

	reqBody := map[string]interface{}{
		"merchantReference": "ref-123",
		"amount":            1000,
		"currency":          "ETB",
		"paymentMethod":     "TELEBIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", "idem-ledger")
	req.Header.Set("X-API-Key", "valid-key")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("Expected 202 Accepted, got %d", w.Code)
	}

	var p domain.Payment
	db.First(&p)
	if p.Status != domain.StateCompletionPending {
		t.Errorf("Expected COMPLETION_PENDING after ledger timeout, got %s", p.Status)
	}
}

func TestCallbacks_Health(t *testing.T) {
	_, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "SUCCESS"},
		&mockLedger{status: "COMMITTED"},
	)

	req, _ := http.NewRequest("GET", "/api/v1/payments/callbacks/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 OK for callback health, got %d", w.Code)
	}
}

func TestCallbacks_Telebirr_Success(t *testing.T) {
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING"},
		&mockLedger{status: "COMMITTED"},
	)

	// 1. Create a payment that transitions to PENDING
	reqBody := map[string]interface{}{
		"merchantReference": "ref-telebirr-cb",
		"amount":            2500,
		"currency":          "ETB",
		"paymentMethod":     "TELEBIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", "idem-telebirr-cb")
	req.Header.Set("X-API-Key", "valid-key")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted && w.Code != http.StatusOK {
		t.Fatalf("Expected 202 Accepted or 200 OK for initial payment, got %d", w.Code)
	}

	var createResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &createResp)
	paymentIDStr, _ := createResp["id"].(string)
	if paymentIDStr == "" {
		paymentIDStr, _ = createResp["paymentId"].(string)
	}

	// 2. Deliver the verified callback
	cbBytes := testCallback{Ref: paymentIDStr, Status: "SUCCESS", Amount: "25.00"}.json()

	cbReq, _ := http.NewRequest("POST", "/api/v1/payments/callbacks/telebirr", bytes.NewBuffer(cbBytes))
	cbReq.Header.Set("Content-Type", "application/json")

	cbW := httptest.NewRecorder()
	r.ServeHTTP(cbW, cbReq)

	if cbW.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for telebirr callback, got %d: %s", cbW.Code, cbW.Body.String())
	}

	// 3. Verify DB state is SUCCEEDED
	var p domain.Payment
	db.Where("id = ?", paymentIDStr).First(&p)
	if p.Status != domain.StateSucceeded {
		t.Errorf("Expected payment status SUCCEEDED after telebirr callback, got %s", p.Status)
	}
}

func TestCallbacks_Cbebirr_Success(t *testing.T) {
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING"},
		&mockLedger{status: "COMMITTED"},
	)

	// 1. Create a payment
	reqBody := map[string]interface{}{
		"merchantReference": "ref-cbe-cb",
		"amount":            3000,
		"currency":          "ETB",
		"paymentMethod":     "CBE_BIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", "idem-cbe-cb")
	req.Header.Set("X-API-Key", "valid-key")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted && w.Code != http.StatusOK {
		t.Fatalf("Expected 202 Accepted or 200 OK, got %d", w.Code)
	}

	var createResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &createResp)
	paymentIDStr, _ := createResp["id"].(string)
	if paymentIDStr == "" {
		paymentIDStr, _ = createResp["paymentId"].(string)
	}

	// 2. Deliver CBE Birr callback
	cbBytes := testCallback{Ref: paymentIDStr, Status: "SUCCESS", Amount: "30.00", Currency: "ETB"}.json()

	cbReq, _ := http.NewRequest("POST", "/api/v1/payments/callbacks/cbebirr", bytes.NewBuffer(cbBytes))
	cbReq.Header.Set("Content-Type", "application/json")

	cbW := httptest.NewRecorder()
	r.ServeHTTP(cbW, cbReq)

	if cbW.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for CBE callback, got %d: %s", cbW.Code, cbW.Body.String())
	}

	// 3. Verify DB state is SUCCEEDED
	var p domain.Payment
	db.Where("id = ?", paymentIDStr).First(&p)
	if p.Status != domain.StateSucceeded {
		t.Errorf("Expected payment status SUCCEEDED after CBE callback, got %s", p.Status)
	}
}

func TestCallbacks_Simulate_Success(t *testing.T) {
	t.Setenv("ENABLE_CALLBACK_SIMULATOR", "true")
	db, r := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING"},
		&mockLedger{status: "COMMITTED"},
	)

	// 1. Create a payment
	reqBody := map[string]interface{}{
		"merchantReference": "ref-sim-cb",
		"amount":            5000,
		"currency":          "ETB",
		"paymentMethod":     "TELEBIRR",
		"providerId":        uuid.New().String(),
	}
	body, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST", "/api/v1/payments", bytes.NewBuffer(body))
	req.Header.Set("Idempotency-Key", "idem-sim-cb")
	req.Header.Set("X-API-Key", "valid-key")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted && w.Code != http.StatusOK {
		t.Fatalf("Expected 202 Accepted or 200 OK, got %d", w.Code)
	}

	var createResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &createResp)
	paymentIDStr, _ := createResp["id"].(string)
	if paymentIDStr == "" {
		paymentIDStr, _ = createResp["paymentId"].(string)
	}

	// 2. Invoke simulation endpoint
	simPayload := map[string]interface{}{
		"paymentId":             paymentIDStr,
		"status":                "SUCCESS",
		"provider":              "telebirr",
		"providerTransactionId": "TB-SIM-8888",
	}
	simBytes, _ := json.Marshal(simPayload)

	simReq, _ := http.NewRequest("POST", "/api/v1/payments/callbacks/simulate", bytes.NewBuffer(simBytes))
	simReq.Header.Set("Content-Type", "application/json")

	simW := httptest.NewRecorder()
	r.ServeHTTP(simW, simReq)

	if simW.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for simulate callback, got %d: %s", simW.Code, simW.Body.String())
	}

	// 3. Verify DB state is SUCCEEDED
	var p domain.Payment
	db.Where("id = ?", paymentIDStr).First(&p)
	if p.Status != domain.StateSucceeded {
		t.Errorf("Expected payment status SUCCEEDED after simulated callback, got %s", p.Status)
	}
}

func TestProcessPublicPayment_TelebirrRedirect(t *testing.T) {
	db, router := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING", redirectURL: "https://app.ethiomobilemoney.et:2121/toPayUrl?prepayId=TB-PREPAY-999"},
		&mockLedger{status: "COMMITTED"},
	)

	// 1. Create a payment in PENDING / CREATED state
	paymentID := uuid.New()
	p := &domain.Payment{
		ID:            paymentID,
		MerchantID:    mockMerchantID,
		Environment:   "TEST",
		Amount:        25000,
		Currency:      "ETB",
		Status:        domain.StateCreated,
		PaymentMethod: "telebirr",
	}
	db.Create(p)

	// 2. Customer checks out and triggers public process endpoint with Telebirr
	checkoutPayload := map[string]interface{}{
		"paymentMethod": "telebirr",
		"phoneNumber":   "+251911234567",
	}
	checkoutBytes, _ := json.Marshal(checkoutPayload)

	req, _ := http.NewRequest("POST", "/api/v1/checkout/payments/"+paymentID.String()+"/process", bytes.NewBuffer(checkoutBytes))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for public checkout process, got %d: %s", w.Code, w.Body.String())
	}

	var res domain.PublicPaymentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if res.Status != domain.StateRequiresAction {
		t.Errorf("Expected status %s, got %s", domain.StateRequiresAction, res.Status)
	}

	expectedURL := "https://app.ethiomobilemoney.et:2121/toPayUrl?prepayId=TB-PREPAY-999"
	if res.CheckoutURL != expectedURL {
		t.Errorf("Expected checkout_url %s, got %s", expectedURL, res.CheckoutURL)
	}

	// 3. Verify Payment in DB transitioned to REQUIRES_ACTION
	var updated domain.Payment
	db.Where("id = ?", paymentID).First(&updated)
	if updated.Status != domain.StateRequiresAction {
		t.Errorf("Expected DB status %s, got %s", domain.StateRequiresAction, updated.Status)
	}
}

func TestMpesaCallback_Success(t *testing.T) {
	db, router := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING"},
		&mockLedger{status: "COMMITTED"},
	)

	// 1. Create a payment in PENDING state awaiting M-Pesa STK push confirmation
	paymentID := uuid.New()
	p := &domain.Payment{
		ID:            paymentID,
		MerchantID:    mockMerchantID,
		Environment:   "TEST",
		Amount:        10000,
		Currency:      "ETB",
		Status:        domain.StatePending,
		PaymentMethod: "mpesa",
	}
	db.Create(p)

	// 2. Safaricom sends successful stkCallback webhook
	req, _ := http.NewRequest("POST", "/api/v1/payments/callbacks/mpesa", bytes.NewReader(testCallback{Ref: paymentID.String(), Status: "SUCCESS", Amount: "100.00"}.json()))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK from M-Pesa callback, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["ResultCode"] != float64(0) {
		t.Errorf("Expected ResultCode 0 in response, got %v", resp["ResultCode"])
	}

	// 3. Verify Payment transitioned to SUCCEEDED in database
	var updated domain.Payment
	db.Where("id = ?", paymentID).First(&updated)
	if updated.Status != domain.StateSucceeded {
		t.Errorf("Expected DB status SUCCEEDED, got %s", updated.Status)
	}
}

func TestMpesaCallback_UserCancelled(t *testing.T) {
	db, router := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING"},
		&mockLedger{status: "COMMITTED"},
	)

	// 1. Create a payment in PENDING state
	paymentID := uuid.New()
	p := &domain.Payment{
		ID:            paymentID,
		MerchantID:    mockMerchantID,
		Environment:   "TEST",
		Amount:        10000,
		Currency:      "ETB",
		Status:        domain.StatePending,
		PaymentMethod: "mpesa",
	}
	db.Create(p)

	// 2. Safaricom sends user cancellation callback
	req, _ := http.NewRequest("POST", "/api/v1/payments/callbacks/mpesa", bytes.NewReader(testCallback{Ref: paymentID.String(), Status: "FAILED"}.json()))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK from M-Pesa callback, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Verify Payment transitioned to FAILED in database
	var updated domain.Payment
	db.Where("id = ?", paymentID).First(&updated)
	if updated.Status != domain.StateFailed {
		t.Errorf("Expected DB status FAILED, got %s", updated.Status)
	}
}

func TestProcessPublicPayment_MpesaPending(t *testing.T) {
	db, router := setupTestApp(t,
		&mockRisk{action: "ALLOW"},
		&mockProvider{status: "PENDING"},
		&mockLedger{status: "COMMITTED"},
	)

	paymentID := uuid.New()
	p := &domain.Payment{
		ID:            paymentID,
		MerchantID:    mockMerchantID,
		Environment:   "TEST",
		Amount:        15000,
		Currency:      "ETB",
		Status:        domain.StateCreated,
		PaymentMethod: "mpesa",
	}
	db.Create(p)

	checkoutPayload := map[string]interface{}{
		"paymentMethod": "mpesa",
		"phoneNumber":   "+251712345678",
	}
	checkoutBytes, _ := json.Marshal(checkoutPayload)

	req, _ := http.NewRequest("POST", "/api/v1/checkout/payments/"+paymentID.String()+"/process", bytes.NewBuffer(checkoutBytes))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for public checkout process, got %d: %s", w.Code, w.Body.String())
	}

	var res domain.PublicPaymentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if res.Status != domain.StatePending {
		t.Errorf("Expected status %s, got %s", domain.StatePending, res.Status)
	}

	var updated domain.Payment
	db.Where("id = ?", paymentID).First(&updated)
	if updated.Status != domain.StatePending {
		t.Errorf("Expected DB status %s, got %s", domain.StatePending, updated.Status)
	}
}

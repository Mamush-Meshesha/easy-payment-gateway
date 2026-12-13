package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"payment-gateway/payment-service/internal/domain"
	handler "payment-gateway/payment-service/internal/handler/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Signatures are verified by provider-service's adapters and tested there
// (services/provider-service/internal/integration/callback_test.go). Here a fake
// answers for provider-service: the body is the verified callback itself.
type fakeVerifier struct{}

type testCallback struct {
	Ref, Status, Amount, Currency, ProviderID string
	Refuse                                    string // signature | malformed | provider | unavailable
}

func (fakeVerifier) VerifyCallback(ctx context.Context, provider string, body []byte, headers http.Header, rawQuery string) (domain.VerifiedCallback, error) {
	out := domain.VerifiedCallback{AckAccepted: `{"ResultCode":0}`, AckRejected: `{"ResultCode":1}`}
	if provider == "simulate" { // not a provider: what provider-service answers when the simulator is off
		return domain.VerifiedCallback{}, domain.ErrCallbackProvider
	}
	var cb testCallback
	if err := json.Unmarshal(body, &cb); err != nil {
		return out, domain.ErrCallbackMalformed
	}
	if err := map[string]error{"signature": domain.ErrCallbackSignature, "malformed": domain.ErrCallbackMalformed,
		"provider": domain.ErrCallbackProvider, "unavailable": domain.ErrCallbackUnavailable}[cb.Refuse]; err != nil {
		return out, err
	}
	out.Reference, out.Status, out.PaidAmount, out.Currency, out.ProviderID = cb.Ref, cb.Status, cb.Amount, cb.Currency, cb.ProviderID
	out.ExternalRef = "TX-1"
	return out, nil
}

func testCallbackVerifier(*testing.T) domain.CallbackVerifier { return fakeVerifier{} }

func (cb testCallback) json() []byte {
	b, _ := json.Marshal(cb)
	return b
}

const callbackURL = "/api/v1/payments/callbacks/telebirr"

func pendingPayment(t *testing.T, db *gorm.DB, amount int64, currency string) uuid.UUID {
	id := uuid.New()
	if err := db.Create(&domain.Payment{
		ID: id, MerchantID: mockMerchantID, Environment: "LIVE",
		Amount: amount, Currency: currency, Status: domain.StatePending, PaymentMethod: "test",
	}).Error; err != nil {
		t.Fatalf("create payment: %v", err)
	}
	return id
}

func post(r *gin.Engine, url string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest("POST", url, bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func assertStatus(t *testing.T, db *gorm.DB, id uuid.UUID, want domain.PaymentState) {
	t.Helper()
	var p domain.Payment
	db.Where("id = ?", id).First(&p)
	if p.Status != want {
		t.Fatalf("payment status = %s, want %s", p.Status, want)
	}
}

func newCallbackApp(t *testing.T) (*gorm.DB, *gin.Engine) {
	return setupTestApp(t, &mockRisk{action: "ALLOW"}, &mockProvider{status: "PENDING"}, &mockLedger{status: "COMMITTED"})
}

func TestCallback_RefusedLeavesPaymentUntouched(t *testing.T) {
	db, r := newCallbackApp(t)
	id := pendingPayment(t, db, 2500, "ETB")
	paid := testCallback{Ref: id.String(), Status: "SUCCESS", Amount: "25.00"}
	with := func(f func(*testCallback)) testCallback { cb := paid; f(&cb); return cb }

	for name, c := range map[string]struct {
		cb   testCallback
		want int
	}{
		"signature":         {with(func(c *testCallback) { c.Refuse = "signature" }), http.StatusUnauthorized},
		"malformed":         {with(func(c *testCallback) { c.Refuse = "malformed" }), http.StatusBadRequest},
		"unknown provider":  {with(func(c *testCallback) { c.Refuse = "provider" }), http.StatusNotFound},
		"provider down":     {with(func(c *testCallback) { c.Refuse = "unavailable" }), http.StatusServiceUnavailable},
		"bad reference":     {with(func(c *testCallback) { c.Ref = "not-a-uuid" }), http.StatusBadRequest},
		"unknown payment":   {with(func(c *testCallback) { c.Ref = uuid.NewString() }), http.StatusNotFound},
		"wrong amount":      {with(func(c *testCallback) { c.Amount = "1.00" }), http.StatusUnprocessableEntity},
		"no amount":         {with(func(c *testCallback) { c.Amount = "" }), http.StatusUnprocessableEntity},
		"wrong currency":    {with(func(c *testCallback) { c.Currency = "USD" }), http.StatusUnprocessableEntity},
		"status not stated": {with(func(c *testCallback) { c.Status = "" }), http.StatusInternalServerError},
	} {
		w := post(r, callbackURL, c.cb.json(), nil)
		if w.Code != c.want || w.Body.String() != `{"ResultCode":1}` {
			t.Errorf("%s: got %d %s, want %d with the provider's refusal", name, w.Code, w.Body.String(), c.want)
		}
		assertStatus(t, db, id, domain.StatePending)
	}
}

// A callback signed by one provider cannot decide a payment sent to another.
func TestCallback_OnlyFromThePaymentsProvider(t *testing.T) {
	db, r := newCallbackApp(t)
	id, provider := pendingPayment(t, db, 2500, "ETB"), uuid.New()
	db.Model(&domain.Payment{}).Where("id = ?", id).Update("provider_id", provider)

	for _, status := range []string{"SUCCESS", "FAILED"} {
		cb := testCallback{Ref: id.String(), Status: status, Amount: "25.00", ProviderID: uuid.NewString()}
		if w := post(r, callbackURL, cb.json(), nil); w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s from another provider: got %d, want 422", status, w.Code)
		}
		assertStatus(t, db, id, domain.StatePending)
	}
	cb := testCallback{Ref: id.String(), Status: "SUCCESS", Amount: "25.00", ProviderID: provider.String()}
	if w := post(r, callbackURL, cb.json(), nil); w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	assertStatus(t, db, id, domain.StateSucceeded)
}

func TestCallback_ReplayDoesNotDoubleApply(t *testing.T) {
	db, r := newCallbackApp(t)
	id := pendingPayment(t, db, 2500, "ETB")

	body := testCallback{Ref: id.String(), Status: "SUCCESS", Amount: "25.00", Currency: "ETB"}.json()
	for i := 0; i < 2; i++ {
		if w := post(r, callbackURL, body, nil); w.Code != http.StatusOK {
			t.Fatalf("delivery %d: got %d", i+1, w.Code)
		}
	}
	assertStatus(t, db, id, domain.StateSucceeded)

	var transitions int64
	db.Model(&domain.PaymentStateHistory{}).Where("payment_id = ? AND to_status = ?", id, domain.StateSucceeded).Count(&transitions)
	if transitions != 1 {
		t.Fatalf("SUCCEEDED applied %d times, want 1", transitions)
	}
}

func TestCallback_NotFinalLeavesPaymentWaiting(t *testing.T) {
	db, r := newCallbackApp(t)
	id := pendingPayment(t, db, 2500, "ETB")
	if w := post(r, callbackURL, testCallback{Ref: id.String(), Status: "PENDING"}.json(), nil); w.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", w.Code)
	}
	assertStatus(t, db, id, domain.StatePending)
}

func TestCallback_RefusedWithoutVerifier(t *testing.T) {
	db, _ := newCallbackApp(t)
	id := pendingPayment(t, db, 2500, "ETB")
	r := routerFor(handler.NewPaymentHandler(buildOrchestrator(db)))

	body := testCallback{Ref: id.String(), Status: "SUCCESS", Amount: "25.00"}.json()
	if w := post(r, callbackURL, body, nil); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", w.Code)
	}
	assertStatus(t, db, id, domain.StatePending)
}

// ---------------------------------------------------------------------------
// Amount parsing
// ---------------------------------------------------------------------------

func TestParseMajorAmount(t *testing.T) {
	cases := []struct {
		in       interface{}
		currency string
		want     int64
		wantErr  bool
	}{
		{"25.00", "ETB", 2500, false},
		{"25", "ETB", 2500, false},
		{"25.5", "ETB", 2550, false},
		{json.Number("100.00"), "KES", 10000, false},
		{float64(100), "ETB", 10000, false},
		{"5000", "XOF", 5000, false},
		{"5000.00", "XOF", 5000, false},
		{"25.001", "ETB", 0, true}, // more decimals than the currency allows
		{"12.5", "XOF", 0, true},
		{"-1", "ETB", 0, true},
		{"", "ETB", 0, true},
		{"abc", "ETB", 0, true},
		{nil, "ETB", 0, true},
	}
	for _, c := range cases {
		got, err := domain.ParseMajorAmount(c.in, c.currency)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("ParseMajorAmount(%v, %s) = %d, %v; want %d, err=%v", c.in, c.currency, got, err, c.want, c.wantErr)
		}
	}
}

// ---------------------------------------------------------------------------
// Simulator
// ---------------------------------------------------------------------------

func simulateBody(id uuid.UUID) []byte {
	b, _ := json.Marshal(map[string]string{"paymentId": id.String(), "status": "SUCCESS"})
	return b
}

func TestSimulate_NotRegisteredByDefault(t *testing.T) {
	t.Setenv("ENABLE_CALLBACK_SIMULATOR", "")
	db, r := newCallbackApp(t)
	id := pendingPayment(t, db, 2500, "ETB")

	if w := post(r, "/api/v1/payments/callbacks/simulate", simulateBody(id), nil); w.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", w.Code)
	}
	assertStatus(t, db, id, domain.StatePending)
}

func TestSimulate_RefusesLivePayments(t *testing.T) {
	t.Setenv("ENABLE_CALLBACK_SIMULATOR", "true")
	db, r := newCallbackApp(t)
	id := pendingPayment(t, db, 2500, "ETB") // Environment LIVE

	if w := post(r, "/api/v1/payments/callbacks/simulate", simulateBody(id), nil); w.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", w.Code)
	}
	assertStatus(t, db, id, domain.StatePending)
}

// ---------------------------------------------------------------------------
// Payer phone (Phase 1.5)
// ---------------------------------------------------------------------------

func TestCheckout_PassesPayerPhoneAndPersistsProvider(t *testing.T) {
	prov := &mockProvider{status: "PENDING"}
	db, r := setupTestApp(t, &mockRisk{action: "ALLOW"}, prov, &mockLedger{status: "COMMITTED"})

	id := uuid.New()
	db.Create(&domain.Payment{ID: id, MerchantID: mockMerchantID, Environment: "TEST", Amount: 15000,
		Currency: "ETB", Status: domain.StateCreated})

	body, _ := json.Marshal(map[string]string{"paymentMethod": "mpesa", "phoneNumber": "0712345678", "payerCountry": "et"})
	if w := post(r, "/api/v1/checkout/payments/"+id.String()+"/process", body, nil); w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}

	if prov.lastPayer.Msisdn != "0712345678" || prov.lastPayer.Country != "ET" {
		t.Fatalf("provider got payer %+v", prov.lastPayer)
	}

	var p domain.Payment
	db.First(&p, "id = ?", id)
	if p.ProviderID == nil || p.PaymentMethod != "mpesa" || p.PayerMsisdn != "0712345678" || p.PayerCountry != "ET" {
		t.Fatalf("not persisted: provider=%v method=%q msisdn=%q country=%q", p.ProviderID, p.PaymentMethod, p.PayerMsisdn, p.PayerCountry)
	}
}

func TestPayment_PayerPhoneNotSerialised(t *testing.T) {
	b, _ := json.Marshal(domain.Payment{PayerMsisdn: "0712345678"})
	if strings.Contains(string(b), "0712345678") {
		t.Fatalf("payer phone leaked in JSON: %s", b)
	}
}

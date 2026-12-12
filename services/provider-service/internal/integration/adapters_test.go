package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"payment-gateway/go-callbackauth"
	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
)

func TestCBEBirrAdapter(t *testing.T) {
	var gotSig string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-CBE-Signature")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	adapter := integration.NewCBEBirrAdapter(integration.CBEBirrConfig{
		BaseURL: server.URL, AppID: "appID", AppKey: "appKey", ShortCode: "123", SecretKey: "s", NotifyURL: "https://gw.example/cb",
	})
	ctx := context.Background()

	status, err := collectV1(adapter, ctx, "pay-cbebirr-123", 100, "ETB", "LIVE", testPayer)
	if err != nil || status != "PENDING" {
		t.Fatalf("payment: status=%s err=%v, want PENDING", status, err)
	}
	if gotSig == "" {
		t.Error("request was not signed")
	}

	// No CBE Birr refund API is integrated: refused, never a fake SUCCESS.
	status, err = refundV1(adapter, ctx, "pay-cbebirr-123", 100, "ETB", "LIVE")
	if !errors.Is(err, domain.ErrNotSupported) || status != "FAILED" {
		t.Errorf("refund: status=%s err=%v, want FAILED/ErrNotSupported", status, err)
	}

	// Unconfigured adapter refuses instead of simulating.
	if status, err := collectV1(integration.NewCBEBirrAdapter(integration.CBEBirrConfig{}), ctx, "p", 100, "ETB", "LIVE", testPayer); err == nil || status != "FAILED" {
		t.Errorf("unconfigured: status=%s err=%v, want FAILED", status, err)
	}
}

func TestAwashPayAdapter(t *testing.T) {
	// AwashPay is a stub: payments and refunds are refused, never faked.
	adapter := integration.NewAwashPayAdapter()
	ctx := context.Background()

	if status, err := collectV1(adapter, ctx, "pay-awash-123", 200, "ETB", "sandbox", testPayer); !errors.Is(err, domain.ErrProviderNotIntegrated) || status != "FAILED" {
		t.Errorf("payment: status=%s err=%v", status, err)
	}
	if status, err := refundV1(adapter, ctx, "pay-awash-123", 200, "ETB", "sandbox"); !errors.Is(err, domain.ErrProviderNotIntegrated) || status != "FAILED" {
		t.Errorf("refund: status=%s err=%v", status, err)
	}
}

func TestMPesa_GeneratePassword(t *testing.T) {
	shortCode := "174379"
	passKey := "bfb279f9aa9bdbcf158e97dd71a467cd2e0c893059b10f78e6b72ada1ed2c919"
	timestamp := "20261017152000"

	pass := integration.GeneratePassword(shortCode, passKey, timestamp)
	if pass == "" {
		t.Fatal("expected non-empty base64 password")
	}

	decoded, err := base64.StdEncoding.DecodeString(pass)
	if err != nil {
		t.Fatalf("failed to decode base64 password: %v", err)
	}
	expected := shortCode + passKey + timestamp
	if string(decoded) != expected {
		t.Errorf("expected decoded string %s, got %s", expected, string(decoded))
	}
}

func TestMPesa_MockServerSTKPush(t *testing.T) {
	// Mock Safaricom Ethiopia Daraja Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/v1/generate":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "mock-daraja-access-token-9999",
				"expires_in":   "3599",
			})
		case "/mpesa/stkpush/v1/processrequest":
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			var body map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"MerchantRequestID":   "mock-merchant-req-123",
				"CheckoutRequestID":   "ws_CO_mock_checkout_456",
				"ResponseCode":        "0",
				"ResponseDescription": "Success. Request accepted for processing",
				"CustomerMessage":     "Success. Request accepted for processing",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	adapter := integration.NewMPesaAdapter(mpesaCfg(server.URL))
	ctx := context.Background()

	status, err := collectV1(adapter, ctx, "pay-test-uuid-001", 15000, "ETB", "sandbox", testPayer)
	if err != nil {
		t.Fatalf("expected no error from STK Push, got: %v", err)
	}
	if status != "PENDING" {
		t.Errorf("expected status PENDING, got %s", status)
	}

	// Reversal without initiator credentials is refused, never a fake SUCCESS.
	refStatus, err := refundV1(adapter, ctx, "ref-test-001", 15000, "ETB", "sandbox")
	if err == nil || refStatus != "FAILED" {
		t.Errorf("refund: status=%s err=%v, want FAILED", refStatus, err)
	}
}

func TestMPesaAdapter_MissingCredentials(t *testing.T) {
	adapter := integration.NewMPesaAdapter(integration.MPesaConfig{})
	ctx := context.Background()

	if status, err := collectV1(adapter, ctx, "pay-mpesa-123", 500, "ETB", "LIVE", testPayer); err == nil || status != "FAILED" {
		t.Errorf("payment without credentials: status=%s err=%v, want FAILED", status, err)
	}
	if status, err := refundV1(adapter, ctx, "pay-mpesa-123", 500, "ETB", "LIVE"); err == nil || status != "FAILED" {
		t.Errorf("refund without credentials: status=%s err=%v, want FAILED", status, err)
	}
}

func TestTelebirrAdapter_MissingCredentials(t *testing.T) {
	// No simulation redirect: an unconfigured adapter refuses.
	adapter := integration.NewTelebirrAdapter(integration.TelebirrConfig{})
	if status, err := collectV1(adapter, context.Background(), "pay-telebirr-123", 500, "ETB", "LIVE", testPayer); err == nil || status != "FAILED" {
		t.Errorf("status=%s err=%v, want FAILED", status, err)
	}
}

func TestCBEBirr_SignatureVerification(t *testing.T) {
	payload := []byte(`{"orderId":"pay-123","amount":"100.00"}`)
	secret := "test-secret-key"

	sig := integration.ComputeHmacSha256(payload, secret)
	if sig == "" {
		t.Fatal("expected non-empty HMAC signature")
	}

	valid := integration.VerifyCbeSignature(payload, sig, secret)
	if !valid {
		t.Error("expected valid signature")
	}

	invalid := integration.VerifyCbeSignature(payload, "bad-sig", secret)
	if invalid {
		t.Error("expected invalid signature to fail")
	}
}

func TestTelebirrAdapter_LivePreOrder(t *testing.T) {
	if os.Getenv("TELEBIRR_APP_SECRET") == "" || os.Getenv("TELEBIRR_BASE_URL") == "" {
		t.Skip("Skipping live Telebirr preOrder test: credentials not set")
	}

	cfg, err := integration.TelebirrConfigFromEnv(os.Getenv)
	if err != nil {
		t.Skipf("Skipping live Telebirr preOrder test: %v", err)
	}
	adapter := integration.NewTelebirrAdapter(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	paymentID := uuid.New().String()
	status, err := collectV1(adapter, ctx, paymentID, 1000, "ETB", "LIVE", testPayer)
	if err != nil {
		t.Fatalf("Live Telebirr preOrder failed: %v", err)
	}

	if !strings.HasPrefix(status, "REDIRECT:") {
		t.Errorf("Expected REDIRECT: prefix with toPayUrl, got %s", status)
	}
	t.Logf("Live Telebirr generated redirect URL: %s", status)
}

// darajaServer is a minimal Daraja mock that records the last STK push body.
func darajaServer(t *testing.T, last *map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/v1/generate":
			json.NewEncoder(w).Encode(map[string]interface{}{"access_token": "tok", "expires_in": "3599"})
		case "/mpesa/stkpush/v1/processrequest":
			json.NewDecoder(r.Body).Decode(last)
			json.NewEncoder(w).Encode(map[string]interface{}{"ResponseCode": "0", "CheckoutRequestID": "ws_1"})
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestMPesa_CallbackURLCarriesVerifiableToken(t *testing.T) {
	var sent map[string]interface{}
	server := darajaServer(t, &sent)
	defer server.Close()

	cfg := mpesaCfg(server.URL)
	cfg.CallbackURL = "https://gw.example/api/v1/payments/callbacks/mpesa"
	adapter := integration.NewMPesaAdapter(cfg)
	ctx := context.Background()
	paymentID := uuid.New().String()

	if status, err := collectV1(adapter, ctx, paymentID, 15000, "ETB", "sandbox", testPayer); err != nil || status != "PENDING" {
		t.Fatalf("status=%s err=%v", status, err)
	}
	if sent["Amount"] != float64(150) {
		t.Fatalf("Amount sent = %v, want 150", sent["Amount"])
	}

	u, err := url.Parse(sent["CallBackURL"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("payment_id"); got != paymentID {
		t.Fatalf("payment_id = %q", got)
	}
	if err := callbackauth.VerifyToken("test-token-secret", paymentID, u.Query().Get("token")); err != nil {
		t.Fatalf("token in CallBackURL does not verify: %v", err)
	}
}

func TestMPesa_FailsClosed(t *testing.T) {
	var sent map[string]interface{}
	server := darajaServer(t, &sent)
	defer server.Close()
	ctx := context.Background()

	t.Run("no token secret", func(t *testing.T) {
		cfg := mpesaCfg(server.URL)
		cfg.CallbackTokenSecret = ""
		if status, err := collectV1(integration.NewMPesaAdapter(cfg), ctx, uuid.New().String(), 15000, "ETB", "LIVE", testPayer); err == nil || status != "FAILED" {
			t.Fatalf("status=%s err=%v, want FAILED", status, err)
		}
	})
	t.Run("fractional amount is not rounded", func(t *testing.T) {
		if status, err := collectV1(integration.NewMPesaAdapter(mpesaCfg(server.URL)), ctx, uuid.New().String(), 15050, "ETB", "LIVE", testPayer); err == nil || status != "FAILED" {
			t.Fatalf("status=%s err=%v, want FAILED", status, err)
		}
	})
}

func TestCardAdapter_RefusesLiveMoney(t *testing.T) {
	adapter := integration.NewCardAcquiringAdapter("visa")
	ctx := context.Background()
	if status, err := collectV1(adapter, ctx, "pay-1", 1000, "ETB", "LIVE", testPayer); !errors.Is(err, domain.ErrProviderNotIntegrated) || status != "FAILED" {
		t.Errorf("payment: status=%s err=%v", status, err)
	}
	if status, err := refundV1(adapter, ctx, "ref-1", 1000, "ETB", "LIVE"); !errors.Is(err, domain.ErrProviderNotIntegrated) || status != "FAILED" {
		t.Errorf("refund: status=%s err=%v", status, err)
	}
}

// refundServer answers the Daraja/Telebirr refund endpoints with a fixed HTTP code.
func refundServer(code int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/v1/generate" {
			json.NewEncoder(w).Encode(map[string]interface{}{"access_token": "tok", "expires_in": "3599"})
			return
		}
		w.WriteHeader(code)
		if code == http.StatusOK {
			json.NewEncoder(w).Encode(map[string]interface{}{"ResponseCode": "0", "ConversationID": "AG_1"})
		}
	}))
}

// withInitiator adds the four values reversals and B2C payouts need.
func withInitiator(cfg integration.MPesaConfig) integration.MPesaConfig {
	cfg.InitiatorName, cfg.SecurityCredential = "initiator", "cred"
	cfg.ResultURL, cfg.TimeoutURL = "https://gw.example/mpesa/result", "https://gw.example/mpesa/timeout"
	return cfg
}

func TestMPesaRefund_NeverReportsSuccess(t *testing.T) {
	ctx := context.Background()

	cases := map[int]string{200: "PENDING", 400: "FAILED", 500: "UNKNOWN"}
	for code, want := range cases {
		server := refundServer(code)
		adapter := integration.NewMPesaAdapter(withInitiator(mpesaCfg(server.URL)))
		status, _ := refundV1(adapter, ctx, "ref-1", 15000, "ETB", "LIVE")
		server.Close()
		if status != want {
			t.Errorf("HTTP %d: status=%s, want %s", code, status, want)
		}
	}

	// Token endpoint down: nothing was sent, so the refund definitively failed.
	adapter := integration.NewMPesaAdapter(withInitiator(mpesaCfg("http://127.0.0.1:1")))
	if status, err := refundV1(adapter, ctx, "ref-1", 15000, "ETB", "LIVE"); status != "FAILED" || err == nil {
		t.Errorf("token failure: status=%s err=%v, want FAILED", status, err)
	}
}

func TestTelebirrRefund_MissingCredentialsFails(t *testing.T) {
	adapter := integration.NewTelebirrAdapter(integration.TelebirrConfig{})
	if status, err := refundV1(adapter, context.Background(), "ref-1", 500, "ETB", "LIVE"); status != "FAILED" || err == nil {
		t.Errorf("status=%s err=%v, want FAILED", status, err)
	}
}

var testPayer = domain.Payer{Msisdn: "0712345678", Country: "ET"}

func TestMPesa_RequiresPayerPhone(t *testing.T) {
	var sent map[string]interface{}
	server := darajaServer(t, &sent)
	defer server.Close()
	adapter := integration.NewMPesaAdapter(mpesaCfg(server.URL))

	for name, payer := range map[string]domain.Payer{
		"no phone":            {},
		"garbage phone":       {Msisdn: "12"},
		"unsupported country": {Msisdn: "0712345678", Country: "KE"},
	} {
		sent = nil
		status, err := collectV1(adapter, context.Background(), uuid.New().String(), 15000, "ETB", "LIVE", payer)
		if err == nil || status != "FAILED" {
			t.Errorf("%s: status=%s err=%v, want FAILED", name, status, err)
		}
		if sent != nil {
			t.Errorf("%s: STK push was sent to %v", name, sent["PhoneNumber"])
		}
	}

	// A valid payer is pushed to exactly that number.
	if _, err := collectV1(adapter, context.Background(), uuid.New().String(), 15000, "ETB", "LIVE", testPayer); err != nil {
		t.Fatal(err)
	}
	if sent["PhoneNumber"] != "251712345678" || sent["PartyA"] != "251712345678" {
		t.Fatalf("STK push went to %v / %v", sent["PhoneNumber"], sent["PartyA"])
	}
}

func mpesaCfg(baseURL string) integration.MPesaConfig {
	return integration.MPesaConfig{
		BaseURL: baseURL, ConsumerKey: "k", ConsumerSecret: "s", PassKey: "p",
		ShortCode: "174379", PartyB: "174379", CallbackURL: "https://gw.example/cb",
		CallbackTokenSecret: "test-token-secret",
	}
}

// Amounts are sent with the currency's own decimals (ISO 4217), not a fixed two.
func TestCBEBirr_AmountUsesCurrencyDecimals(t *testing.T) {
	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	adapter := integration.NewCBEBirrAdapter(integration.CBEBirrConfig{
		BaseURL: server.URL, AppID: "a", AppKey: "k", ShortCode: "1", SecretKey: "s", NotifyURL: "https://gw.example/cb",
	})
	ctx := context.Background()

	for _, tc := range []struct {
		minor    int64
		currency string
		want     string
	}{{2550, "ETB", "25.50"}, {5000, "XOF", "5000"}, {1234, "TND", "1.234"}} {
		if _, err := collectV1(adapter, ctx, "p", tc.minor, tc.currency, "LIVE", testPayer); err != nil {
			t.Fatalf("%s: %v", tc.currency, err)
		}
		if body["amount"] != tc.want {
			t.Errorf("%d %s: sent %v, want %s", tc.minor, tc.currency, body["amount"], tc.want)
		}
	}

	if status, err := collectV1(adapter, ctx, "p", 100, "ZZZ", "LIVE", testPayer); err == nil || status != "FAILED" {
		t.Errorf("unknown currency: status=%s err=%v, want FAILED", status, err)
	}
}

// collectV1 / refundV1 keep these tests in the status-string form.
func collectV1(a domain.ProviderAdapter, ctx context.Context, ref string, amount int64, currency, env string, p domain.Payer) (string, error) {
	r, err := a.Collect(ctx, domain.CollectRequest{Ref: ref, Amount: amount, Currency: currency, Environment: env, Payer: p})
	return r.Status, err
}

func refundV1(a domain.ProviderAdapter, ctx context.Context, ref string, amount int64, currency, env string) (string, error) {
	r, err := a.Refund(ctx, domain.RefundRequest{Ref: ref, OriginalExternalRef: "ORIG-" + ref, Amount: amount, Currency: currency, Environment: env})
	return r.Status, err
}

// darajaStub answers the OAuth endpoint and replies to one Daraja path with a fixed body.
func darajaStub(t *testing.T, path string, status int, reply map[string]interface{}, got *map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/v1/generate" {
			json.NewEncoder(w).Encode(map[string]interface{}{"access_token": "tok", "expires_in": "3599"})
			return
		}
		if r.URL.Path != path {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got != nil {
			_ = json.NewDecoder(r.Body).Decode(got)
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(reply)
	}))
}

func TestMPesa_CollectReturnsCheckoutRequestID(t *testing.T) {
	srv := darajaStub(t, "/mpesa/stkpush/v1/processrequest", 200, map[string]interface{}{"ResponseCode": "0", "CheckoutRequestID": "ws_CO_1"}, nil)
	defer srv.Close()
	r, err := integration.NewMPesaAdapter(mpesaCfg(srv.URL)).Collect(context.Background(),
		domain.CollectRequest{Ref: uuid.NewString(), Amount: 10000, Currency: "ETB", Environment: "LIVE", Payer: testPayer})
	if err != nil || r.Status != domain.StatusPending || r.ExternalRef != "ws_CO_1" {
		t.Fatalf("got %+v err=%v", r, err)
	}
}

// STK Push Query: only result code 0 is success; "still processing" stays pending.
func TestMPesa_QueryStatus(t *testing.T) {
	cases := []struct {
		name   string
		status int
		reply  map[string]interface{}
		want   string
	}{
		{"paid", 200, map[string]interface{}{"ResponseCode": "0", "ResultCode": "0", "ResultDesc": "ok"}, domain.StatusSuccess},
		{"cancelled", 200, map[string]interface{}{"ResponseCode": "0", "ResultCode": "1032", "ResultDesc": "cancelled"}, domain.StatusFailed},
		{"processing", 500, map[string]interface{}{"errorCode": "500.001.1001", "errorMessage": "being processed"}, domain.StatusPending},
		{"daraja down", 503, map[string]interface{}{}, domain.StatusUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var sent map[string]interface{}
			srv := darajaStub(t, "/mpesa/stkpushquery/v1/query", tc.status, tc.reply, &sent)
			defer srv.Close()
			r, _ := integration.NewMPesaAdapter(mpesaCfg(srv.URL)).QueryStatus(context.Background(),
				domain.QueryRequest{Operation: domain.OpCollect, Ref: "p", ExternalRef: "ws_CO_1", Environment: "LIVE"})
			if r.Status != tc.want {
				t.Errorf("status %s, want %s", r.Status, tc.want)
			}
			if sent["CheckoutRequestID"] != "ws_CO_1" {
				t.Errorf("query sent %v", sent)
			}
		})
	}

	// Without the CheckoutRequestID nothing can be asked: UNKNOWN, never FAILED.
	r, _ := integration.NewMPesaAdapter(mpesaCfg("http://127.0.0.1:1")).QueryStatus(context.Background(),
		domain.QueryRequest{Operation: domain.OpCollect, Ref: "p"})
	if r.Status != domain.StatusUnknown {
		t.Errorf("no ref: %s", r.Status)
	}
}

func TestMPesa_ReversalUsesOriginalReceipt(t *testing.T) {
	var sent map[string]interface{}
	srv := darajaStub(t, "/mpesa/reversal/v1/request", 200, map[string]interface{}{"ResponseCode": "0", "ConversationID": "AG_9"}, &sent)
	defer srv.Close()
	a := integration.NewMPesaAdapter(withInitiator(mpesaCfg(srv.URL)))

	r, err := a.Refund(context.Background(), domain.RefundRequest{Ref: "ref-1", OriginalExternalRef: "QKJ12ABC", Amount: 5000, Currency: "ETB", Environment: "LIVE"})
	if err != nil || r.Status != domain.StatusPending || r.ExternalRef != "AG_9" {
		t.Fatalf("got %+v err=%v", r, err)
	}
	if sent["TransactionID"] != "QKJ12ABC" || !strings.HasPrefix(fmt.Sprint(sent["ResultURL"]), "https://gw.example/mpesa/result?op=REFUND&ref=ref-1&token=") {
		t.Errorf("reversal sent %v", sent)
	}

	if r, err := a.Refund(context.Background(), domain.RefundRequest{Ref: "ref-2", Amount: 5000, Currency: "ETB", Environment: "LIVE"}); err == nil || r.Status != domain.StatusFailed {
		t.Errorf("no receipt: %+v err=%v, want FAILED", r, err)
	}
}

func TestMPesa_PayoutB2C(t *testing.T) {
	var sent map[string]interface{}
	srv := darajaStub(t, "/mpesa/b2c/v1/paymentrequest", 200, map[string]interface{}{"ResponseCode": "0", "ConversationID": "AG_B2C"}, &sent)
	defer srv.Close()
	a := integration.NewMPesaAdapter(withInitiator(mpesaCfg(srv.URL)))

	r, err := a.Payout(context.Background(), domain.PayoutRequest{Ref: "po-1", Amount: 25000, Currency: "ETB", Environment: "LIVE",
		Payee: domain.Party{Msisdn: "0711223344", Country: "ET"}})
	if err != nil || r.Status != domain.StatusPending || r.ExternalRef != "AG_B2C" {
		t.Fatalf("got %+v err=%v", r, err)
	}
	if sent["PartyB"] != "251711223344" || sent["CommandID"] != "BusinessPayment" || sent["Amount"] != float64(250) {
		t.Errorf("B2C sent %v", sent)
	}

	// Without the initiator configuration a payout is refused, not attempted.
	if r, err := integration.NewMPesaAdapter(mpesaCfg(srv.URL)).Payout(context.Background(), domain.PayoutRequest{Ref: "po-2", Amount: 100, Currency: "ETB",
		Payee: domain.Party{Msisdn: "0711223344", Country: "ET"}}); err == nil || r.Status != domain.StatusFailed {
		t.Errorf("unconfigured: %+v err=%v", r, err)
	}
}

func TestMPesaConfig_InitiatorAllOrNothing(t *testing.T) {
	base := map[string]string{
		"MPESA_BASE_URL": "https://x", "MPESA_CONSUMER_KEY": "k", "MPESA_CONSUMER_SECRET": "s", "MPESA_PASS_KEY": "p",
		"MPESA_SHORT_CODE": "1", "MPESA_CALLBACK_URL": "https://cb", "CALLBACK_TOKEN_SECRET": "t",
	}
	get := func(m map[string]string) integration.Env { return func(k string) string { return m[k] } }
	if _, err := integration.MPesaConfigFromEnv(get(base)); err != nil {
		t.Fatalf("collect-only config: %v", err)
	}
	base["MPESA_INITIATOR_NAME"] = "init"
	if _, err := integration.MPesaConfigFromEnv(get(base)); err == nil {
		t.Fatal("half an initiator config must fail at startup")
	}
}

func TestTelebirr_CollectsETBOnly(t *testing.T) {
	a := integration.NewTelebirrAdapter(integration.TelebirrConfig{AppID: "app"})
	if r, err := a.Collect(context.Background(), domain.CollectRequest{Ref: "p", Amount: 100, Currency: "KES", Environment: "LIVE"}); err == nil || r.Status != domain.StatusFailed {
		t.Errorf("KES via telebirr: %+v err=%v", r, err)
	}
}

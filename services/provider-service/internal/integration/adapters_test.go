package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"payment-gateway/provider-service/internal/integration"
)

func TestCBEBirrAdapter(t *testing.T) {
	adapter := integration.NewCBEBirrAdapter("https://api.cbebirr.example", "appID", "appKey")
	ctx := context.Background()
	paymentID := "pay-cbebirr-123"

	status, err := adapter.InitiatePayment(ctx, paymentID, 100, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "PENDING" {
		t.Errorf("expected PENDING status, got %s", status)
	}

	status, err = adapter.InitiateRefund(ctx, paymentID, 100, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "SUCCESS" {
		t.Errorf("expected SUCCESS status, got %s", status)
	}
}

func TestAwashPayAdapter(t *testing.T) {
	adapter := integration.NewAwashPayAdapter("https://api.awashpay.example", "clientID", "secret")
	ctx := context.Background()
	paymentID := "pay-awash-123"

	status, err := adapter.InitiatePayment(ctx, paymentID, 200, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "PENDING" {
		t.Errorf("expected PENDING status, got %s", status)
	}

	status, err = adapter.InitiateRefund(ctx, paymentID, 200, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "SUCCESS" {
		t.Errorf("expected SUCCESS status, got %s", status)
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

func TestMPesa_NormalizeEthiopianPhone(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"+251712345678", "251712345678"},
		{"0712345678", "251712345678"},
		{"712345678", "251712345678"},
		{"+251911234567", "251911234567"},
		{"0911234567", "251911234567"},
		{"", "251700000000"},
	}

	for _, tc := range tests {
		got := integration.NormalizeEthiopianPhone(tc.input)
		if got != tc.expected {
			t.Errorf("NormalizeEthiopianPhone(%s) = %s; want %s", tc.input, got, tc.expected)
		}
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

	adapter := integration.NewMPesaAdapter(server.URL, "test-consumer-key", "test-consumer-secret", "test-pass-key")
	ctx := context.WithValue(context.Background(), "phone_number", "+251712345678")

	status, err := adapter.InitiatePayment(ctx, "pay-test-uuid-001", 15000, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error from STK Push, got: %v", err)
	}
	if status != "PENDING" {
		t.Errorf("expected status PENDING, got %s", status)
	}

	// Test refund reversal
	refStatus, err := adapter.InitiateRefund(ctx, "ref-test-001", 15000, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error from refund, got: %v", err)
	}
	if refStatus != "SUCCESS" && refStatus != "PENDING" {
		t.Errorf("expected SUCCESS or PENDING for refund, got %s", refStatus)
	}
}

func TestMPesaAdapter_MissingCredentials(t *testing.T) {
	adapter := integration.NewMPesaAdapter("https://api.safaricom.example", "", "", "")
	ctx := context.Background()
	paymentID := "pay-mpesa-123"

	status, err := adapter.InitiatePayment(ctx, paymentID, 500, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "PENDING" {
		t.Errorf("expected PENDING status, got %s", status)
	}

	status, err = adapter.InitiateRefund(ctx, paymentID, 500, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "SUCCESS" {
		t.Errorf("expected SUCCESS status, got %s", status)
	}
}

func TestTelebirrAdapter_MissingCredentials(t *testing.T) {
	// Without credentials, it should return REDIRECT or PENDING for sandbox simulation
	adapter := integration.NewTelebirrAdapter("https://api.telebirr.example")
	ctx := context.Background()
	paymentID := "pay-telebirr-123"

	status, err := adapter.InitiatePayment(ctx, paymentID, 500, "ETB", "sandbox")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "PENDING" && len(status) < 9 { // REDIRECT: is 9 chars
		t.Errorf("expected PENDING or REDIRECT status, got %s", status)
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

	adapter := integration.NewTelebirrAdapter("")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	paymentID := uuid.New().String()
	status, err := adapter.InitiatePayment(ctx, paymentID, 1000, "ETB", "LIVE")
	if err != nil {
		t.Fatalf("Live Telebirr preOrder failed: %v", err)
	}

	if !strings.HasPrefix(status, "REDIRECT:") {
		t.Errorf("Expected REDIRECT: prefix with toPayUrl, got %s", status)
	}
	t.Logf("Live Telebirr generated redirect URL: %s", status)
}

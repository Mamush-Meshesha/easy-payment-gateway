package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"payment-gateway/go-callbackauth"
	"payment-gateway/go-money"
	"payment-gateway/provider-service/internal/domain"
)

type CBEBirrConfig struct {
	BaseURL   string
	AppID     string
	AppKey    string
	ShortCode string
	SecretKey string
	NotifyURL string
}

type CBEBirrAdapter struct {
	config CBEBirrConfig
	client *http.Client
}

// NewCBEBirrAdapter builds the adapter from a validated config (CBEBirrConfigFromEnv).
func NewCBEBirrAdapter(cfg CBEBirrConfig) domain.ProviderAdapter {
	return &CBEBirrAdapter{config: cfg, client: &http.Client{Timeout: 10 * time.Second}}
}

// SignPayload generates an HMAC-SHA256 signature for CBE Birr requests
func (a *CBEBirrAdapter) SignPayload(payload []byte) string {
	secret := a.config.SecretKey
	if secret == "" {
		secret = a.config.AppKey
	}
	return ComputeHmacSha256(payload, secret)
}

// ComputeHmacSha256 calculates the hex-encoded HMAC-SHA256 of payload with given secret
func ComputeHmacSha256(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyCbeSignature verifies an HMAC-SHA256 signature against CBE Birr secret
func VerifyCbeSignature(payload []byte, signature string, secret string) bool {
	expected := ComputeHmacSha256(payload, secret)
	return hmac.Equal([]byte(expected), []byte(signature))
}

// Collect submits a CBE Birr payment request. The result arrives as a signed
// notification; ExternalRef is our order ID, which the notification carries.
func (a *CBEBirrAdapter) Collect(ctx context.Context, cr domain.CollectRequest) (domain.Result, error) {
	paymentID, amount, currency := cr.Ref, cr.Amount, cr.Currency
	log.Printf("[CBE BIRR] Initiating payment request for PaymentID=%s, Amount=%d, Currency=%s (Environment: %s)\n", paymentID, amount, currency, cr.Environment)

	if a.config.AppID == "" {
		return failed(fmt.Errorf("cbebirr not configured"))
	}

	amountStr, err := money.FormatMajor(amount, currency)
	if err != nil {
		return failed(err)
	}
	reqData := map[string]interface{}{
		"appId":     a.config.AppID,
		"shortCode": a.config.ShortCode,
		"orderId":   paymentID,
		"amount":    amountStr,
		"currency":  currency,
		"notifyUrl": a.config.NotifyURL,
		"timestamp": time.Now().Unix(),
	}

	reqBytes, err := json.Marshal(reqData)
	if err != nil {
		return failed(fmt.Errorf("failed to serialize CBE request: %w", err))
	}

	signature := a.SignPayload(reqBytes)

	req, err := http.NewRequestWithContext(ctx, "POST", a.config.BaseURL+"/api/v1/cbebirr/payment", bytes.NewBuffer(reqBytes))
	if err != nil {
		return failed(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CBE-Signature", signature)
	req.Header.Set("X-App-Key", a.config.AppKey)

	resp, err := a.client.Do(req)
	if err != nil {
		log.Printf("[CBE BIRR] Request error: %v", err)
		return unknown(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Printf("[CBE BIRR] Response Status %d: %s", resp.StatusCode, string(body))

	return asyncOutcome("cbe birr payment", resp.StatusCode, paymentID)
}

// Refund, Payout and QueryStatus: no CBE Birr API for them is integrated, so
// they are refused rather than reported as done.
func (a *CBEBirrAdapter) Refund(ctx context.Context, req domain.RefundRequest) (domain.Result, error) {
	log.Printf("[CBE BIRR] refund %s refused: refunds not supported by this integration", req.Ref)
	return failed(domain.ErrNotSupported)
}

func (a *CBEBirrAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	return failed(domain.ErrNotSupported)
}

func (a *CBEBirrAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	return notSupported(req.Operation)
}

// VerifyCallback checks the HMAC-SHA256 signature, either in the X-CBE-Signature
// header (over the raw body) or in the body's "signature" field (over the sorted
// key=value string of the other fields).
// TODO(immersion): confirm the exact scheme against CBE Birr's merchant API spec.
func (a *CBEBirrAdapter) VerifyCallback(ctx context.Context, req domain.CallbackRequest) (domain.CallbackEvent, error) {
	var ev domain.CallbackEvent
	var fields map[string]any
	if err := decodeJSON(req.Body, &fields); err != nil {
		return ev, err
	}
	signed, signature := req.Body, req.Headers.Get("X-CBE-Signature")
	if signature == "" {
		signed, signature = []byte(callbackauth.SignString(fields, "signature")), text(fields["signature"])
	}
	if err := callbackauth.VerifyHMACHex(signed, signature, a.config.SecretKey); err != nil {
		return ev, err
	}
	ev = domain.CallbackEvent{
		Ref:         text(fields["orderId"]),
		Status:      callbackStatus(text(fields["status"])),
		ExternalRef: text(fields["cbeTransactionId"]),
		PaidAmount:  text(fields["amount"]),
		Currency:    text(fields["currency"]),
	}
	return ev, nil
}

func (a *CBEBirrAdapter) CallbackAck() domain.CallbackAck {
	return domain.CallbackAck{
		Accepted: map[string]any{"resultCode": "0", "resultMsg": "SUCCESS"},
		Rejected: map[string]any{"resultCode": "1", "resultMsg": "rejected"},
	}
}

func (a *CBEBirrAdapter) Capabilities() domain.Capabilities {
	return domain.Capabilities{
		Operations: []string{domain.OpCollect},
		Schemes:    []string{"cbe_birr_et"}, Countries: []string{"ET"}, Currencies: []string{"ETB"},
		Async: true,
	}
}

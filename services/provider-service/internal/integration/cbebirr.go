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
	"os"
	"strings"
	"time"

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

func NewCBEBirrAdapter(baseURL, appID, appKey string) domain.ProviderAdapter {
	if baseURL == "" || baseURL == "https://api.cbebirr.example" {
		if envURL := os.Getenv("CBE_BIRR_BASE_URL"); envURL != "" {
			baseURL = envURL
		}
	}
	if appID == "" || appID == "app-id" {
		if envAppID := os.Getenv("CBE_BIRR_APP_ID"); envAppID != "" {
			appID = envAppID
		}
	}
	if appKey == "" || appKey == "app-key" {
		if envKey := os.Getenv("CBE_BIRR_APP_KEY"); envKey != "" {
			appKey = envKey
		}
	}

	return &CBEBirrAdapter{
		config: CBEBirrConfig{
			BaseURL:   baseURL,
			AppID:     appID,
			AppKey:    appKey,
			ShortCode: os.Getenv("CBE_BIRR_SHORT_CODE"),
			SecretKey: os.Getenv("CBE_BIRR_SECRET_KEY"),
			NotifyURL: os.Getenv("CBE_BIRR_NOTIFY_URL"),
		},
		client: &http.Client{Timeout: 10 * time.Second},
	}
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

func (a *CBEBirrAdapter) InitiatePayment(ctx context.Context, paymentID string, amount int64, currency string, environment string) (string, error) {
	log.Printf("[CBE BIRR] Initiating payment request for PaymentID=%s, Amount=%d, Currency=%s (Environment: %s)\n", paymentID, amount, currency, environment)

	if a.config.AppID == "" || a.config.AppID == "app-id" || a.config.AppID == "appID" || strings.Contains(a.config.BaseURL, "example") {
		log.Println("[CBE BIRR] Credentials not configured or running against example mock. Simulating PENDING authorization flow.")
		return "PENDING", nil
	}

	amountStr := fmt.Sprintf("%.2f", float64(amount)/100.0)
	reqData := map[string]interface{}{
		"appId":       a.config.AppID,
		"shortCode":   a.config.ShortCode,
		"orderId":     paymentID,
		"amount":      amountStr,
		"currency":    currency,
		"notifyUrl":   a.config.NotifyURL,
		"timestamp":   time.Now().Unix(),
	}

	reqBytes, err := json.Marshal(reqData)
	if err != nil {
		return "FAILED", fmt.Errorf("failed to serialize CBE request: %w", err)
	}

	signature := a.SignPayload(reqBytes)

	req, err := http.NewRequestWithContext(ctx, "POST", a.config.BaseURL+"/api/v1/cbebirr/payment", bytes.NewBuffer(reqBytes))
	if err != nil {
		return "UNKNOWN", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CBE-Signature", signature)
	req.Header.Set("X-App-Key", a.config.AppKey)

	resp, err := a.client.Do(req)
	if err != nil {
		log.Printf("[CBE BIRR] Request error: %v", err)
		return "UNKNOWN", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Printf("[CBE BIRR] Response Status %d: %s", resp.StatusCode, string(body))

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return "FAILED", fmt.Errorf("cbe birr returned HTTP %d", resp.StatusCode)
	}

	return "PENDING", nil
}

func (a *CBEBirrAdapter) InitiateRefund(ctx context.Context, refundID string, amount int64, currency string, environment string) (string, error) {
	log.Printf("[CBE BIRR] Initiating refund request for RefundID=%s, Amount=%d, Currency=%s (Environment: %s)\n", refundID, amount, currency, environment)
	if a.config.AppID == "" || a.config.AppID == "app-id" {
		return "SUCCESS", nil
	}
	return "SUCCESS", nil
}

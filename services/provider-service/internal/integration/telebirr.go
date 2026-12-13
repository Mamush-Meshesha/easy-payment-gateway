package integration

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"payment-gateway/go-callbackauth"
	"payment-gateway/go-money"
	"payment-gateway/provider-service/internal/domain"
)

type TelebirrConfig struct {
	BaseURL     string
	AppID       string
	AppKey      string
	ShortCode   string
	NotifyURL   string
	ReturnURL   string
	PublicKey   *rsa.PublicKey
	PrivateKey  *rsa.PrivateKey
	FabricAppID string
	AppSecret   string
	InsecureTLS bool // sandbox only: skip TLS verification of Telebirr's certificate
}

type TelebirrAdapter struct {
	config TelebirrConfig
	client *http.Client
}

func parsePublicKey(keyPEM string) (*rsa.PublicKey, error) {
	if keyPEM == "" {
		return nil, nil // Return nil if not configured, allowing adapter to initialize but fail on use
	}
	keyPEM = strings.ReplaceAll(keyPEM, "\\n", "\n")
	keyPEM = strings.TrimSpace(keyPEM)

	var derBytes []byte
	block, _ := pem.Decode([]byte(keyPEM))
	if block != nil {
		derBytes = block.Bytes
	} else {
		var err error
		derBytes, err = base64.StdEncoding.DecodeString(keyPEM)
		if err != nil {
			return nil, fmt.Errorf("failed to parse public key as PEM or base64: %w", err)
		}
	}

	pub, err := x509.ParsePKIXPublicKey(derBytes)
	if err == nil {
		if rsaPub, ok := pub.(*rsa.PublicKey); ok {
			return rsaPub, nil
		}
	}

	rsaPub, err := x509.ParsePKCS1PublicKey(derBytes)
	if err == nil {
		return rsaPub, nil
	}

	return nil, errors.New("failed to parse public key: neither PKIX nor PKCS#1 RSA format")
}

func parsePrivateKey(keyPEM string) (*rsa.PrivateKey, error) {
	if keyPEM == "" {
		return nil, nil
	}
	keyPEM = strings.ReplaceAll(keyPEM, "\\n", "\n")
	keyPEM = strings.TrimSpace(keyPEM)

	var derBytes []byte
	block, _ := pem.Decode([]byte(keyPEM))
	if block != nil {
		derBytes = block.Bytes
	} else {
		var err error
		derBytes, err = base64.StdEncoding.DecodeString(keyPEM)
		if err != nil {
			return nil, fmt.Errorf("failed to parse private key as PEM or base64: %w", err)
		}
	}

	priv, err := x509.ParsePKCS8PrivateKey(derBytes)
	if err == nil {
		if rsaPriv, ok := priv.(*rsa.PrivateKey); ok {
			return rsaPriv, nil
		}
	}

	// Fallback to PKCS1
	rsaPriv, err := x509.ParsePKCS1PrivateKey(derBytes)
	if err == nil {
		return rsaPriv, nil
	}

	return nil, errors.New("failed to parse private key: neither PKCS#8 nor PKCS#1 RSA format")
}

// NewTelebirrAdapter builds the adapter from a validated config (TelebirrConfigFromEnv).
func NewTelebirrAdapter(cfg TelebirrConfig) domain.ProviderAdapter {
	client := &http.Client{Timeout: 10 * time.Second}
	if cfg.InsecureTLS {
		log.Println("[TELEBIRR] WARNING: TLS verification disabled (TELEBIRR_INSECURE_TLS=true). Sandbox only.")
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	return &TelebirrAdapter{config: cfg, client: client}
}

// sign generates an RSA SHA256 signature for the given payload string
func (a *TelebirrAdapter) sign(payload string) (string, error) {
	if a.config.PrivateKey == nil {
		return "", errors.New("private key not configured")
	}
	hashed := sha256.Sum256([]byte(payload))
	signature, err := rsa.SignPKCS1v15(rand.Reader, a.config.PrivateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(signature), nil
}

// encrypt encrypts the payload using Telebirr's public RSA key (PKCS1v15) in chunks if necessary
func (a *TelebirrAdapter) encrypt(payload []byte) (string, error) {
	if a.config.PublicKey == nil {
		return "", errors.New("public key not configured")
	}

	// Telebirr requires PKCS1v15 encryption
	chunkSize := a.config.PublicKey.Size() - 11 // PKCS1v15 padding overhead
	var encryptedData []byte

	for i := 0; i < len(payload); i += chunkSize {
		end := i + chunkSize
		if end > len(payload) {
			end = len(payload)
		}

		chunk, err := rsa.EncryptPKCS1v15(rand.Reader, a.config.PublicKey, payload[i:end])
		if err != nil {
			return "", err
		}
		encryptedData = append(encryptedData, chunk...)
	}

	return base64.StdEncoding.EncodeToString(encryptedData), nil
}

// VerifySignature verifies an RSA SHA256 signature against Telebirr's public key
func (a *TelebirrAdapter) VerifySignature(payload string, signatureBase64 string) (bool, error) {
	if a.config.PublicKey == nil {
		return false, errors.New("telebirr public key not configured")
	}
	return VerifyRsaSha256Signature(payload, signatureBase64, a.config.PublicKey)
}

// DecryptPayload decrypts data encrypted with our public key using our private key
func (a *TelebirrAdapter) DecryptPayload(encryptedBase64 string) ([]byte, error) {
	if a.config.PrivateKey == nil {
		return nil, errors.New("private key not configured")
	}
	return DecryptRsaPayload(encryptedBase64, a.config.PrivateKey)
}

// VerifyRsaSha256Signature verifies a SHA256withRSA signature against any RSA public key
func VerifyRsaSha256Signature(payload string, signatureBase64 string, pubKey *rsa.PublicKey) (bool, error) {
	if pubKey == nil {
		return false, errors.New("public key is nil")
	}
	signature, err := base64.StdEncoding.DecodeString(signatureBase64)
	if err != nil {
		return false, fmt.Errorf("invalid base64 signature: %w", err)
	}
	hashed := sha256.Sum256([]byte(payload))
	err = rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, hashed[:], signature)
	if err != nil {
		return false, nil
	}
	return true, nil
}

// DecryptRsaPayload decrypts a base64 ciphertext using an RSA private key
func DecryptRsaPayload(encryptedBase64 string, privKey *rsa.PrivateKey) ([]byte, error) {
	if privKey == nil {
		return nil, errors.New("private key is nil")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(encryptedBase64)
	if err != nil {
		return nil, fmt.Errorf("failed to decode base64 ciphertext: %w", err)
	}

	keySize := privKey.Size()
	var decryptedData []byte

	for i := 0; i < len(ciphertext); i += keySize {
		end := i + keySize
		if end > len(ciphertext) {
			end = len(ciphertext)
		}

		chunk, err := rsa.DecryptPKCS1v15(rand.Reader, privKey, ciphertext[i:end])
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt chunk: %w", err)
		}
		decryptedData = append(decryptedData, chunk...)
	}

	return decryptedData, nil
}

// ApplyFabricToken fetches the authentication token required to make API calls to Telebirr.
func (a *TelebirrAdapter) ApplyFabricToken(ctx context.Context) (string, error) {
	reqBody := map[string]string{
		"appSecret": a.config.AppSecret,
	}
	reqBytes, _ := json.Marshal(reqBody)

	// In the snippet, URL is config.baseUrl + "/payment/v1/token"
	req, err := http.NewRequestWithContext(ctx, "POST", a.config.BaseURL+"/payment/v1/token", bytes.NewBuffer(reqBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-APP-Key", a.config.FabricAppID)

	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to apply fabric token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to apply fabric token, status code: %d", resp.StatusCode)
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("failed to decode fabric token response: %w", err)
	}

	// Telebirr token might be at result["token"] or result["payload"].token depending on API version.
	if token, ok := result["token"].(string); ok && token != "" {
		return token, nil
	}
	if payload, ok := result["payload"].(map[string]interface{}); ok {
		if token, ok := payload["token"].(string); ok && token != "" {
			return token, nil
		}
	}

	// If the structure is unknown, just return it as a stringified json for debugging
	resultBytes, _ := json.Marshal(result)
	return string(resultBytes), errors.New("could not find token in response")
}

// buildSignString creates the concatenated string for RSA signing by sorting keys alphabetically
func buildSignString(req map[string]interface{}) string {
	keys := make([]string, 0, len(req))
	for k := range req {
		if k != "sign" && k != "sign_type" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		val := req[k]
		var valStr string
		switch v := val.(type) {
		case string:
			valStr = v
		case map[string]interface{}, map[string]string:
			b, _ := json.Marshal(v)
			valStr = string(b)
		default:
			b, _ := json.Marshal(v)
			valStr = string(b)
		}
		if valStr != "" {
			parts = append(parts, fmt.Sprintf("%s=%s", k, valStr))
		}
	}
	return strings.Join(parts, "&")
}

// Collect creates a Telebirr pre-order. The payer completes it on Telebirr's
// hosted page (RedirectURL); the result arrives as a signed notification.
// ExternalRef is the merch_order_id, which the notification carries.
func (a *TelebirrAdapter) Collect(ctx context.Context, cr domain.CollectRequest) (domain.Result, error) {
	paymentID, amount, currency := cr.Ref, cr.Amount, cr.Currency
	log.Printf("[TELEBIRR] Initiating payment request for PaymentID=%s, Amount=%d, Currency=%s\n", paymentID, amount, currency)

	if a.config.AppID == "" {
		return failed(fmt.Errorf("telebirr not configured"))
	}
	if !strings.EqualFold(currency, "ETB") {
		return failed(fmt.Errorf("telebirr collects ETB only, got %s", currency))
	}

	// 1. Get Fabric Token
	token, err := a.ApplyFabricToken(ctx)
	if err != nil {
		return failed(fmt.Errorf("failed to get fabric token: %w", err))
	}

	amountStr, err := money.FormatMajor(amount, currency)
	if err != nil {
		return failed(err)
	}
	timestamp := fmt.Sprintf("%d", time.Now().Unix())
	nonceStr := uuid.New().String()

	cleanOrderID := strings.ReplaceAll(paymentID, "-", "")
	bizContent := map[string]interface{}{
		"notify_url":            a.config.NotifyURL,
		"trade_type":            "InApp",
		"appid":                 a.config.AppID,
		"merch_code":            a.config.ShortCode,
		"merch_order_id":        cleanOrderID,
		"title":                 "Payment Request",
		"total_amount":          amountStr,
		"trans_currency":        "ETB",
		"timeout_express":       "120m",
		"business_type":         "BuyGoods",
		"payee_identifier":      a.config.ShortCode,
		"payee_identifier_type": "04",
		"payee_type":            "5000",
		"redirect_url":          a.config.ReturnURL,
	}

	reqObj := map[string]interface{}{
		"timestamp":   timestamp,
		"nonce_str":   nonceStr,
		"method":      "payment.preorder",
		"version":     "1.0",
		"biz_content": bizContent,
	}

	// Sign
	signString := buildSignString(reqObj)
	signature, err := a.sign(signString)
	if err != nil {
		return failed(fmt.Errorf("failed to sign payload: %w", err))
	}

	reqObj["sign"] = signature
	reqObj["sign_type"] = "SHA256WithRSA"

	reqBodyBytes, _ := json.Marshal(reqObj)

	req, err := http.NewRequestWithContext(ctx, "POST", a.config.BaseURL+"/payment/v1/merchant/preOrder", bytes.NewBuffer(reqBodyBytes))
	if err != nil {
		return failed(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-APP-Key", a.config.FabricAppID)
	req.Header.Set("Authorization", token)

	resp, err := a.client.Do(req)
	if err != nil {
		log.Printf("[TELEBIRR] Request failed: %v", err)
		return unknown(err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	log.Printf("[TELEBIRR] Response Status %d: %s", resp.StatusCode, string(respBody))

	if resp.StatusCode != http.StatusOK {
		r, err := asyncOutcome("telebirr pre-order", resp.StatusCode, cleanOrderID)
		if err == nil { // accepted, but without the answer that carries the payment page
			return unknown(fmt.Errorf("telebirr pre-order: HTTP %d", resp.StatusCode))
		}
		return r, err
	}

	// Try to extract toPayUrl or prepay_id from response
	var respData struct {
		Code   interface{} `json:"code"`
		Msg    string      `json:"msg"`
		Result string      `json:"result"`
		Data   struct {
			ToPayUrl string `json:"toPayUrl"`
		} `json:"data"`
		BizContent struct {
			PrepayID     string `json:"prepay_id"`
			MerchOrderID string `json:"merch_order_id"`
		} `json:"biz_content"`
	}

	if err := json.Unmarshal(respBody, &respData); err == nil {
		codeStr := fmt.Sprintf("%v", respData.Code)
		log.Printf("[TELEBIRR_DEBUG] Parsed Code: %s, Result: %s, ToPayUrl: %s, PrepayID: %s", codeStr, respData.Result, respData.Data.ToPayUrl, respData.BizContent.PrepayID)
		if codeStr == "200" || codeStr == "0" || respData.Result == "SUCCESS" {
			if respData.Data.ToPayUrl != "" {
				return domain.Result{Status: domain.StatusPending, ExternalRef: cleanOrderID, RedirectURL: respData.Data.ToPayUrl}, nil
			}
			if respData.BizContent.PrepayID != "" {
				toPayUrl := fmt.Sprintf("%s/payment/v1/toPayUrl?prepay_id=%s", a.config.BaseURL, respData.BizContent.PrepayID)
				return domain.Result{Status: domain.StatusPending, ExternalRef: cleanOrderID, RedirectURL: toPayUrl}, nil
			}
		} else if respData.Code != nil || respData.Result != "" {
			return failed(fmt.Errorf("telebirr refused the pre-order: %s %s", codeStr, respData.Msg))
		}
	} else {
		log.Printf("[TELEBIRR] JSON Unmarshal error: %v", err)
	}

	// No page to send the payer to, and no refusal either.
	return unknown(errors.New("telebirr pre-order: the answer has no payment page"))
}

// Refund asks Telebirr to refund an earlier order. Never SUCCESS here: the
// final state comes from Telebirr's notification.
// The request format must be confirmed against Telebirr's current merchant API
// (immersion, 3.2): it is unverified against a live sandbox.
func (a *TelebirrAdapter) Refund(ctx context.Context, rr domain.RefundRequest) (domain.Result, error) {
	refundID, amount, currency := rr.Ref, rr.Amount, rr.Currency
	log.Printf("[TELEBIRR] Initiating refund request for RefundID=%s, Amount=%d, Currency=%s\n", refundID, amount, currency)

	if a.config.AppID == "" {
		return failed(fmt.Errorf("telebirr refund credentials not configured"))
	}
	if rr.OriginalExternalRef == "" {
		return failed(fmt.Errorf("telebirr refund needs the original merch_order_id"))
	}

	amountStr, err := money.FormatMajor(amount, currency)
	if err != nil {
		return failed(err)
	}

	payloadMap := map[string]string{
		"appId":        a.config.AppID,
		"appKey":       a.config.AppKey,
		"nonce":        fmt.Sprintf("%d", time.Now().UnixNano()),
		"outRefundNo":  refundID,
		"outTradeNo":   rr.OriginalExternalRef,
		"refundAmount": amountStr,
		"timestamp":    fmt.Sprintf("%d", time.Now().UnixNano()/int64(time.Millisecond)),
	}

	payloadJSON, _ := json.Marshal(payloadMap)
	payloadStr := string(payloadJSON)

	signature, err := a.sign(payloadStr)
	if err != nil {
		log.Printf("[TELEBIRR] Failed to sign payload: %v", err)
		return failed(err)
	}

	encryptedPayload, err := a.encrypt(payloadJSON)
	if err != nil {
		log.Printf("[TELEBIRR] Failed to encrypt payload: %v", err)
		return failed(err)
	}

	reqBody := map[string]string{
		"appid": a.config.AppID,
		"sign":  signature,
		"ussd":  encryptedPayload,
	}
	reqBodyBytes, _ := json.Marshal(reqBody)

	req, err := http.NewRequestWithContext(ctx, "POST", a.config.BaseURL+"/refund", bytes.NewBuffer(reqBodyBytes))
	if err != nil {
		return failed(err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		log.Printf("[TELEBIRR] Request failed: %v", err)
		return unknown(err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	log.Printf("[TELEBIRR] Response Status %d: %s", resp.StatusCode, string(respBody))

	// An accepted request is not a completed refund.
	return asyncOutcome("telebirr refund", resp.StatusCode, "")
}

// Payout: Telebirr B2C is not integrated yet (partner API confirmed in 3.2).
func (a *TelebirrAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	return failed(domain.ErrNotSupported)
}

// QueryStatus: Telebirr's order query is not integrated yet (3.2). Payments are
// resolved by the signed notification; an unanswered one stays pending.
func (a *TelebirrAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	return notSupported(req.Operation)
}

// VerifyCallback checks Telebirr's SHA256withRSA signature over the sorted
// key=value string of the notification.
func (a *TelebirrAdapter) VerifyCallback(ctx context.Context, req domain.CallbackRequest) (domain.CallbackEvent, error) {
	var ev domain.CallbackEvent
	var fields map[string]any
	if err := decodeJSON(req.Body, &fields); err != nil {
		return ev, err
	}
	sign := text(fields["sign"])
	if err := callbackauth.VerifyRSA(callbackauth.SignString(fields, "sign", "sign_type"), sign, a.config.PublicKey); err != nil {
		return ev, err
	}
	ev = domain.CallbackEvent{
		Ref:         text(fields["outTradeNo"]),
		Status:      callbackStatus(text(fields["tradeStatus"])),
		ExternalRef: text(fields["tradeNo"]),
		PaidAmount:  text(fields["totalAmount"]),
	}
	if ev.ExternalRef == "" {
		ev.ExternalRef = text(fields["transactionNo"])
	}
	return ev, nil
}

func (a *TelebirrAdapter) CallbackAck() domain.CallbackAck {
	return domain.CallbackAck{
		Accepted: map[string]any{"code": 0, "msg": "success"},
		Rejected: map[string]any{"code": 1, "msg": "rejected"},
	}
}

func (a *TelebirrAdapter) Capabilities() domain.Capabilities {
	return domain.Capabilities{
		Operations: []string{domain.OpCollect, domain.OpRefund},
		Schemes:    []string{"telebirr_et"}, Countries: []string{"ET"}, Currencies: []string{"ETB"},
		Async: true,
	}
}

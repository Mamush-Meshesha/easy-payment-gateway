package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"payment-gateway/go-callbackauth"
	"payment-gateway/go-money"
	"payment-gateway/go-msisdn"
	"payment-gateway/provider-service/internal/domain"
)

type MPesaConfig struct {
	BaseURL            string
	ConsumerKey        string
	ConsumerSecret     string
	PassKey            string
	ShortCode          string
	PartyB             string
	CallbackURL        string
	InitiatorName      string
	SecurityCredential string
	// ResultURL / TimeoutURL receive Daraja's asynchronous results for reversals
	// and B2C payouts (all four initiator values are set together, or none).
	ResultURL  string
	TimeoutURL string
	// CallbackTokenSecret signs the per-payment token in CallbackURL.
	CallbackTokenSecret string
}

type MPesaAdapter struct {
	config      MPesaConfig
	client      *http.Client
	mu          sync.RWMutex
	cachedToken string
	tokenExpiry time.Time
	// results holds the B2C/reversal results Daraja posts to ResultURL.
	// Without it, payout and refund status stays unknown.
	results domain.AsyncResultStore
}

// UseResultStore lets QueryStatus answer for payouts and refunds.
func (a *MPesaAdapter) UseResultStore(s domain.AsyncResultStore) { a.results = s }

// GeneratePassword computes the base64 encoded password for Safaricom Daraja STK Push:
// base64(BusinessShortCode + PassKey + Timestamp)
func GeneratePassword(shortCode, passKey, timestamp string) string {
	raw := fmt.Sprintf("%s%s%s", shortCode, passKey, timestamp)
	return base64.StdEncoding.EncodeToString([]byte(raw))
}

// NewMPesaAdapter builds the adapter from a validated config (MPesaConfigFromEnv).
func NewMPesaAdapter(cfg MPesaConfig) domain.ProviderAdapter {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")

	return &MPesaAdapter{
		config: cfg,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// GetAccessToken retrieves an OAuth 2.0 access token using Basic Auth against Daraja OAuth endpoint
func (a *MPesaAdapter) GetAccessToken(ctx context.Context) (string, error) {
	a.mu.RLock()
	if a.cachedToken != "" && time.Now().Before(a.tokenExpiry) {
		token := a.cachedToken
		a.mu.RUnlock()
		return token, nil
	}
	a.mu.RUnlock()

	a.mu.Lock()
	defer a.mu.Unlock()

	// Double check after lock
	if a.cachedToken != "" && time.Now().Before(a.tokenExpiry) {
		return a.cachedToken, nil
	}

	if a.config.ConsumerKey == "" || a.config.ConsumerSecret == "" {
		return "", fmt.Errorf("mpesa consumer key or secret not configured")
	}

	authURL := fmt.Sprintf("%s/oauth/v1/generate?grant_type=client_credentials", a.config.BaseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", authURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create oauth request: %w", err)
	}

	req.SetBasicAuth(a.config.ConsumerKey, a.config.ConsumerSecret)
	req.Header.Set("Accept", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch oauth token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("oauth request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken string      `json:"access_token"`
		ExpiresIn   interface{} `json:"expires_in"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", fmt.Errorf("failed to decode oauth response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("received empty access token from safaricom daraja")
	}

	// Parse expires_in (can be int or string e.g. "3599")
	expiresSeconds := 3599
	switch v := tokenResp.ExpiresIn.(type) {
	case float64:
		expiresSeconds = int(v)
	case string:
		if sec, err := strconv.Atoi(v); err == nil {
			expiresSeconds = sec
		}
	}

	// Buffer expiry by 60 seconds to prevent race conditions
	expiryDuration := time.Duration(expiresSeconds-60) * time.Second
	if expiryDuration < time.Minute {
		expiryDuration = 30 * time.Minute
	}

	a.cachedToken = tokenResp.AccessToken
	a.tokenExpiry = time.Now().Add(expiryDuration)

	log.Printf("[M-PESA] Successfully fetched OAuth token (expires in %v)", expiryDuration)
	return a.cachedToken, nil
}

// partyPhone returns a payer's or payee's number in Daraja format. There is no
// fallback: a prompt or payout to a default number would reach the wrong person.
// This adapter is Safaricom Ethiopia's Daraja; a party in another country needs
// that country's adapter.
func partyPhone(p domain.Payer) (string, error) {
	country := p.Country
	if country == "" {
		country = "ET"
	}
	if !strings.EqualFold(country, "ET") {
		return "", fmt.Errorf("mpesa: country %q not served by this adapter", p.Country)
	}
	phone, err := msisdn.Normalize(p.Msisdn, country)
	if err != nil {
		return "", fmt.Errorf("mpesa: %w", err)
	}
	return phone, nil
}

// darajaResponse covers the fields Daraja uses across STK push, STK query,
// reversal and B2C answers.
type darajaResponse struct {
	CheckoutRequestID string      `json:"CheckoutRequestID"`
	ConversationID    string      `json:"ConversationID"`
	ResponseCode      interface{} `json:"ResponseCode"`
	ResultCode        interface{} `json:"ResultCode"`
	ResultDesc        string      `json:"ResultDesc"`
	ErrorCode         string      `json:"errorCode"`
	ErrorMessage      string      `json:"errorMessage"`
}

func code(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

// post sends an authenticated JSON request to Daraja. A transport error means
// the request may or may not have arrived: callers report UNKNOWN.
func (a *MPesaAdapter) post(ctx context.Context, path string, payload interface{}) (int, darajaResponse, error) {
	var out darajaResponse
	token, err := a.GetAccessToken(ctx)
	if err != nil {
		return 0, out, fmt.Errorf("mpesa token: %w", err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, out, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", a.config.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, out, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, out, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(respBody, &out)
	log.Printf("[M-PESA] %s -> HTTP %d %s", path, resp.StatusCode, string(respBody))
	return resp.StatusCode, out, nil
}

func (a *MPesaAdapter) wholeUnits(amount int64, currency string) (int64, error) {
	// Daraja takes whole major units only. Never round: a different amount than
	// the payment would fail the callback's amount check.
	amt, err := money.WholeUnits(amount, currency)
	if err != nil || amt <= 0 {
		return 0, fmt.Errorf("mpesa requires a positive whole-unit amount, got %d minor units of %s", amount, currency)
	}
	return amt, nil
}

func (a *MPesaAdapter) initiatorReady() error {
	if a.config.InitiatorName == "" || a.config.SecurityCredential == "" || a.config.ResultURL == "" || a.config.TimeoutURL == "" {
		return fmt.Errorf("mpesa initiator (MPESA_INITIATOR_NAME, MPESA_SECURITY_CREDENTIAL, MPESA_RESULT_URL, MPESA_TIMEOUT_URL) not configured")
	}
	return nil
}

func (a *MPesaAdapter) stkPassword() (password, timestamp string) {
	timestamp = time.Now().UTC().Format("20060102150405")
	return GeneratePassword(a.config.ShortCode, a.config.PassKey, timestamp), timestamp
}

// Collect sends an STK Push (Lipa na M-Pesa Online) to the payer's phone.
// ExternalRef is the CheckoutRequestID, used by QueryStatus.
func (a *MPesaAdapter) Collect(ctx context.Context, req domain.CollectRequest) (domain.Result, error) {
	phone, err := partyPhone(req.Payer)
	if err != nil {
		return failed(err)
	}
	if a.config.ConsumerKey == "" {
		return failed(fmt.Errorf("mpesa not configured"))
	}
	amt, err := a.wholeUnits(req.Amount, req.Currency)
	if err != nil {
		return failed(err)
	}
	// Daraja does not sign callbacks, so the callback URL carries a per-payment
	// HMAC token that VerifyCallback checks (CALLBACK_TOKEN_SECRET).
	callbackURL, err := mpesaCallbackURL(a.config.CallbackURL, req.Ref, a.config.CallbackTokenSecret)
	if err != nil {
		return failed(err)
	}
	if _, err := a.GetAccessToken(ctx); err != nil {
		// No STK push was sent: fail now instead of leaving it PENDING forever.
		return failed(fmt.Errorf("mpesa token: %w", err))
	}

	accountRef := strings.ReplaceAll(req.Ref, "-", "")
	if len(accountRef) > 12 {
		accountRef = accountRef[:12]
	}
	password, timestamp := a.stkPassword()
	status, res, err := a.post(ctx, "/mpesa/stkpush/v1/processrequest", map[string]interface{}{
		"BusinessShortCode": a.config.ShortCode,
		"Password":          password,
		"Timestamp":         timestamp,
		"TransactionType":   "CustomerPayBillOnline",
		"Amount":            amt,
		"PartyA":            phone,
		"PartyB":            a.config.PartyB,
		"PhoneNumber":       phone,
		"CallBackURL":       callbackURL,
		"AccountReference":  accountRef,
		"TransactionDesc":   "Pay " + accountRef,
	})
	if err != nil {
		return unknown(err)
	}
	if code(res.ResponseCode) == "0" {
		return domain.Result{Status: domain.StatusPending, ExternalRef: res.CheckoutRequestID}, nil
	}
	if res.ErrorCode != "" || (status >= 400 && status < 500) {
		return failed(fmt.Errorf("mpesa STK push rejected (HTTP %d) %s: %s", status, res.ErrorCode, res.ErrorMessage))
	}
	return unknown(fmt.Errorf("mpesa STK push: unexpected answer HTTP %d", status))
}

// stkStillProcessing: Daraja answers a query for an STK push that is not
// finished yet with this error code.
const stkStillProcessing = "500.001.1001"

// QueryStatus resolves an STK push (Collect) with the STK Push Query API.
// Reversal and B2C results only arrive at MPESA_RESULT_URL, so those are UNKNOWN here.
func (a *MPesaAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	if req.Operation == domain.OpPayout || req.Operation == domain.OpRefund {
		return a.storedResult(ctx, req)
	}
	if req.Operation != domain.OpCollect {
		return notSupported(req.Operation)
	}
	if req.ExternalRef == "" {
		return unknown(fmt.Errorf("mpesa query: CheckoutRequestID required"))
	}
	password, timestamp := a.stkPassword()
	status, res, err := a.post(ctx, "/mpesa/stkpushquery/v1/query", map[string]interface{}{
		"BusinessShortCode": a.config.ShortCode,
		"Password":          password,
		"Timestamp":         timestamp,
		"CheckoutRequestID": req.ExternalRef,
	})
	if err != nil {
		return unknown(err)
	}
	pending := domain.Result{Status: domain.StatusPending, ExternalRef: req.ExternalRef}
	switch rc := code(res.ResultCode); {
	case res.ErrorCode == stkStillProcessing || rc == "4999":
		return pending, nil
	case rc == "0":
		return domain.Result{Status: domain.StatusSuccess, ExternalRef: req.ExternalRef}, nil
	case rc != "" && status == http.StatusOK:
		// Any other result code is final: cancelled (1032), timed out (1037),
		// insufficient funds (1), wrong PIN (2001) ...
		return domain.Result{Status: domain.StatusFailed, ExternalRef: req.ExternalRef}, fmt.Errorf("mpesa: %s (%s)", res.ResultDesc, rc)
	default:
		return unknown(fmt.Errorf("mpesa query: HTTP %d %s %s", status, res.ErrorCode, res.ErrorMessage))
	}
}

// Refund sends a Transaction Reversal of the original M-Pesa receipt.
// Never SUCCESS here: Daraja answers asynchronously at MPESA_RESULT_URL.
func (a *MPesaAdapter) Refund(ctx context.Context, req domain.RefundRequest) (domain.Result, error) {
	if err := a.initiatorReady(); err != nil {
		return failed(err)
	}
	if req.OriginalExternalRef == "" {
		return failed(fmt.Errorf("mpesa reversal needs the original M-Pesa receipt"))
	}
	amt, err := a.wholeUnits(req.Amount, req.Currency)
	if err != nil {
		return failed(err)
	}
	resultURL, timeoutURL, err := a.resultURLs(domain.OpRefund, req.Ref)
	if err != nil {
		return failed(err)
	}
	if _, err := a.GetAccessToken(ctx); err != nil {
		return failed(fmt.Errorf("mpesa token: %w", err)) // nothing was sent
	}
	status, res, err := a.post(ctx, "/mpesa/reversal/v1/request", map[string]interface{}{
		"Initiator":              a.config.InitiatorName,
		"SecurityCredential":     a.config.SecurityCredential,
		"CommandID":              "TransactionReversal",
		"TransactionID":          req.OriginalExternalRef,
		"Amount":                 amt,
		"ReceiverParty":          a.config.ShortCode,
		"RecieverIdentifierType": "11", // Daraja's spelling
		"ResultURL":              resultURL,
		"QueueTimeOutURL":        timeoutURL,
		"Remarks":                "Refund " + req.Ref,
		"Occasion":               "Customer Refund",
	})
	if err != nil {
		return unknown(err)
	}
	if status == http.StatusOK && code(res.ResponseCode) != "0" {
		return failed(fmt.Errorf("mpesa reversal rejected: %s %s", res.ErrorCode, res.ErrorMessage))
	}
	return asyncOutcome("mpesa reversal", status, res.ConversationID)
}

// Payout sends a B2C BusinessPayment to the payee's M-Pesa account.
// Never SUCCESS here: the result arrives at MPESA_RESULT_URL.
func (a *MPesaAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	if err := a.initiatorReady(); err != nil {
		return failed(err)
	}
	phone, err := partyPhone(req.Payee)
	if err != nil {
		return failed(err)
	}
	amt, err := a.wholeUnits(req.Amount, req.Currency)
	if err != nil {
		return failed(err)
	}
	resultURL, timeoutURL, err := a.resultURLs(domain.OpPayout, req.Ref)
	if err != nil {
		return failed(err)
	}
	if _, err := a.GetAccessToken(ctx); err != nil {
		return failed(fmt.Errorf("mpesa token: %w", err)) // nothing was sent
	}
	status, res, err := a.post(ctx, "/mpesa/b2c/v1/paymentrequest", map[string]interface{}{
		"InitiatorName":      a.config.InitiatorName,
		"SecurityCredential": a.config.SecurityCredential,
		"CommandID":          "BusinessPayment",
		"Amount":             amt,
		"PartyA":             a.config.ShortCode,
		"PartyB":             phone,
		"Remarks":            "Payout " + req.Ref,
		"QueueTimeOutURL":    timeoutURL,
		"ResultURL":          resultURL,
		"Occasion":           req.Ref,
	})
	if err != nil {
		return unknown(err)
	}
	if status == http.StatusOK && code(res.ResponseCode) != "0" {
		return failed(fmt.Errorf("mpesa B2C rejected: %s %s", res.ErrorCode, res.ErrorMessage))
	}
	return asyncOutcome("mpesa B2C", status, res.ConversationID)
}

// mpesaCallbackURL appends payment_id and its HMAC token to the configured callback URL.
func mpesaCallbackURL(base, paymentID, secret string) (string, error) {
	if base == "" {
		return "", fmt.Errorf("MPESA_CALLBACK_URL not configured")
	}
	token, err := callbackauth.Token(secret, paymentID)
	if err != nil {
		return "", fmt.Errorf("CALLBACK_TOKEN_SECRET not configured: %w", err)
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("invalid MPESA_CALLBACK_URL: %w", err)
	}
	q := u.Query()
	q.Set("payment_id", paymentID)
	q.Set("token", token)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// MPesaResultToken authenticates Daraja's result for one operation: Daraja does
// not sign results, so each request gets its own HMAC token in the URL.
func MPesaResultToken(secret, operation, ref string) (string, error) {
	return callbackauth.Token(secret, "mpesa-result:"+operation+":"+ref)
}

// VerifyMPesaResultToken checks a token made by MPesaResultToken.
func VerifyMPesaResultToken(secret, operation, ref, token string) error {
	return callbackauth.VerifyToken(secret, "mpesa-result:"+operation+":"+ref, token)
}

// resultURLs adds the operation, our reference and its token to ResultURL and
// TimeoutURL, so the result can be matched and trusted.
func (a *MPesaAdapter) resultURLs(operation, ref string) (string, string, error) {
	if ref == "" {
		return "", "", fmt.Errorf("mpesa: reference required")
	}
	token, err := MPesaResultToken(a.config.CallbackTokenSecret, operation, ref)
	if err != nil {
		return "", "", fmt.Errorf("CALLBACK_TOKEN_SECRET not configured: %w", err)
	}
	with := func(base string) (string, error) {
		u, err := url.Parse(base)
		if err != nil {
			return "", fmt.Errorf("invalid M-Pesa result URL: %w", err)
		}
		q := u.Query()
		q.Set("op", operation)
		q.Set("ref", ref)
		q.Set("token", token)
		u.RawQuery = q.Encode()
		return u.String(), nil
	}
	resultURL, err := with(a.config.ResultURL)
	if err != nil {
		return "", "", err
	}
	timeoutURL, err := with(a.config.TimeoutURL)
	return resultURL, timeoutURL, err
}

// storedResult answers a payout/refund status query from the result Daraja
// posted. No result yet → PENDING; a result for another request → UNKNOWN.
func (a *MPesaAdapter) storedResult(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	if a.results == nil {
		return unknown(fmt.Errorf("mpesa: no result store configured"))
	}
	r, err := a.results.Get(ctx, req.Ref)
	if err != nil {
		return unknown(err)
	}
	if r == nil {
		return domain.Result{Status: domain.StatusPending, ExternalRef: req.ExternalRef}, nil
	}
	if r.Operation != req.Operation || (req.ExternalRef != "" && r.ExternalRef != req.ExternalRef) {
		return unknown(fmt.Errorf("mpesa: stored result for %s does not match the request", req.Ref))
	}
	switch r.Status {
	case domain.StatusSuccess:
		return domain.Result{Status: domain.StatusSuccess, ExternalRef: r.ReceiptRef}, nil
	case domain.StatusFailed:
		return domain.Result{Status: domain.StatusFailed, ExternalRef: r.ExternalRef}, fmt.Errorf("mpesa: %s (%s)", r.ResultDesc, r.ResultCode)
	}
	return unknown(fmt.Errorf("mpesa: stored result has status %q", r.Status))
}

// VerifyCallback authenticates an STK push callback with the per-payment token
// that Collect put in the CallBackURL, because Daraja does not sign callbacks.
func (a *MPesaAdapter) VerifyCallback(ctx context.Context, req domain.CallbackRequest) (domain.CallbackEvent, error) {
	var ev domain.CallbackEvent
	paymentID := req.Query.Get("payment_id")
	if err := callbackauth.VerifyToken(a.config.CallbackTokenSecret, paymentID, req.Query.Get("token")); err != nil {
		return ev, err
	}
	var payload struct {
		Body struct {
			StkCallback *struct {
				CheckoutRequestID string `json:"CheckoutRequestID"`
				ResultCode        any    `json:"ResultCode"`
				CallbackMetadata  struct {
					Item []struct {
						Name  string `json:"Name"`
						Value any    `json:"Value"`
					} `json:"Item"`
				} `json:"CallbackMetadata"`
			} `json:"stkCallback"`
		} `json:"Body"`
	}
	if err := decodeJSON(req.Body, &payload); err != nil {
		return ev, err
	}
	stk := payload.Body.StkCallback
	if stk == nil || text(stk.ResultCode) == "" {
		return ev, fmt.Errorf("%w: no stkCallback result", domain.ErrMalformedCallback)
	}
	ev = domain.CallbackEvent{Ref: paymentID, Status: domain.StatusFailed, ExternalRef: stk.CheckoutRequestID}
	if text(stk.ResultCode) == "0" {
		ev.Status = domain.StatusSuccess
	}
	for _, item := range stk.CallbackMetadata.Item {
		switch {
		case strings.EqualFold(item.Name, "MpesaReceiptNumber") && text(item.Value) != "":
			ev.ExternalRef = text(item.Value)
		case strings.EqualFold(item.Name, "Amount"):
			ev.PaidAmount = text(item.Value)
		}
	}
	return ev, nil
}

func (a *MPesaAdapter) CallbackAck() domain.CallbackAck {
	return domain.CallbackAck{
		Accepted: map[string]any{"ResultCode": 0, "ResultDesc": "Accepted"},
		Rejected: map[string]any{"ResultCode": 1, "ResultDesc": "Rejected"},
	}
}

// Capabilities: refunds and payouts need the initiator credentials.
func (a *MPesaAdapter) Capabilities() domain.Capabilities {
	ops := []string{domain.OpCollect, domain.OpQuery}
	if a.initiatorReady() == nil {
		ops = append(ops, domain.OpPayout, domain.OpRefund)
	}
	return domain.Capabilities{
		Operations: ops,
		Schemes:    []string{"mpesa_et"}, Countries: []string{"ET"}, Currencies: []string{"ETB"},
		Async: true,
	}
}

// ParseResult reads the result Daraja posts for a B2C payout or a reversal.
// ResultCode 0 is success; any other code is a final failure. A success without
// a receipt cannot be reconciled, so it settles nothing.
func (a *MPesaAdapter) ParseResult(op, ref string, body []byte) (*domain.AsyncResult, error) {
	return ParseMPesaResult(op, ref, body)
}

func ParseMPesaResult(op, ref string, body []byte) (*domain.AsyncResult, error) {
	var in struct {
		Result struct {
			ResultCode     any    `json:"ResultCode"`
			ResultDesc     string `json:"ResultDesc"`
			ConversationID string `json:"ConversationID"`
			TransactionID  string `json:"TransactionID"`
		} `json:"Result"`
	}
	if err := decodeJSON(body, &in); err != nil {
		return nil, err
	}
	rc := text(in.Result.ResultCode)
	if rc == "" {
		return nil, fmt.Errorf("%w: ResultCode missing", domain.ErrMalformedCallback)
	}
	desc := in.Result.ResultDesc
	if r := []rune(desc); len(r) > maxResultDesc {
		desc = string(r[:maxResultDesc])
	}
	out := &domain.AsyncResult{
		Ref: ref, Provider: "mpesa", Operation: op, ExternalRef: in.Result.ConversationID,
		Status: domain.StatusFailed, ResultCode: rc, ResultDesc: desc, ReceivedAt: time.Now(),
	}
	if rc == "0" {
		if in.Result.TransactionID == "" {
			return nil, nil
		}
		out.Status, out.ReceiptRef = domain.StatusSuccess, in.Result.TransactionID
	}
	return out, nil
}

const maxResultDesc = 255

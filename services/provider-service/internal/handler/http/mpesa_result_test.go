package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"payment-gateway/provider-service/internal/domain"
	handler "payment-gateway/provider-service/internal/handler/http"
	"payment-gateway/provider-service/internal/infrastructure/router"
	"payment-gateway/provider-service/internal/integration"
	"payment-gateway/provider-service/internal/repository"
)

const secret = "test-token-secret"

// mpesaWorld is a Daraja stub, an M-Pesa adapter using a real result store,
// and the provider-service router that receives Daraja's results.
type mpesaWorld struct {
	adapter domain.ProviderAdapter
	router  *gin.Engine
	sent    map[string]interface{}
}

func newMPesaWorld(t *testing.T) *mpesaWorld {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := &mpesaWorld{}
	daraja := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/v1/generate" {
			json.NewEncoder(rw).Encode(map[string]interface{}{"access_token": "tok", "expires_in": "3599"})
			return
		}
		w.sent = map[string]interface{}{}
		_ = json.NewDecoder(r.Body).Decode(&w.sent)
		json.NewEncoder(rw).Encode(map[string]interface{}{"ResponseCode": "0", "ConversationID": "AG_1"})
	}))
	t.Cleanup(daraja.Close)

	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&domain.AsyncResult{}); err != nil {
		t.Fatal(err)
	}
	store := repository.NewAsyncResultStore(db)
	a := integration.NewMPesaAdapter(integration.MPesaConfig{
		BaseURL: daraja.URL, ConsumerKey: "k", ConsumerSecret: "s", PassKey: "p", ShortCode: "174379", PartyB: "174379",
		CallbackURL: "https://gw.example/cb", CallbackTokenSecret: secret,
		InitiatorName: "initiator", SecurityCredential: "cred",
		ResultURL:  "https://gw.example/api/v1/providers/callbacks/mpesa/result",
		TimeoutURL: "https://gw.example/api/v1/providers/callbacks/mpesa/timeout",
	})
	a.(interface{ UseResultStore(domain.AsyncResultStore) }).UseResultStore(store)
	w.adapter = a
	w.router = router.SetupRouter(handler.NewProviderHandler(nil), handler.NewMPesaResultHandler(store, secret))
	return w
}

// post delivers a Daraja result to the URL the adapter sent (path and query).
func (w *mpesaWorld) post(t *testing.T, rawURL string, result map[string]interface{}) int {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{"Result": result})
	rec := httptest.NewRecorder()
	w.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, u.RequestURI(), bytes.NewReader(body)))
	return rec.Code
}

func (w *mpesaWorld) query(op, ref string) domain.Result {
	r, _ := w.adapter.QueryStatus(context.Background(), domain.QueryRequest{Operation: op, Ref: ref, ExternalRef: "AG_1"})
	return r
}

func TestMPesaB2C_ResultResolvesPayout(t *testing.T) {
	w := newMPesaWorld(t)
	r, err := w.adapter.Payout(context.Background(), domain.PayoutRequest{Ref: "po-1", Amount: 25000, Currency: "ETB",
		Environment: "LIVE", Payee: domain.Party{Msisdn: "0711223344", Country: "ET"}})
	if err != nil || r.Status != domain.StatusPending || r.ExternalRef != "AG_1" {
		t.Fatalf("payout %+v err=%v", r, err)
	}
	resultURL, _ := w.sent["ResultURL"].(string)
	timeoutURL, _ := w.sent["QueueTimeOutURL"].(string)

	if got := w.query(domain.OpPayout, "po-1"); got.Status != domain.StatusPending {
		t.Fatalf("before the result: %+v", got)
	}

	// A forged result (wrong token) is refused and changes nothing.
	forged, _ := url.Parse(resultURL)
	q := forged.Query()
	q.Set("token", "forged")
	forged.RawQuery = q.Encode()
	if code := w.post(t, forged.String(), map[string]interface{}{"ResultCode": 0, "ConversationID": "AG_1", "TransactionID": "X"}); code != http.StatusUnauthorized {
		t.Fatalf("forged result: %d", code)
	}
	// The token is bound to the reference: it cannot settle another payout.
	other, _ := url.Parse(resultURL)
	q = other.Query()
	q.Set("ref", "po-2")
	other.RawQuery = q.Encode()
	if code := w.post(t, other.String(), map[string]interface{}{"ResultCode": 0, "ConversationID": "AG_1", "TransactionID": "X"}); code != http.StatusUnauthorized {
		t.Fatalf("token reused for another ref: %d", code)
	}
	// A queue timeout says nothing about the outcome.
	if code := w.post(t, timeoutURL, map[string]interface{}{}); code != http.StatusOK || w.query(domain.OpPayout, "po-1").Status != domain.StatusPending {
		t.Fatalf("timeout must leave the payout pending: %d", code)
	}

	if code := w.post(t, resultURL, map[string]interface{}{"ResultCode": 0, "ResultDesc": "ok", "ConversationID": "AG_1", "TransactionID": "RCPT1"}); code != http.StatusOK {
		t.Fatalf("result: %d", code)
	}
	if got := w.query(domain.OpPayout, "po-1"); got.Status != domain.StatusSuccess || got.ExternalRef != "RCPT1" {
		t.Fatalf("after success: %+v", got)
	}
	// The first result wins: a later contradictory post is ignored.
	w.post(t, resultURL, map[string]interface{}{"ResultCode": 2001, "ConversationID": "AG_1"})
	if got := w.query(domain.OpPayout, "po-1"); got.Status != domain.StatusSuccess {
		t.Fatalf("result overwritten: %+v", got)
	}
}

func TestMPesaReversal_FailedResultFailsRefund(t *testing.T) {
	w := newMPesaWorld(t)
	r, err := w.adapter.Refund(context.Background(), domain.RefundRequest{Ref: "rf-1", OriginalExternalRef: "RCPT0",
		Amount: 10000, Currency: "ETB", Environment: "LIVE"})
	if err != nil || r.Status != domain.StatusPending {
		t.Fatalf("refund %+v err=%v", r, err)
	}
	resultURL, _ := w.sent["ResultURL"].(string)
	if code := w.post(t, resultURL, map[string]interface{}{"ResultCode": "R000002", "ResultDesc": "rejected", "ConversationID": "AG_1"}); code != http.StatusOK {
		t.Fatalf("result: %d", code)
	}
	if got := w.query(domain.OpRefund, "rf-1"); got.Status != domain.StatusFailed {
		t.Fatalf("got %+v", got)
	}
	// A refund token cannot be used as a payout result.
	if got := w.query(domain.OpPayout, "rf-1"); got.Status != domain.StatusUnknown {
		t.Fatalf("operation mismatch must be UNKNOWN, got %+v", got)
	}
}

func TestMPesaResult_SuccessWithoutReceiptStaysPending(t *testing.T) {
	w := newMPesaWorld(t)
	w.adapter.Payout(context.Background(), domain.PayoutRequest{Ref: "po-9", Amount: 100, Currency: "ETB",
		Environment: "LIVE", Payee: domain.Party{Msisdn: "0711223344", Country: "ET"}})
	resultURL, _ := w.sent["ResultURL"].(string)
	w.post(t, resultURL, map[string]interface{}{"ResultCode": 0, "ConversationID": "AG_1"})
	if got := w.query(domain.OpPayout, "po-9"); got.Status != domain.StatusPending {
		t.Fatalf("got %+v", got)
	}
}

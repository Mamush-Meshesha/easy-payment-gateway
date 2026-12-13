package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
	handler "payment-gateway/payment-service/internal/handler/http"
	"payment-gateway/payment-service/internal/repository"
)

func (a *xbApp) quote(t *testing.T, body map[string]interface{}) (handler.QuoteResponse, *httptest.ResponseRecorder) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", "/api/v1/quotes", bytes.NewReader(b))
	req.Header.Set("X-API-Key", "valid-key")
	w := httptest.NewRecorder()
	a.r.ServeHTTP(w, req)
	var q handler.QuoteResponse
	json.Unmarshal(w.Body.Bytes(), &q)
	return q, w
}

func errorCode(w *httptest.ResponseRecorder) string {
	var e struct {
		Error string `json:"error"`
	}
	json.Unmarshal(w.Body.Bytes(), &e)
	return e.Error
}

var xbQuote = map[string]interface{}{"amount": 100000, "currency": "KES", "payerCountry": "KE", "settlementCurrency": "ETB"}

// The payment gets exactly the quoted fee, rate and credit, also when prices
// changed in between, and a retry returns it instead of failing.
func TestQuote_CrossBorderPaymentGetsItsTerms(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	q, w := a.quote(t, xbQuote)
	// fee 100000 × 2.9% + 30 = 2930; 95000 × 97070 / 100000 = 92216.5, rounded down
	if w.Code != http.StatusCreated || q.PayerAmount != 100000 || q.Fee != 2930 || q.MerchantAmount != 92216 || q.MerchantCurrency != "ETB" ||
		q.FxRate != "0.95" || q.FxMargin != 5000 || q.CorridorID != "corridor-ke-et" || q.ExpiresAt.IsZero() {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if !a.route.requests[0].CheckOnly {
		t.Error("a quote must not reserve the corridor's daily limit")
	}
	a.pricing.err = errors.New("pricing is not asked again")
	extra := map[string]interface{}{"quoteId": q.QuoteID, "providerId": uuid.NewString()}
	for range 2 { // the second is a retry
		if w := a.create(t, "k1", extra); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
	p, _ := a.only(t)
	if p.Status != domain.StateSucceeded || p.FeeAmount != 2930 || p.SettlementAmount != 95000 || p.QuoteID == nil || *p.QuoteID != q.QuoteID {
		t.Fatalf("%+v", p)
	}
	a.prov.lastProvID = uuid.Nil
	if w := a.create(t, "k2", extra); w.Code != http.StatusUnprocessableEntity || a.prov.lastProvID != uuid.Nil {
		t.Errorf("a quote funds one payment: %d %s", w.Code, w.Body.String())
	}
}

func TestQuote_PaymentMustMatch(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	q, _ := a.quote(t, xbQuote)
	for field, value := range map[string]interface{}{
		"amount": 100001, "currency": "UGX", "settlementCurrency": "TZS", "payerCountry": "UG", "fxLockId": "fxlock_1",
	} {
		w := a.create(t, "k-"+field, map[string]interface{}{"quoteId": q.QuoteID, field: value})
		if w.Code != http.StatusUnprocessableEntity || errorCode(w) != "quote_mismatch" {
			t.Errorf("%s: %d %s", field, w.Code, w.Body.String())
		}
	}
	if w := a.create(t, "k-unknown", map[string]interface{}{"quoteId": uuid.New()}); errorCode(w) != "quote_invalid" {
		t.Errorf("unknown quote: %s", w.Body.String())
	}
	a.db.Model(&domain.Quote{}).Where("id = ?", q.QuoteID).Update("merchant_id", uuid.New())
	if w := a.create(t, "k-other", map[string]interface{}{"quoteId": q.QuoteID}); errorCode(w) != "quote_invalid" {
		t.Errorf("another merchant's quote: %s", w.Body.String())
	}
	a.db.Model(&domain.Quote{}).Where("id = ?", q.QuoteID).Updates(map[string]interface{}{"merchant_id": mockMerchantID, "expires_at": time.Now().Add(-time.Second)})
	if w := a.create(t, "k-expired", map[string]interface{}{"quoteId": q.QuoteID}); errorCode(w) != "quote_invalid" {
		t.Errorf("expired quote: %s", w.Body.String())
	}
	var n int64
	if a.db.Model(&domain.Payment{}).Count(&n); n != 0 {
		t.Errorf("%d payments were made", n)
	}
}

func TestQuote_Refusals(t *testing.T) {
	domestic := map[string]interface{}{"amount": 100000, "currency": "ETB", "paymentMethod": "TELEBIRR"}
	for name, c := range map[string]struct {
		body   map[string]interface{}
		change func(*xbApp)
		code   string
	}{
		"no price":            {body: domestic, change: func(a *xbApp) { a.pricing.err = domain.ErrNoPrice }, code: "price_unavailable"},
		"fee takes it all":    {body: map[string]interface{}{"amount": 20, "currency": "ETB", "paymentMethod": "TELEBIRR"}, code: "amount_too_small"},
		"method off":          {body: map[string]interface{}{"amount": 100, "currency": "ETB", "paymentMethod": "carrier_pigeon"}, code: "method_not_enabled"},
		"corridor refuses":    {body: xbQuote, change: func(a *xbApp) { a.route.refuse = domain.ErrNoCorridor }, code: "corridor_unavailable"},
		"no rate":             {body: xbQuote, change: func(a *xbApp) { a.fx.down = true }, code: "fx_quote_unavailable"},
		"no payer country":    {body: map[string]interface{}{"amount": 100, "currency": "KES", "settlementCurrency": "ETB"}, code: "validation_failed"},
		"no method":           {body: map[string]interface{}{"amount": 100, "currency": "ETB"}, code: "validation_failed"},
		"unsupported":         {body: map[string]interface{}{"amount": 100, "currency": "ZZZ", "paymentMethod": "TELEBIRR"}, code: "validation_failed"},
		"pricing unavailable": {body: domestic, change: func(a *xbApp) { a.pricing.err = errors.New("down") }, code: "internal_error"},
	} {
		a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
		if c.change != nil {
			c.change(a)
		}
		if _, w := a.quote(t, c.body); errorCode(w) != c.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	q, w := a.quote(t, domestic)
	if w.Code != http.StatusCreated || q.MerchantAmount != 97070 || q.MerchantCurrency != "ETB" || q.FxRate != "" || q.CorridorID != "" {
		t.Errorf("domestic: %d %s", w.Code, w.Body.String())
	}
	pay := map[string]interface{}{"quoteId": q.QuoteID, "currency": "ETB", "paymentMethod": "MPESA", "payerCountry": "", "settlementCurrency": ""}
	if w := a.create(t, "k1", pay); errorCode(w) != "quote_mismatch" {
		t.Errorf("another method: %s", w.Body.String())
	}
	pay["paymentMethod"] = "telebirr"
	if w := a.create(t, "k2", pay); w.Code != http.StatusOK {
		t.Errorf("domestic payment: %d %s", w.Code, w.Body.String())
	}
}

// Without a price the payer must not be charged (this used to leave the money
// taken and the payment waiting for a price).
func TestPayment_WithoutAPriceNeverReachesTheProvider(t *testing.T) {
	for _, priceErr := range []error{domain.ErrNoPrice, errors.New("pricing down")} {
		a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
		a.pricing.err = priceErr
		w := a.create(t, "k1", nil)
		if p, _ := a.only(t); w.Code != http.StatusUnprocessableEntity || p.Status != domain.StateFailed || a.prov.lastProvID != uuid.Nil || p.FeeAmount != 0 {
			t.Errorf("%v: %d %s provider called: %s", priceErr, w.Code, w.Body.String(), a.prov.lastProvID)
		}
	}
}

// A fee fixed at creation is the one posted, even if the price list changes
// before the payer approves.
func TestPayment_FeeIsFixedAtCreation(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "PENDING", externalRef: "r"}, true)
	if w := a.create(t, "k1", nil); w.Code != http.StatusAccepted {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	a.pricing.err = domain.ErrNoPrice
	p, _ := a.only(t)
	if err := a.orch.ResolvePaymentStatus(context.Background(), p.ID, "SUCCESS", p.ProviderID.String(), "tx"); err != nil {
		t.Fatal(err)
	}
	if p, _ = a.only(t); p.Status != domain.StateSucceeded || p.FeeAmount != 2930 {
		t.Errorf("status %s fee %d", p.Status, p.FeeAmount)
	}
}

func TestPruneQuotes_KeepsUsedOnes(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	used, _ := a.quote(t, xbQuote)
	a.quote(t, xbQuote)
	a.create(t, "k1", map[string]interface{}{"quoteId": used.QuoteID})
	n, err := repository.NewQuoteRepository(a.db).PruneQuotes(context.Background(), time.Now().Add(time.Hour))
	if err != nil || n != 1 {
		t.Errorf("pruned %d, err %v", n, err)
	}
}

// The corridor says which official rates the quote must show.
func TestQuote_ShowsTheOfficialRate(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	if q, _ := a.quote(t, xbQuote); len(q.OfficialRates) != 0 {
		t.Fatalf("not asked for: %+v", q.OfficialRates)
	}
	a.route.official = []domain.OfficialRate{{Currency: "ETB", Source: "nbe"}}
	q, _ := a.quote(t, xbQuote)
	if len(q.OfficialRates) != 1 || q.OfficialRates[0] != (domain.OfficialRate{Currency: "ETB", Source: "nbe", Rate: "1.1"}) {
		t.Fatalf("got %+v", q.OfficialRates)
	}
}

// The method is enough: its provider does not have to be named.
func TestPayment_DomesticByMethod(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	body := map[string]interface{}{"currency": "ETB", "paymentMethod": "carrier_pigeon", "providerId": nil, "payerCountry": "", "settlementCurrency": ""}
	if w := a.create(t, "k1", body); w.Code != http.StatusUnprocessableEntity || errorCode(w) != "method_not_enabled" {
		t.Errorf("method off: %d %s", w.Code, w.Body.String())
	}
	body["paymentMethod"] = "TELEBIRR"
	if w := a.create(t, "k2", body); w.Code != http.StatusOK || a.prov.lastProvID == uuid.Nil {
		t.Errorf("by method: %d %s, provider %s", w.Code, w.Body.String(), a.prov.lastProvID)
	}
}

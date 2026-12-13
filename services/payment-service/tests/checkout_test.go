package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
	handler "payment-gateway/payment-service/internal/handler/http"
)

func (a *xbApp) checkout(t *testing.T) string {
	t.Helper()
	w := a.newCheckout("c1", 95000)
	var s handler.CheckoutCreated
	json.Unmarshal(w.Body.Bytes(), &s)
	if w.Code != http.StatusCreated || s.URL != "https://pay.test/checkout/s/"+s.ID.String() {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	return "/api/v1/checkout/sessions/" + s.ID.String()
}

func (a *xbApp) newCheckout(key string, amount int64) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"amount": amount, "currency": "ETB", "merchantReference": "order-1", "returnUrl": "https://shop.test/done"})
	return post(a.r, "/api/v1/checkout/sessions", b, map[string]string{"X-API-Key": "valid-key", "Idempotency-Key": key})
}

func (a *xbApp) view(t *testing.T, path string) (v handler.CheckoutSessionView) {
	t.Helper()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", path, nil)
	a.r.ServeHTTP(w, req)
	json.Unmarshal(w.Body.Bytes(), &v)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	return v
}

func (a *xbApp) price(t *testing.T, path, country, currency, method string) (q handler.CheckoutQuote, w *httptest.ResponseRecorder) {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"country": country, "currency": currency, "method": method})
	w = post(a.r, path+"/quotes", b, nil)
	json.Unmarshal(w.Body.Bytes(), &q)
	return q, w
}

func (a *xbApp) payCheckout(path string, quote uuid.UUID, phone string, payer map[string]string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"quoteId": quote, "phone": phone, "payer": payer})
	return post(a.r, path+"/payments", b, nil)
}

func TestCheckout_PayFromAnotherCountry(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "PENDING"}, true)
	a.comply.details = []string{domain.DetailName, domain.DetailBirthDate}
	path := a.checkout(t)
	v := a.view(t, path)
	if len(v.Countries) != 2 || v.Countries[1].Phone.CallingCode != "254" || v.Countries[1].Methods[0].Code != "mpesa_ke" || len(v.Countries[1].Methods[0].Prefixes) == 0 || v.Payment != nil || v.Ended {
		t.Fatalf("%+v", v)
	}

	q, w := a.price(t, path, "KE", "KES", "mpesa_ke")
	// 95000 / 0.95 = 100000: the next whole shilling that covers it.
	if w.Code != http.StatusCreated || q.Amount != 100100 || q.Currency != "KES" || q.FxRate != "0.95" || len(q.PayerDetails) != 2 || q.ExpiresIn <= 0 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), `"fee`) {
		t.Error("a payer must not see what the merchant pays")
	}
	if a.comply.limitReq.PayerCountry != "KE" || a.comply.limitReq.Amount != 100100 {
		t.Errorf("compliance was asked %+v", a.comply.limitReq)
	}

	// What is wrong on the form makes no payment and keeps the quote.
	if w := a.payCheckout(path, q.QuoteID, "0712345671", nil); w.Code != http.StatusUnprocessableEntity || errorCode(w) != domain.CodeDetails {
		t.Errorf("without details: %d %s", w.Code, w.Body.String())
	}
	payer := map[string]string{"name": "Amina Otieno", "birthDate": "1990-04-01"}
	if w := a.payCheckout(path, q.QuoteID, "0911234567", payer); errorCode(w) != "phone_invalid" {
		t.Errorf("an Ethiopian number for Kenya: %d %s", w.Code, w.Body.String())
	}

	// Two taps at once make one payment.
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); a.payCheckout(path, q.QuoteID, "0712 345 671", payer) }()
	}
	wg.Wait()
	var n int64
	if a.db.Model(&domain.Payment{}).Count(&n); n != 1 {
		t.Fatalf("%d payments", n)
	}
	p, _ := a.only(t)
	if p.Status != domain.StatePending || p.Amount != 100100 || p.PayerMsisdn != "254712345671" || p.Scheme != "mpesa_ke" || p.CheckoutSessionID == nil ||
		p.MerchantReference != "order-1" || p.ReturnURL != "https://shop.test/done" || p.SettlementAmount < 95000 {
		t.Fatalf("%+v", p)
	}
	v = a.view(t, path)
	if v.Payment == nil || v.Payment.Status != domain.StatePending || v.Payment.MethodName != "M-Pesa" || len(v.Countries) != 0 {
		t.Errorf("%+v", v)
	}
	if _, w := a.price(t, path, "KE", "KES", "mpesa_ke"); w.Code != http.StatusConflict {
		t.Errorf("no other price while it is under way: %d", w.Code)
	}

	// After a failure the payer can try again, with a new price.
	a.db.Model(&p).UpdateColumn("status", domain.StateFailed)
	if w := a.payCheckout(path, q.QuoteID, "0712345671", payer); errorCode(w) != "quote_invalid" {
		t.Errorf("a quote funds one payment: %d %s", w.Code, w.Body.String())
	}
}

// A service that stopped before it asked a provider must not block the checkout.
func TestCheckout_PaymentThatNeverStarted(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "PENDING"}, true)
	path := a.checkout(t)
	q, _ := a.price(t, path, "KE", "KES", "mpesa_ke")
	a.payCheckout(path, q.QuoteID, "0712345671", nil)
	p, _ := a.only(t)
	a.db.Model(&p).UpdateColumn("status", domain.StateCreated)
	if v := a.view(t, path); v.Payment.Status != domain.StateCreated || len(v.Countries) != 0 {
		t.Fatalf("it may still be starting: %+v", v)
	}
	a.db.Model(&p).UpdateColumn("created_at", time.Now().Add(-time.Hour))
	if v := a.view(t, path); v.Payment.Status != domain.StateFailed || len(v.Countries) != 2 {
		t.Fatalf("%+v", v)
	}
	if p, _ := a.only(t); p.Status != domain.StateFailed {
		t.Errorf("%s", p.Status)
	}
}

func TestCheckout_PayAtHome(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "PENDING"}, true)
	path := a.checkout(t)
	home := a.view(t, path).Countries[0]
	if home.Country != "ET" || home.Methods[0].Code != "TELEBIRR" || home.Methods[0].Name != "telebirr" {
		t.Fatalf("%+v", home)
	}
	q, w := a.price(t, path, "ET", "ETB", "TELEBIRR")
	if q.Amount != 95000 || q.FxRate != "" || len(q.PayerDetails) != 0 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := a.payCheckout(path, q.QuoteID, "+251 911 234 567", nil); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if p, _ := a.only(t); p.IsCrossBorder || p.PayerMsisdn != "251911234567" || p.Scheme != "telebirr_et" {
		t.Errorf("%+v", p)
	}
}

func TestCheckout_Refuses(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	path := a.checkout(t)
	if w := a.newCheckout("c1", 95000); w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), strings.TrimPrefix(path, "/api/v1/checkout/sessions/")) {
		t.Errorf("the same request again gives the same checkout: %d %s", w.Code, w.Body.String())
	}
	if w := a.newCheckout("c1", 1); w.Code != http.StatusConflict {
		t.Errorf("same key, other amount: %d", w.Code)
	}
	for _, c := range [][3]string{{"NG", "NGN", "mpesa_ke"}, {"KE", "ETB", "mpesa_ke"}, {"KE", "KES", "telebirr_et"}} {
		if _, w := a.price(t, path, c[0], c[1], c[2]); errorCode(w) != "payer_option_unavailable" {
			t.Errorf("%v: %d %s", c, w.Code, w.Body.String())
		}
	}
	// A merchant's own quote, or another checkout's, is not for this one.
	foreign, _ := a.quote(t, xbQuote)
	if w := a.payCheckout(path, foreign.QuoteID, "0712345671", nil); errorCode(w) != "quote_invalid" {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	q, _ := a.price(t, path, "KE", "KES", "mpesa_ke")
	if w := a.create(t, "k1", map[string]any{"amount": q.Amount, "quoteId": q.QuoteID}); errorCode(w) != "quote_invalid" {
		t.Errorf("a payer's quote in the API: %d %s", w.Code, w.Body.String())
	}

	a.db.Model(&domain.CheckoutSession{}).Where("1 = 1").Update("expires_at", time.Now().Add(-time.Minute))
	if v := a.view(t, path); !v.Ended || len(v.Countries) != 0 {
		t.Errorf("%+v", v)
	}
	if w := a.payCheckout(path, q.QuoteID, "0712345671", nil); w.Code != http.StatusGone {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	var n int64
	if a.db.Model(&domain.Payment{}).Count(&n); n != 0 {
		t.Errorf("%d payments", n)
	}
}

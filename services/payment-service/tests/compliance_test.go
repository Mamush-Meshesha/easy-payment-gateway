package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/go-pii"
	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/infrastructure/grpcserver"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"
	pb "payment-gateway/payment-service/proto"
)

type fakeCompliance struct {
	answer domain.ComplianceAnswer
	err    error
	limit  string
	payer  domain.PayerDetails
	reason string
	asked  int

	limitReq domain.LimitRequest
	details  []string
}

func (f *fakeCompliance) CheckPayment(_ context.Context, _ *domain.Payment, payer domain.PayerDetails, reason string) (*domain.ComplianceAnswer, error) {
	f.asked++
	f.payer, f.reason = payer, reason
	if f.err != nil {
		return nil, f.err
	}
	a := f.answer
	return &a, nil
}

func (f *fakeCompliance) CheckLimit(_ context.Context, req domain.LimitRequest) (*domain.LimitAnswer, error) {
	f.limitReq = req
	return &domain.LimitAnswer{Refused: f.limit, PayerDetails: f.details}, f.err
}

func (a *xbApp) hold(t *testing.T) domain.Payment {
	t.Helper()
	a.comply.answer = domain.ComplianceAnswer{Action: domain.ComplianceReview, Message: "being checked"}
	if w := a.create(t, "held", map[string]interface{}{"payer": map[string]string{"name": "Amina Otieno", "birthDate": "1990-04-01"}}); w.Code != http.StatusAccepted {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	p, _ := a.only(t)
	if p.Status != domain.StateInReview || a.prov.lastProvID != uuid.Nil {
		t.Fatalf("%s: nothing may be collected while a payment is held", p.Status)
	}
	return p
}

func TestCompliance_HeldThenReleased(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	p := a.hold(t)
	if a.comply.payer.Name != "Amina Otieno" || a.comply.payer.BirthDate != "1990-04-01" {
		t.Errorf("asked about %+v", a.comply.payer)
	}
	var raw string
	a.db.Raw("SELECT payer_msisdn FROM payments").Scan(&raw)
	if !strings.HasPrefix(raw, "enc:") || p.PayerMsisdn != "0712345671" {
		t.Errorf("phone stored as %q, read as %q", raw, p.PayerMsisdn)
	}
	s := grpcserver.NewPaymentComplianceGrpcServer(repository.NewPaymentRepository(a.db), a.orch)
	for range 2 { // a decision may be sent again
		res, err := s.ResolveReview(context.Background(), &pb.ResolveReviewRequest{PaymentId: p.ID.String(), Release: true})
		if err != nil || res.Status != "SUCCEEDED" {
			t.Fatalf("%v %v", res, err)
		}
	}
	if len(a.ledgr.crossBorder) != 1 {
		t.Errorf("%d ledger entries", len(a.ledgr.crossBorder))
	}
	st, err := s.GetPaymentStatuses(context.Background(), &pb.GetPaymentStatusesRequest{PaymentIds: []string{p.ID.String(), uuid.NewString()}})
	if err != nil || len(st.Payments) != 1 || st.Payments[0].Status != "SUCCEEDED" {
		t.Errorf("%v %v", st, err)
	}
}

func TestCompliance_HeldThenNotCollected(t *testing.T) {
	for name, c := range map[string]struct {
		release bool
		change  func(*xbApp, domain.Payment)
	}{
		"refused": {false, func(*xbApp, domain.Payment) {}},
		"rate too old": {true, func(a *xbApp, p domain.Payment) {
			a.db.Model(&p).UpdateColumn("created_at", time.Now().Add(-2*time.Hour))
		}},
		"blocked by risk": {true, func(a *xbApp, _ domain.Payment) { a.risk.action = "BLOCK" }},
	} {
		a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
		p := a.hold(t)
		c.change(a, p)
		state, err := a.orch.ResolveReview(context.Background(), p.ID, c.release)
		if err != nil || state != domain.StateFailed || a.prov.lastProvID != uuid.Nil {
			t.Errorf("%s: %s %v", name, state, err)
		}
	}
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	p := a.hold(t)
	a.risk.err = errors.New("down")
	if state, err := a.orch.ResolveReview(context.Background(), p.ID, true); err == nil || state != domain.StateInReview {
		t.Errorf("without an answer from risk it stays held: %s %v", state, err)
	}
}

func TestCompliance_RefusedOrUnavailable(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.comply.answer = domain.ComplianceAnswer{Action: domain.ComplianceRefuse, Code: "payer_details_required", Message: "who pays?", Missing: []string{"payer.name"}}
	w := a.create(t, "k1", nil)
	var res domain.PaymentResponse
	json.Unmarshal(w.Body.Bytes(), &res)
	if w.Code != http.StatusUnprocessableEntity || res.Code != "payer_details_required" || len(res.Missing) != 1 || res.Status != domain.StateFailed {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	for _, c := range []fakeCompliance{{err: errors.New("down")}, {answer: domain.ComplianceAnswer{Action: "?"}}} {
		*a.comply = c
		if w := a.create(t, uuid.NewString(), nil); w.Code != http.StatusUnprocessableEntity || a.prov.lastProvID != uuid.Nil {
			t.Errorf("%d %s", w.Code, w.Body.String())
		}
	}
}

func TestCompliance_RiskReviewIsPassedOn(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.risk.action = "REVIEW"
	a.create(t, "k1", nil)
	if a.comply.reason != "mock" {
		t.Errorf("reason %q", a.comply.reason)
	}
}

func TestCompliance_LimitOfAQuote(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.comply.limit = "above the limit"
	if _, w := a.quote(t, xbQuote); w.Code != http.StatusUnprocessableEntity || errorCode(w) != "limit_exceeded" {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

func TestCompliance_CheckoutAsksForDetailsAgain(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "PENDING"}, false)
	p := domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Environment: "TEST", Amount: 5000, Currency: "ETB", PaymentMethod: "telebirr", Status: domain.StateInitiated, Version: 1}
	if err := a.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	pay := func() *httptest.ResponseRecorder {
		return post(a.r, "/api/v1/checkout/payments/"+p.ID.String()+"/process", []byte(`{"paymentMethod":"telebirr","payer":{"name":"Abebe Bikila"}}`), nil)
	}
	a.comply.answer = domain.ComplianceAnswer{Action: domain.ComplianceRefuse, Code: "payer_details_required", Message: "who pays?", Missing: []string{"payer.birthDate"}}
	if w := pay(); w.Code != http.StatusUnprocessableEntity || errorCode(w) != "payer_details_required" || !strings.Contains(w.Body.String(), "payer.birthDate") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	a.comply.answer = domain.ComplianceAnswer{Action: domain.ComplianceReview, Message: "being checked"}
	if w := pay(); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "IN_REVIEW") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := pay(); w.Code != http.StatusConflict || a.comply.asked != 2 || a.prov.lastProvID != uuid.Nil {
		t.Fatalf("a held payment is started once: %d %s", w.Code, w.Body.String())
	}
}

// cleared lets every payment go on.
func cleared() service.Option {
	return service.WithCompliance(&fakeCompliance{answer: domain.ComplianceAnswer{Action: domain.ComplianceAllow}}, time.Hour)
}

// The number of a payer whose country keeps such data is stored there only.
func TestPhoneNumberStaysInTheCountry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ke.db")
	regions, err := pii.OpenRegions(context.Background(), []string{"PII_REGION_KE=" + path}, "sqlite3")
	if err != nil {
		t.Fatal(err)
	}
	box, _ := pii.New(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))), "payer-phone")
	box.UseRegions(regions)
	domain.ProtectMsisdns(box)
	t.Cleanup(func() { box.UseRegions(nil) })

	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	if w := a.create(t, "k1", map[string]interface{}{"ipAddress": "41.90.1.1"}); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var stored struct{ PayerMsisdn, IPAddress string }
	a.db.Raw("SELECT payer_msisdn, ip_address FROM payments").Scan(&stored)
	if !pii.Reference(stored.PayerMsisdn) || stored.IPAddress != "" {
		t.Errorf("stored here: %+v", stored)
	}
	p, _ := a.only(t)
	if n, err := p.PayerMsisdn.Number(context.Background()); err != nil || n != "0712345671" || a.prov.lastPayer.Msisdn != n {
		t.Errorf("read %q, %v; the provider got %q", n, err, a.prov.lastPayer.Msisdn)
	}
	if err := domain.ForgetMsisdnsElsewhere(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := p.PayerMsisdn.Number(context.Background()); err != nil || n != "" {
		t.Errorf("after its time: %q %v", n, err)
	}

	regions["KE"].Close()
	if w := a.create(t, "k2", nil); w.Code != http.StatusInternalServerError {
		t.Errorf("without the country's database: %d %s", w.Code, w.Body.String())
	}
	a.only(t) // the second payment was not stored here instead
}

func TestRefusedForResidency_KeepsNoNumber(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.comply.answer = domain.ComplianceAnswer{Action: domain.ComplianceRefuse, Code: domain.CodeResidency, Message: "not available"}
	a.create(t, "k1", map[string]interface{}{"ipAddress": "41.90.1.1"})
	if p, _ := a.only(t); p.Status != domain.StateFailed || p.PayerMsisdn != "" || p.IPAddress != "" {
		t.Errorf("%s %q %q", p.Status, p.PayerMsisdn, p.IPAddress)
	}
}

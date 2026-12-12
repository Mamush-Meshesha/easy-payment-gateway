package tests

import (
	"context"
	"testing"
	"time"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/infrastructure/workers"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type queryFixture struct {
	db     *gorm.DB
	prov   *mockProvider
	ledger *recordingLedger
	worker *workers.StatusQueryWorker
}

func newQueryFixture(t *testing.T, answer string) *queryFixture {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.New().String()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.AutoMigrate(&domain.Payment{}, &domain.PaymentStateHistory{}, &domain.IdempotencyKey{}, &domain.OutboxEvent{},
		&domain.Refund{}, &domain.RefundStateHistory{})
	f := &queryFixture{db: db, prov: &mockProvider{status: "SUCCESS", queryStatus: answer}, ledger: &recordingLedger{}}
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, f.prov, f.ledger, &mockPricing{})
	f.worker = workers.NewStatusQueryWorker(db, orch)
	return f
}

// waiting creates a payment that has been waiting for its callback for `age`.
func (f *queryFixture) waiting(t *testing.T, providerRef string, age time.Duration) uuid.UUID {
	t.Helper()
	provID, id := uuid.New(), uuid.New()
	if err := f.db.Create(&domain.Payment{ID: id, MerchantID: mockMerchantID, Environment: "LIVE", Amount: 10000,
		Currency: "ETB", Status: domain.StatePending, ProviderID: &provID, ProviderRef: providerRef, PaymentMethod: "mpesa"}).Error; err != nil {
		t.Fatal(err)
	}
	f.db.Model(&domain.Payment{}).Where("id = ?", id).UpdateColumn("updated_at", time.Now().Add(-age))
	return id
}

func TestStatusQuery_ProviderConfirmsPayment(t *testing.T) {
	f := newQueryFixture(t, "SUCCESS")
	id := f.waiting(t, "ws_CO_1", 5*time.Minute)

	f.worker.RunOnce(context.Background())

	assertStatus(t, f.db, id, domain.StateSucceeded)
	if f.ledger.posts != 1 {
		t.Fatalf("ledger posted %d times, want 1", f.ledger.posts)
	}
}

func TestStatusQuery_ProviderReportsFailure(t *testing.T) {
	f := newQueryFixture(t, "FAILED")
	id := f.waiting(t, "ws_CO_1", 5*time.Minute)
	f.worker.RunOnce(context.Background())
	assertStatus(t, f.db, id, domain.StateFailed)
}

// Only a final answer changes the payment: a lost callback never fails a payment.
func TestStatusQuery_NoFinalAnswerLeavesPaymentWaiting(t *testing.T) {
	for _, answer := range []string{"PENDING", "UNKNOWN"} {
		f := newQueryFixture(t, answer)
		id := f.waiting(t, "ws_CO_1", 5*time.Minute)
		f.worker.RunOnce(context.Background())
		assertStatus(t, f.db, id, domain.StatePending)
	}
}

func TestStatusQuery_SkipsFreshAndUnreferencedPayments(t *testing.T) {
	f := newQueryFixture(t, "FAILED")
	fresh := f.waiting(t, "ws_CO_1", 10*time.Second) // callback may still come
	noRef := f.waiting(t, "", 5*time.Minute)         // nothing to ask the provider about
	tooOld := f.waiting(t, "ws_CO_2", 48*time.Hour)  // past the window: manual review
	f.worker.RunOnce(context.Background())
	if f.prov.queries != 0 {
		t.Fatalf("provider queried %d times, want 0", f.prov.queries)
	}
	for _, id := range []uuid.UUID{fresh, noRef, tooOld} {
		assertStatus(t, f.db, id, domain.StatePending)
	}
}

// A refund sends the provider its own reference of the original payment
// (e.g. the M-Pesa receipt), not our refund ID.
func TestRefund_SendsOriginalProviderReference(t *testing.T) {
	f := newQueryFixture(t, "")
	provID := uuid.New()
	pay := &domain.Payment{ID: uuid.New(), MerchantID: mockMerchantID, Environment: "test", Amount: 5000, Currency: "ETB",
		Status: domain.StateSucceeded, ProviderID: &provID, PaymentMethod: "mpesa", ProviderTxID: "QKJ12ABC", ProviderRef: "ws_CO_1"}
	f.db.Create(pay)
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(f.db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, f.prov, &mockLedger{status: "COMMITTED"}, &mockPricing{})

	if _, err := orch.ProcessRefund(context.Background(), &domain.RefundRequest{
		IdempotencyKey: "r1", PaymentID: pay.ID, Amount: 1000, APIKey: "valid-key"}, "h1"); err != nil {
		t.Fatal(err)
	}
	if f.prov.lastOrigRef != "QKJ12ABC" {
		t.Fatalf("refund sent original ref %q, want the receipt QKJ12ABC", f.prov.lastOrigRef)
	}
}

// The provider's reference from initiation is stored, so a later status query has something to ask about.
func TestPayment_StoresProviderReference(t *testing.T) {
	db, r := setupTestApp(t, &mockRisk{action: "ALLOW"}, &mockProvider{status: "PENDING", externalRef: "ws_CO_77"}, &mockLedger{status: "COMMITTED"})
	body := []byte(`{"merchantReference":"ref-1","amount":1000,"currency":"ETB","paymentMethod":"TELEBIRR","providerId":"` + uuid.NewString() + `","payerPhone":"0711223344","payerCountry":"ET"}`)
	w := post(r, "/api/v1/payments", body, map[string]string{"X-API-Key": "valid-key", "Idempotency-Key": "k1"})
	if w.Code >= 300 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var p domain.Payment
	db.First(&p)
	if p.Status != domain.StatePending || p.ProviderRef != "ws_CO_77" {
		t.Fatalf("status=%s providerRef=%q, want PENDING/ws_CO_77", p.Status, p.ProviderRef)
	}
}

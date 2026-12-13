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
		&mockRisk{action: "ALLOW"}, f.prov, f.ledger, &mockPricing{}, cleared())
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

func TestStatusQuery_SkipsFreshAndOldPayments(t *testing.T) {
	f := newQueryFixture(t, "FAILED")
	fresh := f.waiting(t, "ws_CO_1", 10*time.Second) // callback may still come
	tooOld := f.waiting(t, "ws_CO_2", 48*time.Hour)  // past the window: manual review
	f.worker.RunOnce(context.Background())
	if f.prov.queries != 0 {
		t.Fatalf("provider queried %d times, want 0", f.prov.queries)
	}
	for _, id := range []uuid.UUID{fresh, tooOld} {
		assertStatus(t, f.db, id, domain.StatePending)
	}
}

// A refund sends the provider its own reference of the original payment
// (e.g. the M-Pesa receipt), not our refund ID.
// The provider's answer was lost, or the service stopped while it waited for it:
// the payer may have been debited, so the provider is asked by our own reference.
func TestStatusQuery_LostAnswerIsAskedByOurReference(t *testing.T) {
	for _, state := range []domain.PaymentState{domain.StateUnknown, domain.StateProcessing} {
		f := newQueryFixture(t, "SUCCESS")
		id := f.waiting(t, "", 5*time.Minute)
		f.db.Model(&domain.Payment{}).Where("id = ?", id).UpdateColumn("status", state)

		f.worker.RunOnce(context.Background())

		assertStatus(t, f.db, id, domain.StateSucceeded)
		var p domain.Payment
		f.db.First(&p, "id = ?", id)
		if p.CollectionRef() != "found-"+id.String() || f.ledger.posts != 1 {
			t.Fatalf("%s: reference %q, %d ledger posts", state, p.CollectionRef(), f.ledger.posts)
		}
	}
}

// The provider is certain it never got the request (an outage swallowed it): the
// payment fails, but only when the request cannot be on its way any more.
func TestStatusQuery_RequestThatNeverArrivedFails(t *testing.T) {
	f := newQueryFixture(t, "NOT_FOUND")
	lost, fresh, accepted := f.waiting(t, "", 10*time.Minute), f.waiting(t, "", 3*time.Minute), f.waiting(t, "ws_CO_1", 10*time.Minute)
	f.worker.RunOnce(context.Background())
	assertStatus(t, f.db, lost, domain.StateFailed)
	assertStatus(t, f.db, fresh, domain.StatePending)
	assertStatus(t, f.db, accepted, domain.StatePending)
}

// The service stopped before it asked a provider: nobody paid, so the merchant is
// told it failed. A request that may still be running is left alone.
func TestStatusQuery_PaymentThatNeverStartedFails(t *testing.T) {
	f := newQueryFixture(t, "SUCCESS")
	old, fresh := f.waiting(t, "", time.Hour), f.waiting(t, "", time.Minute)
	for id, age := range map[uuid.UUID]time.Duration{old: time.Hour, fresh: time.Minute} {
		f.db.Model(&domain.Payment{}).Where("id = ?", id).
			UpdateColumns(map[string]any{"status": domain.StateCreated, "created_at": time.Now().Add(-age)})
	}
	f.worker.RunOnce(context.Background())
	assertStatus(t, f.db, old, domain.StateFailed)
	assertStatus(t, f.db, fresh, domain.StateCreated)
	if f.prov.queries != 0 {
		t.Fatal("no provider knows these payments")
	}
}

func TestRefund_SendsOriginalProviderReference(t *testing.T) {
	f := newQueryFixture(t, "")
	provID := uuid.New()
	pay := &domain.Payment{ID: uuid.New(), MerchantID: mockMerchantID, Environment: "test", Amount: 5000, Currency: "ETB",
		Status: domain.StateSucceeded, ProviderID: &provID, PaymentMethod: "mpesa", ProviderTxID: "QKJ12ABC", ProviderRef: "ws_CO_1"}
	f.db.Create(pay)
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(f.db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, f.prov, &mockLedger{status: "COMMITTED"}, &mockPricing{}, cleared())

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

// Payers who never answer must not keep the others from being asked about.
func TestStatusQuery_ManyWaitingDoNotHoldUpTheRest(t *testing.T) {
	f := newQueryFixture(t, "PENDING")
	for range 120 {
		f.waiting(t, "ws_CO_1", 10*time.Minute)
	}
	f.worker.RunOnce(context.Background())
	if f.prov.queries != 120 {
		t.Fatalf("asked about %d of 120 payments", f.prov.queries)
	}
}

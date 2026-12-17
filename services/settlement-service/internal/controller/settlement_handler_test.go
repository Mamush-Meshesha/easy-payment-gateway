package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"
)

type stubSettlementService struct {
	service.SettlementService

	payout      *domain.Payout
	createErr   error
	processErr  error
	getPayout   *domain.Payout
	getErr      error
	listPayouts []*domain.Payout
	listTotal   int64
	listErr     error
	calc        *domain.SettlementCalculation
	calcErr     error
	stmt        *domain.SettlementStatement
	stmtErr     error
}

func (s *stubSettlementService) CreateSettlement(ctx context.Context, mid uuid.UUID, currency string, amount int64, idem string) (*domain.Payout, error) {
	return s.payout, s.createErr
}
func (s *stubSettlementService) ProcessSettlement(ctx context.Context, payoutID uuid.UUID) error {
	return s.processErr
}
func (s *stubSettlementService) GetPayout(ctx context.Context, payoutID uuid.UUID) (*domain.Payout, error) {
	return s.getPayout, s.getErr
}
func (s *stubSettlementService) ListPayouts(ctx context.Context, mid uuid.UUID, limit, offset int) ([]*domain.Payout, int64, error) {
	return s.listPayouts, s.listTotal, s.listErr
}
func (s *stubSettlementService) CalculateSettlement(ctx context.Context, mid uuid.UUID, currency string, start, end time.Time) (*domain.SettlementCalculation, error) {
	return s.calc, s.calcErr
}
func (s *stubSettlementService) GenerateStatement(ctx context.Context, mid uuid.UUID, currency string, start, end time.Time) (*domain.SettlementStatement, error) {
	return s.stmt, s.stmtErr
}

func setupSettlementRouter(svc service.SettlementService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewSettlementHandler(svc)
	g := r.Group("/internal/settlements")
	g.POST("/trigger", h.HandleTriggerSettlement)
	g.POST("/calculate", h.HandleCalculateSettlement)
	g.GET("/:id", h.HandleGetSettlement)
	g.GET("/statement", h.HandleGenerateStatement)
	g.GET("", h.HandleListSettlements)
	return r
}

func TestSettlementHandler_TriggerGetList(t *testing.T) {
	mid, pid := uuid.New(), uuid.New()
	svc := &stubSettlementService{
		payout:      &domain.Payout{ID: pid, MerchantID: mid, Currency: "ETB", Amount: 50000, Status: domain.StateCreated},
		getPayout:   &domain.Payout{ID: pid, MerchantID: mid, Currency: "ETB", Amount: 50000, Status: domain.StateCompleted},
		listPayouts: []*domain.Payout{{ID: pid, MerchantID: mid, Currency: "ETB", Amount: 50000}},
		listTotal:   1,
	}
	r := setupSettlementRouter(svc)

	// 1. Trigger happy path -> 202
	body, _ := json.Marshal(TriggerSettlementRequest{MerchantID: mid.String(), Currency: "ETB", Amount: 50000, IdempotencyKey: "k1"})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/settlements/trigger", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("trigger happy path: got %d (%s)", w.Code, w.Body.String())
	}

	// 2. Trigger conflict when funds owed to cross-border payments -> 409
	svc.createErr = domain.ErrOwedToPayments
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/internal/settlements/trigger", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for ErrOwedToPayments, got %d", w.Code)
	}
	svc.createErr = nil

	// 3. Trigger when ProcessSettlement returns transient error -> 202 with warning
	svc.processErr = errors.New("provider timeout")
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/internal/settlements/trigger", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted || !bytes.Contains(w.Body.Bytes(), []byte("warning")) {
		t.Errorf("expected 202 with warning, got %d (%s)", w.Code, w.Body.String())
	}
	svc.processErr = nil

	// 4. Get by ID -> 200, nil -> 404, bad UUID -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements/"+pid.String(), nil))
	if w.Code != http.StatusOK {
		t.Errorf("get payout: got %d", w.Code)
	}
	svc.getPayout = nil
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements/"+pid.String(), nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("get missing payout: got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements/not-a-uuid", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("get invalid id: got %d", w.Code)
	}

	// 5. List payouts
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements?merchantId="+mid.String()+"&limit=10&offset=0", nil))
	if w.Code != http.StatusOK {
		t.Errorf("list payouts: got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("list without merchantId: got %d", w.Code)
	}
}

func TestSettlementHandler_CalculateAndStatement(t *testing.T) {
	mid := uuid.New()
	svc := &stubSettlementService{
		calc: &domain.SettlementCalculation{MerchantID: mid, Currency: "ETB", ClosingBalance: 42000, AvailableToPay: 42000},
		stmt: &domain.SettlementStatement{
			SettlementCalculation: domain.SettlementCalculation{MerchantID: mid, Currency: "ETB", ClosingBalance: 42000, AvailableToPay: 42000},
			VATInFees:             600,
		},
	}
	r := setupSettlementRouter(svc)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	end := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)

	// Calculate happy path
	body, _ := json.Marshal(CalculateSettlementRequest{MerchantID: mid.String(), Currency: "ETB", PeriodStart: start, PeriodEnd: end})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/settlements/calculate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("calculate happy path: got %d (%s)", w.Code, w.Body.String())
	}

	// Inverted period -> 400
	badBody, _ := json.Marshal(CalculateSettlementRequest{MerchantID: mid.String(), Currency: "ETB", PeriodStart: end, PeriodEnd: start})
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/internal/settlements/calculate", bytes.NewReader(badBody))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("inverted period: expected 400, got %d", w.Code)
	}

	// Statement happy path -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements/statement?merchantId="+mid.String()+"&currency=ETB&periodStart="+start+"&periodEnd="+end, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("statement happy path: got %d (%s)", w.Code, w.Body.String())
	}

	// Missing tax rate -> 422
	svc.stmtErr = domain.ErrNoTaxRate
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/internal/settlements/statement?merchantId="+mid.String()+"&currency=ETB&periodStart="+start+"&periodEnd="+end, nil))
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("ErrNoTaxRate: expected 422, got %d", w.Code)
	}
}

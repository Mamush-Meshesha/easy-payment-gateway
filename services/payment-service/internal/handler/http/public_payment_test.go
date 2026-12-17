package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

type stubPublicOrch struct {
	domain.PaymentOrchestrator

	payment          *domain.Payment
	paymentErr       error
	merchantName     string
	allowedMethods   []string
	publicProcessRes *domain.PublicPaymentResponse
	publicProcessErr error
	merchantProfile  *domain.PublicMerchantProfile
	merchantProfErr  error
	merchantPayRes   *domain.PublicMerchantPaymentResponse
	merchantPayErr   error
}

func (s *stubPublicOrch) GetPaymentByID(ctx context.Context, id uuid.UUID) (*domain.Payment, error) {
	return s.payment, s.paymentErr
}
func (s *stubPublicOrch) GetMerchantName(ctx context.Context, mid uuid.UUID) (string, error) {
	return s.merchantName, nil
}
func (s *stubPublicOrch) GetAllowedPaymentMethods(ctx context.Context, mid uuid.UUID) ([]string, error) {
	return s.allowedMethods, nil
}
func (s *stubPublicOrch) ProcessPublicPayment(ctx context.Context, req *domain.PublicPaymentRequest) (*domain.PublicPaymentResponse, error) {
	return s.publicProcessRes, s.publicProcessErr
}
func (s *stubPublicOrch) GetPublicMerchantProfile(ctx context.Context, mid uuid.UUID) (*domain.PublicMerchantProfile, error) {
	return s.merchantProfile, s.merchantProfErr
}
func (s *stubPublicOrch) CreatePublicMerchantPayment(ctx context.Context, req *domain.PublicMerchantPaymentRequest, hash string) (*domain.PublicMerchantPaymentResponse, error) {
	return s.merchantPayRes, s.merchantPayErr
}

func setupPublicTestRouter(h *PaymentHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		_ = v.RegisterValidation("currency", func(fl validator.FieldLevel) bool {
			return len(fl.Field().String()) == 3
		})
	}
	r := gin.New()
	g := r.Group("/api/v1/checkout")
	g.GET("/payments/:id", h.HandleGetPublicPayment)
	g.POST("/payments/:id/process", h.HandleProcessPublicPayment)
	g.GET("/merchants/:merchantId", h.HandleGetPublicMerchant)
	g.POST("/merchants/:merchantId/payments", h.HandleCreatePublicMerchantPayment)
	return r
}

func TestPublicCheckoutPaymentEndpoints(t *testing.T) {
	pid, mid := uuid.New(), uuid.New()
	orch := &stubPublicOrch{
		payment: &domain.Payment{
			ID: pid, MerchantID: mid, Amount: 15000, Currency: "ETB", Status: domain.StateInitiated, PaymentMethod: "TELEBIRR",
		},
		merchantName:   "Addis Coffee",
		allowedMethods: []string{"telebirr", "CARD", "TELEBIRR"},
		publicProcessRes: &domain.PublicPaymentResponse{
			PaymentID: pid, Status: domain.StateSucceeded, Message: "Paid",
		},
		merchantProfile: &domain.PublicMerchantProfile{
			MerchantID: mid, MerchantName: "Addis Coffee", Status: "ACTIVE", AllowedPaymentMethods: []string{"TELEBIRR", "CARD"}, DefaultCurrency: "ETB", QRMode: "STATIC_MERCHANT",
		},
		merchantPayRes: &domain.PublicMerchantPaymentResponse{
			PaymentID: pid, MerchantID: mid, MerchantName: "Addis Coffee", Amount: 25000, Currency: "ETB", PaymentMethod: "TELEBIRR", Status: domain.StateInitiated, CheckoutURL: "/checkout/" + pid.String(),
		},
	}
	r := setupPublicTestRouter(NewPaymentHandler(orch))

	// 1. GET /checkout/payments/:id deduplicates & uppercases methods
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/checkout/payments/"+pid.String(), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET public payment: got %d (%s)", w.Code, w.Body.String())
	}
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	methods := got["allowedPaymentMethods"].([]any)
	if len(methods) != 2 || methods[0] != "TELEBIRR" || methods[1] != "CARD" {
		t.Errorf("expected deduplicated [TELEBIRR CARD], got %v", methods)
	}

	// Bad UUID -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/checkout/payments/not-a-uuid", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid UUID, got %d", w.Code)
	}

	// 2. POST /checkout/payments/:id/process
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/checkout/payments/"+pid.String()+"/process", bytes.NewBufferString(`{"paymentMethod":"telebirr","phoneNumber":"+251911223344"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST process public payment: got %d (%s)", w.Code, w.Body.String())
	}

	// 3. GET /checkout/merchants/:merchantId
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/checkout/merchants/"+mid.String(), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET public merchant: got %d (%s)", w.Code, w.Body.String())
	}

	// Suspended merchant -> 403
	orch.merchantProfErr = domain.ErrMerchantInactive
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/checkout/merchants/"+mid.String(), nil))
	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for inactive merchant, got %d", w.Code)
	}
	orch.merchantProfErr = nil

	// 4. POST /checkout/merchants/:merchantId/payments requires Idempotency-Key
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/checkout/merchants/"+mid.String()+"/payments", bytes.NewBufferString(`{"amount":25000,"currency":"ETB"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 without Idempotency-Key, got %d", w.Code)
	}

	// Valid static QR payment creation -> 201
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/checkout/merchants/"+mid.String()+"/payments", bytes.NewBufferString(`{"amount":25000,"currency":"ETB","paymentMethod":"TELEBIRR"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "qr-idem-1")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST public merchant payment: got %d (%s)", w.Code, w.Body.String())
	}
}

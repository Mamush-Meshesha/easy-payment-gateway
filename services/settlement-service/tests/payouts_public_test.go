package tests

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	handler "payment-gateway/settlement-service/internal/controller"
	"payment-gateway/settlement-service/internal/domain"
)

func payoutsRouter(repo *mockPayoutRepo, merchant *mockMerchant) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	handler.NewPublicPayoutsHandler(repo, merchant).RegisterRoutes(r)
	return r
}

func getPayouts(r *gin.Engine, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/payouts", nil)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPublicPayouts_ListsOwnEnvironmentMasked(t *testing.T) {
	merchantID, other := uuid.New(), uuid.New()
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	for _, p := range []*domain.Payout{
		{ID: uuid.New(), MerchantID: merchantID, Environment: "LIVE", Amount: 5000, Currency: "KES", Status: domain.StateCompleted,
			DestinationMethod: domain.MethodMobileMoney, DestinationCountry: "KE", ProviderCode: "mpesa", DestinationToken: "254711223344"},
		{ID: uuid.New(), MerchantID: merchantID, Environment: "TEST", Amount: 1, Currency: "KES"},
		{ID: uuid.New(), MerchantID: other, Environment: "LIVE", Amount: 2, Currency: "KES"},
	} {
		repo.payouts[p.ID] = p
	}
	r := payoutsRouter(repo, &mockMerchant{keys: map[string]apiKey{"sk_live_x": {merchantID, "LIVE"}}})

	w := getPayouts(r, "sk_live_x")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var body struct {
		Data []struct {
			Amount      int64 `json:"amount"`
			Destination struct {
				Account  string `json:"account"`
				Provider string `json:"provider"`
			} `json:"destination"`
		} `json:"data"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1 || len(body.Data) != 1 || body.Data[0].Amount != 5000 {
		t.Fatalf("want only the merchant's LIVE payout, got %s", w.Body)
	}
	if got := body.Data[0].Destination.Account; got != "********3344" {
		t.Fatalf("account not masked: %q", got)
	}
}

func TestPublicPayouts_RejectsMissingOrUnknownKey(t *testing.T) {
	r := payoutsRouter(&mockPayoutRepo{payouts: map[uuid.UUID]*domain.Payout{}}, &mockMerchant{})
	for _, key := range []string{"", "sk_live_unknown"} {
		if w := getPayouts(r, key); w.Code != http.StatusUnauthorized {
			t.Fatalf("key %q: want 401, got %d", key, w.Code)
		}
	}
}

func TestPublicPayouts_MerchantServiceDownIs503(t *testing.T) {
	r := payoutsRouter(&mockPayoutRepo{payouts: map[uuid.UUID]*domain.Payout{}}, &mockMerchant{err: errors.New("unavailable")})
	if w := getPayouts(r, "sk_live_x"); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %d", w.Code)
	}
}

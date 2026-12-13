package tests

import (
	"encoding/json"
	"net/http"
	"testing"

	"payment-gateway/payment-service/internal/service"

	"github.com/google/uuid"
)

func TestCreatePayment_RejectsUnsupportedCurrency(t *testing.T) {
	_, r := newCallbackApp(t)
	for _, cur := range []string{"ZZZ", "et", "ETBB"} {
		body, _ := json.Marshal(map[string]interface{}{
			"merchantReference": "ref", "amount": 1000, "currency": cur,
			"paymentMethod": "telebirr", "providerId": uuid.New().String(),
		})
		w := post(r, "/api/v1/payments", body, map[string]string{"X-API-Key": "valid-key", "Idempotency-Key": "k-" + cur})
		if w.Code != http.StatusBadRequest {
			t.Errorf("currency %q: got %d, want 400", cur, w.Code)
		}
	}
}

func TestEMVCoAmountUsesCurrencyDecimals(t *testing.T) {
	etb := service.GenerateDynamicEMVCoPayload("Shop", "Addis Ababa", "acc", 2550, "ETB")
	if !contains(etb, "540525.50") { // tag 54, length 05, "25.50"
		t.Errorf("ETB amount not formatted as 25.50: %s", etb)
	}
	xof := service.GenerateDynamicEMVCoPayload("Shop", "Dakar", "acc", 5000, "XOF")
	if !contains(xof, "54045000") { // tag 54, length 04, "5000"
		t.Errorf("XOF amount not formatted without decimals: %s", xof)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestEMVCoCurrencyCode(t *testing.T) {
	for cur, tag := range map[string]string{"ETB": "5303230", "KES": "5303404", "XOF": "5303952"} {
		if p := service.GenerateDynamicEMVCoPayload("Shop", "City", "acc", 100, cur); !contains(p, tag) {
			t.Errorf("%s: QR missing currency tag %s: %s", cur, tag, p)
		}
	}
	if p := service.GenerateDynamicEMVCoPayload("Shop", "City", "acc", 100, "ZZZ"); p != "" {
		t.Errorf("unknown currency must produce no QR, got %s", p)
	}
}

package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/webhook-service/internal/infrastructure/kafka"
)

const eventKey = "8f14e45f-ceea-467f-a8f5-0c5d2f6a0f2c"

func body(t *testing.T, value string) (map[string]any, uuid.UUID) {
	t.Helper()
	d, err := kafka.NewDelivery([]byte(eventKey), []byte(value), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	json.Unmarshal([]byte(d.Payload), &out)
	if d.ID.String() != eventKey || out["eventId"] != eventKey || out["eventType"] != d.EventType || d.Environment != "TEST" {
		t.Fatalf("delivery %+v", d)
	}
	return out, d.PaymentID
}

func TestNewDelivery_EventTypes(t *testing.T) {
	const ids = `"environment":"TEST","merchantId":"ea6c43fe-0c7c-40cd-873d-16fcc297aaad","amount":100000,"currency":"ETB","timestamp":"2026-12-12T00:00:00Z"`
	const payment = `"paymentId":"01a2682a-cd1d-7abd-a328-95a243d6d0e6","status":"SUCCEEDED","merchantReference":"order-1",`

	b, id := body(t, `{`+payment+ids+`}`)
	if b["eventType"] != "payment.status.changed" || b["status"] != "SUCCEEDED" || id == uuid.Nil {
		t.Errorf("status change %v", b)
	}
	if _, ok := b["settlementStatus"]; ok {
		t.Errorf("a status change has no payout fields: %v", b)
	}
	b, _ = body(t, `{"eventType":"payment.paid_out","settlementStatus":"PAID_OUT","settlementCurrency":"KES","merchantAmount":81977,`+payment+ids+`}`)
	if b["eventType"] != "payment.paid_out" || b["settlementStatus"] != "PAID_OUT" || b["merchantAmount"] != float64(81977) {
		t.Errorf("paid out %v", b)
	}
	b, id = body(t, `{"eventType":"quote.expired","quoteId":"q1","merchantAmount":81977,`+ids+`}`)
	if b["quoteId"] != "q1" || id != uuid.Nil {
		t.Errorf("quote %v", b)
	}
	for _, f := range []string{"paymentId", "status", "merchantReference"} {
		if _, ok := b[f]; ok {
			t.Errorf("a quote event has no %s: %v", f, b)
		}
	}
}

func TestNewDelivery_RefusesWhatItCannotAddress(t *testing.T) {
	for _, v := range []string{`{`, `{"merchantId":"ea6c43fe-0c7c-40cd-873d-16fcc297aaad"}`, `{"quoteId":"q1","merchantId":"x"}`} {
		if _, err := kafka.NewDelivery([]byte(eventKey), []byte(v), time.Now()); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
}

package integration_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"payment-gateway/go-callbackauth"
	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
)

func verify(t *testing.T, a domain.ProviderAdapter, body string, h http.Header, q url.Values, wantErr error, want domain.CallbackEvent) {
	t.Helper()
	if h == nil {
		h = http.Header{}
	}
	ev, err := a.VerifyCallback(context.Background(), domain.CallbackRequest{Body: []byte(body), Headers: h, Query: q})
	if !errors.Is(err, wantErr) || ev != want {
		t.Errorf("got %+v err=%v, want %+v err=%v", ev, err, want, wantErr)
	}
}

func TestTelebirr_VerifyCallback(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	a := integration.NewTelebirrAdapter(integration.TelebirrConfig{PublicKey: &key.PublicKey})
	sign := func(fields map[string]any) string {
		h := sha256.Sum256([]byte(callbackauth.SignString(fields, "sign", "sign_type")))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
		fields["sign"], fields["sign_type"] = base64.StdEncoding.EncodeToString(sig), "SHA256WithRSA"
		b, _ := json.Marshal(fields)
		return string(b)
	}
	paid := map[string]any{"outTradeNo": "p1", "tradeNo": "TB-1", "tradeStatus": "Completed", "totalAmount": "25.00"}
	body := sign(paid)

	verify(t, a, body, nil, nil, nil, domain.CallbackEvent{Ref: "p1", Status: "SUCCESS", ExternalRef: "TB-1", PaidAmount: "25.00"})
	verify(t, a, sign(map[string]any{"outTradeNo": "p1", "transactionNo": "T2", "tradeStatus": "Cancelled"}), nil, nil, nil,
		domain.CallbackEvent{Ref: "p1", Status: "FAILED", ExternalRef: "T2"})
	// A number keeps its exact text, so it is signed and compared as sent.
	verify(t, a, sign(map[string]any{"outTradeNo": "p1", "tradeStatus": "2", "totalAmount": json.Number("25.10")}), nil, nil, nil,
		domain.CallbackEvent{Ref: "p1", Status: "SUCCESS", PaidAmount: "25.10"})

	none := domain.CallbackEvent{}
	verify(t, a, strings.Replace(body, "25.00", "0.01", 1), nil, nil, callbackauth.ErrInvalidSignature, none)
	verify(t, a, `{"outTradeNo":"p1","tradeStatus":"Completed"}`, nil, nil, callbackauth.ErrMissingSignature, none)
	verify(t, a, `not json`, nil, nil, domain.ErrMalformedCallback, none)
	verify(t, integration.NewTelebirrAdapter(integration.TelebirrConfig{}), body, nil, nil, callbackauth.ErrNotConfigured, none)
}

func TestCBEBirr_VerifyCallback(t *testing.T) {
	a := integration.NewCBEBirrAdapter(integration.CBEBirrConfig{SecretKey: "s"})
	body := `{"orderId":"p1","cbeTransactionId":"C1","status":"SUCCESS","amount":30.00,"currency":"ETB"}`
	want := domain.CallbackEvent{Ref: "p1", Status: "SUCCESS", ExternalRef: "C1", PaidAmount: "30.00", Currency: "ETB"}
	head := func(secret string) http.Header {
		h := http.Header{}
		h.Set("X-CBE-Signature", callbackauth.HMACHex([]byte(body), secret))
		return h
	}
	verify(t, a, body, head("s"), nil, nil, want)

	inBody := callbackauth.HMACHex([]byte("amount=30.00&cbeTransactionId=C1&currency=ETB&orderId=p1&status=SUCCESS"), "s")
	verify(t, a, strings.Replace(body, "{", `{"signature":"`+inBody+`",`, 1), nil, nil, nil, want)

	none := domain.CallbackEvent{}
	verify(t, a, body, head("wrong"), nil, callbackauth.ErrInvalidSignature, none)
	verify(t, a, body, nil, nil, callbackauth.ErrMissingSignature, none)
	verify(t, integration.NewCBEBirrAdapter(integration.CBEBirrConfig{}), body, head(""), nil, callbackauth.ErrNotConfigured, none)
}

func TestMPesa_VerifyCallback(t *testing.T) {
	a := integration.NewMPesaAdapter(integration.MPesaConfig{CallbackTokenSecret: "k"})
	query := func(id, signedID string) url.Values {
		tok, _ := callbackauth.Token("k", signedID)
		return url.Values{"payment_id": {id}, "token": {tok}}
	}
	paid := `{"Body":{"stkCallback":{"ResultCode":0,"CheckoutRequestID":"ws_1",
	  "CallbackMetadata":{"Item":[{"Name":"Amount","Value":100.00},{"Name":"MpesaReceiptNumber","Value":"SAF1"}]}}}}`

	verify(t, a, paid, nil, query("p1", "p1"), nil, domain.CallbackEvent{Ref: "p1", Status: "SUCCESS", ExternalRef: "SAF1", PaidAmount: "100.00"})
	verify(t, a, `{"Body":{"stkCallback":{"ResultCode":1032,"CheckoutRequestID":"ws_1"}}}`, nil, query("p1", "p1"), nil,
		domain.CallbackEvent{Ref: "p1", Status: "FAILED", ExternalRef: "ws_1"})

	none := domain.CallbackEvent{}
	verify(t, a, paid, nil, query("p1", "other"), callbackauth.ErrInvalidSignature, none)
	verify(t, a, paid, nil, url.Values{"payment_id": {"p1"}}, callbackauth.ErrMissingSignature, none)
	// A body without a result must not fail a payment that may have been paid.
	verify(t, a, `{}`, nil, query("p1", "p1"), domain.ErrMalformedCallback, none)
}

// Capabilities must say what the adapter really offers.
func TestCapabilities_MatchAdapters(t *testing.T) {
	ctx := context.Background()
	adapters := map[string]domain.ProviderAdapter{
		"telebirr": integration.NewTelebirrAdapter(integration.TelebirrConfig{}),
		"cbebirr":  integration.NewCBEBirrAdapter(integration.CBEBirrConfig{}),
		"mpesa":    integration.NewMPesaAdapter(integration.MPesaConfig{}),
		"awashpay": integration.NewAwashPayAdapter(),
		"card":     integration.NewCardAcquiringAdapter("visa"),
		"mock":     integration.NewMockProviderAdapter(),
		"sandbox":  integration.NewSandboxAdapter(integration.SandboxProvider{Code: "sandbox_ke", Country: "KE", Currency: "KES"}),
	}
	for name, a := range adapters {
		c := a.Capabilities()
		if _, ok := a.(domain.NameChecker); ok != c.Can(domain.OpNameCheck) {
			t.Errorf("%s: NAME_CHECK does not match the adapter", name)
		}
		if _, ok := a.(domain.BalanceReporter); ok != c.Can(domain.OpBalance) {
			t.Errorf("%s: BALANCE does not match the adapter", name)
		}
		if _, err := a.Refund(ctx, domain.RefundRequest{Ref: "r"}); errors.Is(err, domain.ErrNotSupported) && c.Can(domain.OpRefund) {
			t.Errorf("%s: lists REFUND but does not support it", name)
		}
		if _, err := a.Payout(ctx, domain.PayoutRequest{Ref: "o"}); errors.Is(err, domain.ErrNotSupported) && c.Can(domain.OpPayout) {
			t.Errorf("%s: lists PAYOUT but does not support it", name)
		}
	}
	if adapters["mpesa"].Capabilities().Can(domain.OpPayout) {
		t.Error("mpesa without initiator credentials cannot pay out")
	}
	full := integration.NewMPesaAdapter(integration.MPesaConfig{InitiatorName: "i", SecurityCredential: "c", ResultURL: "u", TimeoutURL: "u"})
	if !full.Capabilities().Can(domain.OpPayout) {
		t.Error("mpesa with initiator credentials pays out")
	}
}

func TestSandbox_NameCheckAndBalance(t *testing.T) {
	ctx := context.Background()
	a := integration.NewSandboxAdapter(integration.SandboxProvider{Code: "sandbox_ke", Country: "KE", Currency: "KES"})
	for phone, want := range map[string]domain.NameMatch{"0712345671": domain.NameMatches, "0712345678": domain.NameDiffers} {
		r, err := a.NameCheck(ctx, domain.NameCheckRequest{Destination: domain.Party{Msisdn: phone, Country: "KE"}, Name: "Abebe Bikila"})
		if err != nil || r.Match != want {
			t.Errorf("%s: %+v err=%v, want %s", phone, r, err, want)
		}
	}
	before, err := a.Balance(ctx)
	if err != nil || len(before) != 1 || before[0] != (domain.Balance{Currency: "KES", Amount: 100000000}) {
		t.Fatalf("balance %+v err=%v", before, err)
	}
	for _, phone := range []string{"0712345671", "0712345670"} { // paid, declined
		if _, err := a.Payout(ctx, domain.PayoutRequest{Ref: phone, Amount: 500, Currency: "KES", Payee: domain.Party{Msisdn: phone, Country: "KE"}}); err != nil {
			t.Fatal(err)
		}
	}
	if after, _ := a.Balance(ctx); after[0].Amount != before[0].Amount-500 {
		t.Errorf("balance after one payout of 500: %d", after[0].Amount)
	}
}

func TestCompareNames(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want domain.NameMatch
	}{
		{"Mariam Traoré", "TRAORE, MARIAM", domain.NameMatches},
		{"Abebe Bikila", "Abebe Bikila Demissie", domain.NameClose},
		{"Abebe Bikila", "Abebe Kebede", domain.NameDiffers},
		{"N'Golo Kanté", "NGOLO KANTE", domain.NameMatches},
		{"", "Abebe Bikila", domain.NameDiffers},
	} {
		if got := domain.CompareNames(c.a, c.b); got != c.want {
			t.Errorf("%q / %q = %s, want %s", c.a, c.b, got, c.want)
		}
	}
}

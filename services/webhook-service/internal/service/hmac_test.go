package service

import "testing"

// Vector computed independently: HMAC-SHA256("whsec_test", `1765000000.{"a":1}`).
func TestGenerateHMACSignature_CoversTimestamp(t *testing.T) {
	const want = "bff821b803d16fd6792090a808f6943d2c920f931b611f5bc0a3299fb108c453"
	if got := GenerateHMACSignature("whsec_test", "1765000000", `{"a":1}`); got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
	if GenerateHMACSignature("whsec_test", "1765000001", `{"a":1}`) == want {
		t.Fatal("changing the timestamp must change the signature")
	}
}

package callbackauth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
)

func TestToken(t *testing.T) {
	tok, err := Token("s3cret", "pay-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyToken("s3cret", "pay-1", tok); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if err := VerifyToken("s3cret", "pay-2", tok); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("token for another payment accepted: %v", err)
	}
	if err := VerifyToken("s3cret", "pay-1", ""); !errors.Is(err, ErrMissingSignature) {
		t.Fatalf("empty token: %v", err)
	}
	if err := VerifyToken("", "pay-1", tok); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("missing secret must fail closed: %v", err)
	}
	if _, err := Token("", "pay-1"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Token without secret: %v", err)
	}
}

func TestHMAC(t *testing.T) {
	body := []byte(`{"a":1}`)
	sig := HMACHex(body, "k")
	if err := VerifyHMACHex(body, sig, "k"); err != nil {
		t.Fatal(err)
	}
	if err := VerifyHMACHex(body, strings.ToUpper(sig), "k"); err != nil {
		t.Fatalf("uppercase hex should be accepted: %v", err)
	}
	if err := VerifyHMACHex([]byte(`{"a":2}`), sig, "k"); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("tampered body accepted: %v", err)
	}
	if err := VerifyHMACHex(body, sig, ""); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("missing secret: %v", err)
	}
}

func TestRSA(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))

	for name, k := range map[string]string{"pem": pemKey, "base64": base64.StdEncoding.EncodeToString(der)} {
		pub, err := ParseRSAPublicKey(k)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		payload := "a=1&b=2"
		h := sha256.Sum256([]byte(payload))
		raw, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
		sig := base64.StdEncoding.EncodeToString(raw)
		if err := VerifyRSA(payload, sig, pub); err != nil {
			t.Fatalf("%s: valid signature rejected: %v", name, err)
		}
		if err := VerifyRSA("a=1&b=3", sig, pub); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("%s: tampered payload accepted", name)
		}
	}
	if _, err := ParseRSAPublicKey(""); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("empty key: %v", err)
	}
}

func TestSignString(t *testing.T) {
	var fields map[string]interface{}
	dec := json.NewDecoder(strings.NewReader(`{"sign":"x","sign_type":"RSA","b":"2","a":25.00,"empty":"","n":null}`))
	dec.UseNumber()
	if err := dec.Decode(&fields); err != nil {
		t.Fatal(err)
	}
	got := SignString(fields, "sign", "sign_type")
	if got != "a=25.00&b=2" {
		t.Fatalf("got %q", got)
	}
}

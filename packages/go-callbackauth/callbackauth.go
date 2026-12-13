// Package callbackauth verifies inbound payment-provider callbacks.
//
// A callback can move money (it marks a payment as paid and credits a merchant),
// so nothing in a callback body is trusted until it is authenticated:
//   - Telebirr: SHA256withRSA signature over the sorted key=value sign string,
//     verified with Telebirr's public key.
//   - CBE Birr: HMAC-SHA256 with the shared secret.
//   - Providers that do not sign callbacks (e.g. M-Pesa Daraja): a per-payment
//     HMAC token that we put in the callback URL ourselves when initiating.
package callbackauth

import (
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	ErrNotConfigured    = errors.New("callback verification key not configured")
	ErrMissingSignature = errors.New("callback signature missing")
	ErrInvalidSignature = errors.New("callback signature invalid")
)

// ---------------------------------------------------------------------------
// Per-payment URL token (for providers that do not sign callbacks)
// ---------------------------------------------------------------------------

// Token returns the hex HMAC-SHA256 of the payment ID under secret.
func Token(secret, paymentID string) (string, error) {
	if secret == "" {
		return "", ErrNotConfigured
	}
	return HMACHex([]byte(paymentID), secret), nil
}

// VerifyToken checks a token produced by Token in constant time.
func VerifyToken(secret, paymentID, token string) error {
	if secret == "" {
		return ErrNotConfigured
	}
	if token == "" {
		return ErrMissingSignature
	}
	if !hmac.Equal([]byte(HMACHex([]byte(paymentID), secret)), []byte(strings.ToLower(token))) {
		return ErrInvalidSignature
	}
	return nil
}

// ---------------------------------------------------------------------------
// HMAC-SHA256
// ---------------------------------------------------------------------------

// HMACHex returns the lowercase hex HMAC-SHA256 of payload.
func HMACHex(payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyHMACHex checks a hex HMAC-SHA256 signature in constant time.
func VerifyHMACHex(payload []byte, signature, secret string) error {
	if secret == "" {
		return ErrNotConfigured
	}
	if signature == "" {
		return ErrMissingSignature
	}
	if !hmac.Equal([]byte(HMACHex(payload, secret)), []byte(strings.ToLower(signature))) {
		return ErrInvalidSignature
	}
	return nil
}

// ---------------------------------------------------------------------------
// RSA (SHA256withRSA, PKCS#1 v1.5)
// ---------------------------------------------------------------------------

// ParseRSAPublicKey accepts a PEM ("PUBLIC KEY" or "RSA PUBLIC KEY") or a bare
// base64 DER key, as providers commonly hand them out.
func ParseRSAPublicKey(key string) (*rsa.PublicKey, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, ErrNotConfigured
	}
	var der []byte
	if block, _ := pem.Decode([]byte(key)); block != nil {
		der = block.Bytes
	} else {
		b, err := base64.StdEncoding.DecodeString(key)
		if err != nil {
			return nil, fmt.Errorf("public key is neither PEM nor base64 DER: %w", err)
		}
		der = b
	}
	if pub, err := x509.ParsePKIXPublicKey(der); err == nil {
		if rsaPub, ok := pub.(*rsa.PublicKey); ok {
			return rsaPub, nil
		}
		return nil, errors.New("public key is not RSA")
	}
	return x509.ParsePKCS1PublicKey(der)
}

// VerifyRSA checks a base64 SHA256withRSA (PKCS#1 v1.5) signature over payload.
func VerifyRSA(payload, signatureB64 string, pub *rsa.PublicKey) error {
	if pub == nil {
		return ErrNotConfigured
	}
	if signatureB64 == "" {
		return ErrMissingSignature
	}
	sig, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil {
		return ErrInvalidSignature
	}
	h := sha256.Sum256([]byte(payload))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], sig); err != nil {
		return ErrInvalidSignature
	}
	return nil
}

// ---------------------------------------------------------------------------
// Canonical sign string
// ---------------------------------------------------------------------------

// SignString builds "k1=v1&k2=v2" over the fields sorted by key, skipping the
// excluded keys and empty values. This is the format Telebirr signs, and the
// one used by provider-service when it signs outgoing Telebirr requests.
// Decode the body with json.Decoder.UseNumber so numbers keep their exact text.
func SignString(fields map[string]interface{}, exclude ...string) string {
	skip := make(map[string]bool, len(exclude))
	for _, k := range exclude {
		skip[k] = true
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		if !skip[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		var s string
		switch v := fields[k].(type) {
		case nil:
			s = ""
		case string:
			s = v
		case json.Number:
			s = v.String()
		default:
			b, _ := json.Marshal(v)
			s = string(b)
		}
		if s != "" {
			parts = append(parts, k+"="+s)
		}
	}
	return strings.Join(parts, "&")
}

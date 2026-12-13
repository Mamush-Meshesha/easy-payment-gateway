package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// GenerateHMACSignature signs timestamp + "." + payload, so a captured
// webhook cannot be replayed later with a fresh timestamp: receivers reject
// a timestamp outside their tolerance, and changing it breaks the signature.
func GenerateHMACSignature(secret string, timestamp string, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

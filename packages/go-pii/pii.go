// Package pii protects personal data at rest. Values are sealed with
// AES-256-GCM; a keyed hash finds the same person again without storing who it is.
package pii

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// prefix marks a sealed value, so old plain values can be told apart.
const prefix = "enc:v1:"

var (
	ErrKey    = errors.New("the encryption key must be 32 bytes in base64")
	ErrSealed = errors.New("the value cannot be opened with this key")
)

// Box seals and hashes values for one purpose. Purposes have separate keys, so
// the same value looks different in two services.
type Box struct {
	aead    cipher.AEAD
	mac     []byte
	purpose string
	regions Regions
}

// New derives the purpose's keys from the master key (32 bytes, base64).
func New(masterKey, purpose string) (*Box, error) {
	master, err := base64.StdEncoding.DecodeString(strings.TrimSpace(masterKey))
	if err != nil || len(master) != 32 {
		return nil, ErrKey
	}
	if purpose == "" {
		return nil, errors.New("a purpose is required")
	}
	enc, err := hkdf.Key(sha256.New, master, nil, "pii/seal/"+purpose, 32)
	if err != nil {
		return nil, err
	}
	mac, err := hkdf.Key(sha256.New, master, nil, "pii/hash/"+purpose, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead, mac: mac, purpose: purpose}, nil
}

// Seal encrypts v. An empty value stays empty.
func (b *Box) Seal(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return prefix + base64.RawStdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(v), nil)), nil
}

// Sealed says whether v was made by Seal.
func Sealed(v string) bool { return strings.HasPrefix(v, prefix) }

// Open decrypts a sealed value. An empty value stays empty.
func (b *Box) Open(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if !Sealed(v) {
		return "", fmt.Errorf("%w: it is not sealed", ErrSealed)
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(v, prefix))
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrSealed
	}
	plain, err := b.aead.Open(nil, raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():], nil)
	if err != nil {
		return "", ErrSealed
	}
	return string(plain), nil
}

// Hash returns a keyed fingerprint of v: equal for equal values, and useless
// without the key. An empty value has none.
func (b *Box) Hash(v string) string {
	if v == "" {
		return ""
	}
	m := hmac.New(sha256.New, b.mac)
	m.Write([]byte(v))
	return hex.EncodeToString(m.Sum(nil))
}

package kms

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
)

var (
	masterKeyOnce sync.Once
	masterKey     []byte
)

// getMasterKey retrieves the AES-256 master key from environment variables.
// In production or staging, VAULT_MASTER_KEY is strictly required.
func getMasterKey() ([]byte, error) {
	var initErr error
	masterKeyOnce.Do(func() {
		raw := os.Getenv("VAULT_MASTER_KEY")
		if raw == "" {
			// ECS sets ENVIRONMENT; older setups set ENV. Either one marks a
			// real environment, where a built-in key must never be used.
			if isRealEnvironment(os.Getenv("ENV")) || isRealEnvironment(os.Getenv("ENVIRONMENT")) {
				initErr = errors.New("FATAL: VAULT_MASTER_KEY environment variable is required in production/staging")
				return
			}
			log.Println("WARNING: VAULT_MASTER_KEY not set. Using ephemeral dev key for local environment.")
			raw = "paymentgateway32byteaessupersecu"
		}
		if len(raw) != 32 {
			initErr = fmt.Errorf("VAULT_MASTER_KEY must be exactly 32 bytes for AES-256 (got %d bytes)", len(raw))
			return
		}
		masterKey = []byte(raw)
	})
	if initErr != nil {
		return nil, initErr
	}
	return masterKey, nil
}

// Encrypt encrypts a plaintext string and returns a base64 encoded ciphertext
func Encrypt(plaintext string) (string, error) {
	key, err := getMasterKey()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, aesgcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := aesgcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts a base64 encoded ciphertext back to plaintext
func Decrypt(encoded string) (string, error) {
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}

	key, err := getMasterKey()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := aesgcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := aesgcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

func isRealEnvironment(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "production", "prod", "staging", "live":
		return true
	}
	return false
}

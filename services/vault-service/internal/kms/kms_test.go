package kms_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"payment-gateway/vault-service/internal/kms"
)

func TestKMS_EncryptDecrypt(t *testing.T) {
	plaintext := `{"pan":"4242424242424242","exp_month":"12","exp_year":"2028","cvv":"123"}`

	encrypted, err := kms.Encrypt(plaintext)
	require.NoError(t, err)
	assert.NotEmpty(t, encrypted)
	assert.NotEqual(t, plaintext, encrypted)

	decrypted, err := kms.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)

	// Tampered ciphertext should fail
	_, err = kms.Decrypt("invalid_base64_or_tampered")
	assert.Error(t, err)
}

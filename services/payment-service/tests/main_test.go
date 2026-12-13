package tests

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	pii "payment-gateway/go-pii"
	"payment-gateway/payment-service/internal/domain"
)

func TestMain(m *testing.M) {
	box, err := pii.New(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))), "payer-phone")
	if err != nil {
		panic(err)
	}
	domain.ProtectMsisdns(box)
	os.Exit(m.Run())
}

package integration_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
)

func envOf(m map[string]string) integration.Env {
	return func(k string) string { return m[k] }
}

func mpesaEnv() map[string]string {
	return map[string]string{
		"MPESA_BASE_URL": "https://sandbox.example", "MPESA_CONSUMER_KEY": "k", "MPESA_CONSUMER_SECRET": "s",
		"MPESA_PASS_KEY": "p", "MPESA_SHORT_CODE": "123", "MPESA_CALLBACK_URL": "https://gw.example/cb",
		"CALLBACK_TOKEN_SECRET": "t",
	}
}

func TestRegistry_NothingEnabled(t *testing.T) {
	reg, err := integration.RegistryFromEnv(envOf(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Enabled()) != 0 {
		t.Fatalf("enabled = %v", reg.Enabled())
	}
	// TEST payments still work through the mock…
	if _, err := reg.For("telebirr", "TEST"); err != nil {
		t.Fatalf("TEST: %v", err)
	}
	// …LIVE payments are refused.
	if _, err := reg.For("telebirr", "LIVE"); !errors.Is(err, domain.ErrProviderNotEnabled) {
		t.Fatalf("LIVE: %v, want ErrProviderNotEnabled", err)
	}
}

func TestRegistry_EnabledButMissingConfigFails(t *testing.T) {
	env := map[string]string{"PROVIDERS_ENABLED": "mpesa,cbebirr"}
	_, err := integration.RegistryFromEnv(envOf(env))
	if err == nil {
		t.Fatal("expected startup error")
	}
	for _, want := range []string{"MPESA_CONSUMER_KEY", "CALLBACK_TOKEN_SECRET", "CBE_BIRR_APP_ID"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not name %s: %v", want, err)
		}
	}
}

func TestRegistry_PlaceholderProvidersCannotBeEnabled(t *testing.T) {
	for _, code := range []string{"awashpay", "card", "stripe"} {
		if _, err := integration.RegistryFromEnv(envOf(map[string]string{"PROVIDERS_ENABLED": code})); err == nil {
			t.Errorf("%s: enabling a placeholder must fail", code)
		}
	}
}

func TestRegistry_EnabledProvider(t *testing.T) {
	env := mpesaEnv()
	env["PROVIDERS_ENABLED"] = " MPesa , "
	reg, err := integration.RegistryFromEnv(envOf(env))
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.Enabled(); len(got) != 1 || got[0] != "mpesa" {
		t.Fatalf("enabled = %v", got)
	}
	if _, err := reg.For("MPESA", "LIVE"); err != nil {
		t.Fatalf("LIVE mpesa: %v", err)
	}
	if _, err := reg.For("telebirr", "LIVE"); !errors.Is(err, domain.ErrProviderNotEnabled) {
		t.Fatalf("LIVE telebirr: %v", err)
	}
}

func TestTelebirrConfig_ParsesKeysAndRejectsBadOnes(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	pubDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	env := map[string]string{
		"TELEBIRR_BASE_URL": "https://t.example/", "TELEBIRR_APP_ID": "a", "TELEBIRR_APP_KEY": "k",
		"TELEBIRR_SHORT_CODE": "1", "TELEBIRR_NOTIFY_URL": "https://gw.example/cb", "TELEBIRR_FABRIC_APP_ID": "f",
		"TELEBIRR_APP_SECRET":  "s",
		"TELEBIRR_PUBLIC_KEY":  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})),
		"TELEBIRR_PRIVATE_KEY": string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
	}
	cfg, err := integration.TelebirrConfigFromEnv(envOf(env))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicKey == nil || cfg.PrivateKey == nil || cfg.BaseURL != "https://t.example" || cfg.InsecureTLS {
		t.Fatalf("cfg = %+v", cfg)
	}

	env["TELEBIRR_PRIVATE_KEY"] = "not-a-key"
	if _, err := integration.TelebirrConfigFromEnv(envOf(env)); err == nil {
		t.Fatal("invalid private key accepted")
	}
}

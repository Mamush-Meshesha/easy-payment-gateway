package main

import (
	"path/filepath"
	"testing"

	"payment-gateway/liquidity-service/internal/engine"
)

func TestConnectBanks(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "papss"), filepath.Join(root, "bank")
	for name, c := range map[string]struct {
		env map[string]string
		ok  bool
	}{
		"none":                     {nil, true},
		"both":                     {map[string]string{"SETTLEMENT_PAPSS_DIR": a, "SETTLEMENT_BANK_DIR": b, "SETTLEMENT_BANK_MESSAGE": "pacs.009"}, true},
		"one folder for two banks": {map[string]string{"SETTLEMENT_PAPSS_DIR": a, "SETTLEMENT_BANK_DIR": a + "/"}, false},
		"unknown message":          {map[string]string{"SETTLEMENT_BANK_MESSAGE": "MT103"}, false},
	} {
		e := engine.New(nil, engine.Config{}, nil, nil, nil, nil)
		if err := connectBanks(e, func(k string) string { return c.env[k] }); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

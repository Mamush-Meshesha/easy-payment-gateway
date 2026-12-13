package integration

import (
	"fmt"
	"strings"
)

// Env reads a configuration value (os.Getenv in production, a map in tests).
type Env func(key string) string

// Provider configuration is read once, at startup, from the environment (secrets
// injected from the vault). Adapters never read the environment themselves and
// there are no placeholder defaults: a missing required value is reported, and
// an enabled provider with missing values stops the service from starting.

// required collects missing required keys.
type required struct {
	get     Env
	missing []string
}

func (r *required) str(key string) string {
	v := strings.TrimSpace(r.get(key))
	if v == "" {
		r.missing = append(r.missing, key)
	}
	return v
}

func optional(get Env, key string) string { return strings.TrimSpace(get(key)) }

// TelebirrConfigFromEnv loads the Telebirr (Ethio Telecom) merchant configuration.
func TelebirrConfigFromEnv(get Env) (TelebirrConfig, error) {
	r := &required{get: get}
	cfg := TelebirrConfig{
		BaseURL:     strings.TrimRight(r.str("TELEBIRR_BASE_URL"), "/"),
		AppID:       r.str("TELEBIRR_APP_ID"),
		AppKey:      r.str("TELEBIRR_APP_KEY"),
		ShortCode:   r.str("TELEBIRR_SHORT_CODE"),
		NotifyURL:   r.str("TELEBIRR_NOTIFY_URL"),
		FabricAppID: r.str("TELEBIRR_FABRIC_APP_ID"),
		AppSecret:   r.str("TELEBIRR_APP_SECRET"),
		ReturnURL:   optional(get, "TELEBIRR_RETURN_URL"),
		// Only for Telebirr's sandbox, whose certificate is not publicly trusted.
		InsecureTLS: optional(get, "TELEBIRR_INSECURE_TLS") == "true",
	}
	pubPEM := r.str("TELEBIRR_PUBLIC_KEY")
	privPEM := r.str("TELEBIRR_PRIVATE_KEY")
	if len(r.missing) > 0 {
		return cfg, missingErr("telebirr", r.missing)
	}

	var err error
	if cfg.PublicKey, err = parsePublicKey(pubPEM); err != nil {
		return cfg, fmt.Errorf("telebirr: TELEBIRR_PUBLIC_KEY: %w", err)
	}
	if cfg.PrivateKey, err = parsePrivateKey(privPEM); err != nil {
		return cfg, fmt.Errorf("telebirr: TELEBIRR_PRIVATE_KEY: %w", err)
	}
	return cfg, nil
}

// MPesaConfigFromEnv loads the Safaricom Daraja (M-Pesa) configuration.
// Reversal credentials (initiator) are optional: without them refunds fail.
func MPesaConfigFromEnv(get Env) (MPesaConfig, error) {
	r := &required{get: get}
	cfg := MPesaConfig{
		BaseURL:             strings.TrimRight(r.str("MPESA_BASE_URL"), "/"),
		ConsumerKey:         r.str("MPESA_CONSUMER_KEY"),
		ConsumerSecret:      r.str("MPESA_CONSUMER_SECRET"),
		PassKey:             r.str("MPESA_PASS_KEY"),
		ShortCode:           r.str("MPESA_SHORT_CODE"),
		CallbackURL:         r.str("MPESA_CALLBACK_URL"),
		CallbackTokenSecret: r.str("CALLBACK_TOKEN_SECRET"),
		PartyB:              optional(get, "MPESA_PARTY_B"),
		InitiatorName:       optional(get, "MPESA_INITIATOR_NAME"),
		SecurityCredential:  optional(get, "MPESA_SECURITY_CREDENTIAL"),
		ResultURL:           optional(get, "MPESA_RESULT_URL"),
		TimeoutURL:          optional(get, "MPESA_TIMEOUT_URL"),
	}
	if cfg.PartyB == "" {
		cfg.PartyB = cfg.ShortCode // Daraja: PartyB is the paybill/till receiving the money
	}
	// Reversals and B2C payouts need all four initiator values, or none (then
	// those operations are refused). Half a configuration is a startup error.
	initiator := map[string]string{
		"MPESA_INITIATOR_NAME": cfg.InitiatorName, "MPESA_SECURITY_CREDENTIAL": cfg.SecurityCredential,
		"MPESA_RESULT_URL": cfg.ResultURL, "MPESA_TIMEOUT_URL": cfg.TimeoutURL,
	}
	if cfg.InitiatorName+cfg.SecurityCredential+cfg.ResultURL+cfg.TimeoutURL != "" {
		for k, v := range initiator {
			if v == "" {
				r.missing = append(r.missing, k)
			}
		}
	}
	if len(r.missing) > 0 {
		return cfg, missingErr("mpesa", r.missing)
	}
	return cfg, nil
}

// CBEBirrConfigFromEnv loads the CBE Birr merchant configuration.
func CBEBirrConfigFromEnv(get Env) (CBEBirrConfig, error) {
	r := &required{get: get}
	cfg := CBEBirrConfig{
		BaseURL:   strings.TrimRight(r.str("CBE_BIRR_BASE_URL"), "/"),
		AppID:     r.str("CBE_BIRR_APP_ID"),
		AppKey:    r.str("CBE_BIRR_APP_KEY"),
		ShortCode: r.str("CBE_BIRR_SHORT_CODE"),
		SecretKey: r.str("CBE_BIRR_SECRET_KEY"),
		NotifyURL: r.str("CBE_BIRR_NOTIFY_URL"),
	}
	if len(r.missing) > 0 {
		return cfg, missingErr("cbebirr", r.missing)
	}
	return cfg, nil
}

func missingErr(provider string, keys []string) error {
	return fmt.Errorf("%s: missing %s", provider, strings.Join(keys, ", "))
}

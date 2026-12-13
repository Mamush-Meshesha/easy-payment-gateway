package integration

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"payment-gateway/provider-service/internal/domain"
)

// Registry holds the provider adapters, built once at startup.
//
// TEST payments go to the provider's sandbox (SandboxHub, or one declared in
// SANDBOX_PROVIDERS), otherwise to the mock adapter. LIVE payments go to the
// adapter of a provider listed in PROVIDERS_ENABLED; any other provider is
// refused. A sandbox can never serve LIVE payments.
type Registry struct {
	live      map[string]domain.ProviderAdapter
	sandboxes map[string]domain.ProviderAdapter
	test      domain.ProviderAdapter
}

// NewRegistry builds a registry from ready adapters (used by tests and RegistryFromEnv).
func NewRegistry(live map[string]domain.ProviderAdapter) *Registry {
	if live == nil {
		live = map[string]domain.ProviderAdapter{}
	}
	return &Registry{live: live, sandboxes: map[string]domain.ProviderAdapter{SandboxHub: NewSandboxHub()}, test: NewMockProviderAdapter()}
}

// WithSandboxes adds sandbox adapters (TEST only).
func (r *Registry) WithSandboxes(sps []SandboxProvider) *Registry {
	for _, sp := range sps {
		r.sandboxes[sp.Code] = NewSandboxAdapter(sp)
	}
	return r
}

// RegistryFromEnv enables the providers listed in PROVIDERS_ENABLED
// (comma-separated codes, e.g. "telebirr,mpesa"). Every enabled provider must be
// fully configured; otherwise the error lists everything that is missing.
func RegistryFromEnv(get Env) (*Registry, error) {
	live := map[string]domain.ProviderAdapter{}
	var errs []error

	for _, code := range strings.Split(get("PROVIDERS_ENABLED"), ",") {
		code = strings.ToLower(strings.TrimSpace(code))
		if code == "" {
			continue
		}
		switch code {
		case "telebirr":
			cfg, err := TelebirrConfigFromEnv(get)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			live[code] = NewTelebirrAdapter(cfg)
		case "mpesa":
			cfg, err := MPesaConfigFromEnv(get)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			live[code] = NewMPesaAdapter(cfg)
		case "cbebirr":
			cfg, err := CBEBirrConfigFromEnv(get)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			live[code] = NewCBEBirrAdapter(cfg)
		default:
			// awashpay, card, … exist only as placeholders: they cannot be enabled.
			errs = append(errs, fmt.Errorf("%s: no live integration exists", code))
		}
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("PROVIDERS_ENABLED: %w", errors.Join(errs...))
	}
	sandboxes, err := SandboxProvidersFromEnv(get)
	if err != nil {
		return nil, err
	}
	return NewRegistry(live).WithSandboxes(sandboxes), nil
}

// For returns the adapter for a provider code in the payment's environment.
func (r *Registry) For(code, environment string) (domain.ProviderAdapter, error) {
	if strings.EqualFold(environment, "TEST") {
		if a, ok := r.sandboxes[strings.ToLower(code)]; ok {
			return a, nil
		}
		return r.test, nil
	}
	a, ok := r.live[strings.ToLower(code)]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrProviderNotEnabled, code)
	}
	return a, nil
}

// Serving reports whether a provider takes LIVE payments and whether TEST
// payments go to its own sandbox (otherwise to the generic mock).
func (r *Registry) Serving(code string) (live, sandbox bool) {
	code = strings.ToLower(code)
	_, live = r.live[code]
	_, sandbox = r.sandboxes[code]
	return live, sandbox
}

// Capabilities reports what a provider can do: its LIVE adapter, else its
// sandbox. A provider with neither is only simulated and reports nothing.
func (r *Registry) Capabilities(code string) domain.Capabilities {
	code = strings.ToLower(code)
	if a, ok := r.live[code]; ok {
		return a.Capabilities()
	}
	if a, ok := r.sandboxes[code]; ok {
		return a.Capabilities()
	}
	return domain.Capabilities{}
}

// Enabled lists the providers enabled for LIVE payments.
func (r *Registry) Enabled() []string {
	codes := make([]string, 0, len(r.live))
	for c := range r.live {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	return codes
}

// UseResultStore gives adapters that complete operations asynchronously (M-Pesa
// B2C and reversals, the sandboxes) the store their results are written to.
func (r *Registry) UseResultStore(s domain.AsyncResultStore) *Registry {
	for _, group := range []map[string]domain.ProviderAdapter{r.live, r.sandboxes} {
		for _, a := range group {
			if u, ok := a.(interface{ UseResultStore(domain.AsyncResultStore) }); ok {
				u.UseResultStore(s)
			}
		}
	}
	return r
}

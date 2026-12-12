package domain

import "errors"

var (
	ErrProviderNotFound      = errors.New("provider not found")
	ErrProviderAlreadyExists = errors.New("provider code already exists")
	ErrInvalidInput          = errors.New("invalid input")
	// ErrProviderNotIntegrated: the adapter exists in code but does not call a real
	// provider yet. It must never report SUCCESS for LIVE money.
	ErrProviderNotIntegrated = errors.New("provider is not integrated for live payments")
	// ErrNotSupported: the provider does not offer this operation.
	ErrNotSupported = errors.New("operation not supported by provider")
	// ErrProviderNotEnabled: the provider is not in PROVIDERS_ENABLED, so LIVE money is refused.
	ErrProviderNotEnabled = errors.New("provider not enabled for live payments")
	// ErrMalformedCallback: authentic, but the body cannot be understood.
	ErrMalformedCallback = errors.New("malformed provider callback")
	// ErrPayeeNameMismatch: the account belongs to somebody else; nothing was sent.
	ErrPayeeNameMismatch = errors.New("account holder name does not match the payee")
	ErrProviderInactive  = errors.New("provider is not active")
	// ErrStatusConflict: the provider is already in that status, or changed meanwhile.
	ErrStatusConflict = errors.New("provider status changed or is already set")
)

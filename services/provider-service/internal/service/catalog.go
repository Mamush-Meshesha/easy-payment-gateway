package service

import (
	"context"
	"errors"
	"log"

	"payment-gateway/provider-service/internal/domain"
)

// catalog lists the providers the gateway knows about. It is seeded into the
// providers table at startup (missing rows only) so every lookup goes through
// the database. Being in the catalog does not enable LIVE payments: that needs
// PROVIDERS_ENABLED plus full configuration (see integration.RegistryFromEnv).
// CatalogEntry is one provider row to seed.
type CatalogEntry struct {
	Code, Name, Country string
	Currencies          []string
	Refund              bool
}

var catalog = []CatalogEntry{
	{"telebirr", "Telebirr", "ET", []string{"ETB"}, true},
	{"mpesa", "M-Pesa (Safaricom Ethiopia)", "ET", []string{"ETB"}, true},
	{"cbebirr", "CBE Birr", "ET", []string{"ETB"}, false},
	{"awashpay", "Awash Pay", "ET", []string{"ETB"}, false},
	{"ethswitch", "EthSwitch", "ET", []string{"ETB"}, false},
	{"card", "Card", "", []string{"ETB", "USD"}, false},
	{"stripe", "Stripe", "", []string{"USD"}, false},
	{"cybersource", "CyberSource", "", []string{"USD"}, false},
}

// SeedCatalog inserts catalog providers that are not in the database yet.
// Existing rows (and any admin changes to them) are left untouched.
// extra adds configured entries (sandbox providers).
func SeedCatalog(ctx context.Context, repo domain.ProviderRepository, extra ...CatalogEntry) error {
	for _, c := range append(append([]CatalogEntry{}, catalog...), extra...) {
		_, err := repo.GetProviderByCode(ctx, c.Code)
		if err == nil {
			continue
		}
		if !errors.Is(err, domain.ErrProviderNotFound) {
			return err
		}

		id := domain.ProviderIDForCode(c.Code)
		caps := make([]domain.ProviderCapability, 0, len(c.Currencies))
		for _, cur := range c.Currencies {
			caps = append(caps, domain.ProviderCapability{
				ID:             domain.ProviderIDForCode(c.Code + "." + cur),
				ProviderID:     id,
				Operation:      "PAYMENT",
				Currency:       cur,
				SupportsRefund: c.Refund,
			})
		}
		if err := repo.CreateProvider(ctx, &domain.Provider{
			ID: id, Code: c.Code, Name: c.Name, Country: c.Country,
			Status: domain.ProviderStatusActive, Capabilities: caps,
		}); err != nil {
			return err
		}
		log.Printf("[CATALOG] seeded provider %s (%s)", c.Code, id)
	}
	return nil
}

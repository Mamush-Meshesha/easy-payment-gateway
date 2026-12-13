package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"payment-gateway/pricing-service/internal/domain"
)

const (
	maxRateBps         = 10000
	defaultChangeLimit = 50
	maxChangeLimit     = 200
	maxActorLen        = 64
)

var (
	currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	uuidRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	methodRe   = regexp.MustCompile(`^[A-Z0-9_]{1,50}$`)
)

// PriceAdmin validates and applies price list changes. Every change needs the
// admin's id; the repository writes it into the price history.
type PriceAdmin struct {
	repo domain.PricingRepository
}

func NewPriceAdmin(repo domain.PricingRepository) *PriceAdmin {
	return &PriceAdmin{repo: repo}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrInvalidRequest, fmt.Sprintf(format, a...))
}

func normCurrency(c string) string { return strings.ToUpper(strings.TrimSpace(c)) }

func checkActor(actor string) error {
	if actor == "" || len(actor) > maxActorLen {
		return invalid("the admin making the change is required")
	}
	return nil
}

func checkRate(rateBps int64) error {
	if rateBps < 0 || rateBps > maxRateBps {
		return invalid("rate_bps must be between 0 and %d", maxRateBps)
	}
	return nil
}

func checkCharges(c domain.Charges) error {
	if err := checkRate(c.RateBps); err != nil {
		return err
	}
	switch {
	case c.FixedFee < 0:
		return invalid("fixed_fee must not be negative")
	case c.MinFee < 0 || c.MaxFee < 0:
		return invalid("min_fee and max_fee must not be negative")
	case c.MaxFee > 0 && c.MinFee > c.MaxFee:
		return invalid("min_fee must not be above max_fee")
	}
	return nil
}

func (a *PriceAdmin) List(ctx context.Context, currency, merchantID string) ([]domain.Price, error) {
	return a.repo.ListPrices(ctx, domain.PriceFilter{Currency: normCurrency(currency), MerchantID: strings.TrimSpace(merchantID)})
}

func (a *PriceAdmin) Create(ctx context.Context, p domain.Price, reason string) (*domain.Price, error) {
	p.Currency = normCurrency(p.Currency)
	p.MerchantID = strings.ToLower(strings.TrimSpace(p.MerchantID))
	p.CorridorID = strings.ToLower(strings.TrimSpace(p.CorridorID))
	p.PaymentMethod = strings.ToUpper(strings.TrimSpace(p.PaymentMethod))
	switch {
	case !currencyRe.MatchString(p.Currency):
		return nil, invalid("currency must be a 3-letter ISO code")
	case p.MerchantID != "" && !uuidRe.MatchString(p.MerchantID):
		return nil, invalid("merchant_id must be a merchant id or empty for the default")
	case p.CorridorID != "" && !uuidRe.MatchString(p.CorridorID):
		return nil, invalid("corridor_id must be a corridor id or empty for every payment")
	case p.PaymentMethod != "" && !methodRe.MatchString(p.PaymentMethod):
		return nil, invalid("payment_method must be letters, digits or _ (or empty for every method)")
	case p.MinVolume < 0:
		return nil, invalid("min_volume must not be negative")
	}
	if err := checkCharges(p.Charges()); err != nil {
		return nil, err
	}
	if err := checkActor(p.UpdatedBy); err != nil {
		return nil, err
	}
	p.ID = ""
	if err := a.repo.CreatePrice(ctx, &p, strings.TrimSpace(reason)); err != nil {
		return nil, err
	}
	return &p, nil
}

func (a *PriceAdmin) Update(ctx context.Context, id string, c domain.Charges, actor, reason string) (*domain.Price, error) {
	if !uuidRe.MatchString(id) {
		return nil, domain.ErrPriceNotFound
	}
	if err := checkCharges(c); err != nil {
		return nil, err
	}
	if err := checkActor(actor); err != nil {
		return nil, err
	}
	return a.repo.UpdatePrice(ctx, id, c, actor, strings.TrimSpace(reason))
}

func (a *PriceAdmin) Delete(ctx context.Context, id, actor, reason string) error {
	if !uuidRe.MatchString(id) {
		return domain.ErrPriceNotFound
	}
	if err := checkActor(actor); err != nil {
		return err
	}
	return a.repo.DeletePrice(ctx, id, actor, strings.TrimSpace(reason))
}

func (a *PriceAdmin) Changes(ctx context.Context, currency string, limit int) ([]domain.PriceChange, error) {
	return a.repo.ListPriceChanges(ctx, normCurrency(currency), historyLimit(limit))
}

func historyLimit(limit int) int {
	if limit <= 0 {
		return defaultChangeLimit
	}
	return min(limit, maxChangeLimit)
}

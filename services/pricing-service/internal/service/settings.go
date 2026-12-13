package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"payment-gateway/pricing-service/internal/domain"
)

var (
	partnerRe = regexp.MustCompile(`^[A-Z0-9_-]{1,50}$`)
	countryRe = regexp.MustCompile(`^[A-Z]{2}$`)
	taxNameRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} .-]{0,39}$`)
)

// Settings answers from, and changes, the partner costs, revenue shares and taxes.
type Settings struct {
	repo domain.SettingRepository
}

func NewSettings(repo domain.SettingRepository) *Settings { return &Settings{repo: repo} }

func clean(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func (s *Settings) List(ctx context.Context, kind string, history bool, limit int) ([]domain.Setting, error) {
	switch kind {
	case domain.KindCost, domain.KindShare, domain.KindTax:
	default:
		return nil, invalid("kind must be COST, SHARE or TAX")
	}
	if history {
		return s.repo.History(ctx, kind, historyLimit(limit))
	}
	return s.repo.Current(ctx, kind)
}

// Save validates a setting and adds it as the newest version of its key.
func (s *Settings) Save(ctx context.Context, in domain.Setting) (*domain.Setting, error) {
	if err := checkActor(in.ActorID); err != nil {
		return nil, err
	}
	if in.Reason = strings.TrimSpace(in.Reason); in.Reason == "" {
		return nil, invalid("a reason is required")
	}
	var err error
	switch v := in.Value; {
	case v.Cost != nil:
		in.Kind, err = domain.KindCost, checkCost(v.Cost)
		in.Key = v.Cost.Leg + "/" + v.Cost.Partner + "/" + v.Cost.Currency
	case v.Share != nil:
		in.Kind, err = domain.KindShare, checkShare(v.Share)
		in.Key = v.Share.CorridorID
	case v.Tax != nil:
		in.Kind, err = domain.KindTax, checkTax(v.Tax)
		in.Key = v.Tax.Country + "/" + strings.ToUpper(v.Tax.Name)
	default:
		err = invalid("a cost, a revenue share or a tax is required")
	}
	if err != nil {
		return nil, err
	}
	in.ID, in.ChangedAt = 0, time.Now().UTC()
	if err := s.repo.Save(ctx, &in); err != nil {
		return nil, err
	}
	return &in, nil
}

func checkCost(c *domain.Cost) error {
	c.Leg, c.Partner, c.Currency = clean(c.Leg), clean(c.Partner), normCurrency(c.Currency)
	if c.PaymentsPerMessage == 0 {
		c.PaymentsPerMessage = 1
	}
	switch {
	case c.Leg != domain.LegCollection && c.Leg != domain.LegSettlement && c.Leg != domain.LegPayout:
		return invalid("leg must be COLLECTION, SETTLEMENT or PAYOUT")
	case !partnerRe.MatchString(c.Partner):
		return invalid("partner must be a provider code or a settlement route")
	case !currencyRe.MatchString(c.Currency):
		return invalid("currency must be a 3-letter ISO code")
	case c.FixedFee < 0 || c.MessageFee < 0:
		return invalid("fixed_fee and message_fee must not be negative")
	case c.PaymentsPerMessage < 1:
		return invalid("payments_per_message must be at least 1")
	}
	return checkRate(c.RateBps)
}

func checkShare(r *domain.RevenueShare) error {
	if r.CorridorID = strings.ToLower(strings.TrimSpace(r.CorridorID)); r.CorridorID != "" && !uuidRe.MatchString(r.CorridorID) {
		return invalid("corridor_id must be a corridor id or empty for every corridor")
	}
	if len(r.Lines) == 0 {
		return invalid("at least one party is required")
	}
	var total int64
	seen := map[string]bool{}
	for i := range r.Lines {
		l := &r.Lines[i]
		l.Party = clean(l.Party)
		switch {
		case !partnerRe.MatchString(l.Party):
			return invalid("party must be a short code such as LICENSEE")
		case seen[l.Party]:
			return invalid("%s is listed twice", l.Party)
		case l.Bps <= 0 || l.Bps > maxRateBps:
			return invalid("the share of %s must be between 1 and %d basis points", l.Party, maxRateBps)
		}
		seen[l.Party] = true
		total += l.Bps
	}
	if total > maxRateBps {
		return invalid("the shares add up to more than the fee")
	}
	return nil
}

func checkTax(t *domain.Tax) error {
	t.Country, t.Name = clean(t.Country), strings.TrimSpace(t.Name)
	switch {
	case !countryRe.MatchString(t.Country):
		return invalid("country must be a 2-letter ISO code")
	case !taxNameRe.MatchString(t.Name):
		return invalid("name must be a short name such as VAT")
	}
	return checkRate(t.RateBps)
}

func (s *Settings) Taxes(ctx context.Context, country string) ([]domain.Tax, error) {
	all, err := s.repo.Current(ctx, domain.KindTax)
	if err != nil {
		return nil, err
	}
	var out []domain.Tax
	for _, v := range all {
		if v.Value.Tax != nil && v.Value.Tax.Country == clean(country) {
			out = append(out, *v.Value.Tax)
		}
	}
	return out, nil
}

// EstimateCosts prices each item. An item without a partner gets the dearest
// one of its leg and currency, so a margin is never shown too high.
func (s *Settings) EstimateCosts(ctx context.Context, items []domain.CostItem) ([]domain.ItemCost, error) {
	all, err := s.repo.Current(ctx, domain.KindCost)
	if err != nil {
		return nil, err
	}
	out := make([]domain.ItemCost, len(items))
	for i, it := range items {
		if it.Amount < 0 {
			return nil, invalid("an amount must not be negative")
		}
		for _, v := range all {
			c := v.Value.Cost
			if c == nil || c.Leg != clean(it.Leg) || c.Currency != normCurrency(it.Currency) || (it.Partner != "" && c.Partner != clean(it.Partner)) {
				continue
			}
			share := (c.MessageFee + c.PaymentsPerMessage - 1) / c.PaymentsPerMessage // rounded up
			if amount := percentOf(it.Amount, c.RateBps) + c.FixedFee + share; !out[i].Known || amount > out[i].Amount {
				out[i] = domain.ItemCost{Known: true, Amount: amount, Partner: c.Partner}
			}
		}
	}
	return out, nil
}

// SplitRevenue gives each party its part of a fee, rounded down; what is left
// stays with the platform.
func (s *Settings) SplitRevenue(ctx context.Context, corridorID string, fee int64) ([]domain.PartyAmount, error) {
	if fee < 0 {
		return nil, invalid("the fee must not be negative")
	}
	all, err := s.repo.Current(ctx, domain.KindShare)
	if err != nil {
		return nil, err
	}
	var share *domain.RevenueShare
	for _, v := range all {
		r := v.Value.Share
		if r != nil && (r.CorridorID == strings.ToLower(corridorID) || (r.CorridorID == "" && share == nil)) {
			share = r
		}
	}
	if share == nil {
		return nil, nil
	}
	var out []domain.PartyAmount
	for _, l := range share.Lines {
		if amount := (fee/10000)*l.Bps + (fee%10000)*l.Bps/10000; amount > 0 {
			out = append(out, domain.PartyAmount{Party: l.Party, Amount: amount})
		}
	}
	return out, nil
}

package engine

import (
	"context"
	"fmt"
	"strconv"
	"time"

	money "payment-gateway/go-money"
)

// Kinds of monitoring rules.
const (
	RuleVelocity    = "VELOCITY"         // Count payments by one payer in the window
	RuleStructuring = "STRUCTURING"      // Count payments WithinPercent below the limit in the window
	RuleCorridor    = "UNUSUAL_CORRIDOR" // the first payer from a country after Count payments
	RuleInOut       = "RAPID_IN_OUT"     // the payer's account was paid by a merchant in the window
	RuleRound       = "ROUND_AMOUNTS"    // Count payments that are multiples of RoundTo in the window
)

var RuleKinds = []string{RuleVelocity, RuleStructuring, RuleCorridor, RuleInOut, RuleRound}

// runRules returns the names of the rules the payment meets and their scores
// together. The payment itself counts too.
func (e *Engine) runRules(ctx context.Context, c *Check) ([]string, int, error) {
	var rules []Rule
	if err := e.db.WithContext(ctx).Where("enabled").Order("kind").Find(&rules).Error; err != nil {
		return nil, 0, err
	}
	var met []string
	score := 0
	for _, r := range rules {
		hit, err := e.meets(ctx, &r, c)
		if err != nil {
			return nil, 0, fmt.Errorf("rule %s: %w", r.Kind, err)
		}
		if hit {
			met = append(met, r.Name)
			score += r.Score
		}
	}
	return met, score, nil
}

func (e *Engine) meets(ctx context.Context, r *Rule, c *Check) (bool, error) {
	earlier := e.db.WithContext(ctx).Model(&Check{}).Where("environment = ?", c.Environment)
	since := c.CreatedAt.Add(-time.Duration(r.WindowMinutes) * time.Minute)
	byPayer := func() (int64, error) {
		var n int64
		err := earlier.Where("payer = ? AND created_at >= ?", c.Payer, since).Count(&n).Error
		return n + 1, err
	}
	switch r.Kind {
	case RuleVelocity:
		if c.Payer == "" {
			return false, nil
		}
		n, err := byPayer()
		return n >= int64(r.Count), err

	case RuleStructuring:
		country, err := e.countryRule(e.db.WithContext(ctx), c.PayerCountry)
		if err != nil || country == nil || country.Currency != c.Currency || c.Payer == "" {
			return false, err
		}
		limit := country.TravelFrom
		if limit == 0 {
			limit = country.LargeFrom
		}
		low := limit - limit/100*int64(r.WithinPercent)
		if limit == 0 || c.Amount < low || c.Amount >= limit {
			return false, nil
		}
		earlier = earlier.Where("currency = ? AND amount >= ? AND amount < ?", c.Currency, low, limit)
		n, err := byPayer()
		return n >= int64(r.Count), err

	case RuleCorridor:
		if !c.CrossBorder {
			return false, nil
		}
		var all, same int64
		if err := earlier.Where("merchant_id = ? AND action <> ?", c.MerchantID, Refuse).
			Select("COUNT(*), COALESCE(SUM(CASE WHEN payer_country = ? THEN 1 ELSE 0 END), 0)", c.PayerCountry).Row().Scan(&all, &same); err != nil {
			return false, err
		}
		return all >= int64(r.Count) && same == 0, nil

	case RuleInOut:
		if c.Payer == "" {
			return false, nil
		}
		var n int64
		err := earlier.Where("beneficiary = ? AND created_at >= ? AND action <> ?", c.Payer, since, Refuse).Count(&n).Error
		return n > 0, err

	case RuleRound:
		unit, err := money.ParseMajor(strconv.FormatInt(r.RoundTo, 10), c.Currency)
		if err != nil || c.Payer == "" || c.Amount%unit != 0 {
			return false, err
		}
		earlier = earlier.Where("currency = ? AND amount % ? = 0", c.Currency, unit)
		n, err := byPayer()
		return n >= int64(r.Count), err
	}
	return false, fmt.Errorf("unknown kind %q", r.Kind)
}

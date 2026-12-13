package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	money "payment-gateway/go-money"
)

// Policy is everything admins decide about compliance.
type Policy struct {
	Rules      []Rule
	Countries  []CountryRule
	Tiers      []TierLimit
	Formats    []ReportFormat
	AlertScore int
	HoldScore  int
}

func (e *Engine) Policy(ctx context.Context) (*Policy, error) {
	p := &Policy{AlertScore: e.cfg.AlertScore, HoldScore: e.cfg.HoldScore}
	db := e.db.WithContext(ctx)
	for _, err := range []error{
		db.Order("kind").Find(&p.Rules).Error, db.Order("country").Find(&p.Countries).Error,
		db.Order("country, currency, tier").Find(&p.Tiers).Error, db.Order("country, kind").Find(&p.Formats).Error,
	} {
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}

// save writes one policy row and the record of the change.
func save[T any](e *Engine, ctx context.Context, what string, row *T, actor string) (*T, error) {
	if actor == "" {
		return nil, fmt.Errorf("%w: who changes it is required", ErrInvalid)
	}
	err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(row).Error; err != nil {
			return err
		}
		return logChange(tx, what, row, actor, e.now())
	})
	return row, err
}

func (e *Engine) SaveRule(ctx context.Context, r Rule, actor string) (*Rule, error) {
	r.Name = strings.TrimSpace(r.Name)
	window := r.WindowMinutes >= 1 && r.WindowMinutes <= 90*24*60
	switch {
	case !slices.Contains(RuleKinds, r.Kind):
		return nil, fmt.Errorf("%w: the kind is one of %s", ErrInvalid, strings.Join(RuleKinds, ", "))
	case r.Name == "":
		return nil, fmt.Errorf("%w: the rule needs a name", ErrInvalid)
	case r.Score < 1 || r.Score > 100:
		return nil, fmt.Errorf("%w: the score is 1 to 100", ErrInvalid)
	case r.Kind != RuleCorridor && !window:
		return nil, fmt.Errorf("%w: the time window is 1 minute to 90 days", ErrInvalid)
	case r.Kind != RuleInOut && r.Count < 2:
		return nil, fmt.Errorf("%w: the number of payments is at least 2", ErrInvalid)
	case r.Kind == RuleStructuring && (r.WithinPercent < 1 || r.WithinPercent > 50):
		return nil, fmt.Errorf("%w: just below the limit is 1 to 50 percent", ErrInvalid)
	case r.Kind == RuleRound && r.RoundTo < 1:
		return nil, fmt.Errorf("%w: the round amount is at least 1", ErrInvalid)
	}
	r.UpdatedBy, r.UpdatedAt = actor, e.now()
	return save(e, ctx, "rule "+r.Kind, &r, actor)
}

func (e *Engine) SaveCountryRule(ctx context.Context, r CountryRule, actor string) (*CountryRule, error) {
	switch {
	case !code(r.Country, 2) || !money.IsSupported(r.Currency):
		return nil, fmt.Errorf("%w: a country and one of our currencies are required", ErrInvalid)
	case r.TravelFrom < 0 || r.LargeFrom < 0 || r.SecondFrom < 0:
		return nil, fmt.Errorf("%w: amounts are zero or more", ErrInvalid)
	case r.RetentionDays < 365:
		return nil, fmt.Errorf("%w: personal data is kept for at least a year", ErrInvalid)
	}
	r.UpdatedBy, r.UpdatedAt = actor, e.now()
	return save(e, ctx, "country "+r.Country, &r, actor)
}

func (e *Engine) SaveTierLimit(ctx context.Context, l TierLimit, actor string) (*TierLimit, error) {
	switch {
	case !code(l.Country, 2) || !money.IsSupported(l.Currency):
		return nil, fmt.Errorf("%w: a country and one of our currencies are required", ErrInvalid)
	case l.Tier < 0 || l.Tier > 3:
		return nil, fmt.Errorf("%w: the level of verification is 0 to 3", ErrInvalid)
	case l.PerPayment <= 0 || l.PerMonth < l.PerPayment:
		return nil, fmt.Errorf("%w: the monthly limit is at least the one per payment", ErrInvalid)
	}
	l.UpdatedBy, l.UpdatedAt = actor, e.now()
	return save(e, ctx, fmt.Sprintf("limit %s/%d/%s", l.Country, l.Tier, l.Currency), &l, actor)
}

func (e *Engine) SaveReportFormat(ctx context.Context, f ReportFormat, actor string) (*ReportFormat, error) {
	fields, known := ReportFields[f.Kind]
	switch {
	case !code(f.Country, 2) || !known:
		return nil, fmt.Errorf("%w: a country and a kind of report are required", ErrInvalid)
	case !oneOf(f.Delimiter, ",", ";", "|", "\t"):
		return nil, fmt.Errorf("%w: the columns are separated by a comma, semicolon, bar or tab", ErrInvalid)
	case dateFormats[f.DateFormat] == "":
		return nil, fmt.Errorf("%w: dates are written ISO, DMY or YMD", ErrInvalid)
	case len(f.Columns) == 0:
		return nil, fmt.Errorf("%w: the report needs columns", ErrInvalid)
	}
	for _, c := range f.Columns {
		if strings.TrimSpace(c.Header) == "" || !slices.Contains(fields, c.Field) {
			return nil, fmt.Errorf("%w: column %q has no header, or the report has no field %q", ErrInvalid, c.Header, c.Field)
		}
	}
	f.UpdatedBy, f.UpdatedAt = actor, e.now()
	return save(e, ctx, "report "+f.Country+"/"+f.Kind, &f, actor)
}

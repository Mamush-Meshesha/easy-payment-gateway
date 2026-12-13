package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/compliance-service/internal/names"
)

const (
	Allow  = "ALLOW"
	Review = "REVIEW"
	Refuse = "REFUSE"

	CodeLists     = "lists_out_of_date"
	CodeMerchant  = "merchant_not_cleared"
	CodeLimit     = "limit_exceeded"
	CodeResidency = "data_residency"
	CodeDetails   = "payer_details_required"

	// What a payer may read. It never says that a name is on a list.
	messageReview = "This payment is being checked. It goes on, or is refused, when the check is finished."
)

// Outcomes that mean that no money came in.
var notPaid = []string{"FAILED", "CANCELLED", "EXPIRED"}

type PaymentRequest struct {
	PaymentID        uuid.UUID
	Environment      string
	MerchantID       string
	Payer            Person
	PayerCountry     string
	Amount           int64
	Currency         string
	CrossBorder      bool
	MerchantAmount   int64
	MerchantCurrency string
	ReviewReason     string
}

func (r *PaymentRequest) validate() error {
	if err := validEnvironment(r.Environment); err != nil {
		return err
	}
	switch {
	case r.PaymentID == uuid.Nil || r.MerchantID == "":
		return fmt.Errorf("%w: a payment and its merchant are required", ErrInvalid)
	case r.Amount <= 0 || !code(r.Currency, 3) || r.MerchantAmount <= 0 || !code(r.MerchantCurrency, 3):
		return fmt.Errorf("%w: amounts above zero in three-letter currencies are required", ErrInvalid)
	case r.PayerCountry != "" && !code(r.PayerCountry, 2), r.CrossBorder && r.PayerCountry == "":
		return fmt.Errorf("%w: the payer's country is a two-letter code", ErrInvalid)
	}
	return nil
}

func digits(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
}

// CheckPayment answers for one payment, once: asked again, it says the same.
// Only a refusal is looked at again, because the payer may add what was missing.
// LIVE payments are refused wherever something needed is missing or unknown;
// TEST ones are not, so that a sandbox works without it.
func (e *Engine) CheckPayment(ctx context.Context, r PaymentRequest) (*Check, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	if c, err := e.answered(ctx, r.PaymentID); c != nil || err != nil {
		return c, err
	}
	m, err := e.merchants.Get(ctx, r.MerchantID)
	if err != nil {
		return nil, fmt.Errorf("merchant: %w", err)
	}
	if r.PayerCountry == "" {
		r.PayerCountry = m.Country
	}
	b := e.book.Load()
	c := &Check{PaymentID: r.PaymentID, Environment: r.Environment, MerchantID: r.MerchantID, MerchantCountry: m.Country,
		PayerCountry: r.PayerCountry, CrossBorder: r.CrossBorder, Amount: r.Amount, Currency: r.Currency,
		MerchantAmount: r.MerchantAmount, MerchantCurrency: r.MerchantCurrency, Missing: []string{}, Lists: map[string]int64{}, CreatedAt: e.now()}
	if b != nil {
		c.Lists = b.versions
	}
	r.Payer.Phone = digits(r.Payer.Phone)
	c.Payer = e.box.Hash(r.Payer.Phone)

	travel, err := e.refuse(ctx, b, &r, m, c)
	if err != nil {
		return nil, err
	}
	var kase *Case
	if c.Action != Refuse {
		if kase, err = e.judge(ctx, &r, c); err != nil {
			return nil, err
		}
	}
	err = e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if kase != nil {
			if err := openCase(tx, kase); err != nil {
				return err
			}
			c.CaseID = &kase.ID
		}
		if travel != nil && c.Action != Refuse {
			if err := tx.Create(travel).Error; err != nil {
				return err
			}
		}
		// A refusal is replaced; an answer that let it go on or held it never is.
		res := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "payment_id"}}, UpdateAll: true,
			Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("compliance_checks.action = ?", Refuse)}}}).Create(c)
		if res.Error == nil && res.RowsAffected == 0 {
			return errAnswered
		}
		return res.Error
	})
	if err != nil {
		// Asked twice at the same time: the first answer counts.
		if first, readErr := e.answered(ctx, r.PaymentID); first != nil && readErr == nil {
			return first, nil
		}
		return nil, err
	}
	return c, nil
}

var errAnswered = errors.New("the payment was checked at the same time")

func (e *Engine) answered(ctx context.Context, id uuid.UUID) (*Check, error) {
	var c Check
	err := e.db.WithContext(ctx).First(&c, "payment_id = ? AND action <> ?", id, Refuse).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &c, err
}

// refuse sets why the payment cannot be made, if so, and returns the record of
// who pays whom.
func (e *Engine) refuse(ctx context.Context, b *book, r *PaymentRequest, m *Merchant, c *Check) (*TravelRecord, error) {
	no := func(code, message string) (*TravelRecord, error) {
		c.Action, c.Code, c.Message = Refuse, code, message
		return nil, nil
	}
	live := r.Environment == Live
	if live {
		if stale := b.stale(e.now(), r.PayerCountry, m.Country); len(stale) > 0 {
			return no(CodeLists, "Payments are paused for a moment. Try again later.")
		}
		clear, _, err := e.CheckMerchant(ctx, m)
		if err != nil {
			return nil, err
		}
		if !clear {
			return no(CodeMerchant, "This merchant cannot take payments at the moment.")
		}
		residency, err := e.countries.Residency(ctx, r.PayerCountry)
		if err != nil {
			return nil, fmt.Errorf("country %s: %w", r.PayerCountry, err)
		}
		if residency != "NONE" && !slices.Contains(e.cfg.StoredIn, r.PayerCountry) && !e.box.Elsewhere(r.PayerCountry) {
			return no(CodeResidency, "Payments from this country are not available.")
		}
	}
	if message, err := e.overLimit(ctx, r.Environment, m, r.MerchantAmount, r.MerchantCurrency); err != nil {
		return nil, err
	} else if message != "" {
		return no(CodeLimit, message)
	}

	if !r.CrossBorder {
		return nil, nil
	}
	rule, err := e.countryRule(e.db.WithContext(ctx), r.PayerCountry)
	if err != nil {
		return nil, err
	}
	has := map[string]bool{
		detailName:  len(names.Tokens(r.Payer.Name)) >= 2,
		detailPhone: r.Payer.Phone != "",
		// An ID number or an address does as well.
		detailBirthDate: e.birthDate(r.Payer.BirthDate) || strings.TrimSpace(r.Payer.IDNumber) != "" || strings.TrimSpace(r.Payer.Address) != "",
	}
	for _, d := range detailsNeeded(live, rule, r.Currency, r.Amount) {
		if !has[d] {
			c.Missing = append(c.Missing, d)
		}
	}
	if r.Payer.BirthDate != "" && !e.birthDate(r.Payer.BirthDate) && !slices.Contains(c.Missing, detailBirthDate) {
		c.Missing = append(c.Missing, detailBirthDate)
	}
	if len(c.Missing) > 0 {
		return no(CodeDetails, "The law asks who pays: give the payer's full name and phone number, and the birth date, ID number or address.")
	}

	account, err := e.merchants.Account(ctx, r.MerchantID, r.MerchantCurrency)
	if err != nil {
		return nil, fmt.Errorf("payout account: %w", err)
	}
	if account == "" && live {
		return no(CodeMerchant, "This merchant has no account to be paid to.")
	}
	c.Beneficiary = e.box.Hash(digits(account))
	if strings.TrimSpace(r.Payer.Name) == "" {
		return nil, nil
	}
	sealed, err := e.seal(ctx, r.PayerCountry, Transfer{Originator: r.Payer, Beneficiary: m.LegalName, BeneficiaryAccount: account, BeneficiaryCountry: m.Country})
	if err != nil {
		return nil, err
	}
	return &TravelRecord{PaymentID: r.PaymentID, Environment: r.Environment, PayerCountry: r.PayerCountry, Sealed: sealed, CreatedAt: c.CreatedAt}, nil
}

// birthDate says whether v is the birth date of somebody alive.
func (e *Engine) birthDate(v string) bool {
	d, err := time.Parse(time.DateOnly, v)
	return err == nil && d.Before(e.now()) && d.Year() > e.now().Year()-130
}

// judge screens the payer and runs the monitoring rules. The case, if any, is
// not stored yet.
func (e *Engine) judge(ctx context.Context, r *PaymentRequest, c *Check) (*Case, error) {
	c.Action = Allow
	var matches []Match
	var err error
	if len(names.Tokens(r.Payer.Name)) > 0 {
		c.Screened = true
		if matches, err = e.screen(e.db.WithContext(ctx), r.Payer, e.clearedAs(SubjectPayment, r.Environment, r.MerchantID, r.Payer)); err != nil {
			return nil, err
		}
	}
	rules, score, err := e.runRules(ctx, c)
	if err != nil {
		return nil, err
	}
	c.Score = score
	held := len(matches) > 0 || r.ReviewReason != "" || score >= e.cfg.HoldScore
	if !held && score < e.cfg.AlertScore {
		return nil, nil
	}
	k := &Case{ID: uuid.Must(uuid.NewV7()), Environment: r.Environment, Kind: KindMonitoring, Subject: SubjectPayment, PaymentID: &r.PaymentID,
		MerchantID: r.MerchantID, Country: r.PayerCountry, Amount: r.Amount, Currency: r.Currency, Held: held, Status: StatusOpen,
		PersonHash: e.identity(r.Payer), CreatedAt: c.CreatedAt}
	var why []string
	if len(matches) > 0 {
		k.Kind = kindOf(matches)
		why = append(why, "The payer's name is like "+listed(matches))
	} else if r.ReviewReason != "" {
		k.Kind = KindRisk
	}
	if r.ReviewReason != "" {
		why = append(why, "Risk rule: "+r.ReviewReason)
	}
	k.Summary = clip(strings.Join(append(why, rules...), ". "), 500)
	if k.Sealed, err = e.seal(ctx, r.PayerCountry, CaseFacts{Person: r.Payer, Matches: matches[:min(len(matches), maxMatches)], Rules: rules}); err != nil {
		return nil, err
	}
	if held {
		c.Action, c.Message = Review, messageReview
	}
	return k, nil
}

// maxMatches are kept in a case; the best ones come first.
const maxMatches = 50

func clip(v string, n int) string {
	if r := []rune(v); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return v
}

// listed counts matches by list: "3 listed names (EU, UN)".
func listed(matches []Match) string {
	var codes []string
	for _, m := range matches {
		if !slices.Contains(codes, m.ListCode) {
			codes = append(codes, m.ListCode)
		}
	}
	slices.Sort(codes)
	word := "names"
	if len(matches) == 1 {
		word = "name"
	}
	return fmt.Sprintf("%d listed %s (%s)", len(matches), word, strings.Join(codes, ", "))
}

// The payer details a check can ask for.
const (
	detailName      = "payer.name"
	detailPhone     = "payerPhone"
	detailBirthDate = "payer.birthDate"
)

// detailsNeeded says what a cross-border payment must say about its payer. rule
// is the payer's country's, nil when it has none.
func detailsNeeded(live bool, rule *CountryRule, currency string, amount int64) []string {
	if rule != nil && rule.Currency == currency && amount >= rule.TravelFrom || live && (rule == nil || rule.Currency != currency) {
		return []string{detailName, detailPhone, detailBirthDate}
	}
	if live {
		return []string{detailName} // without it nobody can be screened
	}
	return nil
}

// PayerDetails says what a cross-border payment will need to say about its payer.
func (e *Engine) PayerDetails(ctx context.Context, env, country, currency string, amount int64) ([]string, error) {
	rule, err := e.countryRule(e.db.WithContext(ctx), country)
	if err != nil {
		return nil, err
	}
	return detailsNeeded(env == Live, rule, currency, amount), nil
}

// CheckLimit says why the merchant may not take the amount; "" when it may.
func (e *Engine) CheckLimit(ctx context.Context, env, merchantID string, amount int64, currency string) (string, error) {
	if err := validEnvironment(env); err != nil {
		return "", err
	}
	m, err := e.merchants.Get(ctx, merchantID)
	if err != nil {
		return "", fmt.Errorf("merchant: %w", err)
	}
	return e.overLimit(ctx, env, m, amount, currency)
}

func (e *Engine) overLimit(ctx context.Context, env string, m *Merchant, amount int64, currency string) (string, error) {
	var l TierLimit
	err := e.db.WithContext(ctx).First(&l, "country = ? AND tier = ? AND currency = ?", m.Country, m.Tier, currency).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if env == Live {
			return "No limit is set for this merchant's level of verification in " + currency + ".", nil
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if amount > l.PerPayment {
		return "The payment is above what this merchant's level of verification allows. A higher level raises the limit.", nil
	}
	now := e.now().UTC()
	var month int64
	err = e.db.WithContext(ctx).Model(&Check{}).
		Where("environment = ? AND merchant_id = ? AND merchant_currency = ? AND created_at >= ? AND action <> ? AND outcome NOT IN ?",
			env, m.ID, currency, time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), Refuse, notPaid).
		Select("COALESCE(SUM(merchant_amount), 0)").Scan(&month).Error
	if err != nil {
		return "", err
	}
	if month+amount > l.PerMonth {
		return "This merchant has reached the monthly limit of its level of verification. A higher level raises the limit.", nil
	}
	return "", nil
}

func (e *Engine) countryRule(db *gorm.DB, country string) (*CountryRule, error) {
	var r CountryRule
	err := db.First(&r, "country = ?", country).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &r, err
}

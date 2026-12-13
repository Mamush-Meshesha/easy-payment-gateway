package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/go-iso20022"
	"payment-gateway/go-money"
)

// ErrNoAccount: no bank account is entered for one side of an instruction.
var ErrNoAccount = errors.New("no bank account")

// SaveAccount stores the platform's account in a country, for one currency.
func (e *Engine) SaveAccount(ctx context.Context, a BankAccount) (*BankAccount, error) {
	up := func(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
	a.Country, a.Currency, a.BIC = up(a.Country), up(a.Currency), up(a.BIC)
	a.Name, a.Account = strings.TrimSpace(a.Name), strings.TrimSpace(a.Account)
	a.OpensAt, a.CutOff = strings.TrimSpace(a.OpensAt), strings.TrimSpace(a.CutOff)
	if err := validEnvironment(a.Environment); err != nil {
		return nil, err
	}
	switch {
	case !countryRe.MatchString(a.Country) || !money.IsSupported(a.Currency):
		return nil, fmt.Errorf("%w: a country (ISO 3166-1 alpha-2) and a currency are required", ErrInvalid)
	case a.Name == "" || len(a.Name) > 140:
		return nil, fmt.Errorf("%w: the account holder is 1 to 140 characters", ErrInvalid)
	case !iso20022.ValidBIC(a.BIC):
		return nil, fmt.Errorf("%w: the BIC has 8 or 11 characters, e.g. CBETETAA", ErrInvalid)
	case !iso20022.ValidAccount(a.Account):
		return nil, fmt.Errorf("%w: the account is an IBAN or account number of at most 34 characters", ErrInvalid)
	case !validHours(a.OpensAt, a.CutOff):
		return nil, fmt.Errorf("%w: the bank's opening time and cut-off are times like 08:00 and 15:00, the cut-off later", ErrInvalid)
	case a.Environment == Live && a.CutOff == "":
		return nil, fmt.Errorf("%w: a LIVE account needs the bank's opening time and cut-off", ErrInvalid)
	}
	a.UpdatedAt = e.now().UTC()
	if err := e.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&a).Error; err != nil {
		return nil, err
	}
	return &a, nil
}

func (e *Engine) ListAccounts(ctx context.Context, environment string) ([]BankAccount, error) {
	if err := validEnvironment(environment); err != nil {
		return nil, err
	}
	var out []BankAccount
	err := e.db.WithContext(ctx).Where("environment = ?", environment).Order("country, currency").Find(&out).Error
	return out, err
}

// bankAccount returns the platform's account for one side of an instruction.
// TEST money needs none: the simulated bank does not look at it.
func (e *Engine) bankAccount(tx *gorm.DB, env, country, currency string) (*BankAccount, error) {
	var a BankAccount
	err := tx.Take(&a, "environment = ? AND country = ? AND currency = ?", env, country, currency).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if env == Test {
			return &BankAccount{Name: "Test account " + country, BIC: "TEST" + country + "XX", Account: "TEST" + country + currency}, nil
		}
		return nil, fmt.Errorf("%w for %s in %s", ErrNoAccount, currency, country)
	}
	return &a, err
}

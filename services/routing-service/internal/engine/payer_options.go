package engine

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PayerMethod is a scheme a payer can pay with.
type PayerMethod struct {
	Code, Name, Type string
	Rails            []string // that collect for it
}

// PayerOption is a country, and a currency of it, that payers can pay from.
type PayerOption struct {
	Country    Country
	Currency   string
	CorridorID uuid.UUID // uuid.Nil in the merchant's own country
	Methods    []PayerMethod
}

// PayerOptions returns where payers of a merchant can pay from: every corridor
// that would take a payment now, and the merchant's own country.
func (s *CorridorStore) PayerOptions(merchantID uuid.UUID, home, currency, environment string, kycTier int32) ([]PayerOption, error) {
	home, currency = upper(home), upper(currency)
	corridors, err := s.List(&merchantID)
	if err != nil {
		return nil, err
	}
	var out []PayerOption
	for _, c := range corridors {
		if c.DstCurrency != currency || c.SrcCurrency == currency {
			continue
		}
		_, err := s.Resolve(ResolveRequest{MerchantID: merchantID, PayerCountry: c.SrcCountry, SourceCurrency: c.SrcCurrency,
			SettlementCurrency: currency, Environment: environment, KycTier: kycTier, CheckOnly: true})
		if err != nil {
			if slices.ContainsFunc(closed, func(known error) bool { return errors.Is(err, known) }) {
				continue
			}
			return nil, err
		}
		o, err := s.payerOption(c.SrcCountry, c.SrcCurrency, c.CollectProvider, environment)
		if err != nil {
			return nil, err
		}
		if o.CorridorID = c.ID; len(o.Methods) > 0 {
			out = append(out, *o)
		}
	}
	o, err := s.payerOption(home, currency, "", environment)
	if err == nil && slices.Contains(o.Country.Currencies, currency) {
		out = append(out, *o)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	slices.SortFunc(out, func(a, b PayerOption) int {
		return cmp.Or(cmp.Compare(a.Country.Name, b.Country.Name), cmp.Compare(a.Currency, b.Currency))
	})
	return out, nil
}

// closed are the reasons why a corridor takes no payments now.
var closed = []error{ErrNoCorridor, ErrCorridorDisabled, ErrMerchantNotEnabled, ErrAmbiguousCorridor, ErrKycTier,
	ErrCountryNotOpen, ErrCountryCurrency, ErrRouteApproval, ErrRailNotCertified}

// payerOption lists the schemes of a country that can collect. rail is the
// corridor's; "" = any. The sandbox plays every scheme.
func (s *CorridorStore) payerOption(country, currency, rail, environment string) (*PayerOption, error) {
	o := &PayerOption{Currency: currency}
	if err := s.db.Where("iso2 = ?", country).Take(&o.Country).Error; err != nil {
		return nil, err
	}
	var schemes []Scheme
	if err := s.db.Where("country = ? AND currency = ? AND enabled", country, currency).Order("name").Find(&schemes).Error; err != nil {
		return nil, err
	}
	test := environment == environmentTest
	for _, sc := range schemes {
		if !slices.Contains(sc.Capabilities, CapCollect) {
			continue
		}
		m := PayerMethod{Code: sc.Code, Name: sc.Name, Type: sc.Type}
		for _, r := range sc.Rails {
			if r.Enabled && slices.Contains(r.Capabilities, CapCollect) && (test || r.CertifiedAt != nil) {
				m.Rails = append(m.Rails, r.Rail)
			}
		}
		if rail == "" || slices.Contains(m.Rails, rail) || test && strings.HasPrefix(rail, sandboxPrefix) {
			o.Methods = append(o.Methods, m)
		}
	}
	return o, nil
}

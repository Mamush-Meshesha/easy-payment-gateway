package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/go-schemes"
)

var (
	ErrInvalidScheme    = errors.New("invalid scheme")
	ErrSchemeNotFound   = errors.New("scheme not found")
	ErrSchemeChanged    = errors.New("the scheme was changed by someone else; reload it and try again")
	ErrSchemeExists     = errors.New("the scheme already exists in this currency")
	ErrRailNotCertified = errors.New("no certified rail for this payment")
)

// What a scheme or a rail can do.
const (
	CapCollect   = "COLLECT"
	CapPayout    = "PAYOUT"
	CapRefund    = "REFUND"
	CapQuery     = "QUERY"
	CapNameCheck = "NAME_CHECK"
)

var (
	capabilities = []string{CapCollect, CapPayout, CapRefund, CapQuery, CapNameCheck}
	schemeTypes  = []string{"MOBILE_MONEY", "BANK", "CARD"}
	schemeCodeRe = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)
)

const (
	maxSchemeCode = 50
	maxSchemeName = 100
	cutOffLayout  = "15:04"
)

// SchemeRail is one way to reach a scheme: a provider-service adapter, direct
// or through an aggregator.
type SchemeRail struct {
	Rail         string     `json:"rail"` // provider code
	Capabilities []string   `json:"capabilities"`
	Enabled      bool       `json:"enabled"`
	CertifiedAt  *time.Time `json:"certifiedAt,omitempty"` // passed the conformance kit for these capabilities
}

// Scheme is a wallet or bank transfer of one country in one currency.
type Scheme struct {
	Code         string   `gorm:"size:50;primaryKey" json:"code"` // ends with the country, e.g. mtn_momo_gh
	Currency     string   `gorm:"size:3;primaryKey" json:"currency"`
	Country      string   `gorm:"size:2;not null;index" json:"country"`
	Type         string   `gorm:"size:20;not null" json:"type"`
	Name         string   `gorm:"size:100;not null" json:"name"`
	Capabilities []string `gorm:"type:text;serializer:json;not null" json:"capabilities"`
	MinAmount    int64    `gorm:"not null" json:"minAmount"` // per payment, minor units; 0 = none
	MaxAmount    int64    `gorm:"not null" json:"maxAmount"`
	CutOff       string   `gorm:"size:5;not null" json:"cutOff"` // HH:MM in the country's time zone; "" = none
	// DisputeResponseDays is how long a merchant has to answer a dispute.
	DisputeResponseDays int32        `gorm:"not null;default:7" json:"disputeResponseDays"`
	Enabled             bool         `gorm:"not null" json:"enabled"`
	Rails               []SchemeRail `gorm:"type:text;serializer:json;not null" json:"rails"` // best first
	Version             int64        `gorm:"not null" json:"version"`
	UpdatedBy           string       `gorm:"size:64;not null" json:"updatedBy"` // admin user id; "" for a seeded row
	UpdatedAt           time.Time    `json:"updatedAt"`
}

// SchemeChange is one entry of the catalog's audit log, written in the same
// transaction as the change. Rows are never updated or deleted.
type SchemeChange struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Code      string    `gorm:"size:50;not null;index"`
	Before    *Scheme   `gorm:"type:text;serializer:json"` // nil when created
	After     Scheme    `gorm:"type:text;serializer:json;not null"`
	ActorID   string    `gorm:"size:64;not null"`
	Reason    string    `gorm:"type:text;not null"`
	ChangedAt time.Time `gorm:"not null;index"`
}

// A scheme that does not say gets the default (the same as the column's).
const (
	defaultDisputeResponseDays = 7
	maxDisputeResponseDays     = 120
)

// SeedSchemes returns the catalog's data file, one row per currency. No rail is
// certified in it, so no scheme can take LIVE payments straight from the seed.
func SeedSchemes() ([]Scheme, error) {
	var in []struct {
		Scheme
		Currencies []string `json:"currencies"`
	}
	if err := json.Unmarshal(schemes.JSON, &in); err != nil {
		return nil, fmt.Errorf("schemes.json: %w", err)
	}
	var out []Scheme
	for _, e := range in {
		for _, cur := range e.Currencies {
			sc := e.Scheme
			sc.Currency, sc.Enabled, sc.Version = cur, true, 1
			sc.Rails = slices.Clone(sc.Rails)
			for i := range sc.Rails {
				sc.Rails[i].Enabled, sc.Rails[i].CertifiedAt = true, nil
			}
			out = append(out, sc)
		}
	}
	return out, nil
}

// MigrateSchemes creates the catalog and adds missing schemes. Existing rows
// are left alone: after the first start the database is the source.
func MigrateSchemes(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		if err := migratePostgres(db); err != nil {
			return err
		}
	} else {
		if err := db.AutoMigrate(&Scheme{}, &SchemeChange{}); err != nil {
			return err
		}
	}
	seed, err := SeedSchemes()
	if err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error
}

func upper(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ListSchemes returns the catalog, or one country's part of it.
func (s *CorridorStore) ListSchemes(country string) ([]Scheme, error) {
	q := s.db.Order("country, code, currency")
	if country = upper(country); country != "" {
		q = q.Where("country = ?", country)
	}
	var out []Scheme
	err := q.Find(&out).Error
	return out, err
}

func validateScheme(tx *gorm.DB, c *Scheme) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrInvalidScheme}, a...)...)
	}
	checkCaps := func(list, allowed []string, what string) error {
		for _, v := range list {
			if !slices.Contains(allowed, v) {
				return bad("%s: %s is not one of %s", what, v, strings.Join(allowed, ", "))
			}
		}
		return nil
	}
	n := utf8.RuneCountInString(c.Name)
	switch {
	case len(c.Code) > maxSchemeCode || !schemeCodeRe.MatchString(c.Code) || !strings.HasSuffix(c.Code, "_"+strings.ToLower(c.Country)):
		return bad("the code is lower case and ends with the country, e.g. mtn_momo_gh")
	case !slices.Contains(schemeTypes, c.Type):
		return bad("type must be one of %s", strings.Join(schemeTypes, ", "))
	case n == 0 || n > maxSchemeName:
		return bad("a name of at most %d characters is required", maxSchemeName)
	case len(c.Capabilities) == 0:
		return bad("at least one capability is required")
	case c.MinAmount < 0 || c.MaxAmount < 0 || (c.MaxAmount > 0 && c.MinAmount > c.MaxAmount):
		return bad("limits must be non-negative and min <= max")
	case c.DisputeResponseDays < 1 || c.DisputeResponseDays > maxDisputeResponseDays:
		return bad("the time to answer a dispute is 1 to %d days", maxDisputeResponseDays)
	}
	if c.CutOff != "" {
		if t, err := time.Parse(cutOffLayout, c.CutOff); err != nil || t.Format(cutOffLayout) != c.CutOff {
			return bad("the cut-off is HH:MM")
		}
	}
	if err := checkCaps(c.Capabilities, capabilities, "capabilities"); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, r := range c.Rails {
		if len(r.Rail) > maxSchemeCode || !schemeCodeRe.MatchString(r.Rail) || seen[r.Rail] {
			return bad("each rail is a provider code, listed once")
		}
		seen[r.Rail] = true
		if len(r.Capabilities) == 0 {
			return bad("rail %s has no capability", r.Rail)
		}
		if err := checkCaps(r.Capabilities, c.Capabilities, "rail "+r.Rail); err != nil {
			return err
		}
	}
	var country Country
	err := tx.Where("iso2 = ?", c.Country).Take(&country).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return bad("%s is not in the country registry", c.Country)
	}
	if err != nil {
		return err
	}
	if !slices.Contains(country.Currencies, c.Currency) {
		return bad("%s is not a currency of %s", c.Currency, country.Name)
	}
	return nil
}

// keepCertificates copies the certificates of the rails in before. A rail that
// gained a capability has to pass the conformance kit again.
func keepCertificates(rails, before []SchemeRail) {
	for i := range rails {
		r := &rails[i]
		r.CertifiedAt = nil
		for _, old := range before {
			gained := slices.ContainsFunc(r.Capabilities, func(v string) bool { return !slices.Contains(old.Capabilities, v) })
			if old.Rail == r.Rail && !gained {
				r.CertifiedAt = old.CertifiedAt
			}
		}
	}
}

// SaveScheme creates (in.Version 0) or replaces a scheme and records the
// change. Country and type are fixed once created, and certificates are kept
// from the stored row: they cannot be set here.
func (s *CorridorStore) SaveScheme(in Scheme, actor, reason string) (*Scheme, error) {
	actor, reason, err := checkChange(ErrInvalidScheme, actor, reason)
	if err != nil {
		return nil, err
	}
	in.Code, in.Currency, in.Country = lower(in.Code), upper(in.Currency), upper(in.Country)
	in.Name, in.CutOff = strings.TrimSpace(in.Name), strings.TrimSpace(in.CutOff)
	in.Capabilities = normList(in.Capabilities, strings.ToUpper)
	rails := make([]SchemeRail, 0, len(in.Rails))
	for _, r := range in.Rails {
		r.Rail, r.Capabilities = lower(r.Rail), normList(r.Capabilities, strings.ToUpper)
		rails = append(rails, r)
	}
	in.Rails = rails

	err = s.db.Transaction(func(tx *gorm.DB) error {
		var before *Scheme
		var row Scheme
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ? AND currency = ?", in.Code, in.Currency).Take(&row).Error
		switch {
		case err == nil && in.Version == 0:
			return ErrSchemeExists
		case err == nil && in.Version != row.Version:
			return ErrSchemeChanged
		case err == nil:
			before = &row
			in.Country, in.Type = row.Country, row.Type
			if in.DisputeResponseDays == 0 {
				in.DisputeResponseDays = row.DisputeResponseDays
			}
			keepCertificates(in.Rails, row.Rails)
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		case in.Version != 0:
			return ErrSchemeNotFound
		default:
			keepCertificates(in.Rails, nil)
			if in.DisputeResponseDays == 0 {
				in.DisputeResponseDays = defaultDisputeResponseDays
			}
		}
		if err := validateScheme(tx, &in); err != nil {
			return err
		}
		in.Version, in.UpdatedBy, in.UpdatedAt = in.Version+1, actor, s.now().UTC()
		if before == nil {
			// A plain insert: of two admins creating the same scheme, one fails.
			err = tx.Create(&in).Error
		} else {
			err = tx.Save(&in).Error
		}
		if err != nil {
			return err
		}
		return tx.Create(&SchemeChange{
			ID: uuid.Must(uuid.NewV7()), Code: in.Code, Before: before, After: in,
			ActorID: actor, Reason: reason, ChangedAt: in.UpdatedAt,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &in, nil
}

// sandboxPrefix starts the code of every simulated provider (provider-service).
const sandboxPrefix = "sandbox_"

// RecordConformance certifies a rail when proven covers everything the rail does
// for this scheme, and removes its certificate otherwise. A run that leaves an
// uncertified rail uncertified changes nothing.
func (s *CorridorStore) RecordConformance(code, currency, rail string, proven []string, actor, reason string) (*Scheme, error) {
	actor, reason, err := checkChange(ErrInvalidScheme, actor, reason)
	if err != nil {
		return nil, err
	}
	rail, proven = lower(rail), normList(proven, strings.ToUpper)
	var out Scheme
	err = s.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ? AND currency = ?", lower(code), upper(currency)).Take(&out).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSchemeNotFound
		}
		if err != nil {
			return err
		}
		before := out
		out.Rails = slices.Clone(out.Rails)
		i := slices.IndexFunc(out.Rails, func(r SchemeRail) bool { return r.Rail == rail })
		if i < 0 {
			return fmt.Errorf("%w: %s is not a rail of %s", ErrInvalidScheme, rail, out.Code)
		}
		r := &out.Rails[i]
		missing := slices.ContainsFunc(r.Capabilities, func(v string) bool { return !slices.Contains(proven, v) })
		now := s.now().UTC()
		switch {
		case !missing && strings.HasPrefix(rail, sandboxPrefix):
			return fmt.Errorf("%w: a sandbox cannot be certified", ErrInvalidScheme)
		case !missing:
			r.CertifiedAt = &now
		case r.CertifiedAt == nil:
			return nil
		default:
			r.CertifiedAt = nil
		}
		out.Version, out.UpdatedBy, out.UpdatedAt = out.Version+1, actor, now
		if err := tx.Save(&out).Error; err != nil {
			return err
		}
		return tx.Create(&SchemeChange{
			ID: uuid.Must(uuid.NewV7()), Code: out.Code, Before: &before, After: out,
			ActorID: actor, Reason: reason, ChangedAt: now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListSchemeChanges returns the audit log, newest first.
func (s *CorridorStore) ListSchemeChanges(code string, limit int) ([]SchemeChange, error) {
	if limit <= 0 {
		limit = defaultChangeLimit
	}
	q := s.db.Order("changed_at DESC, id DESC").Limit(min(limit, maxChangeLimit))
	if code = lower(code); code != "" {
		q = q.Where("code = ?", code)
	}
	var out []SchemeChange
	err := q.Find(&out).Error
	return out, err
}

// railsAllow checks that both providers of a corridor are certified rails of an
// enabled scheme. TEST payments move no money and are not held to it.
func (s *CorridorStore) railsAllow(c Corridor, environment string) error {
	if environment == environmentTest {
		return nil
	}
	for _, end := range []struct{ country, currency, rail, capability string }{
		{c.SrcCountry, c.SrcCurrency, c.CollectProvider, CapCollect},
		{c.DstCountry, c.DstCurrency, c.PayoutProvider, CapPayout},
	} {
		var list []Scheme
		if err := s.db.Where("country = ? AND currency = ? AND enabled", end.country, end.currency).Find(&list).Error; err != nil {
			return err
		}
		if !slices.ContainsFunc(list, func(sc Scheme) bool {
			return slices.ContainsFunc(sc.Rails, func(r SchemeRail) bool {
				return r.Rail == end.rail && r.Enabled && r.CertifiedAt != nil && slices.Contains(r.Capabilities, end.capability)
			})
		}) {
			return fmt.Errorf("%w: %s for %s in %s %s", ErrRailNotCertified, end.rail, end.capability, end.country, end.currency)
		}
	}
	return nil
}

package engine

import (
	_ "embed"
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

	"payment-gateway/go-money"
)

var (
	ErrInvalidCountry  = errors.New("invalid country")
	ErrCountryNotFound = errors.New("country not found")
	ErrCountryNotReady = errors.New("the country is not ready for this status")
	ErrCountryChanged  = errors.New("the country was changed by someone else; reload it and try again")
	ErrCountryNotOpen  = errors.New("country is not open for payments")
	ErrRouteApproval   = errors.New("this currency route needs a valid approval")
	ErrCountryCurrency = errors.New("currency is not accepted in the country")
)

// Country statuses. They gate every corridor: LIVE payments need both ends
// LIVE, TEST payments need neither end DISABLED.
const (
	CountryDisabled = "DISABLED"
	CountryTestOnly = "TEST_ONLY"
	CountryLive     = "LIVE"
)

// Unreviewed marks a legal or scheme fact nobody has checked yet.
const Unreviewed = "UNKNOWN"

const environmentTest = "TEST"

var (
	countryStatuses = []string{CountryDisabled, CountryTestOnly, CountryLive}
	papssStatuses   = []string{Unreviewed, "NONE", "ONBOARDING", "LIVE"}
	fxRegimes       = []string{Unreviewed, "FREE", "MANAGED", FxControlled}
	licenceRoutes   = []string{Unreviewed, "PARTNER", "OWN", "SPONSOR_BANK"}
	dataResidencies = []string{Unreviewed, "NONE", "IN_COUNTRY", "REGION"}
	weekDays        = []string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}
	languageRe      = regexp.MustCompile(`^[a-z]{2,3}$`)
)

const (
	maxCountryName     = 200
	maxCountryNote     = 2000
	maxHolidays        = 200
	maxHolidayName     = 100
	minReason          = 5
	maxReason          = 500
	maxActor           = 64
	defaultChangeLimit = 50
	maxChangeLimit     = 200
)

// Country is one row of the registry. ISO codes, name, phone code and time
// zone are fixed facts; the other fields are changed through UpdateCountry.
type Country struct {
	ISO2        string   `gorm:"size:2;primaryKey;column:iso2" json:"iso2"`
	ISO3        string   `gorm:"size:3;not null;uniqueIndex;column:iso3" json:"iso3"`
	Name        string   `gorm:"size:100;not null" json:"name"`
	PhoneCode   string   `gorm:"size:4;not null" json:"phoneCode"`
	Timezone    string   `gorm:"size:64;not null" json:"timezone"`
	Status      string   `gorm:"size:20;not null" json:"status"`
	Currencies  []string `gorm:"type:text;serializer:json;not null" json:"currencies"` // primary first
	Languages   []string `gorm:"type:text;serializer:json;not null" json:"languages"`  // main first
	Regulator   string   `gorm:"size:200;not null" json:"regulator"`
	PapssStatus string   `gorm:"size:20;not null" json:"papssStatus"`
	FxRegime    string   `gorm:"size:20;not null" json:"fxRegime"`
	// OfficialRateSource is the fx-service source whose rate the law wants on a
	// quote in this country's currency; "" = not required.
	OfficialRateSource string `gorm:"size:64;not null;default:''" json:"officialRateSource"`
	FxNotes            string `gorm:"type:text;not null" json:"fxNotes"`
	RepatriationRules  string `gorm:"type:text;not null" json:"repatriationRules"`
	LicenceRoute       string `gorm:"size:20;not null" json:"licenceRoute"`
	Licensee           string `gorm:"size:200;not null" json:"licensee"`
	DataResidency      string `gorm:"size:20;not null" json:"dataResidency"`
	// The days banks work, MON to SUN, and the dates they do not.
	BusinessDays []string  `gorm:"type:text;serializer:json;not null;default:'[]'" json:"businessDays"`
	Holidays     []Holiday `gorm:"type:text;serializer:json;not null;default:'[]'" json:"holidays"`
	Version      int64     `gorm:"not null" json:"version"`
	UpdatedBy    string    `gorm:"size:64;not null" json:"updatedBy"` // admin user id; "" for a seeded row
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Holiday is a day on which the country's banks are closed.
type Holiday struct {
	Date string `json:"date"` // 2006-01-02, in the country
	Name string `json:"name"`
}

// FxControlled: money may leave or enter the country only on an approved route.
const (
	FxControlled  = "CONTROLLED"
	maxRateSource = 64 // as in fx-service
)

// CountryChange is one entry of the registry's audit log, written in the same
// transaction as the change. Rows are never updated or deleted.
type CountryChange struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	ISO2      string    `gorm:"size:2;not null;index;column:iso2"`
	Before    Country   `gorm:"type:text;serializer:json;not null"`
	After     Country   `gorm:"type:text;serializer:json;not null"`
	ActorID   string    `gorm:"size:64;not null"`
	Reason    string    `gorm:"type:text;not null"`
	ChangedAt time.Time `gorm:"not null;index"`
}

//go:embed countries.json
var countrySeed []byte

// SeedCountries returns the reviewed data file: facts only. Legal and scheme
// fields start unreviewed, so no country can go live straight from the seed.
func SeedCountries() ([]Country, error) {
	var out []Country
	if err := json.Unmarshal(countrySeed, &out); err != nil {
		return nil, fmt.Errorf("countries.json: %w", err)
	}
	for i := range out {
		c := &out[i]
		c.PapssStatus, c.FxRegime, c.LicenceRoute, c.DataResidency = Unreviewed, Unreviewed, Unreviewed, Unreviewed
		c.Version, c.Holidays = 1, []Holiday{} // holidays move from year to year: entered by an admin
	}
	return out, nil
}

// MigrateCountries creates the registry and adds missing countries. Existing
// rows are left alone: after the first start the database is the source.
func MigrateCountries(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		if err := migratePostgres(db); err != nil {
			return err
		}
	} else {
		if err := db.AutoMigrate(&Country{}, &CountryChange{}); err != nil {
			return err
		}
	}
	seed, err := SeedCountries()
	if err != nil {
		return err
	}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
		return err
	}
	// Rows from before there were business days; an admin cannot save a row without.
	for _, c := range seed {
		if err := db.Model(&Country{}).Where("iso2 = ? AND business_days = '[]'", c.ISO2).
			Select("BusinessDays").UpdateColumns(Country{BusinessDays: c.BusinessDays}).Error; err != nil {
			return err
		}
	}
	return nil
}

// normCalendar puts the days in the order of the week and the holidays in the
// order of their dates.
func normCalendar(days []string, holidays []Holiday) ([]string, []Holiday) {
	days = normList(days, strings.ToUpper)
	slices.SortStableFunc(days, func(a, b string) int { return slices.Index(weekDays, a) - slices.Index(weekDays, b) })
	out := make([]Holiday, 0, len(holidays))
	for _, h := range holidays {
		out = append(out, Holiday{Date: strings.TrimSpace(h.Date), Name: strings.TrimSpace(h.Name)})
	}
	slices.SortFunc(out, func(a, b Holiday) int { return strings.Compare(a.Date, b.Date) })
	return days, out
}

func validateCalendar(c *Country) error {
	if len(c.BusinessDays) == 0 {
		return fmt.Errorf("%w: at least one business day is required", ErrInvalidCountry)
	}
	for _, d := range c.BusinessDays {
		if !slices.Contains(weekDays, d) {
			return fmt.Errorf("%w: business days must be among %s", ErrInvalidCountry, strings.Join(weekDays, ", "))
		}
	}
	if len(c.Holidays) > maxHolidays {
		return fmt.Errorf("%w: at most %d holidays", ErrInvalidCountry, maxHolidays)
	}
	for i, h := range c.Holidays {
		if _, err := time.Parse(time.DateOnly, h.Date); err != nil {
			return fmt.Errorf("%w: a holiday needs a date like 2026-12-25, got %q", ErrInvalidCountry, h.Date)
		}
		if n := utf8.RuneCountInString(h.Name); n == 0 || n > maxHolidayName {
			return fmt.Errorf("%w: the holiday on %s needs a name of at most %d characters", ErrInvalidCountry, h.Date, maxHolidayName)
		}
		if i > 0 && c.Holidays[i-1].Date == h.Date {
			return fmt.Errorf("%w: %s is listed twice as a holiday", ErrInvalidCountry, h.Date)
		}
	}
	return nil
}

func (s *CorridorStore) ListCountries() ([]Country, error) {
	var out []Country
	err := s.db.Order("name").Find(&out).Error
	return out, err
}

func normList(in []string, norm func(string) string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = norm(strings.TrimSpace(v)); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func validateCountry(c *Country) error {
	for _, f := range []struct {
		name, value string
		allowed     []string
	}{
		{"status", c.Status, countryStatuses},
		{"PAPSS status", c.PapssStatus, papssStatuses},
		{"FX regime", c.FxRegime, fxRegimes},
		{"licence route", c.LicenceRoute, licenceRoutes},
		{"data residency", c.DataResidency, dataResidencies},
	} {
		if !slices.Contains(f.allowed, f.value) {
			return fmt.Errorf("%w: %s must be one of %s", ErrInvalidCountry, f.name, strings.Join(f.allowed, ", "))
		}
	}
	for _, l := range c.Languages {
		if !languageRe.MatchString(l) {
			return fmt.Errorf("%w: languages are ISO 639 codes, e.g. en", ErrInvalidCountry)
		}
	}
	tooLong := func(s string, n int) bool { return utf8.RuneCountInString(s) > n }
	switch {
	case len(c.Currencies) == 0 || len(c.Languages) == 0:
		return fmt.Errorf("%w: at least one currency and one language are required", ErrInvalidCountry)
	case tooLong(c.Regulator, maxCountryName) || tooLong(c.Licensee, maxCountryName):
		return fmt.Errorf("%w: regulator and licensee are at most %d characters", ErrInvalidCountry, maxCountryName)
	case len(c.OfficialRateSource) > maxRateSource:
		return fmt.Errorf("%w: the official rate source is a name of at most %d characters", ErrInvalidCountry, maxRateSource)
	case tooLong(c.FxNotes, maxCountryNote) || tooLong(c.RepatriationRules, maxCountryNote):
		return fmt.Errorf("%w: notes are at most %d characters", ErrInvalidCountry, maxCountryNote)
	}
	return validateCalendar(c)
}

// ready reports why a country cannot have its status yet. today is a date.
func ready(c *Country, today string) error {
	if c.Status == CountryDisabled {
		return nil
	}
	for _, cur := range c.Currencies {
		if !money.IsSupported(cur) {
			return fmt.Errorf("%w: currency %s is not supported by the gateway", ErrCountryNotReady, cur)
		}
	}
	if c.Status != CountryLive {
		return nil
	}
	var missing []string
	if c.FxRegime == Unreviewed {
		missing = append(missing, "FX regime")
	}
	if c.LicenceRoute == Unreviewed {
		missing = append(missing, "licence route")
	}
	if c.Licensee == "" {
		missing = append(missing, "licensee")
	}
	if c.DataResidency == Unreviewed {
		missing = append(missing, "data residency")
	}
	if !slices.ContainsFunc(c.Holidays, func(h Holiday) bool { return h.Date >= today }) {
		missing = append(missing, "coming holidays")
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: review first: %s", ErrCountryNotReady, strings.Join(missing, ", "))
	}
	return nil
}

// checkChange cleans and checks who changes a registry and why.
func checkChange(invalid error, actor, reason string) (string, string, error) {
	actor, reason = strings.TrimSpace(actor), strings.TrimSpace(reason)
	if actor == "" || len(actor) > maxActor {
		return "", "", fmt.Errorf("%w: the admin making the change is required", invalid)
	}
	if n := utf8.RuneCountInString(reason); n < minReason || n > maxReason {
		return "", "", fmt.Errorf("%w: a reason of %d to %d characters is required", invalid, minReason, maxReason)
	}
	return actor, reason, nil
}

// UpdateCountry replaces the changeable fields of in.ISO2 and records the
// change. in.Version must be the version the caller read.
func (s *CorridorStore) UpdateCountry(in Country, actor, reason string) (*Country, error) {
	actor, reason, err := checkChange(ErrInvalidCountry, actor, reason)
	if err != nil {
		return nil, err
	}
	var out Country
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var before Country
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("iso2 = ?", strings.ToUpper(strings.TrimSpace(in.ISO2))).Take(&before).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCountryNotFound
		}
		if err != nil {
			return err
		}
		if in.Version != before.Version {
			return ErrCountryChanged
		}
		out = before
		out.Status = in.Status
		out.Currencies = normList(in.Currencies, strings.ToUpper)
		out.Languages = normList(in.Languages, strings.ToLower)
		out.Regulator = strings.TrimSpace(in.Regulator)
		out.PapssStatus, out.FxRegime = in.PapssStatus, in.FxRegime
		out.OfficialRateSource = strings.ToLower(strings.TrimSpace(in.OfficialRateSource))
		out.FxNotes, out.RepatriationRules = strings.TrimSpace(in.FxNotes), strings.TrimSpace(in.RepatriationRules)
		out.LicenceRoute, out.Licensee = in.LicenceRoute, strings.TrimSpace(in.Licensee)
		out.DataResidency = in.DataResidency
		out.BusinessDays, out.Holidays = normCalendar(in.BusinessDays, in.Holidays)
		if err := validateCountry(&out); err != nil {
			return err
		}
		if err := ready(&out, s.now().UTC().Format(time.DateOnly)); err != nil {
			return err
		}
		out.Version, out.UpdatedBy, out.UpdatedAt = before.Version+1, actor, s.now().UTC()
		if err := tx.Save(&out).Error; err != nil {
			return err
		}
		return tx.Create(&CountryChange{
			ID: uuid.Must(uuid.NewV7()), ISO2: out.ISO2, Before: before, After: out,
			ActorID: actor, Reason: reason, ChangedAt: out.UpdatedAt,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListCountryChanges returns the audit log, newest first.
func (s *CorridorStore) ListCountryChanges(iso2 string, limit int) ([]CountryChange, error) {
	if limit <= 0 {
		limit = defaultChangeLimit
	}
	q := s.db.Order("changed_at DESC, id DESC").Limit(min(limit, maxChangeLimit))
	if iso2 = strings.ToUpper(strings.TrimSpace(iso2)); iso2 != "" {
		q = q.Where("iso2 = ?", iso2)
	}
	var out []CountryChange
	err := q.Find(&out).Error
	return out, err
}

// countriesAllow checks that both ends of a corridor are open for the
// environment and take its currencies. Any environment but TEST needs LIVE.
func (s *CorridorStore) countriesAllow(c Corridor, environment string) error {
	ends, err := s.ends(c)
	if err != nil {
		return err
	}
	for _, end := range ends {
		row := end.country
		if row.Status != CountryLive && !(environment == environmentTest && row.Status == CountryTestOnly) {
			return fmt.Errorf("%w: %s is %s", ErrCountryNotOpen, row.Name, row.Status)
		}
		if !slices.Contains(row.Currencies, end.currency) {
			return fmt.Errorf("%w: %s in %s", ErrCountryCurrency, end.currency, row.Name)
		}
	}
	return nil
}

type corridorEnd struct {
	country  Country
	currency string
}

// ends returns the corridor's two countries with the currency used in each.
func (s *CorridorStore) ends(c Corridor) ([]corridorEnd, error) {
	out := []corridorEnd{{Country{ISO2: c.SrcCountry}, c.SrcCurrency}, {Country{ISO2: c.DstCountry}, c.DstCurrency}}
	for i := range out {
		iso := out[i].country.ISO2
		out[i].country = Country{}
		err := s.db.Where("iso2 = ?", iso).Take(&out[i].country).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: %s is not in the country registry", ErrCountryNotOpen, iso)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// routeApproved reports why the corridor may not be used: a country with
// controlled currency is on it, and there is no approval, or it has run out.
func (s *CorridorStore) routeApproved(c Corridor) error {
	if c.FxApprovalRef != "" && (c.FxApprovedUntil == "" || s.now().UTC().Format(time.DateOnly) <= c.FxApprovedUntil) {
		return nil
	}
	ends, err := s.ends(c)
	if err != nil {
		return err
	}
	for _, end := range ends {
		if end.country.FxRegime != FxControlled {
			continue
		}
		if c.FxApprovalRef == "" {
			return fmt.Errorf("%w: the currency of %s is controlled", ErrRouteApproval, end.country.Name)
		}
		return fmt.Errorf("%w: the currency of %s is controlled, and the approval ended on %s", ErrRouteApproval, end.country.Name, c.FxApprovedUntil)
	}
	return nil
}

// OfficialRate is an official rate that a quote on a corridor must carry.
type OfficialRate struct{ Currency, Source string }

// OfficialRates returns the official rates the countries of a corridor want on
// its quotes. They count for a country's own currency, the first in its list.
func (s *CorridorStore) OfficialRates(c Corridor) ([]OfficialRate, error) {
	if c.SrcCurrency == c.DstCurrency {
		return nil, nil // nothing is converted
	}
	ends, err := s.ends(c)
	if err != nil {
		return nil, err
	}
	var out []OfficialRate
	for _, end := range ends {
		if src := end.country.OfficialRateSource; src != "" && end.country.Currencies[0] == end.currency {
			out = append(out, OfficialRate{Currency: end.currency, Source: src})
		}
	}
	return out, nil
}

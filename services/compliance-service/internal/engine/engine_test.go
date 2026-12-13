package engine

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	pii "payment-gateway/go-pii"
)

var ctx = context.Background()

const listCSV = `reference,name,aliases,birth_dates,type
A1,Saddam Hussein Al-Tikriti,Abu Ali,1937-04-28,person
A2,Jamil Mukulu,,1965,person
A3,Evil Trading Company,,,organisation
`

// world is the other services.
type world struct {
	t         *testing.T
	db        *gorm.DB
	e         *Engine
	at        time.Time
	merchant  Merchant
	account   string
	residency string
	content   string // of the published list
	fetchErr  error
	resolved  map[uuid.UUID]bool
	payErr    error
	suspended []string
	statuses  map[uuid.UUID]string
}

func (w *world) Get(context.Context, string) (*Merchant, error) { m := w.merchant; return &m, nil }
func (w *world) Each(_ context.Context, fn func(*Merchant) error) error {
	m := w.merchant
	return fn(&m)
}
func (w *world) Account(context.Context, string, string) (string, error) { return w.account, nil }
func (w *world) Suspend(_ context.Context, id, _ string) error {
	w.suspended = append(w.suspended, id)
	return nil
}
func (w *world) Residency(context.Context, string) (string, error) { return w.residency, nil }
func (w *world) Fetch(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(w.content)), w.fetchErr
}
func (w *world) Resolve(_ context.Context, id uuid.UUID, release bool) error {
	if w.payErr == nil {
		w.resolved[id] = release
	}
	return w.payErr
}
func (w *world) Statuses(context.Context, []uuid.UUID) (map[uuid.UUID]string, error) {
	return w.statuses, nil
}

func newWorld(t *testing.T) *world {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	conn, _ := db.DB()
	conn.SetMaxOpenConns(1)
	require.NoError(t, Migrate(db))
	require.NoError(t, Migrate(db), "migrating twice changes nothing")
	require.NoError(t, db.Where("1 = 1").Delete(&List{}).Error)

	w := &world{t: t, db: db, at: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), content: listCSV, account: "254711223344", residency: "NONE",
		merchant: Merchant{ID: "m1", LegalName: "Nairobi Crafts Ltd", Country: "KE", Tier: 1}, resolved: map[uuid.UUID]bool{}, statuses: map[uuid.UUID]string{}}
	box, err := pii.New(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))), "compliance")
	require.NoError(t, err)
	cfg, err := ConfigFromEnv(func(string) string { return "" })
	require.NoError(t, err)
	w.e = New(db, cfg, box, w, w, w, w)
	w.e.now = func() time.Time { return w.at }

	_, err = w.e.SaveList(ctx, List{Code: "X", Name: "A list", Kind: KindSanctions, Format: "CSV", URL: "https://lists.example/x.csv", MaxAgeHours: 48, Threshold: 85, Enabled: true}, "admin")
	require.NoError(t, err)
	_, err = w.e.Refresh(ctx, "X", "", false, "")
	require.NoError(t, err)
	_, err = w.e.SaveTierLimit(ctx, TierLimit{Country: "KE", Tier: 1, Currency: "KES", PerPayment: 1_000_000, PerMonth: 2_000_000}, "admin")
	require.NoError(t, err)
	_, err = w.e.SaveCountryRule(ctx, CountryRule{Country: "ET", Currency: "ETB", TravelFrom: 100_000, LargeFrom: 500_000, SecondFrom: 200_000, RetentionDays: 1825}, "admin")
	require.NoError(t, err)
	return w
}

// payment is one of 500.00 ETB from Ethiopia to a merchant in Kenya.
func payment(env string) PaymentRequest {
	return PaymentRequest{PaymentID: uuid.Must(uuid.NewV7()), Environment: env, MerchantID: "m1", Payer: Person{Name: "Abebe Kebede", Phone: "+251911000001"},
		PayerCountry: "ET", Amount: 50_000, Currency: "ETB", CrossBorder: true, MerchantAmount: 40_000, MerchantCurrency: "KES"}
}

func (w *world) check(r PaymentRequest) *Check {
	w.t.Helper()
	c, err := w.e.CheckPayment(ctx, r)
	require.NoError(w.t, err)
	return c
}

func (w *world) onlyCase() *CaseView {
	w.t.Helper()
	all, n, err := w.e.Cases(ctx, CaseQuery{Environment: Live, Status: Waiting})
	require.NoError(w.t, err)
	require.EqualValues(w.t, 1, n)
	v, err := w.e.Case(ctx, all[0].ID, "")
	require.NoError(w.t, err)
	return v
}

func TestAnOrdinaryPaymentGoesOn(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	c := w.check(r)
	require.Equal(t, Allow, c.Action)
	require.True(t, c.Screened)
	require.Equal(t, map[string]int64{"X": 1}, c.Lists)

	// Asked again it gives the same answer, even with other data.
	r.Payer.Name = "Saddam Hussein"
	require.Equal(t, Allow, w.check(r).Action)

	var record TravelRecord
	require.NoError(t, w.db.First(&record, "payment_id = ?", r.PaymentID).Error)
	require.NotContains(t, record.Sealed, "Abebe")
	var transfer Transfer
	require.NoError(t, w.e.open(ctx, record.Sealed, &transfer))
	require.Equal(t, Transfer{Originator: Person{Name: "Abebe Kebede", Phone: "251911000001"}, Beneficiary: "Nairobi Crafts Ltd", BeneficiaryAccount: "254711223344", BeneficiaryCountry: "KE"}, transfer)
}

func TestLiveIsRefusedWhereSomethingIsMissing(t *testing.T) {
	for name, c := range map[string]struct {
		code   string
		change func(*world, *PaymentRequest)
	}{
		"the list is too old":            {CodeLists, func(w *world, _ *PaymentRequest) { w.at = w.at.Add(49 * time.Hour) }},
		"no payer name":                  {CodeDetails, func(_ *world, r *PaymentRequest) { r.Payer.Name = "" }},
		"only a first name":              {CodeDetails, func(_ *world, r *PaymentRequest) { r.Payer.Name = "Abebe" }},
		"a large payment":                {CodeDetails, func(_ *world, r *PaymentRequest) { r.Amount = 100_000 }},
		"a payer country without a rule": {CodeDetails, func(_ *world, r *PaymentRequest) { r.PayerCountry, r.Currency = "UG", "UGX" }},
		"a birth date that cannot be":    {CodeDetails, func(_ *world, r *PaymentRequest) { r.Payer.BirthDate = "2030-01-01" }},
		"above the limit":                {CodeLimit, func(_ *world, r *PaymentRequest) { r.MerchantAmount = 1_000_001 }},
		"a level without a limit":        {CodeLimit, func(w *world, _ *PaymentRequest) { w.merchant.Tier = 2 }},
		"data must stay in the country":  {CodeResidency, func(w *world, _ *PaymentRequest) { w.residency = "IN_COUNTRY" }},
		"residency not reviewed":         {CodeResidency, func(w *world, _ *PaymentRequest) { w.residency = "UNKNOWN" }},
		"no payout account":              {CodeMerchant, func(w *world, _ *PaymentRequest) { w.account = "" }},
		"a listed merchant":              {CodeMerchant, func(w *world, _ *PaymentRequest) { w.merchant.LegalName = "Evil Trading Co" }},
		"a listed representative":        {CodeMerchant, func(w *world, _ *PaymentRequest) { w.merchant.Representative = Person{Name: "Jameel Mukulu"} }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			r := payment(Live)
			c.change(w, &r)
			got := w.check(r)
			require.Equal(t, Refuse, got.Action)
			require.Equal(t, c.code, got.Code)
			var records int64
			require.NoError(t, w.db.Model(&TravelRecord{}).Count(&records).Error)
			require.Zero(t, records, "nothing personal is kept of a refused payment")
		})
	}
}

func TestTestPaymentsWorkWithoutSetup(t *testing.T) {
	w := newWorld(t)
	w.at = w.at.Add(1000 * time.Hour) // stale
	w.residency, w.account, w.merchant.Tier = "UNKNOWN", "", 0
	r := payment(Test)
	r.Payer = Person{Phone: "251911000001"}
	require.Equal(t, Allow, w.check(r).Action)

	// Yet what is set counts, so that it can be tried.
	r = payment(Test)
	r.Amount, r.Payer.Name = 100_000, ""
	c := w.check(r)
	require.Equal(t, CodeDetails, c.Code)
	require.Equal(t, []string{"payer.name", "payer.birthDate"}, c.Missing)
}

func TestPayerDetailsAllowALargePayment(t *testing.T) {
	for _, p := range []Person{{BirthDate: "1990-02-28"}, {Address: "Bole, Addis Ababa"}, {IDNumber: "EP123"}} {
		w := newWorld(t)
		r := payment(Live)
		r.Amount, p.Name, p.Phone = 100_000, "Abebe Kebede", "251911000001"
		r.Payer = p
		require.Equal(t, Allow, w.check(r).Action)
	}
}

func TestMissingDetailsCanBeAddedToTheSamePayment(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	r.Amount = 100_000
	require.Equal(t, CodeDetails, w.check(r).Code)
	r.Payer.BirthDate = "1990-02-28"
	require.Equal(t, Allow, w.check(r).Action)
	r.Payer.BirthDate = ""
	require.Equal(t, Allow, w.check(r).Action, "once let through, the answer stays")
	var stored int64
	w.db.Model(&Check{}).Count(&stored)
	require.EqualValues(t, 1, stored)
}

func TestAMatchHoldsThePaymentUntilTwoPeopleRelease(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	r.Payer.Name, r.Amount, r.Payer.Address = "Sadam Husayn", 200_000, "Addis Ababa"
	r.Payer.BirthDate = "1937-04-28"
	c := w.check(r)
	require.Equal(t, Review, c.Action)
	require.NotContains(t, c.Message, "list", "a payer is never told of a match")

	k := w.onlyCase()
	require.Equal(t, KindSanctions, k.Kind)
	require.True(t, k.Held && k.NeedsSecond)
	require.Equal(t, "A1", k.Facts.Matches[0].Ref)
	require.NotContains(t, k.Summary+k.Sealed, "Husayn")

	_, err := w.e.Decide(ctx, k.ID, Release, "ok", "ann")
	require.ErrorIs(t, err, ErrInvalid, "a reason is needed")
	v, err := w.e.Decide(ctx, k.ID, Release, "another birth place", "ann")
	require.NoError(t, err)
	require.Equal(t, StatusProposed, v.Status)
	w.e.Apply(ctx)
	require.Empty(t, w.resolved, "one person is not enough")
	_, err = w.e.Decide(ctx, k.ID, Release, "another birth place", "ann")
	require.ErrorIs(t, err, ErrSameOne)

	_, err = w.e.Decide(ctx, k.ID, Release, "checked the passport", "ben")
	require.NoError(t, err)
	w.payErr = errors.New("payment-service is down")
	w.e.Apply(ctx)
	w.payErr = nil
	w.e.Apply(ctx)
	require.Equal(t, map[uuid.UUID]bool{r.PaymentID: true}, w.resolved)
	_, err = w.e.Decide(ctx, k.ID, Reject, "too late now", "ben")
	require.ErrorIs(t, err, ErrDecided)

	// The same person is not held again, until the entry changes.
	r.PaymentID = uuid.New()
	require.Equal(t, Allow, w.check(r).Action)
	unknown := r
	unknown.PaymentID, unknown.Payer.BirthDate = uuid.New(), ""
	require.Equal(t, Review, w.check(unknown).Action, "a name alone is nobody in particular")
	w.content = strings.Replace(listCSV, "Abu Ali", "Abu Ali;Saddam H.", 1)
	_, err = w.e.Refresh(ctx, "X", "", false, "")
	require.NoError(t, err)
	r.PaymentID = uuid.New()
	require.Equal(t, Review, w.check(r).Action)
}

func TestAClearanceGoesNoFurther(t *testing.T) {
	w := newWorld(t)
	release := func(r PaymentRequest) {
		t.Helper()
		require.Equal(t, Review, w.check(r).Action)
		var k Case
		require.NoError(t, w.e.db.First(&k, "payment_id = ?", r.PaymentID).Error)
		for _, who := range []string{"ann", "ben"} {
			if v, err := w.e.Decide(ctx, k.ID, Release, "another person", who); err == nil && v.Status == StatusReleased {
				return
			}
		}
		t.Fatal("not released")
	}
	named := func(env, born string) PaymentRequest {
		r := payment(env)
		r.Payer.Name, r.Payer.BirthDate = "Sadam Husayn", born
		return r
	}
	release(named(Test, "1937-04-28"))
	require.Equal(t, Allow, w.check(named(Test, "1937-04-28")).Action)
	require.Equal(t, Review, w.check(named(Live, "1937-04-28")).Action, "a test clears nobody for real payments")
	release(named(Live, ""))
	require.Equal(t, Review, w.check(named(Live, "")).Action, "a name alone clears nobody")
}

func TestOnePersonRefusesAndReports(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	r.Payer.Name = "Jamil Mukulu"
	require.Equal(t, Review, w.check(r).Action)
	k := w.onlyCase()
	_, err := w.e.Decide(ctx, k.ID, Report, "it is him", "ann")
	require.NoError(t, err)
	w.e.Apply(ctx)
	require.Equal(t, map[uuid.UUID]bool{r.PaymentID: false}, w.resolved)

	f, err := w.e.Export(ctx, Live, "ET", ReportSuspicious, w.at.Add(-time.Hour), w.at.Add(time.Hour), "ann")
	require.NoError(t, err)
	require.Equal(t, 1, f.Rows)
	require.Contains(t, f.Content, "Jamil Mukulu")
	require.Contains(t, f.Content, "it is him")
}

func TestABirthDateRulesOutAMatch(t *testing.T) {
	w := newWorld(t)
	for born, want := range map[string]string{"1999-01-01": Allow, "1966-01-01": Review, "": Review} {
		r := payment(Live)
		r.Payer.Name, r.Payer.BirthDate = "Jamil Mukulu", born
		require.Equal(t, want, w.check(r).Action, born)
	}
}

func TestAMatchNamesTheAliasThatMatched(t *testing.T) {
	w := newWorld(t)
	require.Equal(t, "Saddam Hussein Al-Tikriti, also known as Abu Ali", w.e.Search(Person{Name: "Abu Ali"})[0].Name)
	require.Equal(t, "Saddam Hussein Al-Tikriti", w.e.Search(Person{Name: "Saddam Husein Tikriti"})[0].Name)
}

func TestRiskReviewHolds(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	r.ReviewReason = "Odd device"
	require.Equal(t, Review, w.check(r).Action)
	require.Equal(t, KindRisk, w.onlyCase().Kind)
}

func TestMonthlyLimit(t *testing.T) {
	w := newWorld(t)
	var ids []uuid.UUID
	for range 2 {
		r := payment(Live)
		r.MerchantAmount = 1_000_000
		require.Equal(t, Allow, w.check(r).Action)
		ids = append(ids, r.PaymentID)
	}
	r := payment(Live)
	require.Equal(t, CodeLimit, w.check(r).Code)
	message, err := w.e.CheckLimit(ctx, Live, "m1", 1, "KES")
	require.NoError(t, err)
	require.Contains(t, message, "monthly")

	// A failed payment does not count; nor does last month.
	w.at = w.at.Add(2 * time.Minute)
	w.statuses = map[uuid.UUID]string{ids[0]: "FAILED", ids[1]: "PENDING"}
	w.e.LearnOutcomes(ctx)
	message, err = w.e.CheckLimit(ctx, Live, "m1", 1_000_000, "KES")
	require.NoError(t, err)
	require.Empty(t, message)
}

func TestMonitoringRules(t *testing.T) {
	// Each rule alone, with score 100, so that meeting it holds the payment.
	for kind, c := range map[string]struct {
		rule Rule
		run  func(w *world) (before, hit PaymentRequest) // before must pass, hit must not
	}{
		RuleVelocity: {Rule{Count: 3, WindowMinutes: 60}, func(w *world) (PaymentRequest, PaymentRequest) {
			w.check(payment(Live))
			w.at = w.at.Add(-2 * time.Hour)
			w.check(payment(Live)) // too long ago
			w.at = w.at.Add(2 * time.Hour)
			return payment(Live), payment(Live)
		}},
		RuleStructuring: {Rule{Count: 2, WindowMinutes: 60, WithinPercent: 10}, func(w *world) (PaymentRequest, PaymentRequest) {
			w.check(payment(Live)) // far below
			first, second := payment(Live), payment(Live)
			first.Amount, second.Amount = 95_000, 90_000
			return first, second
		}},
		RuleCorridor: {Rule{Count: 2}, func(w *world) (PaymentRequest, PaymentRequest) {
			w.check(payment(Live))
			hit := payment(Live)
			hit.PayerCountry, hit.Currency, hit.Payer.Address = "UG", "UGX", "Kampala"
			return payment(Live), hit
		}},
		RuleInOut: {Rule{WindowMinutes: 60}, func(w *world) (PaymentRequest, PaymentRequest) {
			before, hit := payment(Live), payment(Live)
			hit.Payer.Phone = "+254 711 223344" // where the merchant is paid
			return before, hit
		}},
		RuleRound: {Rule{Count: 2, WindowMinutes: 60, RoundTo: 500}, func(w *world) (PaymentRequest, PaymentRequest) {
			odd := payment(Live)
			odd.Amount = 50_001
			w.check(odd)
			return payment(Live), payment(Live)
		}},
	} {
		t.Run(kind, func(t *testing.T) {
			w := newWorld(t)
			require.NoError(t, w.db.Where("1 = 1").Delete(&Rule{}).Error)
			c.rule.Kind, c.rule.Name, c.rule.Score, c.rule.Enabled = kind, "The rule "+kind, 100, true
			_, err := w.e.SaveRule(ctx, c.rule, "admin")
			require.NoError(t, err)
			before, hit := c.run(w)
			require.Equal(t, Allow, w.check(before).Action)
			require.Equal(t, Review, w.check(hit).Action)
			require.Equal(t, []string{"The rule " + kind}, w.onlyCase().Facts.Rules)
		})
	}
}

func TestAnAlertBelowTheHoldScoreLetsThePaymentGoOn(t *testing.T) {
	w := newWorld(t)
	_, err := w.e.SaveRule(ctx, Rule{Kind: RuleVelocity, Name: "Often", Count: 2, WindowMinutes: 60, Score: 60, Enabled: true}, "admin")
	require.NoError(t, err)
	w.check(payment(Live))
	require.Equal(t, Allow, w.check(payment(Live)).Action)
	k := w.onlyCase()
	require.False(t, k.Held)
	_, err = w.e.Decide(ctx, k.ID, Reject, "watch this payer", "ann")
	require.NoError(t, err)
	w.e.Apply(ctx)
	require.Empty(t, w.resolved, "the payment went on long ago")
}

func TestMerchantCases(t *testing.T) {
	w := newWorld(t)
	w.merchant.LegalName = "Evil Trading Company"
	w.e.CheckMerchants(ctx)
	w.e.CheckMerchants(ctx)
	k := w.onlyCase()
	require.Equal(t, SubjectMerchant, k.Subject)
	require.True(t, k.NeedsSecond)

	_, err := w.e.Decide(ctx, k.ID, Reject, "it is them", "ann")
	require.NoError(t, err)
	w.e.Apply(ctx)
	require.Equal(t, []string{"m1"}, w.suspended)
	clear, id, err := w.e.CheckMerchantID(ctx, "m1")
	require.NoError(t, err)
	require.False(t, clear)
	require.Equal(t, k.ID, *id)

	// Refused by mistake: two people can still release it.
	for _, who := range []string{"ann", "ben"} {
		_, err = w.e.Decide(ctx, k.ID, Release, "another company", who)
		require.NoError(t, err)
	}
	clear, _, err = w.e.CheckMerchantID(ctx, "m1")
	require.NoError(t, err)
	require.True(t, clear)
	w.e.CheckMerchants(ctx)
	require.Equal(t, Allow, w.check(payment(Live)).Action)
}

func TestListVersions(t *testing.T) {
	w := newWorld(t)
	w.content = strings.Replace(listCSV, "A3,Evil Trading Company,,,organisation\n", "A4,Another One,,,person\n", 1)
	l, err := w.e.Refresh(ctx, "X", "", false, "")
	require.NoError(t, err)
	require.EqualValues(t, 2, l.Version)
	var v ListVersion
	require.NoError(t, w.db.First(&v, "list_code = 'X' AND version = 2").Error)
	require.Equal(t, []int{3, 1, 1}, []int{v.Entries, v.Added, v.Removed})
	require.Empty(t, w.e.Search(Person{Name: "Evil Trading Company"}))
	require.Len(t, w.e.Search(Person{Name: "Another One"}), 1)

	// The same again: checked now, no new version.
	w.at = w.at.Add(time.Hour)
	l, err = w.e.Refresh(ctx, "X", "", false, "")
	require.NoError(t, err)
	require.EqualValues(t, 2, l.Version)
	require.Equal(t, w.at, *l.CheckedAt)
}

func TestABrokenListKeepsTheOldOne(t *testing.T) {
	for name, c := range map[string]struct {
		content string
		err     error
	}{
		"not there":       {"", errors.New("404")},
		"another format":  {"<html>", nil},
		"half a file":     {listCSV + "A9,", nil},
		"much smaller":    {"reference,name\nA1,Saddam Hussein\n", nil},
		"only its header": {"reference,name\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.content, w.fetchErr = c.content, c.err
			_, err := w.e.Refresh(ctx, "X", "", false, "")
			require.Error(t, err)
			all, err := w.e.Lists(ctx)
			require.NoError(t, err)
			require.NotEmpty(t, all[0].LastError)
			require.Equal(t, 3, all[0].Entries)
			require.Len(t, w.e.Search(Person{Name: "Jamil Mukulu"}), 1)
		})
	}
	w := newWorld(t)
	l, err := w.e.Refresh(ctx, "X", "reference,name\nA1,Saddam Hussein\n", true, "ann")
	require.NoError(t, err)
	require.Equal(t, 1, l.Entries)
}

func TestReports(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		r := payment(Live)
		r.Amount, r.Payer.Address = 500_000, "=1+1"
		require.Equal(t, Allow, w.check(r).Action)
		w.statuses[r.PaymentID] = outcomePaid
	}
	small := payment(Live)
	w.check(small)
	w.statuses[small.PaymentID] = outcomePaid
	failed := payment(Live)
	w.check(failed)
	w.statuses[failed.PaymentID] = "FAILED"
	w.at = w.at.Add(2 * time.Minute)
	w.e.LearnOutcomes(ctx)

	export := func(kind string) *ReportFile {
		f, err := w.e.Export(ctx, Live, "ET", kind, w.at.Add(-time.Hour), w.at.Add(time.Hour), "ann")
		require.NoError(t, err)
		return f
	}
	large := export(ReportLarge)
	require.Equal(t, 2, large.Rows)
	require.Contains(t, large.Content, "5000.00,ETB,m1,Nairobi Crafts Ltd,KE,254711223344,400.00,KES,Abebe Kebede,,'=1+1,,251911000001,ET")
	require.Equal(t, 3, export(ReportTravel).Rows)
	require.Contains(t, export(ReportVolumes).Content, "2026-12,ET,KE,ETB,3,10500.00")

	// A format of the country's own, with a column that must not be empty.
	_, err := w.e.SaveReportFormat(ctx, ReportFormat{Country: "ET", Kind: ReportLarge, Delimiter: ";", DateFormat: "DMY",
		Columns: []ReportColumn{{Header: "Datum", Field: "date", Required: true}, {Header: "Name", Field: "payerName", Required: true}}}, "ann")
	require.NoError(t, err)
	require.Equal(t, "Datum;Name\n12/12/2026;Abebe Kebede\n12/12/2026;Abebe Kebede\n", export(ReportLarge).Content)
	_, err = w.e.SaveReportFormat(ctx, ReportFormat{Country: "ET", Kind: ReportLarge, Delimiter: ";", DateFormat: "DMY",
		Columns: []ReportColumn{{Header: "ID", Field: "payerIdNumber", Required: true}}}, "ann")
	require.NoError(t, err)
	f := export(ReportLarge)
	require.Empty(t, f.Content)
	require.Len(t, f.Problems, 2)
	require.Contains(t, f.Problems[0], "ID is missing")
}

func TestPersonalDataIsForgotten(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	r.Payer.Name = "Jamil Mukulu"
	w.check(r)
	k := w.onlyCase()
	_, err := w.e.Decide(ctx, k.ID, Reject, "it is him", "ann")
	require.NoError(t, err)

	w.at = w.at.AddDate(0, 0, 1824)
	w.e.Forget(ctx)
	v, err := w.e.Case(ctx, k.ID, "")
	require.NoError(t, err)
	require.Equal(t, "Jamil Mukulu", v.Facts.Person.Name)

	w.at = w.at.AddDate(0, 0, 2)
	w.e.Forget(ctx)
	v, err = w.e.Case(ctx, k.ID, "")
	require.NoError(t, err)
	require.Empty(t, v.Facts.Person.Name)
	require.Equal(t, StatusRejected, v.Status, "the decision stays")
	var records int64
	require.NoError(t, w.db.Model(&TravelRecord{}).Count(&records).Error)
	require.Zero(t, records)
	c, err := w.e.answered(ctx, r.PaymentID)
	require.NoError(t, err)
	require.Empty(t, c.Payer+c.Beneficiary)
}

func TestWhoLookedIsKept(t *testing.T) {
	w := newWorld(t)
	r := payment(Live)
	r.Payer.Name = "Jamil Mukulu"
	w.check(r)
	id := w.onlyCase().ID
	_, err := w.e.Case(ctx, id, "ann")
	require.NoError(t, err)
	_, err = w.e.Assign(ctx, id, "ann", "ben")
	require.NoError(t, err)
	v, err := w.e.Note(ctx, id, "asked for a passport", "ann")
	require.NoError(t, err)
	require.Equal(t, "ann", v.AssigneeID)
	var kinds []string
	for _, ev := range v.Events {
		kinds = append(kinds, ev.Kind)
	}
	require.Equal(t, []string{EventOpened, EventViewed, EventAssigned, EventNote}, kinds)
}

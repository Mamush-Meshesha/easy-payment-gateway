package engine

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	money "payment-gateway/go-money"
)

// Kinds of reports.
const (
	ReportSuspicious = "SUSPICIOUS" // cases reported to the authority (STR, SAR)
	ReportLarge      = "LARGE"      // payments from the country's limit on (CTR)
	ReportVolumes    = "VOLUMES"    // payments per month, direction and currency
	ReportTravel     = "TRAVEL"     // who paid whom across a border (FATF 16)
)

var (
	personFields  = []string{"payerName", "payerBirthDate", "payerAddress", "payerIdNumber", "payerPhone", "payerCountry"}
	paymentFields = []string{"paymentId", "date", "amount", "currency", "merchantId", "merchantName", "merchantCountry", "merchantAccount", "merchantAmount", "merchantCurrency"}

	// ReportFields are the fields a format can use, in their usual order.
	ReportFields = map[string][]string{
		ReportSuspicious: append([]string{"caseId", "decidedAt", "reason", "findings"}, append(paymentFields, personFields...)...),
		ReportLarge:      append(append([]string{}, paymentFields...), personFields...),
		ReportTravel:     append(append([]string{}, paymentFields...), personFields...),
		ReportVolumes:    {"month", "payerCountry", "merchantCountry", "currency", "payments", "amount"},
	}

	dateFormats = map[string]string{"ISO": time.DateOnly, "DMY": "02/01/2006", "YMD": "20060102"}
)

const (
	maxReportDays = 366
	maxReportRows = 50_000
	maxProblems   = 20
)

type ReportFile struct {
	Name     string
	Content  string
	Rows     int
	Problems []string // not empty: the file does not meet its format, so there is no content
}

type reportRow map[string]string

// Export writes a report about a country's payers (VOLUMES: payers or
// merchants) in the format its licensee wants. Who took it out is kept.
func (e *Engine) Export(ctx context.Context, env, country, kind string, from, to time.Time, actor string) (*ReportFile, error) {
	if err := validEnvironment(env); err != nil {
		return nil, err
	}
	fields, known := ReportFields[kind]
	switch {
	case !known || !code(country, 2):
		return nil, fmt.Errorf("%w: a country and a kind of report are required", ErrInvalid)
	case !to.After(from) || to.Sub(from) > maxReportDays*24*time.Hour:
		return nil, fmt.Errorf("%w: the time is at most %d days, from before to", ErrInvalid, maxReportDays)
	case actor == "":
		return nil, fmt.Errorf("%w: who takes it out is required", ErrInvalid)
	}
	format := ReportFormat{Delimiter: ",", DateFormat: "ISO"}
	for _, f := range fields {
		format.Columns = append(format.Columns, ReportColumn{Header: f, Field: f})
	}
	var own []ReportFormat
	if err := e.db.WithContext(ctx).Where("country = ? AND kind = ?", country, kind).Find(&own).Error; err != nil {
		return nil, err
	}
	if len(own) > 0 {
		format = own[0]
	}

	write := map[string]func(context.Context, string, string, time.Time, time.Time, string) ([]reportRow, error){
		ReportSuspicious: e.suspiciousRows, ReportLarge: e.largeRows, ReportTravel: e.travelRows, ReportVolumes: e.volumeRows,
	}[kind]
	rows, err := write(ctx, env, country, from, to, dateFormats[format.DateFormat])
	if err != nil {
		return nil, err
	}
	if len(rows) > maxReportRows {
		return nil, fmt.Errorf("%w: more than %d rows; take a shorter time", ErrInvalid, maxReportRows)
	}

	out := &ReportFile{Rows: len(rows), Name: strings.ToLower(fmt.Sprintf("%s-%s-%s-%s.csv", country, kind, env, from.Format("20060102")))}
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Comma = []rune(format.Delimiter)[0]
	record := make([]string, len(format.Columns))
	for i, c := range format.Columns {
		record[i] = c.Header
	}
	_ = w.Write(record)
	for n, r := range rows {
		for i, c := range format.Columns {
			record[i] = plain(r[c.Field])
			if c.Required && record[i] == "" && len(out.Problems) < maxProblems {
				out.Problems = append(out.Problems, fmt.Sprintf("Row %d (%s): %s is missing", n+1, r["paymentId"], c.Header))
			}
		}
		_ = w.Write(record)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	if len(out.Problems) == 0 {
		out.Content = b.String()
	}
	err = logChange(e.db.WithContext(ctx), "export "+country+"/"+kind+"/"+env, map[string]any{"from": from, "to": to, "rows": len(rows), "problems": len(out.Problems)}, actor, e.now())
	return out, err
}

// plain keeps a spreadsheet from running a value as a formula.
func plain(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func major(amount int64, currency string) (string, error) { return money.FormatMajor(amount, currency) }

func (r reportRow) person(p Person) {
	r["payerName"], r["payerBirthDate"], r["payerAddress"], r["payerIdNumber"], r["payerPhone"] = p.Name, p.BirthDate, p.Address, p.IDNumber, p.Phone
}

// paymentRows are the rows of payments, with who paid whom where it is kept.
func (e *Engine) paymentRows(ctx context.Context, checks []Check, dates string) ([]reportRow, error) {
	ids := make([]uuid.UUID, len(checks))
	for i := range checks {
		ids[i] = checks[i].PaymentID
	}
	transfers := map[uuid.UUID]Transfer{}
	for start := 0; start < len(ids); start += 1000 {
		var records []TravelRecord
		if err := e.db.WithContext(ctx).Where("payment_id IN ?", ids[start:min(start+1000, len(ids))]).Find(&records).Error; err != nil {
			return nil, err
		}
		for _, t := range records {
			var v Transfer
			if err := e.open(ctx, t.Sealed, &v); err != nil {
				return nil, err
			}
			transfers[t.PaymentID] = v
		}
	}
	out := make([]reportRow, 0, len(checks))
	for i := range checks {
		c := &checks[i]
		amount, err := major(c.Amount, c.Currency)
		if err != nil {
			return nil, err
		}
		received, err := major(c.MerchantAmount, c.MerchantCurrency)
		if err != nil {
			return nil, err
		}
		t := transfers[c.PaymentID]
		r := reportRow{"paymentId": c.PaymentID.String(), "date": c.CreatedAt.UTC().Format(dates), "amount": amount, "currency": c.Currency,
			"merchantId": c.MerchantID, "merchantName": t.Beneficiary, "merchantCountry": c.MerchantCountry, "merchantAccount": t.BeneficiaryAccount,
			"merchantAmount": received, "merchantCurrency": c.MerchantCurrency, "payerCountry": c.PayerCountry}
		r.person(t.Originator)
		if r["merchantName"] == "" {
			m, err := e.merchants.Get(ctx, c.MerchantID)
			if err != nil {
				return nil, fmt.Errorf("merchant %s: %w", c.MerchantID, err)
			}
			r["merchantName"] = m.LegalName
		}
		out = append(out, r)
	}
	return out, nil
}

func (e *Engine) paid(ctx context.Context, env, country string, from, to time.Time, where string, args ...any) ([]Check, error) {
	var out []Check
	err := e.db.WithContext(ctx).Where("environment = ? AND payer_country = ? AND outcome = ? AND created_at >= ? AND created_at < ?", env, country, outcomePaid, from, to).
		Where(where, args...).Order("created_at, payment_id").Limit(maxReportRows + 1).Find(&out).Error
	return out, err
}

func (e *Engine) largeRows(ctx context.Context, env, country string, from, to time.Time, dates string) ([]reportRow, error) {
	rule, err := e.countryRule(e.db.WithContext(ctx), country)
	if err != nil {
		return nil, err
	}
	if rule == nil || rule.LargeFrom == 0 {
		return nil, fmt.Errorf("%w: %s has no amount from which payments are reported", ErrInvalid, country)
	}
	checks, err := e.paid(ctx, env, country, from, to, "currency = ? AND amount >= ?", rule.Currency, rule.LargeFrom)
	if err != nil {
		return nil, err
	}
	return e.paymentRows(ctx, checks, dates)
}

func (e *Engine) travelRows(ctx context.Context, env, country string, from, to time.Time, dates string) ([]reportRow, error) {
	checks, err := e.paid(ctx, env, country, from, to, "cross_border AND payment_id IN (SELECT payment_id FROM compliance_travel_records)")
	if err != nil {
		return nil, err
	}
	return e.paymentRows(ctx, checks, dates)
}

func (e *Engine) suspiciousRows(ctx context.Context, env, country string, from, to time.Time, dates string) ([]reportRow, error) {
	var cases []Case
	err := e.db.WithContext(ctx).Where("environment = ? AND country = ? AND status = ? AND closed_at >= ? AND closed_at < ?", env, country, StatusReported, from, to).
		Order("closed_at, id").Limit(maxReportRows + 1).Find(&cases).Error
	if err != nil {
		return nil, err
	}
	out := make([]reportRow, 0, len(cases))
	for i := range cases {
		k := &cases[i]
		r := reportRow{"merchantId": k.MerchantID, "payerCountry": k.Country}
		if k.PaymentID != nil {
			c, err := e.answered(ctx, *k.PaymentID)
			if err != nil {
				return nil, err
			}
			if c != nil {
				rows, err := e.paymentRows(ctx, []Check{*c}, dates)
				if err != nil {
					return nil, err
				}
				r = rows[0]
			}
		}
		var facts CaseFacts
		if err := e.open(ctx, k.Sealed, &facts); err != nil {
			return nil, err
		}
		if k.Subject == SubjectPayment {
			r.person(facts.Person)
		} else {
			r["merchantName"] = facts.Person.Name
		}
		var decided CaseEvent
		if err := e.db.WithContext(ctx).Where("case_id = ? AND kind = ?", k.ID, EventDecided).Order("id DESC").First(&decided).Error; err != nil {
			return nil, err
		}
		r["caseId"], r["decidedAt"], r["findings"] = k.ID.String(), decided.At.UTC().Format(dates), k.Summary
		r["reason"] = strings.TrimPrefix(decided.Text, Report+": ")
		out = append(out, r)
	}
	return out, nil
}

func (e *Engine) volumeRows(ctx context.Context, env, country string, from, to time.Time, _ string) ([]reportRow, error) {
	type total struct {
		Month           string
		PayerCountry    string
		MerchantCountry string
		Currency        string
		Payments        int64
		Amount          int64
	}
	month := "to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM')"
	if e.db.Name() != "postgres" {
		month = "strftime('%Y-%m', created_at)"
	}
	var totals []total
	err := e.db.WithContext(ctx).Model(&Check{}).
		Select(month+" AS month, payer_country, merchant_country, currency, COUNT(*) AS payments, SUM(amount) AS amount").
		Where("environment = ? AND (payer_country = ? OR merchant_country = ?) AND outcome = ? AND created_at >= ? AND created_at < ?", env, country, country, outcomePaid, from, to).
		Group("1, 2, 3, 4").Order("1, 2, 3, 4").Scan(&totals).Error
	if err != nil {
		return nil, err
	}
	out := make([]reportRow, 0, len(totals))
	for _, t := range totals {
		amount, err := major(t.Amount, t.Currency)
		if err != nil {
			return nil, err
		}
		out = append(out, reportRow{"month": t.Month, "payerCountry": t.PayerCountry, "merchantCountry": t.MerchantCountry, "currency": t.Currency,
			"payments": fmt.Sprint(t.Payments), "amount": amount})
	}
	return out, nil
}

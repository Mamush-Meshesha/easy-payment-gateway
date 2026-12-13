package statement

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // the image has no time zones
)

// Format says how a partner's CSV is written. It is data: a new partner needs
// no code. Empty fields have the usual meaning.
type Format struct {
	Columns Columns `json:"columns"`
	// OutValues are what the direction column says when money left our account,
	// and OKValues what the status column says of a booking that happened.
	// Rows with another status are left out.
	OutValues []string `json:"outValues,omitempty"`
	OKValues  []string `json:"okValues,omitempty"`

	SkipRows   int    `json:"skipRows,omitempty"`   // before the header
	Delimiter  string `json:"delimiter,omitempty"`  // "," unless given
	Decimal    string `json:"decimal,omitempty"`    // "." unless given
	Thousands  string `json:"thousands,omitempty"`  // refused unless given
	MinorUnits bool   `json:"minorUnits,omitempty"` // amounts are in cents
	DateLayout string `json:"dateLayout,omitempty"` // e.g. DD/MM/YYYY HH:mm:ss; ISO 8601 unless given
	TimeZone   string `json:"timeZone,omitempty"`   // e.g. Africa/Nairobi; UTC unless given
	// FeesBilled: the partner sends a bill for the fees; they do not come off the balance.
	FeesBilled bool `json:"feesBilled,omitempty"`
}

// Columns are header names; case, spaces and underscores do not matter.
type Columns struct {
	References []string `json:"references,omitempty"` // at least one of them
	Amount     string   `json:"amount,omitempty"`     // below zero: the money went out
	In         string   `json:"in,omitempty"`         // instead of one amount
	Out        string   `json:"out,omitempty"`
	Direction  string   `json:"direction,omitempty"`
	Fee        string   `json:"fee,omitempty"`
	Currency   string   `json:"currency,omitempty"`
	Status     string   `json:"status,omitempty"`
	Date       string   `json:"date,omitempty"`
	Text       string   `json:"text,omitempty"`
	Balance    string   `json:"balance,omitempty"` // after the row
}

// Standard is the format of partners without one of their own.
var Standard = Format{
	Columns: Columns{References: []string{"reference", "provider_transaction_id", "transaction_id"}, Amount: "amount", Direction: "direction", Fee: "fee",
		Currency: "currency", Status: "status", Date: "date", Text: "description"},
	OutValues: []string{"OUT", "DEBIT", "DR", "D"},
	OKValues:  []string{"SUCCESS", "SUCCEEDED", "SUCCESSFUL", "COMPLETED"},
}

// ParseFormat reads a format as it is kept; "" is the standard one.
func ParseFormat(raw string) (Format, error) {
	if strings.TrimSpace(raw) == "" {
		return Standard, nil
	}
	var f Format
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		return f, fmt.Errorf("the format is not valid: %w", err)
	}
	if c := f.Columns; len(c.References) == 0 && c.Amount+c.In+c.Out+c.Date == "" { // e.g. only the time zone, for an MT940
		f.Columns, f.OutValues, f.OKValues = Standard.Columns, Standard.OutValues, Standard.OKValues
	}
	c := f.Columns
	switch {
	case len(c.References) == 0:
		return f, errors.New("name a column with the reference")
	case (c.Amount == "") == (c.In == "" || c.Out == ""):
		return f, errors.New("name either the amount column, or both the in and the out column")
	case c.Direction != "" && len(f.OutValues) == 0:
		return f, errors.New("say what the direction column contains when money goes out")
	case c.Status != "" && len(f.OKValues) == 0:
		return f, errors.New("say what the status column contains when a booking happened")
	case c.Date == "":
		return f, errors.New("name the date column")
	case len([]rune(f.Delimiter)) > 1 || len([]rune(f.Decimal)) > 1 || len([]rune(f.Thousands)) > 1:
		return f, errors.New("the delimiter and the separators are one character")
	case f.Thousands != "" && f.Thousands == f.decimal():
		return f, errors.New("the thousands and the decimal separator must differ")
	case f.SkipRows < 0 || f.SkipRows > 100:
		return f, errors.New("at most 100 rows can be skipped")
	}
	if _, err := time.LoadLocation(f.TimeZone); err != nil {
		return f, fmt.Errorf("unknown time zone %q", f.TimeZone)
	}
	return f, nil
}

func (f Format) decimal() string {
	if f.Decimal == "" {
		return "."
	}
	return f.Decimal
}

func (f Format) location() *time.Location {
	if loc, err := time.LoadLocation(f.TimeZone); err == nil {
		return loc
	}
	return time.UTC
}

var layoutWords = strings.NewReplacer("YYYY", "2006", "YY", "06", "MMM", "Jan", "MM", "01", "DD", "02", "HH", "15", "hh", "03", "mm", "04", "ss", "05", "AM", "PM", "am", "pm")

func (f Format) date(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", time.DateOnly}
	if f.DateLayout != "" {
		layouts = []string{layoutWords.Replace(f.DateLayout)}
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, f.location()); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("date %q is not written as the format says", s)
}

func simple(s string) string {
	return strings.NewReplacer(" ", "", "_", "", "-", "", ".", "").Replace(strings.ToLower(strings.TrimSpace(s)))
}

func says(list []string, v string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(v)) })
}

func csvFile(data []byte, currency string, f Format) (*Statement, error) {
	for range f.SkipRows {
		_, rest, ok := bytes.Cut(data, []byte("\n"))
		if !ok {
			return nil, fmt.Errorf("%w: there is nothing after the skipped rows", ErrInvalid)
		}
		data = rest
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.TrimLeadingSpace, r.LazyQuotes = true, true
	if f.Delimiter != "" {
		r.Comma = []rune(f.Delimiter)[0]
	}
	head, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	at := map[string]int{}
	for i, h := range head {
		at[simple(h)] = i
	}
	col := func(name string) int {
		if i, ok := at[simple(name)]; ok && name != "" {
			return i
		}
		return -1
	}
	c := f.Columns
	var refs []int
	for _, name := range c.References {
		if i := col(name); i >= 0 {
			refs = append(refs, i)
		}
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("%w: no column is called %s", ErrInvalid, strings.Join(c.References, " or "))
	}
	// What the format names must be there. The standard one has optional columns.
	standard := len(Standard.Columns.References) == len(c.References) && c.Amount == Standard.Columns.Amount
	for _, name := range []string{c.Amount, c.In, c.Out, c.Direction, c.Fee, c.Currency, c.Status, c.Date, c.Text, c.Balance} {
		if name != "" && col(name) < 0 && !(standard && name != c.Amount && name != c.Date) {
			return nil, fmt.Errorf("%w: no column is called %s", ErrInvalid, name)
		}
	}

	st := &Statement{}
	for row := f.SkipRows + 2; ; row++ {
		v, err := r.Read()
		if errors.Is(err, io.EOF) {
			return st, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		cell := func(name string) string {
			if i := col(name); i >= 0 {
				return strings.TrimSpace(v[i])
			}
			return ""
		}
		bad := func(err error) (*Statement, error) { return nil, fmt.Errorf("%w: row %d: %v", ErrInvalid, row, err) }
		if strings.Join(v, "") == "" {
			continue
		}
		if s := cell(c.Status); col(c.Status) >= 0 && !says(f.OKValues, s) {
			continue
		}
		if cur := strings.ToUpper(cell(c.Currency)); cur != "" && cur != currency {
			return bad(fmt.Errorf("it is in %s, the account in %s", cur, currency))
		}
		l := Line{Text: cell(c.Text)}
		for _, i := range refs {
			l.References = append(l.References, v[i])
			l.References = append(l.References, word.FindAllString(v[i], -1)...) // e.g. in a narration
		}
		if l.At, err = f.date(cell(c.Date)); err != nil {
			return bad(err)
		}
		if c.Amount != "" {
			if l.Amount, err = amount(cell(c.Amount), currency, f); err != nil {
				return bad(err)
			}
			l.Out = says(f.OutValues, cell(c.Direction))
		} else {
			var in, out int64
			if s := cell(c.In); s != "" {
				if in, err = amount(s, currency, f); err != nil {
					return bad(err)
				}
			}
			if s := cell(c.Out); s != "" {
				if out, err = amount(s, currency, f); err != nil {
					return bad(err)
				}
			}
			if in != 0 && out != 0 {
				return bad(errors.New("money went both in and out"))
			}
			if l.Amount = in; out != 0 {
				l.Amount, l.Out = max(out, -out), true
			}
		}
		if l.Amount < 0 {
			l.Amount, l.Out = -l.Amount, true
		}
		if s := cell(c.Fee); s != "" {
			if l.Fee, err = amount(s, currency, f); err != nil {
				return bad(err)
			}
			l.Fee, l.HasFee = max(l.Fee, -l.Fee), true
		}
		if l.Amount == 0 && l.Fee == 0 {
			continue // e.g. a row with only the balance
		}
		if s := cell(c.Balance); s != "" {
			b, err := amount(s, currency, f)
			if err != nil {
				return bad(err)
			}
			if st.Opening == nil {
				open := b - l.net(f.FeesBilled)
				st.Opening = &open
			}
			st.Closing = &b
		}
		st.Lines = append(st.Lines, l)
	}
}

func (l Line) net(feesBilled bool) int64 {
	n := l.Amount
	if l.Out {
		n = -n
	}
	if !feesBilled {
		n -= l.Fee
	}
	return n
}

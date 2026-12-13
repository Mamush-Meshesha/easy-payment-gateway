// Package statement reads partners' account statements: CSV files with the
// columns the partner uses, MT940, and camt.053 or camt.054.
package statement

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"payment-gateway/go-iso20022"
	"payment-gateway/go-money"
)

// ErrInvalid: the file cannot be read as it is. Nothing of it is used.
var ErrInvalid = errors.New("the statement cannot be read")

// Line is one booking on our account. Amounts are minor units.
type Line struct {
	References []string // any of them may be ours
	Out        bool     // the money left our account
	Amount     int64
	Fee        int64 // what the partner took for it
	HasFee     bool  // the statement says what the fee was, also when it was 0
	At         time.Time
	Text       string
}

type Statement struct {
	Currency         string // empty when the file does not say
	From, To         time.Time
	Opening, Closing *int64
	Lines            []Line
}

// Parse finds out what kind of file it is and reads it. Files that give no
// currency are in the account's.
func Parse(data []byte, currency string, f Format) (*Statement, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	var st *Statement
	var err error
	switch {
	case len(data) == 0:
		return nil, fmt.Errorf("%w: the file is empty", ErrInvalid)
	case data[0] == '<':
		st, err = camt(data)
	case bytes.HasPrefix(data, []byte("{1:")), bytes.HasPrefix(data, []byte(":20:")):
		st, err = mt940(string(data), f)
	default:
		st, err = csvFile(data, currency, f)
	}
	if err != nil {
		return nil, err
	}
	if st.Currency != "" && st.Currency != currency {
		return nil, fmt.Errorf("%w: it is in %s, the account in %s", ErrInvalid, st.Currency, currency)
	}
	for i := range st.Lines {
		refs := st.Lines[i].References[:0]
		for _, r := range st.Lines[i].References {
			if r = strings.TrimSpace(r); r != "" && !slices.Contains(refs, r) {
				refs = append(refs, r)
			}
		}
		st.Lines[i].References = refs
	}
	if st.From.IsZero() {
		st.From, st.To = days(st.Lines, f.location())
	}
	return st, nil
}

// days is the period of whole days the lines are in.
func days(lines []Line, in *time.Location) (from, to time.Time) {
	for _, l := range lines {
		if l.At.IsZero() {
			continue
		}
		if from.IsZero() || l.At.Before(from) {
			from = l.At
		}
		if l.At.After(to) {
			to = l.At
		}
	}
	if from.IsZero() {
		return
	}
	return midnight(from, in), midnight(to, in).AddDate(0, 0, 1)
}

func midnight(t time.Time, in *time.Location) time.Time {
	y, m, d := t.In(in).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, in)
}

func camt(data []byte) (*Statement, error) {
	doc, err := iso20022.ParseStatement(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	st := &Statement{Currency: doc.Currency, From: doc.From, To: doc.To, Opening: doc.Opening, Closing: doc.Closing}
	for _, e := range doc.Entries {
		if !e.Booked {
			continue // only announced
		}
		if st.Currency == "" {
			st.Currency = e.Currency
		}
		if e.Currency != st.Currency {
			return nil, fmt.Errorf("%w: entries in %s and %s", ErrInvalid, st.Currency, e.Currency)
		}
		st.Lines = append(st.Lines, Line{References: []string{e.EndToEndID, e.Reference}, Out: !e.Credit, Amount: e.Amount, At: e.BookedOn, Text: e.Text})
	}
	return st, nil
}

// amount reads major units, e.g. "1 250.50". Minor units only when the format says so.
func amount(s, currency string, f Format) (int64, error) {
	s = strings.TrimSpace(s)
	for _, sep := range []string{f.Thousands, " ", " ", " "} {
		if sep != "" {
			s = strings.ReplaceAll(s, sep, "")
		}
	}
	if f.Decimal != "" && f.Decimal != "." {
		if strings.Contains(s, ".") {
			return 0, fmt.Errorf("amount %q has a point, the format says %q", s, f.Decimal)
		}
		s = strings.Replace(s, f.Decimal, ".", 1)
	}
	if f.MinorUnits {
		if strings.Contains(s, ".") {
			return 0, fmt.Errorf("amount %q is not in minor units", s)
		}
		var v int64
		_, err := fmt.Sscanf(s+"\n", "%d\n", &v)
		return v, err
	}
	sign := int64(1)
	if strings.HasPrefix(s, "-") {
		sign, s = -1, s[1:]
	}
	v, err := money.ParseMajor(strings.TrimSuffix(strings.TrimPrefix(s, "+"), "."), currency)
	return sign * v, err
}

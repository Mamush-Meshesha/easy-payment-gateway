package statement

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"payment-gateway/go-money"
)

var (
	// value date, entry date, mark (C, D, or R for a reversal), funds code,
	// amount, type, our reference, the bank's, and the rest on the next line
	line61  = regexp.MustCompile(`(?s)^(\d{6})(\d{4})?(R?[CD])([A-Z])?([\d]+,\d*)([A-Z][A-Z0-9]{3})([^\n/]*(?:/[^\n/]+)*)(?://([^\n]*))?(?:\n(.*))?$`)
	balance = regexp.MustCompile(`^([CD])(\d{6})([A-Z]{3})([\d]+,\d*)`)
	// a word of the free text that can be a reference
	word = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9_-]{7,}`)
)

// mt940 reads a customer statement message, or several pages of one.
func mt940(data string, f Format) (*Statement, error) {
	st := &Statement{}
	bad := func(tag, v string) (*Statement, error) {
		return nil, fmt.Errorf("%w: field :%s:%s", ErrInvalid, tag, v)
	}
	bal := func(v string) (int64, time.Time, bool) {
		m := balance.FindStringSubmatch(v)
		if m == nil || (st.Currency != "" && st.Currency != m[3]) {
			return 0, time.Time{}, false
		}
		st.Currency = m[3]
		day, err1 := time.ParseInLocation("060102", m[2], f.location())
		n, err2 := euro(m[4], m[3])
		if m[1] == "D" {
			n = -n
		}
		return n, day, err1 == nil && err2 == nil
	}
	for _, fd := range fields(data) {
		switch fd.tag {
		case "60F", "60M":
			n, day, ok := bal(fd.value)
			if !ok {
				return bad(fd.tag, fd.value)
			}
			if st.Opening == nil {
				st.Opening, st.From = &n, day
			}
		case "62F", "62M":
			n, day, ok := bal(fd.value)
			if !ok {
				return bad(fd.tag, fd.value)
			}
			st.Closing, st.To = &n, day.AddDate(0, 0, 1)
		case "61":
			m := line61.FindStringSubmatch(fd.value)
			if m == nil || st.Currency == "" {
				return bad(fd.tag, fd.value)
			}
			day, err := time.ParseInLocation("060102", m[1], f.location())
			if err != nil {
				return bad(fd.tag, fd.value)
			}
			n, err := euro(m[5], st.Currency)
			if err != nil {
				return bad(fd.tag, fd.value)
			}
			l := Line{Out: m[3] == "D" || m[3] == "RC", Amount: n, At: day, Text: strings.TrimSpace(m[9]), References: []string{m[8]}}
			if ref := strings.TrimSpace(m[7]); ref != "NONREF" {
				l.References = append(l.References, ref)
			}
			st.Lines = append(st.Lines, l)
		case "86":
			if n := len(st.Lines); n > 0 {
				l := &st.Lines[n-1]
				l.Text = strings.TrimSpace(l.Text + " " + strings.ReplaceAll(fd.value, "\n", " "))
				// Banks cut references at the end of a line.
				l.References = append(l.References, word.FindAllString(fd.value, -1)...)
				l.References = append(l.References, word.FindAllString(strings.ReplaceAll(fd.value, "\n", ""), -1)...)
			}
		}
	}
	if st.Opening == nil || st.Closing == nil {
		return nil, fmt.Errorf("%w: an MT940 has an opening and a closing balance (:60F: and :62F:)", ErrInvalid)
	}
	// The balance is dated the day before where the bank opens with the last closing one.
	if from, _ := days(st.Lines, f.location()); !from.IsZero() && from.After(st.From) && from.Before(st.To) {
		st.From = from
	}
	if !st.From.Before(st.To) {
		st.From = st.To.AddDate(0, 0, -1)
	}
	return st, nil
}

type field struct{ tag, value string }

var tagStart = regexp.MustCompile(`^:(\d{2}[A-Z]?):`)

func fields(data string) []field {
	var out []field
	for _, l := range strings.Split(strings.ReplaceAll(data, "\r", ""), "\n") {
		if strings.HasPrefix(l, "{1:") || strings.HasPrefix(l, "-") { // the envelope
			if _, rest, ok := strings.Cut(l, "{4:"); ok {
				l = rest
			} else {
				continue
			}
		}
		if m := tagStart.FindStringSubmatch(l); m != nil {
			out = append(out, field{m[1], l[len(m[0]):]})
		} else if n := len(out); n > 0 && strings.TrimSpace(l) != "" {
			out[n-1].value += "\n" + l
		}
	}
	return out
}

// euro reads an amount with a comma: MT940 always has one, "100,".
func euro(s, currency string) (int64, error) {
	return money.ParseMajor(strings.TrimSuffix(strings.Replace(s, ",", ".", 1), "."), currency)
}

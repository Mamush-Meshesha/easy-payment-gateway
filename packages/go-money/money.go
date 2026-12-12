// Package money converts between minor units (int64, as stored everywhere in
// the gateway) and the major-unit decimal strings providers send and expect,
// using each currency's ISO 4217 exponent. No floating point is used.
package money

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

var (
	ErrUnknownCurrency = errors.New("unknown currency")
	ErrInvalidAmount   = errors.New("invalid amount")
)

// currency is one ISO 4217 row: minor-unit digits and the 3-digit numeric code.
type currency struct {
	exp     int
	numeric string
}

// currencies: unknown currencies are rejected rather than assumed to have 2
// decimals. Add a row to support a new currency.
var currencies = map[string]currency{
	// East Africa / Horn
	"ETB": {2, "230"}, "KES": {2, "404"}, "UGX": {0, "800"}, "TZS": {2, "834"}, "RWF": {0, "646"},
	"BIF": {0, "108"}, "DJF": {0, "262"}, "SOS": {2, "706"}, "SDG": {2, "938"}, "SSP": {2, "728"},
	"ERN": {2, "232"},
	// West & Central Africa
	"NGN": {2, "566"}, "GHS": {2, "936"}, "XOF": {0, "952"}, "XAF": {0, "950"}, "GNF": {0, "324"},
	"SLE": {2, "925"}, "LRD": {2, "430"}, "GMD": {2, "270"}, "CDF": {2, "976"},
	"CVE": {2, "132"}, "MRU": {2, "929"}, "STN": {2, "930"},
	// Southern & North Africa
	"ZAR": {2, "710"}, "ZMW": {2, "967"}, "MWK": {2, "454"}, "MZN": {2, "943"}, "BWP": {2, "072"},
	"NAD": {2, "516"}, "AOA": {2, "973"}, "KMF": {0, "174"}, "MGA": {2, "969"},
	"SZL": {2, "748"}, "LSL": {2, "426"}, "MUR": {2, "480"}, "SCR": {2, "690"}, "ZWG": {2, "924"},
	"EGP": {2, "818"}, "MAD": {2, "504"}, "TND": {3, "788"}, "DZD": {2, "012"}, "LYD": {3, "434"},
	// International
	"USD": {2, "840"}, "EUR": {2, "978"}, "GBP": {2, "826"}, "CNY": {2, "156"}, "AED": {2, "784"},
	"SAR": {2, "682"}, "INR": {2, "356"}, "JPY": {0, "392"},
}

func lookup(code string) (currency, error) {
	c, ok := currencies[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return currency{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, code)
	}
	return c, nil
}

// Exponent returns the number of minor-unit digits of an ISO 4217 code.
func Exponent(code string) (int, error) {
	c, err := lookup(code)
	return c.exp, err
}

// NumericCode returns the ISO 4217 3-digit numeric code ("ETB" → "230"), as
// used by EMVCo QR and ISO 8583.
func NumericCode(code string) (string, error) {
	c, err := lookup(code)
	return c.numeric, err
}

// IsSupported reports whether the currency is in the table.
func IsSupported(currency string) bool {
	_, err := Exponent(currency)
	return err == nil
}

// ParseMajor converts a major-unit amount ("25.00", "25", json.Number, 25.5)
// into minor units. More decimals than the currency allows is an error, not a
// silent rounding.
func ParseMajor(v interface{}, currency string) (int64, error) {
	exp, err := Exponent(currency)
	if err != nil {
		return 0, err
	}
	var s string
	switch t := v.(type) {
	case nil:
		return 0, ErrInvalidAmount
	case string:
		s = t
	case json.Number:
		s = t.String()
	case float64:
		s = strconv.FormatFloat(t, 'f', -1, 64)
	case float32:
		s = strconv.FormatFloat(float64(t), 'f', -1, 32)
	case int:
		s = strconv.Itoa(t)
	case int64:
		s = strconv.FormatInt(t, 10)
	default:
		return 0, ErrInvalidAmount
	}
	s = strings.TrimSpace(s) // no separator stripping: "25,50" must not become 2550
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, ErrInvalidAmount
	}

	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || (hasDot && frac == "") {
		return 0, ErrInvalidAmount
	}
	frac = strings.TrimRight(frac, "0")
	if len(frac) > exp {
		return 0, ErrInvalidAmount
	}
	frac += strings.Repeat("0", exp-len(frac))
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, ErrInvalidAmount
		}
	}
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	return n, nil
}

// ParseSignedMajor is ParseMajor for statement amounts that may be negative
// (debits). A leading "-" negates the result.
func ParseSignedMajor(s string, currency string) (int64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "-") {
		n, err := ParseMajor(s[1:], currency)
		return -n, err
	}
	return ParseMajor(s, currency)
}

// FormatMajor renders minor units as a major-unit decimal string with exactly
// the currency's number of decimals: 2550 ETB → "25.50", 5000 XOF → "5000".
func FormatMajor(minor int64, currency string) (string, error) {
	exp, err := Exponent(currency)
	if err != nil {
		return "", err
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	if exp == 0 {
		return sign + strconv.FormatInt(minor, 10), nil
	}
	pow := int64(1)
	for i := 0; i < exp; i++ {
		pow *= 10
	}
	return fmt.Sprintf("%s%d.%0*d", sign, minor/pow, exp, minor%pow), nil
}

// WholeUnits returns the amount in whole major units, or an error when the
// amount has a fractional part (for schemes that only accept whole units).
func WholeUnits(minor int64, currency string) (int64, error) {
	exp, err := Exponent(currency)
	if err != nil {
		return 0, err
	}
	pow := int64(1)
	for i := 0; i < exp; i++ {
		pow *= 10
	}
	if minor%pow != 0 {
		return 0, fmt.Errorf("%w: %d minor units of %s is not a whole amount", ErrInvalidAmount, minor, currency)
	}
	return minor / pow, nil
}

// AfterFee returns what is left of total after a fee taken as fee out of amount:
// floor(total × (amount − fee) / amount). total is amount itself, or amount
// converted to another currency. Needs 0 <= fee <= amount and amount > 0.
func AfterFee(total, amount, fee int64) int64 {
	n := new(big.Int).Mul(big.NewInt(total), big.NewInt(amount-fee))
	return n.Quo(n, big.NewInt(amount)).Int64()
}

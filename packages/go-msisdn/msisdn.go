// Package msisdn checks mobile numbers for every country in the registry. The
// rules are data (rules.json), built by update_rules.py. They are reviewed in
// git and not edited at runtime: a wrong rule could send a payout to a stranger.
package msisdn

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrCountry = errors.New("no phone rules for the country")
	ErrInvalid = errors.New("not a valid mobile number")
)

type rule struct {
	Code    string              `json:"code"`    // calling code without "+"
	Trunk   string              `json:"trunk"`   // dialled first inside the country only; "" where there is none
	Mobile  string              `json:"mobile"`  // pattern of a national mobile number
	Example string              `json:"example"` // a national mobile number, to show how they look
	Wallets map[string][]string `json:"wallets"` // wallet scheme → national prefixes of its operator

	mobile *regexp.Regexp
}

//go:embed rules.json
var rulesJSON []byte

var rules = mustLoad()

func mustLoad() map[string]*rule {
	var out map[string]*rule
	if err := json.Unmarshal(rulesJSON, &out); err != nil {
		panic("go-msisdn: rules.json: " + err.Error())
	}
	for _, r := range out {
		r.mobile = regexp.MustCompile(`^(?:` + r.Mobile + `)$`)
	}
	return out
}

func find(country string) (*rule, error) {
	r, ok := rules[strings.ToUpper(strings.TrimSpace(country))]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrCountry, country)
	}
	return r, nil
}

// CallingCode returns the country's calling code without "+", or "" if unknown.
func CallingCode(country string) string {
	r, err := find(country)
	if err != nil {
		return ""
	}
	return r.Code
}

// Format is how a country's mobile numbers are written, for a form that checks
// them before they are sent. Normalize still decides.
type Format struct {
	CallingCode string              `json:"callingCode"` // without "+"
	Trunk       string              `json:"trunk"`       // dialled first inside the country; "" where there is none
	Mobile      string              `json:"mobile"`      // pattern of a national number
	Example     string              `json:"example"`     // one, to show how they look
	Wallets     map[string][]string `json:"-"`           // scheme → national prefixes of its operator
}

// FormatOf returns the format of a country's mobile numbers.
func FormatOf(country string) (Format, error) {
	r, err := find(country)
	if err != nil {
		return Format{}, err
	}
	return Format{CallingCode: r.Code, Trunk: r.Trunk, Mobile: r.Mobile, Example: r.Example, Wallets: r.Wallets}, nil
}

var separators = strings.NewReplacer(" ", "", " ", "", "-", "", ".", "", "(", "", ")", "", "/", "")

// Normalize returns a mobile number of the country as international digits
// without "+". It accepts the number in international form ("+251 71 234 5678",
// "00251…", "251…") and as dialled in the country ("0712345678", "712345678").
// There is no default: anything else, or a number that could be read in two
// ways, is an error.
func Normalize(phone, country string) (string, error) {
	r, err := find(country)
	if err != nil {
		return "", err
	}
	invalid := fmt.Errorf("%w in %s", ErrInvalid, strings.ToUpper(strings.TrimSpace(country)))

	digits := separators.Replace(strings.TrimSpace(phone))
	plus := strings.HasPrefix(digits, "+")
	digits = strings.TrimPrefix(digits, "+")
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return "", invalid
	}

	var national string
	accept := func(n string, ok bool) bool {
		if !ok || !r.mobile.MatchString(n) {
			return true
		}
		if national != "" && national != n {
			return false
		}
		national = n
		return true
	}
	abroad, hasCode := strings.CutPrefix(digits, r.Code)
	unambiguous := accept(abroad, hasCode)
	if !plus {
		exit, hasExit := strings.CutPrefix(digits, "00"+r.Code)
		local, hasTrunk := strings.CutPrefix(digits, r.Trunk)
		unambiguous = unambiguous && accept(exit, hasExit) && accept(digits, true) && accept(local, hasTrunk)
	}
	if national == "" || !unambiguous {
		return "", invalid
	}
	return r.Code + national, nil
}

// Wallet returns the wallet scheme that usually serves a number returned by
// Normalize, or "" if unknown. It is a hint to preselect a wallet, never a
// reason to refuse one: people keep their number when they change operator.
func Wallet(msisdn, country string) string {
	r, err := find(country)
	if err != nil {
		return ""
	}
	national, ok := strings.CutPrefix(msisdn, r.Code)
	if !ok {
		return ""
	}
	best, scheme := 0, ""
	for s, prefixes := range r.Wallets {
		for _, p := range prefixes {
			if len(p) > best && strings.HasPrefix(national, p) {
				best, scheme = len(p), s
			}
		}
	}
	return scheme
}

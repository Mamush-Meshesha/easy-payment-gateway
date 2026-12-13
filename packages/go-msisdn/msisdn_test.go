package msisdn

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

type sample struct {
	Mobile   string `json:"mobile"`
	Landline string `json:"landline"`
}

// Golden samples: every country has a mobile number that must be accepted in
// each way it is written, and wrong numbers that must be refused.
func TestEveryCountry(t *testing.T) {
	raw, err := os.ReadFile("testdata/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string]sample
	if err := json.Unmarshal(raw, &samples); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 54 || len(samples) != len(rules) {
		t.Fatalf("rules for %d countries and samples for %d, want 54", len(rules), len(samples))
	}
	for iso, s := range samples {
		r := rules[iso]
		if r == nil {
			t.Errorf("%s: no rule", iso)
			continue
		}
		want := r.Code + s.Mobile
		for _, in := range []string{
			want, "+" + want, "00" + want, s.Mobile, r.Trunk + s.Mobile,
			"+" + r.Code + " " + s.Mobile[:2] + "-" + s.Mobile[2:], " (" + s.Mobile[:3] + ") " + s.Mobile[3:],
		} {
			if got, err := Normalize(in, strings.ToLower(iso)); err != nil || got != want {
				t.Errorf("%s: Normalize(%q) = %q, %v; want %q", iso, in, got, err, want)
			}
		}
		bad := map[string]string{
			"empty": "", "letters": s.Mobile[:3] + "x" + s.Mobile[3:], "other country": "+1" + s.Mobile,
			"too short": "+" + r.Code + s.Mobile[:5], "too long": "+" + want + "00000",
		}
		if s.Landline != "" {
			bad["landline"] = "+" + r.Code + s.Landline
		}
		for why, in := range bad {
			if got, err := Normalize(in, iso); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: %s: Normalize(%q) = %q, %v; want ErrInvalid", iso, why, in, got, err)
			}
		}
	}
}

func TestNormalize(t *testing.T) {
	for _, c := range []struct{ in, country, want string }{
		{"0912345678", "et", "251912345678"},
		{"+234 803 123 4567", "NG", "2348031234567"},
		{"0110123456", "KE", "254110123456"},  // newer 01 range
		{"0707123456", "CI", "2250707123456"}, // the leading 0 belongs to the number
		{"0197123456", "BJ", "2290197123456"}, // ten digits since 2024
		{"+2250707123456", "CI", "2250707123456"},
		{"12", "ET", ""},
		{"07123456789", "ET", ""},    // one digit too many
		{"97123456", "BJ", ""},       // the old eight digits
		{"254712345678", "ET", ""},   // Kenyan number given as Ethiopian
		{"+0912345678", "ET", ""},    // "+" needs a calling code
		{"0115512345", "ET", ""},     // Addis Ababa landline
		{"+251+912345678", "ET", ""}, // "+" only at the start
	} {
		got, err := Normalize(c.in, c.country)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("Normalize(%q, %s) = %q, %v; want %q", c.in, c.country, got, err, c.want)
		}
	}
	if _, err := Normalize("0712345678", "XX"); !errors.Is(err, ErrCountry) {
		t.Errorf("unknown country: %v", err)
	}
}

func TestWallet(t *testing.T) {
	for _, c := range []struct{ in, country, want string }{
		{"0911234567", "ET", "telebirr_et"},
		{"0711234567", "ET", "mpesa_et"},
		{"0722123456", "KE", "mpesa_ke"},
		{"0733123456", "KE", "airtel_money_ke"},
		{"0244123456", "GH", "mtn_momo_gh"},
		{"0201234567", "GH", "telecel_cash_gh"},
		{"0772123456", "UG", "mtn_momo_ug"},
		{"0701234567", "UG", "airtel_money_ug"},
		{"0754123456", "TZ", "mpesa_tz"},
		{"0781234567", "RW", "mtn_momo_rw"},
		{"771234567", "SN", "orange_money_sn"},
		{"0707123456", "CI", "orange_money_ci"},
		{"0961234567", "ZM", "mtn_momo_zm"},
		{"0771234567", "ZW", "ecocash_zw"},
		{"0821234567", "ZA", ""}, // no operator wallet
	} {
		n, err := Normalize(c.in, c.country)
		if err != nil {
			t.Errorf("%s %s: %v", c.country, c.in, err)
			continue
		}
		if got := Wallet(n, c.country); got != c.want {
			t.Errorf("Wallet(%s) = %q, want %q", n, got, c.want)
		}
	}
	if got := Wallet("254722123456", "ET"); got != "" {
		t.Errorf("a number of another country gave %q", got)
	}
}

// A wallet belongs to one country, and its prefixes to one wallet and to
// numbers that can exist.
func TestWalletData(t *testing.T) {
	code := regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*_[a-z]{2}$`)
	for iso, r := range rules {
		owner := map[string]string{}
		for scheme, prefixes := range r.Wallets {
			if !code.MatchString(scheme) || !strings.HasSuffix(scheme, "_"+strings.ToLower(iso)) {
				t.Errorf("%s: bad scheme code %q", iso, scheme)
			}
			for _, p := range prefixes {
				if o := owner[p]; o != "" {
					t.Errorf("%s: prefix %s belongs to %s and %s", iso, p, o, scheme)
				}
				owner[p] = scheme
			}
		}
	}
}

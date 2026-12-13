package money

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

func TestNumericCodesAreUnique(t *testing.T) {
	seen := map[string]string{}
	for code, c := range currencies {
		if !regexp.MustCompile(`^\d{3}$`).MatchString(c.numeric) {
			t.Errorf("%s: numeric code %q", code, c.numeric)
		}
		if other, dup := seen[c.numeric]; dup {
			t.Errorf("%s and %s share numeric code %s", code, other, c.numeric)
		}
		seen[c.numeric] = code
	}
}

// The frontend keeps its own copy of the exponents to display amounts. A
// difference would show or send amounts that are wrong by a power of ten.
func TestFrontendTableMatches(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/lib/format.ts")
	if err != nil {
		t.Fatal(err)
	}
	table := regexp.MustCompile(`(?s)const EXPONENTS[^{]*\{(.*?)\n\};`).FindSubmatch(src)
	if table == nil {
		t.Fatal("EXPONENTS table not found in format.ts")
	}
	frontend := map[string]int{}
	for _, m := range regexp.MustCompile(`\b([A-Z]{3}): (\d)`).FindAllSubmatch(table[1], -1) {
		frontend[string(m[1])], _ = strconv.Atoi(string(m[2]))
	}
	for code, c := range currencies {
		if exp, ok := frontend[code]; !ok || exp != c.exp {
			t.Errorf("%s: go-money has %d decimals, the frontend has %d (present: %v)", code, c.exp, exp, ok)
		}
	}
	for code := range frontend {
		if !IsSupported(code) {
			t.Errorf("%s is in the frontend but not in go-money", code)
		}
	}
}

package domain

import (
	"strings"
	"unicode"
)

// canonicalMethod folds the spellings callers use for one method
// ("CBE_BIRR", "cbebirr", "m-pesa") to one key: letters and digits, upper case.
func canonicalMethod(code string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, code)
}

// MethodEnabled reports whether method is in the merchant's enabled list.
// The list is explicit (merchant-service sends every method that is on), so an
// empty list means none are enabled: fail closed.
func MethodEnabled(enabled []string, method string) bool {
	want := canonicalMethod(method)
	if want == "" {
		return false
	}
	for _, m := range enabled {
		if canonicalMethod(m) == want {
			return true
		}
	}
	return false
}

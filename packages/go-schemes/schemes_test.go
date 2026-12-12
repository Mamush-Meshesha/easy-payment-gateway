package schemes

import (
	"strings"
	"testing"
)

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range All() {
		if seen[s.Code] || !strings.HasSuffix(s.Code, "_"+strings.ToLower(s.Country)) || len(s.Currencies) == 0 || len(s.Capabilities) == 0 ||
			(s.Type != TypeMobileMoney && s.Type != TypeBank) {
			t.Errorf("bad scheme %+v", s)
		}
		seen[s.Code] = true
	}
	if len(seen) == 0 {
		t.Fatal("empty catalog")
	}
}

package names

import (
	"strings"
	"testing"
)

func score(a, b string) int { return Score(Tokens(a), Tokens(b)) }

func TestScore(t *testing.T) {
	const threshold = 85
	for _, c := range []struct {
		a, b string
		hit  bool
	}{
		{"Saddam Hussein Al-Tikriti", "SADDAM HUSSEIN AL TIKRITI", true},
		{"hussein saddam", "Saddam Hussein", true},                                      // word order
		{"Sadam Husayn", "Saddam Hussein", true},                                        // spelling
		{"Saddam Hussein", "Saddam Hussein Al-Tikriti", true},                           // a part of the name
		{"José Muñoz Garcia", "Jose Munoz Garcia", true},                                // accents
		{"Muhammad Hassan Akhund", "Mullah Mohammed Hasan", true},                       // variants and titles
		{"Haji Khairullah Money Exchange Ltd", "Haji Khair Ullah Money Service", false}, // another name of it is on the list
		{"Abebe Kebede", "Abebe Bikila", false},
		{"Grace Wanjiku Kamau", "Grace Mugabe", false},
		{"Mohamed Ali", "Mohamed Hassan", false},
		{"Lalibela Crafts", "Lalibela Trading", false},
	} {
		if s := score(c.a, c.b); (s >= threshold) != c.hit {
			t.Errorf("%q and %q: %d, want a match: %v", c.a, c.b, s, c.hit)
		}
		if score(c.a, c.b) != score(c.b, c.a) {
			t.Errorf("%q and %q: the order of the names matters", c.a, c.b)
		}
	}
	if s := score("Saddam Hussein", "saddam  HUSSEIN"); s != 100 {
		t.Errorf("the same name scores %d", s)
	}
}

func TestIndexFindsTheOwner(t *testing.T) {
	x := NewIndex()
	for i, n := range []string{"Saddam Hussein Al-Tikriti", "Abu Ali", "Jamil Mukulu", "AL SHABAAB"} {
		x.Add(n, i)
	}
	if got := x.Find("Jameel MUKULU", 85); len(got) != 1 || got[2] < 85 {
		t.Fatalf("found %v", got)
	}
	if got := x.Find("Mukulu", 85); len(got) != 0 {
		t.Fatalf("one word of a longer name is not a match: %v", got)
	}
	if got := x.Find("Al-Shabaab", 85); got[3] != 100 {
		t.Fatalf("found %v", got)
	}
	if got := x.Find("", 85); len(got) != 0 {
		t.Fatalf("no name, no match: %v", got)
	}
	if got := x.Find(strings.Repeat("x", 200), 85); len(got) != 0 {
		t.Fatalf("found %v", got)
	}
}

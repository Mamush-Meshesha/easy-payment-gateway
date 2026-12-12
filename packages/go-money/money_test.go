package money

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseMajor(t *testing.T) {
	cases := []struct {
		in       interface{}
		currency string
		want     int64
		wantErr  bool
	}{
		{"25.00", "ETB", 2500, false},
		{"25", "ETB", 2500, false},
		{"25.5", "etb", 2550, false},
		{"25,50", "ETB", 0, true}, // decimal comma is rejected, never read as 2550
		{json.Number("100.00"), "KES", 10000, false},
		{float64(100), "ETB", 10000, false},
		{"5000", "XOF", 5000, false},
		{"5000.00", "XOF", 5000, false},
		{"1.234", "TND", 1234, false},
		{"25.001", "ETB", 0, true},
		{"12.5", "XOF", 0, true},
		{"-1", "ETB", 0, true},
		{"1e3", "ETB", 0, true},
		{"", "ETB", 0, true},
		{nil, "ETB", 0, true},
		{"10", "ZZZ", 0, true},
	}
	for _, c := range cases {
		got, err := ParseMajor(c.in, c.currency)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("ParseMajor(%v, %s) = %d, %v; want %d, err=%v", c.in, c.currency, got, err, c.want, c.wantErr)
		}
	}
	if _, err := ParseMajor("1", "ZZZ"); !errors.Is(err, ErrUnknownCurrency) {
		t.Errorf("unknown currency: %v", err)
	}
}

func TestParseSignedMajor(t *testing.T) {
	if n, err := ParseSignedMajor("-12.50", "ETB"); err != nil || n != -1250 {
		t.Fatalf("got %d, %v", n, err)
	}
}

func TestFormatMajor(t *testing.T) {
	cases := []struct {
		minor    int64
		currency string
		want     string
	}{
		{2550, "ETB", "25.50"}, {5, "ETB", "0.05"}, {5000, "XOF", "5000"}, {1234, "TND", "1.234"}, {-150, "USD", "-1.50"},
	}
	for _, c := range cases {
		if got, err := FormatMajor(c.minor, c.currency); err != nil || got != c.want {
			t.Errorf("FormatMajor(%d, %s) = %q, %v; want %q", c.minor, c.currency, got, err, c.want)
		}
	}
	if _, err := FormatMajor(1, "ZZZ"); err == nil {
		t.Error("unknown currency accepted")
	}
}

func TestAfterFee(t *testing.T) {
	for _, c := range [][4]int64{{100, 100, 3, 97}, {95000, 100000, 2930, 92216}, {1, 100, 1, 0}, {100, 100, 100, 0}, {1 << 62, 1 << 62, 0, 1 << 62}} {
		if got := AfterFee(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("AfterFee(%d, %d, %d) = %d, want %d", c[0], c[1], c[2], got, c[3])
		}
	}
}

func TestWholeUnits(t *testing.T) {
	if n, err := WholeUnits(15000, "ETB"); err != nil || n != 150 {
		t.Fatalf("got %d, %v", n, err)
	}
	if _, err := WholeUnits(15050, "ETB"); err == nil {
		t.Fatal("fractional accepted")
	}
	if n, err := WholeUnits(5000, "XOF"); err != nil || n != 5000 {
		t.Fatalf("XOF got %d, %v", n, err)
	}
}

func TestNumericCode(t *testing.T) {
	for code, want := range map[string]string{"ETB": "230", "kes": "404", "XOF": "952", "BWP": "072", "USD": "840"} {
		if got, err := NumericCode(code); err != nil || got != want {
			t.Errorf("NumericCode(%s) = %q, %v; want %s", code, got, err, want)
		}
	}
	if _, err := NumericCode("ZZZ"); err == nil {
		t.Error("unknown currency must be rejected")
	}
	for code, c := range currencies {
		if len(c.numeric) != 3 {
			t.Errorf("%s: numeric code %q is not 3 digits", code, c.numeric)
		}
	}
}

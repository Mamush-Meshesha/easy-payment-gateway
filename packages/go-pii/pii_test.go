package pii

import (
	"encoding/base64"
	"strings"
	"testing"
)

func box(t *testing.T, fill, purpose string) *Box {
	t.Helper()
	b, err := New(base64.StdEncoding.EncodeToString([]byte(strings.Repeat(fill, 32))), purpose)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSealAndOpen(t *testing.T) {
	b := box(t, "a", "test")
	one, _ := b.Seal("251911223344")
	two, _ := b.Seal("251911223344")
	if one == two || strings.Contains(one, "2519") || !Sealed(one) {
		t.Fatalf("sealed values must differ and hide the value: %s %s", one, two)
	}
	if got, err := b.Open(one); err != nil || got != "251911223344" {
		t.Fatalf("open: %q %v", got, err)
	}
	for _, other := range []*Box{box(t, "b", "test"), box(t, "a", "other")} {
		if _, err := other.Open(one); err == nil {
			t.Fatal("another key or purpose must not open it")
		}
	}
	if _, err := b.Open(one[:len(one)-2] + "AA"); err == nil {
		t.Fatal("a changed value must not open")
	}
	if _, err := b.Open("251911223344"); err == nil {
		t.Fatal("a plain value is not sealed")
	}
}

func TestHash(t *testing.T) {
	a, other := box(t, "a", "test"), box(t, "b", "test")
	if a.Hash("x") != a.Hash("x") || a.Hash("x") == a.Hash("y") || a.Hash("x") == other.Hash("x") || a.Hash("") != "" {
		t.Fatal("a hash is equal for equal values under the same key only")
	}
}

func TestNewRefusesBadKeys(t *testing.T) {
	for _, k := range []string{"", "short", base64.StdEncoding.EncodeToString([]byte("too short"))} {
		if _, err := New(k, "test"); err == nil {
			t.Fatalf("key %q accepted", k)
		}
	}
}

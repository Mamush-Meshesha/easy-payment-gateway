package engine

import (
	"testing"
	"time"
)

func TestNettingRunsAtTheClock(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, "2026-12-12T"+s+"Z")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		now, want string
		every     time.Duration
	}{
		{"11:14:07", "12:00:00", time.Hour},
		{"11:59:59", "12:00:00", time.Hour}, // a restart just before does not move it
		{"12:00:00", "13:00:00", time.Hour}, // once per cycle
		{"11:14:07", "11:15:00", 15 * time.Minute},
	} {
		if got := nextRun(at(c.now), c.every); !got.Equal(at(c.want)) {
			t.Errorf("at %s every %s: next run %s, want %s", c.now, c.every, got.Format(time.TimeOnly), c.want)
		}
	}
}

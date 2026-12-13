package engine

import (
	"fmt"
	"time"
	_ "time/tzdata" // the service's image has no time zones

	"gorm.io/gorm"
)

// Country is what liquidity needs to know of a country. Without a Zone its
// calendar is not known, and no LIVE money moves by it.
type Country struct {
	PapssLive bool
	Zone      *time.Location
	Days      map[time.Weekday]bool // banks work
	Holidays  map[string]bool       // 2006-01-02
}

// open reports whether banks in the country work on the date of t.
func (c Country) open(t time.Time) bool {
	return c.Days[t.Weekday()] && !c.Holidays[t.Format(time.DateOnly)]
}

const (
	clock = "15:04"
	// maxWait is how far ahead a day on which both countries work is looked for.
	maxWait = 60
)

// nextSettlement returns when money can next leave one country for the other:
// now, or when the sending bank next opens. Banks in both countries have to
// work on that date, and the sending bank takes instructions from opens to cutOff
// in its own time; empty = all day.
func nextSettlement(now time.Time, from, to Country, opens, cutOff string) (time.Time, error) {
	if from.Zone == nil || to.Zone == nil {
		return time.Time{}, fmt.Errorf("the bank calendar of a country is not known")
	}
	local := now.In(from.Zone)
	for day := 0; day <= maxWait; day++ {
		// Transfers carry a date, not a time, so both calendars are asked for the same date.
		start := time.Date(local.Year(), local.Month(), local.Day()+day, 0, 0, 0, 0, from.Zone)
		end := time.Date(local.Year(), local.Month(), local.Day()+day+1, 0, 0, 0, 0, from.Zone)
		if cutOff != "" {
			o, err := time.Parse(clock, opens)
			if err != nil {
				return time.Time{}, err
			}
			c, err := time.Parse(clock, cutOff)
			if err != nil {
				return time.Time{}, err
			}
			end = time.Date(start.Year(), start.Month(), start.Day(), c.Hour(), c.Minute(), 0, 0, from.Zone)
			start = time.Date(start.Year(), start.Month(), start.Day(), o.Hour(), o.Minute(), 0, 0, from.Zone)
		}
		if !now.Before(end) || !from.open(start) || !to.open(start) {
			continue
		}
		if now.After(start) {
			return now, nil
		}
		return start, nil
	}
	return time.Time{}, fmt.Errorf("the banks of the two countries have no common working day in the next %d days", maxWait)
}

// next is nextSettlement for an instruction between two ends: now itself when
// the bank takes it, so the caller compares with the now it passed. TEST money moves
// at any time, unless a TEST bank account with hours is entered for its source.
func (e *Engine) next(tx *gorm.DB, now time.Time, env string, countries map[string]Country, from, to end) (time.Time, error) {
	var a BankAccount
	if err := tx.Limit(1).Find(&a, "environment = ? AND country = ? AND currency = ?", env, from.country, from.currency).Error; err != nil {
		return time.Time{}, err
	}
	if env == Test && a.CutOff == "" {
		return now, nil
	}
	at, err := nextSettlement(now, countries[from.country], countries[to.country], a.OpensAt, a.CutOff)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s to %s: %w", from.country, to.country, err)
	}
	return at.UTC(), nil
}

// validHours checks a bank's opening time and cut-off: both, or neither.
func validHours(opens, cutOff string) bool {
	if opens == "" && cutOff == "" {
		return true
	}
	o, err := time.Parse(clock, opens)
	c, err2 := time.Parse(clock, cutOff)
	return err == nil && err2 == nil && o.Before(c)
}

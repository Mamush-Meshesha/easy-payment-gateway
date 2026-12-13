package engine

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"payment-gateway/go-iso20022"
)

func calendar(t *testing.T, zone string, days []time.Weekday, holidays ...string) Country {
	z, err := time.LoadLocation(zone)
	require.NoError(t, err)
	c := Country{Zone: z, Days: map[time.Weekday]bool{}, Holidays: map[string]bool{}}
	for _, d := range days {
		c.Days[d] = true
	}
	for _, h := range holidays {
		c.Holidays[h] = true
	}
	return c
}

var (
	monFri = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
	sunThu = []time.Weekday{time.Sunday, time.Monday, time.Tuesday, time.Wednesday, time.Thursday}
)

func TestNextSettlement(t *testing.T) {
	ke := calendar(t, "Africa/Nairobi", monFri, "2026-12-25")
	et := calendar(t, "Africa/Addis_Ababa", monFri, "2026-12-14")
	eg := calendar(t, "Africa/Cairo", sunThu)
	gh := calendar(t, "Africa/Accra", monFri)
	// Nairobi is 3 hours ahead of UTC. 10 December 2026 is a Thursday.
	for name, c := range map[string]struct {
		now      string
		from, to Country
		want     string // "" = now
	}{
		"open":                               {"2026-12-10T09:00:00Z", ke, gh, ""},
		"before it opens":                    {"2026-12-10T04:00:00Z", ke, gh, "2026-12-10T05:00:00Z"},
		"the last minute":                    {"2026-12-10T11:59:59Z", ke, gh, ""},
		"at the cut-off":                     {"2026-12-10T12:00:00Z", ke, gh, "2026-12-11T05:00:00Z"},
		"Friday evening":                     {"2026-12-11T16:00:00Z", ke, gh, "2026-12-14T05:00:00Z"},
		"a holiday where the money goes":     {"2026-12-11T16:00:00Z", ke, et, "2026-12-15T05:00:00Z"},
		"a holiday where it comes from":      {"2026-12-25T09:00:00Z", ke, gh, "2026-12-28T05:00:00Z"},
		"Friday, to where Friday is weekend": {"2026-12-11T09:00:00Z", ke, eg, "2026-12-14T05:00:00Z"},
		"Sunday, from where banks work":      {"2026-12-13T09:00:00Z", eg, ke, "2026-12-14T06:00:00Z"},
		"after midnight there, not in UTC":   {"2026-12-13T21:30:00Z", ke, gh, "2026-12-14T05:00:00Z"},
	} {
		now, err := time.Parse(time.RFC3339, c.now)
		require.NoError(t, err)
		got, err := nextSettlement(now, c.from, c.to, "08:00", "15:00")
		require.NoError(t, err, name)
		want := now
		if c.want != "" {
			want, _ = time.Parse(time.RFC3339, c.want)
		}
		require.True(t, want.Equal(got), "%s: want %s, got %s", name, want, got.UTC())
	}
	at := time.Date(2026, 12, 12, 21, 30, 0, 0, time.UTC) // Saturday; Sunday in Nairobi
	got, err := nextSettlement(at, ke, gh, "", "")
	require.NoError(t, err)
	require.Equal(t, "2026-12-13T21:00", got.UTC().Format("2006-01-02T15:04"), "from midnight on Monday in Nairobi, although it is still Sunday in Accra")
	_, err = nextSettlement(at, ke, Country{}, "", "")
	require.ErrorContains(t, err, "not known")
	_, err = nextSettlement(at, ke, calendar(t, "Africa/Cairo", []time.Weekday{time.Saturday}), "", "")
	require.ErrorContains(t, err, "no common working day")
}

func TestBank_WaitsForTheCutOff(t *testing.T) {
	w, b := newBankWorld(t)
	w.countries["KE"] = calendar(t, "Africa/Nairobi", monFri)
	// The world's clock is on a Saturday, 15:00 in Nairobi.
	w.e.RunBanks(ctx)
	i := w.only()
	monday := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	require.Equal(t, []string{StatusOpen, ""}, []string{i.Status, i.SendProblem}, "waiting is not a problem")
	require.True(t, monday.Equal(*i.SettleAt), i.SettleAt)
	require.Empty(t, b.sent)

	w.at = monday.Add(time.Minute)
	w.e.RunBanks(ctx)
	i = w.only()
	require.Equal(t, StatusSent, i.Status)
	require.Nil(t, i.SettleAt)
	require.Contains(t, b.sent[i.MessageID+".xml"], "<IntrBkSttlmDt>2026-12-14<")

	// A bank that is closed is not late.
	w.countries["KE"] = calendar(t, "Africa/Nairobi", monFri, "2026-12-15")
	w.at = w.at.Add(25 * time.Hour)
	w.e.RunBanks(ctx)
	require.Empty(t, w.e.late)
	w.at = w.at.Add(24 * time.Hour)
	w.e.RunBanks(ctx)
	require.Len(t, w.e.late, 1)
}

// The clock moves on while the engine works.
func TestBank_OpenIsOpenWithAMovingClock(t *testing.T) {
	w, b := newBankWorld(t)
	w.e.SetClock(func() time.Time { w.at = w.at.Add(time.Microsecond); return w.at })
	w.e.RunBanks(ctx)
	require.Equal(t, StatusSent, w.only().Status)
	require.Len(t, b.sent, 1)
	w.pay("there", 1, 1) // no pool: it waits
	w.e.RunCover(ctx)
	require.Empty(t, w.expected, "the banks are open")
}

func TestBank_UnknownCalendarSendsNothing(t *testing.T) {
	w, b := newBankWorld(t)
	delete(w.countries, "ET")
	w.e.RunBanks(ctx)
	require.Equal(t, StatusOpen, w.only().Status)
	require.Contains(t, w.only().SendProblem, "calendar")
	require.Empty(t, b.sent)
}

// A payment that waits for money is told when money can next come.
func TestCover_WaitingPaymentShowsTheNextSettlement(t *testing.T) {
	w := newWorld(t)
	w.countries["KE"] = calendar(t, "Africa/Nairobi", monFri)
	_, err := w.e.SaveAccount(ctx, BankAccount{Environment: Live, Country: "KE", Currency: "KES", Name: "EasyPay", BIC: "KCBLKENX", Account: "1", OpensAt: "08:00", CutOff: "15:00"})
	require.NoError(t, err)
	w.pool("ET", "ETB", "telebirr", 100)
	covered, waits := w.pay("there", 1, 100), w.pay("there", 1, 500)
	w.e.RunCover(ctx)
	w.e.RunCover(ctx)
	monday := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	require.Equal(t, map[uuid.UUID][]time.Time{waits: {monday}}, w.expected, "told once")
	require.Contains(t, w.told, covered)

	w.at = monday.Add(time.Hour) // open: money may come any time now
	w.e.RunCover(ctx)
	require.Len(t, w.expected[waits], 1)
	w.at = monday.Add(7 * time.Hour) // and missed again
	w.e.RunCover(ctx)
	require.Equal(t, monday.Add(24*time.Hour), w.expected[waits][1])
}

func TestTest_HasHoursOnlyWhenEntered(t *testing.T) {
	w := newWorld(t)
	w.countries["KE"] = calendar(t, "Africa/Nairobi", monFri)
	b := &bank{sent: map[string]string{}}
	w.e.SetBank(Test, RoutePapss, Bank{Channel: b, Kind: iso20022.BankTransfer})
	w.pay("there", 100000, 120000)
	w.e.RunCover(ctx)
	require.NoError(t, w.db.Model(&Payment{}).Where("1 = 1").Update("environment", Test).Error)
	w.e.RunNetting(ctx)
	account := BankAccount{Environment: Test, Country: "KE", Currency: "KES", Name: "EasyPay", BIC: "KCBLKENX", Account: "1", OpensAt: "08:00", CutOff: "15:00"}
	_, err := w.e.SaveAccount(ctx, account)
	require.NoError(t, err)
	w.e.RunBanks(ctx)
	require.Empty(t, b.sent, "Saturday")
	account.OpensAt, account.CutOff = "", ""
	_, err = w.e.SaveAccount(ctx, account)
	require.NoError(t, err)
	w.e.RunBanks(ctx)
	require.Len(t, b.sent, 1, "simulated banks never close")
}

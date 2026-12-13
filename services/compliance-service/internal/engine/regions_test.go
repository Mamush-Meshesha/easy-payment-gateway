package engine

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"payment-gateway/go-pii"
)

// A country that keeps its data has it in its own database, and only there.
func TestDataStaysInTheCountry(t *testing.T) {
	w := newWorld(t)
	w.residency = "IN_COUNTRY"
	require.Equal(t, CodeResidency, w.check(payment(Live)).Code)

	path := filepath.Join(t.TempDir(), "et.db")
	regions, err := pii.OpenRegions(ctx, []string{"HOME=/", "PII_REGION_ET=" + path, "PII_REGION_KE="}, "sqlite3")
	require.NoError(t, err)
	w.e.box.UseRegions(regions)
	require.Equal(t, []string{"ET"}, w.e.box.Countries())

	r := payment(Live)
	require.Equal(t, Allow, w.check(r).Action)
	var record TravelRecord
	require.NoError(t, w.db.First(&record, "payment_id = ?", r.PaymentID).Error)
	require.True(t, pii.Reference(record.Sealed), record.Sealed)
	var transfer Transfer
	require.NoError(t, w.e.open(ctx, record.Sealed, &transfer))
	require.Equal(t, "Abebe Kebede", transfer.Originator.Name)

	et, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	rows := func() (n int) {
		require.NoError(t, et.QueryRow("SELECT count(*) FROM pii_values").Scan(&n))
		return n
	}
	var sealed string
	require.NoError(t, et.QueryRow("SELECT sealed FROM pii_values").Scan(&sealed))
	require.True(t, pii.Sealed(sealed), "there it is encrypted as well")

	// An open case needs it for longer than the retention.
	k := Case{ID: r.PaymentID, Environment: Live, Country: "ET", Status: StatusOpen, Sealed: record.Sealed, CreatedAt: w.at}
	require.NoError(t, w.db.Create(&k).Error)
	w.at = time.Now().AddDate(6, 0, 0)
	w.e.Forget(ctx)
	require.Equal(t, 1, rows())
	require.NoError(t, w.db.Model(&k).Update("closed_at", time.Now()).Error)
	w.e.Forget(ctx)
	require.Zero(t, rows())

	// Its database cannot be reached: the payment waits, it is not stored here.
	w2 := newWorld(t)
	w2.residency = "IN_COUNTRY"
	w2.e.box.UseRegions(regions)
	regions["ET"].Close()
	_, err = w2.e.CheckPayment(ctx, payment(Live))
	require.Error(t, err)
	var n int64
	require.NoError(t, w2.db.Model(&TravelRecord{}).Count(&n).Error)
	require.Zero(t, n)

	_, err = pii.OpenRegions(ctx, []string{"PII_REGION_kenya=x"}, "sqlite3")
	require.Error(t, err)
}

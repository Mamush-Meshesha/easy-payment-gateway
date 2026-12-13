package statement

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheStandardCSV(t *testing.T) {
	st, err := Parse([]byte("\xef\xbb\xbfReference,Provider Transaction ID,Amount,Direction,Fee,Status,Date\n"+
		"p1,mp-1,\"1250.50\",IN,12.50,SUCCESS,2026-12-01T10:00:00Z\n"+
		"p2,mp-2,300,OUT,,completed,2026-12-02 09:00:00\n"+
		"p3,mp-3,1,IN,,FAILED,2026-12-03\n"), "KES", Standard)
	require.NoError(t, err)
	require.Len(t, st.Lines, 2)
	assert.Equal(t, []string{"p1", "mp-1"}, st.Lines[0].References)
	assert.Equal(t, int64(125050), st.Lines[0].Amount)
	assert.Equal(t, int64(1250), st.Lines[0].Fee)
	assert.True(t, st.Lines[0].HasFee)
	assert.True(t, st.Lines[1].Out)
	assert.False(t, st.Lines[1].HasFee)
	assert.Equal(t, "2026-12-01", st.From.Format(time.DateOnly))
	assert.Equal(t, "2026-12-03", st.To.Format(time.DateOnly))
}

func TestAPartnersOwnCSV(t *testing.T) {
	f, err := ParseFormat(`{"columns":{"references":["Receipt No."],"in":"Paid In","out":"Withdrawn","date":"Completion Time","balance":"Balance"},
		"skipRows":2,"delimiter":";","decimal":",","thousands":".","dateLayout":"DD/MM/YYYY HH:mm","timeZone":"Africa/Nairobi"}`)
	require.NoError(t, err)
	st, err := Parse([]byte("Organisation;EasyPay\nShort code;1\nReceipt No.;Completion Time;Paid In;Withdrawn;Balance\n"+
		"AB1;01/12/2026 01:30;1.500,25;;11.500,25\nAB2;01/12/2026 12:00;;-500,00;11.000,25\n"), "KES", f)
	require.NoError(t, err)
	require.Len(t, st.Lines, 2)
	assert.Equal(t, int64(150025), st.Lines[0].Amount)
	assert.Equal(t, "2026-11-30T22:30:00Z", st.Lines[0].At.UTC().Format(time.RFC3339))
	assert.True(t, st.Lines[1].Out)
	assert.Equal(t, int64(50000), st.Lines[1].Amount)
	assert.Equal(t, int64(1000000), *st.Opening)
	assert.Equal(t, int64(1100025), *st.Closing)
	assert.Equal(t, "2026-11-30T21:00:00Z", st.From.UTC().Format(time.RFC3339), "a day begins in Nairobi")
}

func TestWhatIsUnclearIsRefused(t *testing.T) {
	for name, file := range map[string]string{
		"empty":             "",
		"no reference":      "amount,date\n1,2026-12-01\n",
		"other currency":    "reference,amount,currency,date\np,1,USD,2026-12-01\n",
		"thousands":         "reference,amount,date\np,\"1,250.00\",2026-12-01\n",
		"too many decimals": "reference,amount,date\np,1.234,2026-12-01\n",
		"date":              "reference,amount,date\np,1,01/12/2026\n",
		"no balance":        ":20:X\n:61:2612011201C1,NTRFp\n",
		"not a statement":   "<html></html>",
	} {
		_, err := Parse([]byte(file), "KES", Standard)
		assert.ErrorIs(t, err, ErrInvalid, name)
	}
	for _, f := range []string{`{`, `{"columns":{"amount":"a","date":"d"}}`, `{"columns":{"references":["r"],"date":"d"}}`, `{"columns":{"references":["r"],"amount":"a","date":"d"},"x":1}`,
		`{"columns":{"references":["r"],"amount":"a","date":"d"},"timeZone":"Mars"}`, `{"columns":{"references":["r"],"amount":"a","date":"d","status":"s"}}`} {
		_, err := ParseFormat(f)
		assert.Error(t, err, f)
	}
}

func TestMT940(t *testing.T) {
	st, err := Parse([]byte("{1:F01BANKKENAXXXX}{2:I940}{4:\r\n:20:STMT1\r\n:25:123\r\n:28C:1/1\r\n:60F:C261130KES1000,00\r\n"+
		":61:2612011201C250,5NTRFpay-12345678//BANKREF1\r\n:86:from a traveller\r\n:61:2612011201D100,NTRFNONREF//BANKREF2\r\n:86:/ROC/0190aaaa-bbbb-7ccc-8ddd-eeee\r\nffff0000 rent\r\n"+
		":62F:C261201KES1150,50\r\n-}"), "KES", Standard)
	require.NoError(t, err)
	require.Len(t, st.Lines, 2)
	assert.Equal(t, int64(100000), *st.Opening)
	assert.Equal(t, int64(115050), *st.Closing)
	assert.Equal(t, int64(25050), st.Lines[0].Amount)
	assert.Contains(t, st.Lines[0].References, "pay-12345678")
	assert.Contains(t, st.Lines[0].References, "BANKREF1")
	assert.True(t, st.Lines[1].Out)
	assert.Contains(t, st.Lines[1].References, "0190aaaa-bbbb-7ccc-8ddd-eeeeffff0000", "a reference that was cut at the end of the line")
	assert.Equal(t, "2026-12-01", st.From.Format(time.DateOnly))
	assert.Equal(t, "2026-12-02", st.To.Format(time.DateOnly))
}

// The samples are made up, see their README. Real files replace them.
func TestTheSamples(t *testing.T) {
	const dir = "testdata/samples/"
	raw, err := os.ReadFile(dir + "formats.json")
	require.NoError(t, err)
	var accounts map[string]struct {
		Currency string          `json:"currency"`
		Format   json.RawMessage `json:"format"`
	}
	require.NoError(t, json.Unmarshal(raw, &accounts))

	for file, want := range map[string]struct {
		lines, out int
		balances   bool
		reference  string // of the first line
	}{
		"telebirr_et.csv":                    {3, 1, true, "0190b001-1111-7aaa-8bbb-000000000001"},
		"cbebirr_et.csv":                     {2, 1, false, "0190b002-1111-7aaa-8bbb-000000000001"},
		"mpesa_ke.csv":                       {3, 2, true, "0190b003-1111-7aaa-8bbb-000000000001"},
		"mtn_momo_gh.csv":                    {2, 1, true, "0190b004-1111-7aaa-8bbb-000000000001"},
		"orange_money_sn.csv":                {2, 1, true, "0190b005-1111-7aaa-8bbb-000000000001"},
		"bank_transfer_ng.csv":               {3, 2, true, "0190b006-1111-7aaa-8bbb-000000000001"},
		"bank_of_abyssinia_et.mt940":         {3, 1, true, "0190b007-1111-7aaa-8bbb-000000000001"},
		"correspondent_bank_usd.camt053.xml": {3, 2, true, "0190b00811117aaa8bbb000000000001"},
		"papss_member_bank_kes.camt054.xml":  {1, 0, false, "0190b00911117aaa8bbb000000000001"},
	} {
		t.Run(file, func(t *testing.T) {
			account, ok := accounts[file]
			require.True(t, ok)
			f, err := ParseFormat(string(account.Format))
			require.NoError(t, err)
			data, err := os.ReadFile(dir + file)
			require.NoError(t, err)
			st, err := Parse(data, account.Currency, f)
			require.NoError(t, err)
			require.Len(t, st.Lines, want.lines)
			assert.Contains(t, st.Lines[0].References, want.reference)
			out, net := 0, int64(0)
			for _, l := range st.Lines {
				if l.Out {
					out++
				}
				net += l.net(f.FeesBilled)
			}
			assert.Equal(t, want.out, out, "lines that went out")
			if want.balances {
				assert.Equal(t, *st.Closing, *st.Opening+net, "the closing balance is the opening one and the lines")
			}
		})
		delete(accounts, file)
	}
	assert.Empty(t, accounts, "every sample is read here")
}

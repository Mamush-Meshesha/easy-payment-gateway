package channel

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"payment-gateway/go-iso20022"
	"payment-gateway/liquidity-service/internal/engine"
)

// always is a network whose banks work every day.
type always struct{ nothing }

func (always) Countries(context.Context) (map[string]engine.Country, error) {
	c := engine.Country{Zone: time.UTC, Days: map[time.Weekday]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true}}
	return map[string]engine.Country{"CI": c, "SN": c}, nil
}

type nothing struct {
	engine.Payments
	engine.Network
	engine.Partners
	engine.Ledger
}

// A LIVE instruction goes through the shared folder: the file is there for the
// bank, and the bank's answer is worked in.
func TestDirectory_WithTheEngine(t *testing.T) {
	ctx, root := ctx, t.TempDir()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, engine.Migrate(db))
	n := nothing{}
	e := engine.New(db, engine.Config{AnswerWithin: time.Hour}, n, always{n}, n, n)
	e.SetClock(func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) })
	d, err := NewDirectory(root)
	require.NoError(t, err)
	d.now = func() time.Time { return time.Now().Add(time.Minute) }
	e.SetBank(engine.Live, engine.RoutePapss, engine.Bank{Channel: d, Kind: iso20022.CustomerTransfer, ClearingSystem: "PAPSS"})
	for _, c := range []string{"CI", "SN"} { // one currency, XOF: nothing is exchanged
		_, err := e.SaveAccount(ctx, engine.BankAccount{Environment: engine.Live, Country: c, Currency: "XOF", Name: "EasyPay " + c, BIC: "TEST" + c + "AB", Account: "1" + c, OpensAt: "08:00", CutOff: "15:00"})
		require.NoError(t, err)
	}
	i := engine.Instruction{ID: uuid.Must(uuid.NewV7()), Environment: engine.Live, FromCountry: "CI", FromCurrency: "XOF", FromAmount: 5100, ToCountry: "SN", ToCurrency: "XOF", ToAmount: 5000,
		Route: engine.RoutePapss, Status: engine.StatusOpen, Payments: 1}
	require.NoError(t, db.Create(&i).Error)

	e.RunBanks(ctx)
	files, err := os.ReadDir(filepath.Join(root, "outbox"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	sent, _ := os.ReadFile(filepath.Join(root, "outbox", files[0].Name()))
	require.Contains(t, string(sent), `<IntrBkSttlmAmt Ccy="XOF">5000</IntrBkSttlmAmt>`)

	answer := fmt.Sprintf(`<Document xmlns="urn:iso:std:iso:20022:tech:xsd:pacs.002.001.10"><FIToFIPmtStsRpt><OrgnlGrpInfAndSts><OrgnlMsgId>%s</OrgnlMsgId></OrgnlGrpInfAndSts><TxInfAndSts><TxSts>ACSC</TxSts></TxInfAndSts></FIToFIPmtStsRpt></Document>`,
		strings.TrimSuffix(files[0].Name(), ".xml"))
	require.NoError(t, os.WriteFile(filepath.Join(root, "inbox", "answer.xml"), []byte(answer), 0o600))
	e.RunBanks(ctx)
	require.NoError(t, db.Take(&i, "id = ?", i.ID).Error)
	require.Equal(t, []any{engine.StatusConfirmed, int64(5000), int64(5000)}, []any{i.Status, i.SoldAmount, i.BoughtAmount})
	require.FileExists(t, filepath.Join(root, "processed", "answer.xml"))
}

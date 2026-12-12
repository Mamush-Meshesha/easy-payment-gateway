package tests

import (
	"context"
	"strings"
	"testing"

	"payment-gateway/reconciliation-service/internal/service"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Decimal amounts follow the currency's ISO 4217 decimals, never a fixed ×100.
func TestCSVParser_AmountUsesCurrencyDecimals(t *testing.T) {
	csvData := `provider_transaction_id,amount,currency,status
t1,25.50,ETB,SUCCESS
t2,5000.0,XOF,SUCCESS
t3,"1,234",TND,SUCCESS
t4,0.1,ETB,SUCCESS
`
	records, err := service.NewCSVStatementSource().Parse(context.Background(), strings.NewReader(csvData))
	require.NoError(t, err)
	require.Len(t, records, 4)
	assert.Equal(t, int64(2550), records[0].Amount)
	assert.Equal(t, int64(5000), records[1].Amount)
	assert.Equal(t, int64(1234), records[2].Amount) // TND has 3 decimals
	assert.Equal(t, int64(10), records[3].Amount)
}

func TestCSVParser_RejectsAmbiguousOrOverPreciseAmounts(t *testing.T) {
	for _, amt := range []string{`"1,234.50"`, "25.505", "12.5"} {
		cur := "ETB"
		if amt == "12.5" {
			cur = "XOF" // XOF has no decimals
		}
		csvData := "provider_transaction_id,amount,currency,status\nt1," + amt + "," + cur + ",SUCCESS\n"
		_, err := service.NewCSVStatementSource().Parse(context.Background(), strings.NewReader(csvData))
		assert.Error(t, err, "amount %s %s must be rejected", amt, cur)
	}
}

func TestMT940Parser_RejectsUnparseableLine(t *testing.T) {
	mt940Data := `:20:STMTREF
:25:1000123456789/ETB
:60F:C261015ETB100000,00
:61:2610161016CR10000,00NTRFNONREF//TB-1
:61:garbage
:62F:C261016ETB110000,00
-`
	_, err := service.NewCSVStatementSource().Parse(context.Background(), strings.NewReader(mt940Data))
	assert.Error(t, err)
}

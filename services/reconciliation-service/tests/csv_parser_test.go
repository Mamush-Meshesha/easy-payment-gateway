package tests

import (
	"context"
	"payment-gateway/reconciliation-service/internal/domain"
	"payment-gateway/reconciliation-service/internal/service"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCSVParser_ValidFile(t *testing.T) {
	csvData := `provider_transaction_id,amount,currency,status
txn-001,1000,ETB,SUCCESS
txn-002,2500,USD,FAILED
txn-003,500,ETB,PENDING
`
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(csvData))

	assert.NoError(t, err)
	assert.Len(t, records, 3)

	assert.Equal(t, "txn-001", records[0].ProviderTransactionID)
	assert.Equal(t, int64(1000), records[0].Amount)
	assert.Equal(t, "ETB", records[0].Currency)
	assert.Equal(t, "SUCCESS", records[0].Status)

	assert.Equal(t, "txn-002", records[1].ProviderTransactionID)
	assert.Equal(t, int64(2500), records[1].Amount)
	assert.Equal(t, "USD", records[1].Currency)
	assert.Equal(t, "FAILED", records[1].Status)
}

func TestCSVParser_MissingRequiredColumn(t *testing.T) {
	csvData := `provider_transaction_id,currency,status
txn-001,ETB,SUCCESS
`
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(csvData))

	assert.ErrorIs(t, err, domain.ErrInvalidCSVFormat)
	assert.Nil(t, records)
	assert.Contains(t, err.Error(), "missing required column 'amount'")
}

func TestCSVParser_InvalidAmount(t *testing.T) {
	csvData := `provider_transaction_id,amount,currency,status
txn-001,invalid_amount,ETB,SUCCESS
`
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(csvData))

	assert.Error(t, err)
	assert.Nil(t, records)
	assert.Contains(t, err.Error(), "invalid amount format for tx txn-001")
}

func TestCSVParser_EmptyFile(t *testing.T) {
	csvData := ``
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(csvData))

	assert.ErrorIs(t, err, domain.ErrInvalidCSVFormat)
	assert.Nil(t, records)
}

func TestCSVParser_TelebirrClearingFormat(t *testing.T) {
	telebirrCSV := `TransactionID,MerchantCode,CustomerPhone,Amount,Fee,NetAmount,Timestamp,Status
TB-TX-1001,MERCH_01,251911223344,500.00,7.50,492.50,2026-10-15 14:00:00,SUCCESS
TB-TX-1002,MERCH_01,251922334455,1250.50,18.75,1231.75,2026-10-15 14:15:00,SUCCESS
`
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(telebirrCSV))

	assert.NoError(t, err)
	assert.Len(t, records, 2)

	assert.Equal(t, "TB-TX-1001", records[0].ProviderTransactionID)
	assert.Equal(t, int64(50000), records[0].Amount)
	assert.Equal(t, int64(750), records[0].Fee)
	assert.Equal(t, int64(49250), records[0].NetAmount)
	assert.Equal(t, "ETB", records[0].Currency)
	assert.Equal(t, "SUCCESS", records[0].Status)

	assert.Equal(t, "TB-TX-1002", records[1].ProviderTransactionID)
	assert.Equal(t, int64(125050), records[1].Amount)
	assert.Equal(t, int64(1875), records[1].Fee)
	assert.Equal(t, int64(123175), records[1].NetAmount)
}

func TestCSVParser_CbeSettlementFormat(t *testing.T) {
	cbeCSV := `orderId,cbeTransactionId,amount,fee,currency,status
ORD-991,CBE-TX-8801,3500.00,52.50,ETB,SUCCESS
ORD-992,CBE-TX-8802,750.25,11.25,ETB,SUCCESS
`
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(cbeCSV))

	assert.NoError(t, err)
	assert.Len(t, records, 2)

	assert.Equal(t, "CBE-TX-8801", records[0].ProviderTransactionID)
	assert.Equal(t, int64(350000), records[0].Amount)
	assert.Equal(t, int64(5250), records[0].Fee)
	assert.Equal(t, "ETB", records[0].Currency)
}

func TestMT940Parser_BankingStatement(t *testing.T) {
	mt940Data := `:20:STMTREF-20261016
:25:1000123456789/ETB
:28C:001/01
:60F:C261015ETB100000,00
:61:2610161016CR10000,00NTRFNONREF//TB-SETTLE-001
:86:Telebirr Daily Clearing Batch 001
:61:2610161016CR25000,50NTRFNONREF//CBE-SETTLE-002
:86:CBE Birr Batch Settlement
:62F:C261016ETB135000,50
-`
	parser := service.NewCSVStatementSource()
	records, err := parser.Parse(context.Background(), strings.NewReader(mt940Data))

	assert.NoError(t, err)
	assert.Len(t, records, 2)

	assert.Equal(t, "TB-SETTLE-001", records[0].ProviderTransactionID)
	assert.Equal(t, int64(1000000), records[0].Amount)
	assert.Equal(t, "ETB", records[0].Currency)
	assert.Equal(t, "SUCCESS", records[0].Status)

	assert.Equal(t, "CBE-SETTLE-002", records[1].ProviderTransactionID)
	assert.Equal(t, int64(2500050), records[1].Amount)
	assert.Equal(t, "ETB", records[1].Currency)
}

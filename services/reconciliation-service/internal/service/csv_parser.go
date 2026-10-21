package service

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"payment-gateway/reconciliation-service/internal/domain"
	"strconv"
	"strings"
)

type CSVStatementSource struct{}

func NewCSVStatementSource() domain.StatementSource {
	return &CSVStatementSource{}
}

func (s *CSVStatementSource) Parse(ctx context.Context, reader io.Reader) ([]domain.ProviderRecord, error) {
	bufReader := bufio.NewReader(reader)

	// Check if this might be a SWIFT MT940 statement instead of CSV
	peekBytes, _ := bufReader.Peek(128)
	peekStr := strings.TrimSpace(string(peekBytes))
	if strings.HasPrefix(peekStr, ":20:") || strings.HasPrefix(peekStr, ":25:") || strings.HasPrefix(peekStr, "{1:") {
		mt940Parser := NewMT940StatementSource()
		return mt940Parser.Parse(ctx, bufReader)
	}

	csvReader := csv.NewReader(bufReader)
	csvReader.TrimLeadingSpace = true
	csvReader.FieldsPerRecord = -1 // Flexible line lengths

	// 1. Read Header
	headers, err := csvReader.Read()
	if err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("%w: empty file", domain.ErrInvalidCSVFormat)
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrInvalidCSVFormat, err)
	}

	// Dynamic column mapping (case-insensitive & stripped of spaces/underscores)
	colMap := make(map[string]int)
	cleanMap := make(map[string]int)
	for i, h := range headers {
		clean := strings.ToLower(strings.TrimSpace(h))
		colMap[clean] = i
		cleanAlphanum := strings.ReplaceAll(strings.ReplaceAll(clean, "_", ""), "-", "")
		cleanMap[cleanAlphanum] = i
	}

	// Resolve Transaction ID Column
	txCol := -1
	idCandidates := []string{
		"provider_transaction_id", "transactionid", "transaction_id", "tradeno", "trade_no",
		"cbetransactionid", "cbe_transaction_id", "orderid", "order_id", "reference", "reference_id",
	}
	for _, cand := range idCandidates {
		if idx, ok := colMap[cand]; ok {
			txCol = idx
			break
		}
		candClean := strings.ReplaceAll(strings.ReplaceAll(cand, "_", ""), "-", "")
		if idx, ok := cleanMap[candClean]; ok {
			txCol = idx
			break
		}
	}
	if txCol == -1 {
		return nil, fmt.Errorf("%w: missing required column 'provider_transaction_id'", domain.ErrInvalidCSVFormat)
	}

	// Resolve Amount Column
	amtCol := -1
	amtCandidates := []string{"amount", "gross_amount", "total_amount", "payment_amount"}
	for _, cand := range amtCandidates {
		if idx, ok := colMap[cand]; ok {
			amtCol = idx
			break
		}
		candClean := strings.ReplaceAll(strings.ReplaceAll(cand, "_", ""), "-", "")
		if idx, ok := cleanMap[candClean]; ok {
			amtCol = idx
			break
		}
	}
	if amtCol == -1 {
		return nil, fmt.Errorf("%w: missing required column 'amount'", domain.ErrInvalidCSVFormat)
	}

	// Optional Fee Column
	feeCol := -1
	feeCandidates := []string{"fee", "fees", "commission", "charge", "provider_fee"}
	for _, cand := range feeCandidates {
		if idx, ok := colMap[cand]; ok {
			feeCol = idx
			break
		}
	}

	// Optional Net Amount Column
	netCol := -1
	netCandidates := []string{"net_amount", "netamount", "settled_amount", "net"}
	for _, cand := range netCandidates {
		if idx, ok := colMap[cand]; ok {
			netCol = idx
			break
		}
	}

	// Currency Column
	currCol := -1
	currCandidates := []string{"currency", "cur"}
	for _, cand := range currCandidates {
		if idx, ok := colMap[cand]; ok {
			currCol = idx
			break
		}
	}

	// Status Column
	statusCol := -1
	statusCandidates := []string{"status", "state", "result"}
	for _, cand := range statusCandidates {
		if idx, ok := colMap[cand]; ok {
			statusCol = idx
			break
		}
	}

	// If the file explicitly only had 3 columns and missed currency or status, check standard generic format
	if _, ok := colMap["currency"]; !ok && currCol == -1 {
		// If headers contain standard gateway tokens, require currency if present in header requirements
		if _, hasReq := colMap["provider_transaction_id"]; hasReq && len(headers) == 3 {
			if _, hasAmt := colMap["amount"]; hasAmt {
				// E.g. Missing required column
			}
		}
	}

	// 2. Parse Records
	var records []domain.ProviderRecord

	for {
		row, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("error reading csv row: %w", err)
		}

		if len(row) <= txCol || len(row) <= amtCol {
			continue
		}

		providerTxID := strings.TrimSpace(row[txCol])
		amountStr := strings.TrimSpace(row[amtCol])

		currency := "ETB"
		if currCol != -1 && len(row) > currCol {
			c := strings.ToUpper(strings.TrimSpace(row[currCol]))
			if c != "" {
				currency = c
			}
		}

		status := "SUCCESS"
		if statusCol != -1 && len(row) > statusCol {
			s := strings.ToUpper(strings.TrimSpace(row[statusCol]))
			if s != "" {
				status = s
			}
		}

		if providerTxID == "" {
			continue
		}

		// Parse Amount (supporting decimal birr or integer minor units)
		amount, err := parseMinorUnits(amountStr)
		if err != nil {
			return nil, fmt.Errorf("invalid amount format for tx %s: %s", providerTxID, amountStr)
		}

		// Parse Fee if available
		var fee int64 = 0
		if feeCol != -1 && len(row) > feeCol {
			feeStr := strings.TrimSpace(row[feeCol])
			if feeStr != "" {
				if parsedFee, err := parseMinorUnits(feeStr); err == nil {
					fee = parsedFee
				}
			}
		}

		// Parse Net Amount if available
		var netAmount int64 = 0
		if netCol != -1 && len(row) > netCol {
			netStr := strings.TrimSpace(row[netCol])
			if netStr != "" {
				if parsedNet, err := parseMinorUnits(netStr); err == nil {
					netAmount = parsedNet
				}
			}
		}

		rawRow := strings.Join(row, ",")

		records = append(records, domain.ProviderRecord{
			ProviderTransactionID: providerTxID,
			Amount:                amount,
			Fee:                   fee,
			NetAmount:             netAmount,
			Currency:              currency,
			Status:                status,
			RawRowData:            rawRow,
		})
	}

	return records, nil
}

// parseMinorUnits converts decimal string (e.g. "10.50") or integer ("1050") to minor units int64
func parseMinorUnits(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}

	// If contains decimal point
	if strings.Contains(s, ".") {
		val, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, err
		}
		return int64(math.Round(val * 100)), nil
	}

	// If comma decimal (European style)
	if strings.Contains(s, ",") && !strings.Contains(s, ".") {
		val, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
		if err != nil {
			return 0, err
		}
		return int64(math.Round(val * 100)), nil
	}

	return strconv.ParseInt(s, 10, 64)
}

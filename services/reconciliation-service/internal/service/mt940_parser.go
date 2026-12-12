package service

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"payment-gateway/reconciliation-service/internal/domain"
	"regexp"
	"strings"
)

type MT940StatementSource struct{}

func NewMT940StatementSource() domain.StatementSource {
	return &MT940StatementSource{}
}

// Regex to extract :61: statement line components
// Format: :61:YYMMDD[MMDD]D/C[type]Amount[//Reference]
var line61Regex = regexp.MustCompile(`^:61:(\d{6})(\d{4})?([CD]|RC|RD)([A-Z])?([0-9]+(?:[.,][0-9]*)?)(.+)?$`)

func (m *MT940StatementSource) Parse(ctx context.Context, reader io.Reader) ([]domain.ProviderRecord, error) {
	scanner := bufio.NewScanner(reader)
	var records []domain.ProviderRecord
	var currentCurrency = "ETB"

	var currentTxID string
	var currentAmount int64
	var currentStatus = "SUCCESS"
	var currentRaw string
	inRecord := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Account identification or Opening balance line often has currency, e.g. :60F:C261015ETB100000,00
		if strings.HasPrefix(line, ":60F:") || strings.HasPrefix(line, ":60M:") {
			tagContent := line[5:]
			if len(tagContent) >= 10 {
				curr := tagContent[7:10]
				if len(curr) == 3 && curr == strings.ToUpper(curr) {
					currentCurrency = curr
				}
			}
		} else if strings.HasPrefix(line, ":25:") {
			// Account tag may end with /ETB
			parts := strings.Split(line[4:], "/")
			if len(parts) > 1 && len(parts[1]) == 3 {
				currentCurrency = strings.ToUpper(parts[1])
			}
		}

		if strings.HasPrefix(line, ":61:") {
			// If previous record pending push
			if inRecord && currentTxID != "" {
				records = append(records, domain.ProviderRecord{
					ProviderTransactionID: currentTxID,
					Amount:                currentAmount,
					Currency:              currentCurrency,
					Status:                currentStatus,
					RawRowData:            currentRaw,
				})
			}

			inRecord = true
			currentRaw = line
			matches := line61Regex.FindStringSubmatch(line)
			if len(matches) > 5 {
				amt, err := parseDecimalAmount(matches[5], currentCurrency)
				if err != nil {
					// A wrong amount would reconcile as a false match or mismatch: reject the file.
					return nil, fmt.Errorf("mt940 line %q: %w", line, err)
				}
				currentAmount = amt

				// Check for reference in trailing string, e.g. //TX-12345
				trailing := ""
				if len(matches) > 6 {
					trailing = matches[6]
				}
				if strings.Contains(trailing, "//") {
					parts := strings.Split(trailing, "//")
					if len(parts) > 1 {
						currentTxID = strings.TrimSpace(parts[1])
					}
				} else {
					currentTxID = strings.TrimSpace(trailing)
				}
			} else {
				return nil, fmt.Errorf("mt940: unparseable statement line %q", line)
			}
		} else if strings.HasPrefix(line, ":86:") && inRecord {
			currentRaw += " " + line
			info := strings.TrimPrefix(line, ":86:")
			// If tx ID was missing or generic, extract from :86: info
			if currentTxID == "" || strings.HasPrefix(currentTxID, "NONREF") {
				currentTxID = strings.TrimSpace(info)
			}
		} else if strings.HasPrefix(line, ":62F:") || strings.HasPrefix(line, ":62M:") {
			// Statement end tag
			if inRecord && currentTxID != "" {
				records = append(records, domain.ProviderRecord{
					ProviderTransactionID: currentTxID,
					Amount:                currentAmount,
					Currency:              currentCurrency,
					Status:                currentStatus,
					RawRowData:            currentRaw,
				})
				inRecord = false
				currentTxID = ""
			}
		}
	}

	if inRecord && currentTxID != "" {
		records = append(records, domain.ProviderRecord{
			ProviderTransactionID: currentTxID,
			Amount:                currentAmount,
			Currency:              currentCurrency,
			Status:                currentStatus,
			RawRowData:            currentRaw,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading MT940 statement: %w", err)
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("%w: no valid statement lines found in MT940 file", domain.ErrInvalidCSVFormat)
	}

	return records, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

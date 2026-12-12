package domain

import money "payment-gateway/go-money"

// ParseMajorAmount converts a provider amount in major units ("25.00", 25,
// json.Number) into minor units using the currency's ISO 4217 exponent
// (shared table in packages/go-money). Extra decimals or an unknown currency
// are errors, never a silent rounding.
func ParseMajorAmount(v interface{}, currency string) (int64, error) {
	n, err := money.ParseMajor(v, currency)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	return n, nil
}

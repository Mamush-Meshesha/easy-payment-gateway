package service

import (
	"fmt"
	"strings"

	money "payment-gateway/go-money"
)

// EMVCo QR Code Merchant-Presented Mode Tag IDs
const (
	TagPayloadFormatIndicator      = "00"
	TagPointOfInitiationMethod     = "01"
	TagMerchantAccountInfoTelebirr = "26"
	TagMerchantAccountInfoCBE      = "27"
	TagMerchantCategoryCode        = "52"
	TagTransactionCurrency         = "53"
	TagTransactionAmount           = "54"
	TagCountryCode                 = "58"
	TagMerchantName                = "59"
	TagMerchantCity                = "60"
	TagCRC                         = "63"
)

// FormatTLV formats a single Tag-Length-Value field per EMVCo standard
func FormatTLV(tag, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, len(value), value)
}

// CalculateCRC16 computes the CRC-16 CCITT (polynomial 0x1021, init 0xFFFF)
func CalculateCRC16(data string) string {
	crc := uint16(0xFFFF)
	for i := 0; i < len(data); i++ {
		crc ^= uint16(data[i]) << 8
		for j := 0; j < 8; j++ {
			if (crc & 0x8000) != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc = crc << 1
			}
		}
	}
	return fmt.Sprintf("%04X", crc)
}

// GenerateDynamicEMVCoPayload builds a standard EMVCo payload string
func GenerateDynamicEMVCoPayload(merchantName, merchantCity, merchantAccount string, amountMinor int64, currency string) string {
	var sb strings.Builder

	// Payload Format Indicator ("01")
	sb.WriteString(FormatTLV(TagPayloadFormatIndicator, "01"))

	// Point of Initiation: "12" = Dynamic QR (Amount Included) or "11" = Static
	if amountMinor > 0 {
		sb.WriteString(FormatTLV(TagPointOfInitiationMethod, "12"))
	} else {
		sb.WriteString(FormatTLV(TagPointOfInitiationMethod, "11"))
	}

	// Merchant Account Info (Telebirr / CBE Switch Sub-Tag)
	subTagGUI := FormatTLV("00", "ET.PAYMENTGATEWAY")
	subTagAcct := FormatTLV("01", merchantAccount)
	sb.WriteString(FormatTLV(TagMerchantAccountInfoTelebirr, subTagGUI+subTagAcct))

	// Merchant Category Code: "5999" (General Merchandise)
	sb.WriteString(FormatTLV(TagMerchantCategoryCode, "5999"))

	// Currency: ISO 4217 numeric code. An unknown currency gets no QR rather
	// than one labelled with the wrong currency.
	currCode, err := money.NumericCode(currency)
	if err != nil {
		return ""
	}
	sb.WriteString(FormatTLV(TagTransactionCurrency, currCode))

	// Transaction Amount
	if amountMinor > 0 {
		// Currency is validated at the API edge. If it still cannot be formatted,
		// produce no QR rather than one with a wrong amount.
		amountMajor, err := money.FormatMajor(amountMinor, currency)
		if err != nil {
			return ""
		}
		sb.WriteString(FormatTLV(TagTransactionAmount, amountMajor))
	}

	// Country Code
	sb.WriteString(FormatTLV(TagCountryCode, "ET"))

	// Merchant Name
	if merchantName == "" {
		merchantName = "Merchant Gateway"
	}
	if len(merchantName) > 25 {
		merchantName = merchantName[:25]
	}
	sb.WriteString(FormatTLV(TagMerchantName, merchantName))

	// Merchant City
	if merchantCity == "" {
		merchantCity = "Addis Ababa"
	}
	sb.WriteString(FormatTLV(TagMerchantCity, merchantCity))

	// Append CRC tag ID and length ("6304") before computing checksum
	rawWithoutCRC := sb.String() + TagCRC + "04"
	crc := CalculateCRC16(rawWithoutCRC)

	return rawWithoutCRC + crc
}

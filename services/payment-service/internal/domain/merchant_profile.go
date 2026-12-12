package domain

import "strings"

// PublicName is the name to show customers: the display name the merchant
// chose, or the legal name when none is set.
func (p MerchantProfile) PublicName() string {
	if name := strings.TrimSpace(p.DisplayName); name != "" {
		return name
	}
	return p.LegalName
}

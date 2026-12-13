package engine

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/compliance-service/internal/lists"
)

// The four public lists every country's partners ask for, and rules to start
// with. Seeded once; admins change them from then on.
func seed(db *gorm.DB) error {
	now := time.Now()
	all := []List{
		{Code: "UN", Name: "United Nations Security Council consolidated list", Format: lists.FormatUN, URL: "https://scsanctions.un.org/resources/xml/en/consolidated.xml"},
		{Code: "OFAC", Name: "US Treasury OFAC specially designated nationals", Format: lists.FormatOFAC, URL: "https://sanctionslistservice.ofac.treas.gov/api/PublicationPreview/exports/SDN.XML"},
		{Code: "EU", Name: "European Union consolidated financial sanctions", Format: lists.FormatEU, URL: "https://webgate.ec.europa.eu/fsd/fsf/public/files/xmlFullSanctionsList_1_1/content?token=dG9rZW4tMjAxNw"},
		{Code: "UK", Name: "United Kingdom sanctions list", Format: lists.FormatUK, URL: "https://sanctionslist.fcdo.gov.uk/docs/UK-Sanctions-List.xml"},
	}
	for i := range all {
		l := &all[i]
		l.Kind, l.Countries, l.MaxAgeHours, l.Threshold, l.Enabled, l.UpdatedAt = KindSanctions, []string{}, 72, 85, true, now
	}
	rules := []Rule{
		{Kind: RuleVelocity, Name: "Many payments by one payer", Count: 10, WindowMinutes: 60, Score: 60},
		{Kind: RuleStructuring, Name: "Several payments just below the limit for payer details", Count: 3, WindowMinutes: 24 * 60, WithinPercent: 10, Score: 100},
		{Kind: RuleCorridor, Name: "A country this merchant never had payers from", Count: 50, Score: 40},
		{Kind: RuleInOut, Name: "The payer was paid by a merchant shortly before", WindowMinutes: 24 * 60, Score: 100},
		{Kind: RuleRound, Name: "Several round amounts by one payer", Count: 3, WindowMinutes: 24 * 60, RoundTo: 1000, Score: 30},
	}
	for i := range rules {
		rules[i].Enabled, rules[i].UpdatedAt = true, now
	}
	once := clause.OnConflict{DoNothing: true}
	if err := db.Clauses(once).Create(&all).Error; err != nil {
		return err
	}
	return db.Clauses(once).Create(&rules).Error
}

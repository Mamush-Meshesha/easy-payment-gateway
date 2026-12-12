// Package schemes holds the starting catalog of African payment schemes: the
// wallets and bank transfers of each country. routing-service seeds its
// database from it and is the source afterwards; provider-service's sandbox
// uses it to play every scheme.
package schemes

import (
	_ "embed"
	"encoding/json"
)

//go:embed schemes.json
var JSON []byte

const (
	TypeMobileMoney = "MOBILE_MONEY"
	TypeBank        = "BANK"
)

type Scheme struct {
	Code         string   `json:"code"` // ends with the country, e.g. mtn_momo_gh
	Country      string   `json:"country"`
	Type         string   `json:"type"`
	Name         string   `json:"name"`
	Currencies   []string `json:"currencies"`
	Capabilities []string `json:"capabilities"`
}

// All returns the catalog. The file is part of the program, so a broken one is
// a build defect and panics.
func All() []Scheme {
	var out []Scheme
	if err := json.Unmarshal(JSON, &out); err != nil {
		panic("schemes.json: " + err.Error())
	}
	return out
}

package conformance

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

// The cases of one scheme on one rail: what the partner answers in each
// situation. See README.md for the format and how to record them.
type caseFile struct {
	Provider string              `json:"provider"`
	Scheme   string              `json:"scheme"`
	Country  string              `json:"country"`
	Currency string              `json:"currency"`
	Config   map[string]string   `json:"config"` // adapter configuration, by environment variable name
	Common   []exchange          `json:"common"` // answers every case needs, e.g. the access token
	Cases    map[string]testCase `json:"cases"`
}

type testCase struct {
	RecordedAt string     `json:"recordedAt"` // date it was captured from the partner; "" = written from documentation
	Ref        string     `json:"ref"`        // our reference used when it was recorded
	Amount     int64      `json:"amount"`     // minor units
	Msisdn     string     `json:"msisdn"`
	Name       string     `json:"name"`
	HTTP       []exchange `json:"http"`
	Callback   *callback  `json:"callback"` // payment notification that settles the case
	Result     rawBody    `json:"result"`   // asynchronous payout or refund result that settles it
}

type exchange struct {
	Path   string   `json:"path"`
	Status int      `json:"status"`
	Body   rawBody  `json:"body"`
	Money  bool     `json:"money"`  // this request moves the money
	Expect []string `json:"expect"` // text the request must contain
}

type callback struct {
	// How the kit authenticates it when it is not a recording: RSA_BODY,
	// HMAC_HEADER or REQUEST_URL (the URL the adapter gave the partner).
	Sign       string            `json:"sign"`
	Header     string            `json:"header"`    // HMAC_HEADER
	SecretKey  string            `json:"secretKey"` // HMAC_HEADER: name in config
	URLField   string            `json:"urlField"`  // REQUEST_URL: field of the money request
	Headers    map[string]string `json:"headers"`
	Body       rawBody           `json:"body"`
	PaidAmount string            `json:"paidAmount"` // as written in the body
}

// rawBody keeps a body byte for byte. A JSON string is taken as the exact text,
// which a recorded signature over the raw body needs.
type rawBody string

func (b *rawBody) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		*b = rawBody(s)
		return nil
	}
	*b = rawBody(raw)
	return nil
}

//go:embed cases/*.json
var caseFS embed.FS

func loadCases() ([]caseFile, error) {
	entries, err := caseFS.ReadDir("cases")
	if err != nil {
		return nil, err
	}
	var out []caseFile
	for _, e := range entries {
		raw, err := caseFS.ReadFile("cases/" + e.Name())
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		var f caseFile
		if err := dec.Decode(&f); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		for name := range f.Cases {
			if !knownCase(name) {
				return nil, fmt.Errorf("%s: no check uses the case %q", e.Name(), name)
			}
		}
		out = append(out, f)
	}
	return out, nil
}

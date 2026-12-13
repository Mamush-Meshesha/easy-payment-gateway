package iso20022

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"payment-gateway/go-money"
)

// Kinds of answers, without the version: banks move on at their own pace, and
// the fields read here are the same in all of them.
const (
	StatusReport = "pacs.002"
	Notification = "camt.054"
	Statement    = "camt.053"
)

var namespaceRe = regexp.MustCompile(`((?:pacs|camt)\.\d{3})\.\d{3}\.\d{2}$`)

// Kind returns the message type of a document, e.g. pacs.002.
func Kind(data []byte) (string, error) {
	dec := decoder(data)
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", fmt.Errorf("%w: not an XML document", ErrInvalid)
		}
		if el, ok := tok.(xml.StartElement); ok {
			m := namespaceRe.FindStringSubmatch(el.Name.Space)
			if el.Name.Local != "Document" || m == nil {
				return "", fmt.Errorf("%w: unknown document %q", ErrInvalid, el.Name.Space)
			}
			return m[1], nil
		}
	}
}

// decoder reads XML with no outside entities; the standard library has none.
func decoder(data []byte) *xml.Decoder {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	return dec
}

func read(data []byte, want string, into any) error {
	kind, err := Kind(data)
	if err != nil {
		return err
	}
	if kind != want {
		return fmt.Errorf("%w: %s, not %s", ErrInvalid, kind, want)
	}
	if err := decoder(data).Decode(into); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// Status codes of a transfer (pacs.002).
const (
	Accepted  = "ACCP" // checked; also ACTC, ACSP, ACWC on the way
	Completed = "ACSC" // settled on the creditor's side; ACCC is the same
	Rejected  = "RJCT"
	Pending   = "PDNG"
)

// TransferStatus is what the bank says about one transfer.
type TransferStatus struct {
	MessageID  string // of the transfer
	EndToEndID string // may be empty when the whole message is meant
	Code       string
	Reason     string // code and text, when rejected
}

func (s TransferStatus) Done() bool { return s.Code == Completed || s.Code == "ACCC" }

type reason struct {
	Code        string   `xml:"Rsn>Cd"`
	Proprietary string   `xml:"Rsn>Prtry"`
	Info        []string `xml:"AddtlInf"`
}

func (r reason) String() string {
	return strings.TrimSpace(strings.Join(append([]string{r.Code + r.Proprietary}, r.Info...), " "))
}

func reasons(rs []reason) string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		if s := r.String(); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, "; ")
}

// ParseStatus reads a pacs.002. A status of the whole message counts for every
// transfer that has none of its own.
func ParseStatus(data []byte) ([]TransferStatus, error) {
	var doc struct {
		Group struct {
			MessageID string   `xml:"OrgnlMsgId"`
			Code      string   `xml:"GrpSts"`
			Reasons   []reason `xml:"StsRsnInf"`
		} `xml:"FIToFIPmtStsRpt>OrgnlGrpInfAndSts"`
		Txs []struct {
			MessageID  string   `xml:"OrgnlGrpInf>OrgnlMsgId"`
			EndToEndID string   `xml:"OrgnlEndToEndId"`
			Code       string   `xml:"TxSts"`
			Reasons    []reason `xml:"StsRsnInf"`
		} `xml:"FIToFIPmtStsRpt>TxInfAndSts"`
	}
	if err := read(data, StatusReport, &doc); err != nil {
		return nil, err
	}
	var out []TransferStatus
	for _, tx := range doc.Txs {
		s := TransferStatus{MessageID: tx.MessageID, EndToEndID: tx.EndToEndID, Code: tx.Code, Reason: reasons(tx.Reasons)}
		if s.MessageID == "" {
			s.MessageID = doc.Group.MessageID
		}
		if s.Code == "" {
			s.Code = doc.Group.Code
		}
		if s.Reason == "" {
			s.Reason = reasons(doc.Group.Reasons)
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		out = append(out, TransferStatus{MessageID: doc.Group.MessageID, Code: doc.Group.Code, Reason: reasons(doc.Group.Reasons)})
	}
	for _, s := range out {
		if s.Code == "" || (s.MessageID == "" && s.EndToEndID == "") {
			return nil, fmt.Errorf("%w: a status without its transfer or code", ErrInvalid)
		}
	}
	return out, nil
}

// Entry is one booking on our account (camt.053 and camt.054).
type Entry struct {
	Account    string
	Credit     bool // money came in; a reversed entry is turned round
	Amount     int64
	Currency   string
	Booked     bool // false: only announced
	BookedOn   time.Time
	EndToEndID string // of the transfer, if the bank passes it on
	Reference  string // the bank's own
	Text       string
}

type entryXML struct {
	Amount   amount `xml:"Amt"`
	Side     string `xml:"CdtDbtInd"`
	Reversal bool   `xml:"RvslInd"`
	// The status is plain text in older versions and a code in newer ones.
	Status struct {
		Text string `xml:",chardata"`
		Code string `xml:"Cd"`
	} `xml:"Sts"`
	Date      string `xml:"BookgDt>Dt"`
	DateTime  string `xml:"BookgDt>DtTm"`
	Reference string `xml:"AcctSvcrRef"`
	Text      string `xml:"AddtlNtryInf"`
	Details   []struct {
		EndToEndID string `xml:"Refs>EndToEndId"`
		Reference  string `xml:"Refs>AcctSvcrRef"`
		Amount     amount `xml:"Amt"`
		Side       string `xml:"CdtDbtInd"`
	} `xml:"NtryDtls>TxDtls"`
}

type accountXML struct {
	IBAN     string     `xml:"Acct>Id>IBAN"`
	Other    string     `xml:"Acct>Id>Othr>Id"`
	Entries  []entryXML `xml:"Ntry"`
	From     string     `xml:"FrToDt>FrDtTm"`
	To       string     `xml:"FrToDt>ToDtTm"`
	Balances []struct {
		Type     string `xml:"Tp>CdOrPrtry>Cd"`
		Amount   amount `xml:"Amt"`
		Side     string `xml:"CdtDbtInd"`
		Date     string `xml:"Dt>Dt"`
		DateTime string `xml:"Dt>DtTm"`
	} `xml:"Bal"`
}

// moment reads a date or a date and time; without a zone it is UTC.
func moment(values ...string) time.Time {
	for _, v := range values {
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", time.DateOnly} {
			if t, err := time.Parse(layout, strings.TrimSpace(v)); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// AccountStatement is a camt.053 with its balances, or a camt.054 without.
type AccountStatement struct {
	Account          string
	Currency         string
	From, To         time.Time // To is not included; zero when not given
	Opening, Closing *int64    // minor units
	Entries          []Entry
}

// ParseStatement reads the statement of one account, in one or more parts.
func ParseStatement(data []byte) (*AccountStatement, error) {
	parts, err := accounts(data)
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("%w: there is no statement in it", ErrInvalid)
	}
	out := &AccountStatement{Account: parts[0].IBAN + parts[0].Other}
	for _, acc := range parts {
		if acc.IBAN+acc.Other != out.Account {
			return nil, fmt.Errorf("%w: statements of several accounts", ErrInvalid)
		}
		for _, b := range acc.Balances {
			first := b.Type == "OPBD" || b.Type == "PRCD"
			if !first && b.Type != "CLBD" {
				continue
			}
			n, err := money.ParseMajor(strings.TrimSpace(b.Amount.Value), b.Amount.Currency)
			if err != nil || (out.Currency != "" && out.Currency != b.Amount.Currency) {
				return nil, fmt.Errorf("%w: balance %q %s", ErrInvalid, b.Amount.Value, b.Amount.Currency)
			}
			if b.Side == "DBIT" {
				n = -n
			}
			out.Currency = b.Amount.Currency
			day := moment(b.Date, b.DateTime)
			if first && out.Opening == nil {
				out.Opening = &n
			}
			if b.Type == "CLBD" {
				out.Closing = &n
				if !day.IsZero() {
					out.To = day.Truncate(24*time.Hour).AddDate(0, 0, 1)
				}
			}
		}
		if from := moment(acc.From); !from.IsZero() && (out.From.IsZero() || from.Before(out.From)) {
			out.From = from
		}
		if to := moment(acc.To); !to.IsZero() {
			// "Until 23:59:59" means the whole day.
			if day := to.Truncate(24 * time.Hour); !to.Equal(day) && to.Add(time.Minute).After(day.AddDate(0, 0, 1)) {
				to = day.AddDate(0, 0, 1)
			}
			if to.After(out.To) || moment(acc.From).IsZero() {
				out.To = to
			}
		}
		for _, e := range acc.Entries {
			list, err := e.entries(out.Account)
			if err != nil {
				return nil, err
			}
			out.Entries = append(out.Entries, list...)
		}
	}
	if out.From.IsZero() || !out.From.Before(out.To) {
		out.From, out.To = time.Time{}, time.Time{} // the caller takes the entries' days
	}
	return out, nil
}

// ParseEntries reads the bookings of a camt.053 or camt.054. An entry that
// stands for several transfers gives one Entry for each.
func ParseEntries(data []byte) ([]Entry, error) {
	parts, err := accounts(data)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, acc := range parts {
		for _, e := range acc.Entries {
			list, err := e.entries(acc.IBAN + acc.Other)
			if err != nil {
				return nil, err
			}
			out = append(out, list...)
		}
	}
	return out, nil
}

func accounts(data []byte) ([]accountXML, error) {
	var doc struct {
		Statements    []accountXML `xml:"BkToCstmrStmt>Stmt"`
		Notifications []accountXML `xml:"BkToCstmrDbtCdtNtfctn>Ntfctn"`
	}
	kind, err := Kind(data)
	if err != nil {
		return nil, err
	}
	if kind != Statement && kind != Notification {
		return nil, fmt.Errorf("%w: %s has no entries", ErrInvalid, kind)
	}
	if err := read(data, kind, &doc); err != nil {
		return nil, err
	}
	return append(doc.Statements, doc.Notifications...), nil
}

func (e entryXML) entries(acc string) ([]Entry, error) {
	if e.Side != "CRDT" && e.Side != "DBIT" {
		return nil, fmt.Errorf("%w: an entry is CRDT or DBIT, got %q", ErrInvalid, e.Side)
	}
	on := time.Time{}
	for layout, v := range map[string]string{time.DateOnly: e.Date, time.RFC3339: e.DateTime, "2006-01-02T15:04:05": e.DateTime} {
		if t, err := time.Parse(layout, v); err == nil {
			on = t
		}
	}
	status := strings.TrimSpace(e.Status.Text) + e.Status.Code
	base := Entry{Account: acc, Booked: status == "BOOK", BookedOn: on, Reference: e.Reference, Text: e.Text}
	fill := func(x Entry, a amount, side string) (Entry, error) {
		minor, err := money.ParseMajor(strings.TrimSpace(a.Value), a.Currency)
		if err != nil || minor < 0 {
			return x, fmt.Errorf("%w: amount %q %s", ErrInvalid, a.Value, a.Currency)
		}
		x.Amount, x.Currency, x.Credit = minor, a.Currency, (side == "CRDT") != e.Reversal
		return x, nil
	}
	if len(e.Details) < 2 {
		// One transfer: the entry's own amount is what was booked.
		for _, d := range e.Details {
			base.EndToEndID = d.EndToEndID
			if d.Reference != "" {
				base.Reference = d.Reference
			}
		}
		one, err := fill(base, e.Amount, e.Side)
		return []Entry{one}, err
	}
	out := make([]Entry, 0, len(e.Details))
	for _, d := range e.Details {
		x := base
		x.EndToEndID = d.EndToEndID
		if d.Reference != "" {
			x.Reference = d.Reference
		}
		side := d.Side
		if side == "" {
			side = e.Side
		}
		x, err := fill(x, d.Amount, side)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

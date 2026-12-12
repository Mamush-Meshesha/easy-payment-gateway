// Package iso20022 builds and reads the bank messages that move money between
// countries: credit transfers out (pacs.008, pacs.009), and what the bank says
// about them (pacs.002 status, camt.054 notification, camt.053 statement).
//
// It covers the fields the gateway uses. Amounts are minor units; on the wire
// they are decimals with the currency's own number of places.
package iso20022

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"payment-gateway/go-money"
)

// ErrInvalid: the message cannot be built from this, or read.
var ErrInvalid = errors.New("invalid ISO 20022 message")

// Kinds of messages, with the version that is built and expected.
const (
	CustomerTransfer = "pacs.008.001.08" // between customers of the banks
	BankTransfer     = "pacs.009.001.08" // between the banks themselves
)

// Party is one side of a transfer.
type Party struct {
	Name    string
	BIC     string // of its bank; for a BankTransfer the bank is the party
	Account string // IBAN, or the bank's own account number
	Country string // ISO 3166-1 alpha-2
}

// Transfer is one credit transfer.
type Transfer struct {
	Kind       string // CustomerTransfer or BankTransfer
	MessageID  string // at most 35 characters, never used twice
	EndToEndID string // at most 35 characters; comes back in every answer
	UETR       string // UUID version 4
	CreatedAt  time.Time
	SettleOn   time.Time // the date only
	Amount     int64
	Currency   string
	Debtor     Party
	Creditor   Party
	// ClearingSystem carries it, e.g. PAPSS; empty = over the banks' own accounts.
	ClearingSystem string
	Text           string // at most 140 characters, shown on both statements
}

var (
	bicRe     = regexp.MustCompile(`^[A-Z0-9]{4}[A-Z]{2}[A-Z0-9]{2}([A-Z0-9]{3})?$`)
	ibanRe    = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
	accountRe = regexp.MustCompile(`^[A-Za-z0-9/\-?:().,'+ ]{1,34}$`)
	countryRe = regexp.MustCompile(`^[A-Z]{2}$`)
	uetrRe    = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)
	// The characters every bank takes (SWIFT's set); anything else is replaced.
	otherRe = regexp.MustCompile(`[^A-Za-z0-9/\-?:().,'+ ]`)
)

// ValidBIC and ValidAccount are for whoever stores them.
func ValidBIC(s string) bool     { return bicRe.MatchString(s) }
func ValidAccount(s string) bool { return accountRe.MatchString(s) }

// text keeps s within n characters of the set that every bank takes.
func text(s string, n int) string {
	s = strings.TrimSpace(otherRe.ReplaceAllString(s, " "))
	if utf8.RuneCountInString(s) > n {
		s = strings.TrimSpace(s[:n]) // one byte each after the replacement
	}
	return s
}

func (t *Transfer) check() error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
	id := func(s string) bool { return s != "" && len(s) <= 35 && s == text(s, 35) }
	switch {
	case t.Kind != CustomerTransfer && t.Kind != BankTransfer:
		return bad("kind")
	case !id(t.MessageID) || !id(t.EndToEndID):
		return bad("message and end-to-end IDs are 1 to 35 plain characters")
	case !uetrRe.MatchString(t.UETR):
		return bad("the UETR is a version 4 UUID")
	case t.CreatedAt.IsZero() || t.SettleOn.IsZero():
		return bad("creation and settlement dates")
	case t.Amount <= 0:
		return bad("amount")
	}
	for side, p := range map[string]Party{"debtor": t.Debtor, "creditor": t.Creditor} {
		switch {
		case text(p.Name, 140) == "":
			return bad(side + " name")
		case !bicRe.MatchString(p.BIC):
			return bad(side + " BIC")
		case !accountRe.MatchString(p.Account):
			return bad(side + " account")
		case !countryRe.MatchString(p.Country):
			return bad(side + " country")
		}
	}
	return nil
}

// The elements are in the order of the schema: a bank refuses another one.
type (
	amount struct {
		Currency string `xml:"Ccy,attr"`
		Value    string `xml:",chardata"`
	}
	agent struct {
		BIC string `xml:"FinInstnId>BICFI"`
	}
	party struct {
		Name    string `xml:"Nm"`
		Country string `xml:"PstlAdr>Ctry"`
	}
	account struct {
		IBAN  string `xml:"Id>IBAN,omitempty"`
		Other *other `xml:"Id>Othr,omitempty"`
	}
	other struct {
		ID string `xml:"Id"`
	}
	settlementInfo struct {
		Method string          `xml:"SttlmMtd"`
		System *clearingSystem `xml:"ClrSys,omitempty"`
	}
	clearingSystem struct {
		Proprietary string `xml:"Prtry"`
	}
	header struct {
		MessageID  string         `xml:"MsgId"`
		CreatedAt  string         `xml:"CreDtTm"`
		Count      int            `xml:"NbOfTxs"`
		Settlement settlementInfo `xml:"SttlmInf"`
	}
	paymentID struct {
		InstructionID string `xml:"InstrId"`
		EndToEndID    string `xml:"EndToEndId"`
		TransactionID string `xml:"TxId"`
		UETR          string `xml:"UETR"`
	}
	customerTx struct {
		ID            paymentID `xml:"PmtId"`
		Amount        amount    `xml:"IntrBkSttlmAmt"`
		Date          string    `xml:"IntrBkSttlmDt"`
		Charges       string    `xml:"ChrgBr"`
		Debtor        party     `xml:"Dbtr"`
		DebtorAccount account   `xml:"DbtrAcct"`
		DebtorAgent   agent     `xml:"DbtrAgt"`
		CreditorAgent agent     `xml:"CdtrAgt"`
		Creditor      party     `xml:"Cdtr"`
		CreditorAcct  account   `xml:"CdtrAcct"`
		Text          string    `xml:"RmtInf>Ustrd,omitempty"`
	}
	bankTx struct {
		ID            paymentID `xml:"PmtId"`
		Amount        amount    `xml:"IntrBkSttlmAmt"`
		Date          string    `xml:"IntrBkSttlmDt"`
		Debtor        agent     `xml:"Dbtr"`
		DebtorAccount account   `xml:"DbtrAcct"`
		CreditorAgent agent     `xml:"CdtrAgt"`
		Creditor      agent     `xml:"Cdtr"`
		CreditorAcct  account   `xml:"CdtrAcct"`
		Text          string    `xml:"RmtInf>Ustrd,omitempty"`
	}
	customerDocument struct {
		XMLName xml.Name   `xml:"Document"`
		NS      string     `xml:"xmlns,attr"`
		Header  header     `xml:"FIToFICstmrCdtTrf>GrpHdr"`
		Tx      customerTx `xml:"FIToFICstmrCdtTrf>CdtTrfTxInf"`
	}
	bankDocument struct {
		XMLName xml.Name `xml:"Document"`
		NS      string   `xml:"xmlns,attr"`
		Header  header   `xml:"FICdtTrf>GrpHdr"`
		Tx      bankTx   `xml:"FICdtTrf>CdtTrfTxInf"`
	}
)

func accountOf(p Party) account {
	if id := strings.ReplaceAll(p.Account, " ", ""); ibanRe.MatchString(id) {
		return account{IBAN: id}
	}
	return account{Other: &other{ID: p.Account}}
}

// Build returns the message.
func (t *Transfer) Build() ([]byte, error) {
	if err := t.check(); err != nil {
		return nil, err
	}
	value, err := money.FormatMajor(t.Amount, t.Currency)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	h := header{MessageID: t.MessageID, CreatedAt: t.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"), Count: 1, Settlement: settlementInfo{Method: "INDA"}}
	if t.ClearingSystem != "" {
		h.Settlement = settlementInfo{Method: "CLRG", System: &clearingSystem{text(t.ClearingSystem, 35)}}
	}
	id := paymentID{InstructionID: t.EndToEndID, EndToEndID: t.EndToEndID, TransactionID: t.EndToEndID, UETR: t.UETR}
	sum, day, note := amount{t.Currency, value}, t.SettleOn.UTC().Format(time.DateOnly), text(t.Text, 140)

	var doc any
	if t.Kind == BankTransfer {
		doc = bankDocument{NS: namespace(t.Kind), Header: h, Tx: bankTx{
			ID: id, Amount: sum, Date: day, Debtor: agent{t.Debtor.BIC}, DebtorAccount: accountOf(t.Debtor),
			CreditorAgent: agent{t.Creditor.BIC}, Creditor: agent{t.Creditor.BIC}, CreditorAcct: accountOf(t.Creditor), Text: note,
		}}
	} else {
		doc = customerDocument{NS: namespace(t.Kind), Header: h, Tx: customerTx{
			ID: id, Amount: sum, Date: day, Charges: "SHAR",
			Debtor: party{text(t.Debtor.Name, 140), t.Debtor.Country}, DebtorAccount: accountOf(t.Debtor), DebtorAgent: agent{t.Debtor.BIC},
			CreditorAgent: agent{t.Creditor.BIC}, Creditor: party{text(t.Creditor.Name, 140), t.Creditor.Country}, CreditorAcct: accountOf(t.Creditor), Text: note,
		}}
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(body, '\n')...), nil
}

func namespace(kind string) string { return "urn:iso:std:iso:20022:tech:xsd:" + kind }

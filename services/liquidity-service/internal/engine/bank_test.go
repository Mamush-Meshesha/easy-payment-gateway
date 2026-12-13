package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"payment-gateway/go-iso20022"
)

// bank is a channel in memory.
type bank struct {
	sent    map[string]string
	inbox   []File
	err     error
	doneErr error
}

func (b *bank) Send(_ context.Context, f File) error {
	if b.err == nil {
		b.sent[f.Name] = string(f.Data)
	}
	return b.err
}
func (b *bank) Receive(context.Context) ([]File, error) {
	return append([]File(nil), b.inbox...), b.err
}
func (b *bank) Done(_ context.Context, name string) error {
	if b.doneErr != nil {
		return b.doneErr
	}
	for i, f := range b.inbox {
		if f.Name == name {
			b.inbox = append(b.inbox[:i], b.inbox[i+1:]...)
			break
		}
	}
	return nil
}

func (b *bank) says(name, kind, body string) {
	b.inbox = append(b.inbox, File{Name: name, Data: []byte(`<Document xmlns="urn:iso:std:iso:20022:tech:xsd:` + kind + `">` + body + `</Document>`)})
}

func status(i Instruction, code string) string {
	return fmt.Sprintf(`<FIToFIPmtStsRpt><OrgnlGrpInfAndSts><OrgnlMsgId>%s</OrgnlMsgId></OrgnlGrpInfAndSts><TxInfAndSts><OrgnlEndToEndId>%s</OrgnlEndToEndId><TxSts>%s</TxSts><StsRsnInf><Rsn><Cd>AC01</Cd></Rsn></StsRsnInf></TxInfAndSts></FIToFIPmtStsRpt>`, i.MessageID, plain(i.ID), code)
}

func booking(i Instruction, side, currency, amount string) string {
	return fmt.Sprintf(`<BkToCstmrDbtCdtNtfctn><Ntfctn><Ntry><Amt Ccy="%s">%s</Amt><CdtDbtInd>%s</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><AcctSvcrRef>FT1</AcctSvcrRef><NtryDtls><TxDtls><Refs><EndToEndId>%s</EndToEndId></Refs></TxDtls></NtryDtls></Ntry></Ntfctn></BkToCstmrDbtCdtNtfctn>`, currency, amount, side, plain(i.ID))
}

// newBankWorld has one open instruction: 1,000.00 KES out of KE, 1,200.00 ETB into ET, by PAPSS.
func newBankWorld(t *testing.T) (*world, *bank) {
	w, b := newWorld(t), &bank{sent: map[string]string{}}
	w.papssLive("KE", "ET")
	w.e.SetBank(Live, RoutePapss, Bank{Channel: b, Kind: iso20022.BankTransfer, ClearingSystem: "PAPSS"})
	for _, a := range []BankAccount{{Country: "KE", Currency: "KES", BIC: "KCBLKENX", Account: "111"}, {Country: "ET", Currency: "ETB", BIC: "CBETETAA", Account: "222"}} {
		a.Environment, a.Name, a.OpensAt, a.CutOff = Live, "EasyPay", "08:00", "15:00"
		_, err := w.e.SaveAccount(ctx, a)
		require.NoError(t, err)
	}
	w.pay("there", 100000, 120000)
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	return w, b
}

func (w *world) papssLive(countries ...string) {
	for iso, c := range w.countries {
		c.PapssLive = slices.Contains(countries, iso)
		w.countries[iso] = c
	}
}

func (w *world) only() Instruction {
	w.t.Helper()
	list := w.instructions()
	require.Len(w.t, list, 1)
	return list[0]
}

func TestBank_SendsOnceAndConfirmsWithWhatWasBooked(t *testing.T) {
	w, b := newBankWorld(t)
	b.err = errors.New("connection lost")
	w.e.RunBanks(ctx)
	i := w.only()
	require.Equal(t, StatusSent, i.Status, "from when the message is written it counts as sent")
	require.Empty(t, b.sent)
	b.err = nil
	w.e.RunBanks(ctx)
	w.e.RunBanks(ctx)
	require.Len(t, b.sent, 1, "the same message, once")
	message := b.sent[i.MessageID+".xml"]
	for _, want := range []string{`<IntrBkSttlmAmt Ccy="ETB">1200.00<`, "<BICFI>KCBLKENX<", "<Id>222<", "<EndToEndId>" + plain(i.ID) + "<"} {
		require.Contains(t, message, want)
	}

	b.says("s1.xml", "pacs.002.001.10", status(i, "ACSP"))
	w.e.RunBanks(ctx)
	require.Equal(t, []string{StatusSent, "ACSP"}, []string{w.only().Status, w.only().BankStatus})
	b.says("s2.xml", "pacs.002.001.10", status(i, "ACSC"))
	w.e.RunBanks(ctx)
	require.Equal(t, StatusSent, w.only().Status, "settled, but nobody said what it cost")
	require.Empty(t, w.trades)

	b.says("n1.xml", "camt.054.001.08", booking(i, "DBIT", "KES", "1003.50"))
	w.bookErr = errors.New("ledger down")
	w.e.RunBanks(ctx)
	require.Equal(t, StatusSent, w.only().Status)
	require.Empty(t, b.inbox, "it is stored, so the bank's copy may go")
	w.bookErr = nil
	w.e.RunBanks(ctx)
	w.e.RunBanks(ctx)
	i = w.only()
	require.Equal(t, []any{StatusConfirmed, "FT1", bankActor}, []any{i.Status, i.Reference, i.ResolvedBy})
	require.Equal(t, []Trade{{ID: i.ID, Environment: Live, SoldCurrency: "KES", SoldAmount: 100350, BoughtCurrency: "ETB", BoughtAmount: 120000, BankReference: "FT1"}}, w.trades)
}

// The two notifications can come first, and the arrived amount counts.
func TestBank_BookingsOnBothSidesAreEnough(t *testing.T) {
	w, b := newBankWorld(t)
	w.e.RunBanks(ctx)
	i := w.only()
	b.says("a.xml", "camt.053.001.08", `<BkToCstmrStmt><Stmt>`+booking(i, "DBIT", "KES", "1000.00")[len(`<BkToCstmrDbtCdtNtfctn><Ntfctn>`):len(booking(i, "DBIT", "KES", "1000.00"))-len(`</Ntfctn></BkToCstmrDbtCdtNtfctn>`)]+`</Stmt></BkToCstmrStmt>`)
	b.says("b.xml", "camt.054.001.08", booking(i, "CRDT", "ETB", "1199.00"))
	w.e.RunBanks(ctx)
	require.Equal(t, StatusConfirmed, w.only().Status)
	require.Equal(t, []int64{100000, 119900}, []int64{w.trades[0].SoldAmount, w.trades[0].BoughtAmount})
}

func TestBank_RefusalGoesToTheNextRoute(t *testing.T) {
	w, papss := newBankWorld(t)
	correspondent := &bank{sent: map[string]string{}}
	w.e.SetBank(Live, RouteBank, Bank{Channel: correspondent, Kind: iso20022.CustomerTransfer})
	w.e.RunBanks(ctx)
	first := w.only()
	papss.says("r.xml", "pacs.002.001.10", status(first, "RJCT"))
	w.e.RunBanks(ctx)
	w.e.RunBanks(ctx)
	i := w.only()
	require.Equal(t, []string{RouteBank, StatusSent, "", "AC01"}, []string{i.Route, i.Status, i.BankStatus, i.BankReason}, "why the first one refused it stays visible")
	require.NotEqual(t, first.MessageID, i.MessageID)
	require.Len(t, correspondent.sent, 1)

	// PAPSS changes its mind: too late, it is with the other bank now.
	papss.says("late.xml", "pacs.002.001.10", status(first, "ACSC"))
	papss.says("late2.xml", "camt.054.001.08", booking(i, "DBIT", "KES", "1000.00"))
	w.e.RunBanks(ctx)
	require.Equal(t, []any{StatusSent, "", int64(0)}, []any{w.only().Status, w.only().BankStatus, w.only().SoldAmount})

	correspondent.says("r.xml", "pacs.002.001.10", status(i, "RJCT"))
	w.e.RunBanks(ctx)
	w.e.RunBanks(ctx)
	i = w.only()
	require.Equal(t, []string{RouteHold, StatusOpen, "RJCT", "AC01"}, []string{i.Route, i.Status, i.BankStatus, i.BankReason}, "treasury decides")
	require.Len(t, papss.sent, 1)
	require.Len(t, correspondent.sent, 1)
}

func TestBank_WhatTheBankHasCannotBeRejectedByHand(t *testing.T) {
	w, _ := newBankWorld(t)
	w.e.RunBanks(ctx)
	_, err := w.e.Resolve(ctx, Resolution{ID: w.only().ID, Reference: "x"})
	require.ErrorIs(t, err, ErrWithBank)
	i, err := w.e.Resolve(ctx, Resolution{ID: w.only().ID, Confirmed: true, Reference: "by phone", SoldAmount: 1, BoughtAmount: 1, Actor: "admin-1"})
	require.NoError(t, err)
	require.Equal(t, StatusConfirmed, i.Status)
}

func TestBank_NeedsAccountsOnBothSides(t *testing.T) {
	w, b := newBankWorld(t)
	require.NoError(t, w.db.Delete(&BankAccount{}, "country = 'ET'").Error)
	w.e.RunBanks(ctx)
	i := w.only()
	require.Equal(t, []string{StatusOpen, "no bank account for ETB in ET"}, []string{i.Status, i.SendProblem})
	require.Empty(t, b.sent)
	_, err := w.e.SaveAccount(ctx, BankAccount{Environment: Live, Country: "ET", Currency: "ETB", Name: "EasyPay", BIC: "CBETETAA", Account: "222", OpensAt: "08:00", CutOff: "15:00"})
	require.NoError(t, err)
	w.e.RunBanks(ctx)
	require.Equal(t, []string{StatusSent, ""}, []string{w.only().Status, w.only().SendProblem}, "sent once the account is there")
	require.Len(t, b.sent, 1)
}

// What waited for treasury is sent when a bank is set up; what a bank refused is not.
func TestBank_SetUpLaterTakesWhatWaits(t *testing.T) {
	w, b := newBankWorld(t)
	w.e.banks = map[string]map[string]Bank{}
	require.NoError(t, w.db.Model(&Instruction{}).Where("1 = 1").Update("route", RouteHold).Error)
	w.e.RunBanks(ctx)
	require.Equal(t, RouteHold, w.only().Route)
	require.NoError(t, w.db.Model(&Instruction{}).Where("1 = 1").Update("bank_status", iso20022.Rejected).Error)
	w.e.SetBank(Live, RouteBank, Bank{Channel: b, Kind: iso20022.CustomerTransfer})
	w.e.RunBanks(ctx)
	require.Equal(t, RouteHold, w.only().Route, "refused: treasury decides")
	require.NoError(t, w.db.Model(&Instruction{}).Where("1 = 1").Update("bank_status", "").Error)
	w.e.RunBanks(ctx)
	require.Equal(t, []string{RouteBank, StatusSent}, []string{w.only().Route, w.only().Status})
	require.Contains(t, b.sent[w.only().MessageID+".xml"], "<SttlmMtd>INDA</SttlmMtd>", "over the banks' own accounts")
}

func TestBank_MessagesThatChangeNothing(t *testing.T) {
	w, b := newBankWorld(t)
	w.e.RunBanks(ctx)
	i := w.only()
	other := i
	other.ID, other.MessageID = uuid.New(), "unknown"
	b.says("1.xml", "pacs.002.001.10", status(other, "ACSC"))
	b.says("2.xml", "camt.054.001.08", booking(other, "DBIT", "KES", "5.00"))
	b.says("3.xml", "camt.054.001.08", booking(i, "DBIT", "USD", "5.00"))
	b.inbox = append(b.inbox, File{Name: "4.txt", Data: []byte("hello \xff")})
	b.says("5.xml", "pain.001.001.09", "")
	w.e.RunBanks(ctx)
	require.Equal(t, []any{StatusSent, "", int64(0)}, []any{w.only().Status, w.only().BankStatus, w.only().SoldAmount})
	var kept []Message
	require.NoError(t, w.db.Where("direction = 'IN' AND done_at IS NOT NULL AND note <> ''").Find(&kept).Error)
	require.Len(t, kept, 5, "all are kept with a note")

	// A file that could not be taken away is seen again, and counts once.
	b.doneErr = errors.New("read only")
	b.says("6.xml", "pacs.002.001.10", status(i, "ACCP"))
	w.e.RunBanks(ctx)
	b.doneErr = nil
	w.e.RunBanks(ctx)
	var n int64
	w.db.Model(&Message{}).Where("name = '6.xml'").Count(&n)
	require.Equal(t, int64(1), n)
	require.Equal(t, "ACCP", w.only().BankStatus)
}

func TestBank_AlertsWhenThereIsNoEnd(t *testing.T) {
	w, _ := newBankWorld(t)
	w.e.RunBanks(ctx)
	w.at = w.at.Add(23 * time.Hour)
	w.e.RunBanks(ctx)
	require.Empty(t, w.e.late)
	w.at = w.at.Add(2 * time.Hour)
	w.e.RunBanks(ctx)
	require.Len(t, w.e.late, 1)
	require.Equal(t, StatusSent, w.only().Status, "it is never sent again by itself")
}

func TestSaveAccount_Validates(t *testing.T) {
	w := newWorld(t)
	ok := BankAccount{Environment: Live, Country: "ke", Currency: "kes", Name: "EasyPay", BIC: "kcblkenx", Account: "KE12 3456", OpensAt: "08:00", CutOff: "15:00"}
	a, err := w.e.SaveAccount(ctx, ok)
	require.NoError(t, err)
	require.Equal(t, "KCBLKENX", a.BIC)
	for name, change := range map[string]func(*BankAccount){
		"environment": func(a *BankAccount) { a.Environment = "" }, "country": func(a *BankAccount) { a.Country = "KEN" }, "currency": func(a *BankAccount) { a.Currency = "ZZZ" },
		"name": func(a *BankAccount) { a.Name = " " }, "BIC": func(a *BankAccount) { a.BIC = "KCB" }, "account": func(a *BankAccount) { a.Account = "<1>" },
		"LIVE without hours": func(a *BankAccount) { a.OpensAt, a.CutOff = "", "" }, "only one hour": func(a *BankAccount) { a.OpensAt = "" },
		"cut-off before it opens": func(a *BankAccount) { a.CutOff = "07:00" }, "no time": func(a *BankAccount) { a.CutOff = "3pm" },
	} {
		bad := ok
		change(&bad)
		_, err := w.e.SaveAccount(ctx, bad)
		require.ErrorIs(t, err, ErrInvalid, name)
	}
	list, err := w.e.ListAccounts(ctx, Live)
	require.NoError(t, err)
	require.Len(t, list, 1)
}

package iso20022

import (
	"encoding/xml"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write testdata")

func transfer(kind string) *Transfer {
	return &Transfer{
		Kind: kind, MessageID: "01a268ea796c7442b59e813b8d555dac", EndToEndID: "01a268ea796c7442b59e813b8d555dad", UETR: "6f1c2a1e-8d4b-4f7a-9c1e-2b5d7a9e0f13",
		CreatedAt: time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC), SettleOn: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC),
		Amount: 8197750, Currency: "KES", ClearingSystem: "PAPSS", Text: "Settlement <EasyPay> & Zürich",
		Debtor:   Party{Name: "EasyPay Ethiopia", BIC: "CBETETAA", Account: "1000123456789", Country: "ET"},
		Creditor: Party{Name: "EasyPay Kenya", BIC: "KCBLKENX", Account: "KE12 3456 7890 1234 5", Country: "KE"},
	}
}

// The exact messages, so that no change to them goes unseen.
func TestBuild_Golden(t *testing.T) {
	for _, kind := range []string{CustomerTransfer, BankTransfer} {
		got, err := transfer(kind).Build()
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join("testdata", kind+".xml")
		if *update {
			os.WriteFile(file, got, 0o644)
		}
		want, err := os.ReadFile(file)
		if err != nil || string(want) != string(got) {
			t.Errorf("%s differs (go test -update to accept):\n%s", kind, got)
		}
		checkSchema(t, kind, got)

		own := transfer(kind) // over the banks' own accounts
		own.ClearingSystem = ""
		if got, err = own.Build(); err != nil {
			t.Fatal(err)
		}
		checkSchema(t, kind, got)
	}
	for _, f := range []string{"pacs.002.001.10", "camt.054.001.08", "camt.053.001.08"} {
		data, err := os.ReadFile(filepath.Join("testdata", f+".xml"))
		if err != nil {
			t.Fatal(err)
		}
		checkSchema(t, f, data)
	}
}

// checkSchema validates a message against the official schema (xsd/README.md).
func checkSchema(t *testing.T, kind string, message []byte) {
	t.Helper()
	skip := t.Logf
	if os.Getenv("REQUIRE_XSD") == "true" {
		skip = t.Errorf
	}
	schema := filepath.Join("xsd", kind+".xsd")
	if _, err := os.Stat(schema); err != nil {
		skip("%s is not checked: %s is missing", kind, schema)
		return
	}
	lint, err := exec.LookPath("xmllint")
	if err != nil {
		skip("%s is not checked: xmllint is missing", kind)
		return
	}
	cmd := exec.Command(lint, "--nonet", "--noout", "--schema", schema, "-")
	cmd.Stdin = strings.NewReader(string(message))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%s does not follow its schema: %s", kind, out)
	}
}

func TestBuild_WritesWhatBanksAccept(t *testing.T) {
	for _, c := range []struct {
		amount         int64
		currency, want string
	}{{8197750, "KES", "81977.50"}, {5000, "UGX", "5000"}, {1234, "TND", "1.234"}} {
		x := transfer(CustomerTransfer)
		x.Amount, x.Currency = c.amount, c.currency
		got, err := x.Build()
		if err != nil || !strings.Contains(string(got), `<IntrBkSttlmAmt Ccy="`+c.currency+`">`+c.want+`<`) {
			t.Errorf("%d %s: %v\n%s", c.amount, c.currency, err, got)
		}
	}
	got, _ := transfer(CustomerTransfer).Build()
	for _, want := range []string{"<Ustrd>Settlement  EasyPay    Z rich</Ustrd>", "<IBAN>KE123456789012345</IBAN>", "<Id>1000123456789</Id>", "<Prtry>PAPSS</Prtry>"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
	x := transfer(BankTransfer)
	x.ClearingSystem = ""
	if got, _ := x.Build(); !strings.Contains(string(got), "<SttlmMtd>INDA</SttlmMtd>") || strings.Contains(string(got), "ClrSys") {
		t.Errorf("without a clearing system\n%s", got)
	}
}

func TestBuild_Refuses(t *testing.T) {
	for name, change := range map[string]func(*Transfer){
		"kind": func(t *Transfer) { t.Kind = "pacs.004" }, "no message ID": func(t *Transfer) { t.MessageID = "" },
		"long ID": func(t *Transfer) { t.EndToEndID = strings.Repeat("x", 36) }, "odd ID": func(t *Transfer) { t.MessageID = "a<b" },
		"UETR": func(t *Transfer) { t.UETR = "01a268ea-796c-7442-b59e-813b8d555dac" }, "no amount": func(t *Transfer) { t.Amount = 0 },
		"currency": func(t *Transfer) { t.Currency = "ZZZ" }, "no date": func(t *Transfer) { t.SettleOn = time.Time{} },
		"name": func(t *Transfer) { t.Debtor.Name = "ኢትዮጵያ" }, "BIC": func(t *Transfer) { t.Creditor.BIC = "KCB" },
		"account": func(t *Transfer) { t.Creditor.Account = "" }, "country": func(t *Transfer) { t.Debtor.Country = "Kenya" },
	} {
		x := transfer(CustomerTransfer)
		change(x)
		if _, err := x.Build(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func file(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name+".xml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseStatus(t *testing.T) {
	got, err := ParseStatus(file(t, "pacs.002.001.10"))
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if got[0] != (TransferStatus{MessageID: "MSG-1", EndToEndID: "E2E-1", Code: Completed}) || !got[0].Done() {
		t.Errorf("settled %+v", got[0])
	}
	if got[1] != (TransferStatus{MessageID: "MSG-1", EndToEndID: "E2E-2", Code: Rejected, Reason: "AC01 Incorrect account number"}) || got[1].Done() {
		t.Errorf("rejected %+v", got[1])
	}
	whole := doc(StatusReport+".001.12", `<FIToFIPmtStsRpt><OrgnlGrpInfAndSts><OrgnlMsgId>M</OrgnlMsgId><GrpSts>RJCT</GrpSts><StsRsnInf><Rsn><Prtry>X9</Prtry></Rsn></StsRsnInf></OrgnlGrpInfAndSts></FIToFIPmtStsRpt>`)
	got, err = ParseStatus(whole)
	if err != nil || len(got) != 1 || got[0] != (TransferStatus{MessageID: "M", Code: Rejected, Reason: "X9"}) {
		t.Errorf("of the whole message, in a newer version: %+v %v", got, err)
	}
	for name, bad := range map[string][]byte{
		"not XML": []byte("hello"), "another message": file(t, "camt.054.001.08"), "cut off": file(t, "pacs.002.001.10")[:300],
		"no code": doc(StatusReport+".001.10", `<FIToFIPmtStsRpt><OrgnlGrpInfAndSts><OrgnlMsgId>M</OrgnlMsgId></OrgnlGrpInfAndSts></FIToFIPmtStsRpt>`),
	} {
		if _, err := ParseStatus(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func doc(kind, body string) []byte {
	return []byte(xml.Header + `<Document xmlns="` + namespace(kind) + `">` + body + `</Document>`)
}

func TestParseEntries(t *testing.T) {
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	got, err := ParseEntries(file(t, "camt.054.001.08"))
	want := Entry{Account: "1000123456789", Amount: 10120000, Currency: "ETB", Booked: true, BookedOn: day, EndToEndID: "E2E-1", Reference: "FT26349XYZ"}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("notification %+v %v", got, err)
	}
	got, err = ParseEntries(file(t, "camt.053.001.08"))
	if err != nil || len(got) != 4 {
		t.Fatalf("statement %+v %v", got, err)
	}
	for i, w := range []Entry{
		{Account: "KE123456789012345", Credit: true, Amount: 8197750, Currency: "KES", Booked: true, BookedOn: day, EndToEndID: "E2E-1", Reference: "R1"},
		{Account: "KE123456789012345", Credit: true, Amount: 100, Currency: "KES", Booked: true, BookedOn: day, EndToEndID: "A", Reference: "R2"},
		{Account: "KE123456789012345", Credit: true, Amount: 250, Currency: "KES", Booked: true, BookedOn: day, EndToEndID: "B", Reference: "R2"},
		{Account: "KE123456789012345", Credit: false, Amount: 500, Currency: "KES", BookedOn: day, Reference: "R3"}, // a credit taken back, not booked yet
	} {
		if got[i] != w {
			t.Errorf("entry %d: %+v\nwant %+v", i, got[i], w)
		}
	}
	for name, ntry := range map[string]string{
		"side":   `<Ntry><Amt Ccy="KES">1.00</Amt><CdtDbtInd>X</CdtDbtInd></Ntry>`,
		"amount": `<Ntry><Amt Ccy="KES">1.005</Amt><CdtDbtInd>CRDT</CdtDbtInd></Ntry>`,
	} {
		if _, err := ParseEntries(doc(Notification+".001.08", `<BkToCstmrDbtCdtNtfctn><Ntfctn>`+ntry+`</Ntfctn></BkToCstmrDbtCdtNtfctn>`)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

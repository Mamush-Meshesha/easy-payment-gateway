package channel

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"sync"
	"time"

	"payment-gateway/liquidity-service/internal/engine"
)

// Simulator is the bank of TEST money. It settles every transfer at once and
// reports what it took, as the real ones do in pacs.002 and camt.054. A transfer
// whose amount ends in refuses (e.g. 13: 1,250.13) is refused.
//
// Its answers are kept in memory: after a restart an instruction without an
// answer stays with the bank, and treasury ends it.
type Simulator struct {
	mu    sync.Mutex
	files []engine.File
	seen  map[string]bool
	now   func() time.Time
	// refuses is the end of the amounts that are refused.
	refuses string
	// Cost returns what the debtor's side pays for a transfer, by its end-to-end ID.
	cost func(ctx context.Context, endToEndID string) (amount, currency string, err error)
}

func NewSimulator(cost func(ctx context.Context, endToEndID string) (amount, currency string, err error), refuses string) *Simulator {
	return &Simulator{refuses: refuses, seen: map[string]bool{}, now: time.Now, cost: cost}
}

const namespace = "urn:iso:std:iso:20022:tech:xsd:"

func (s *Simulator) Send(ctx context.Context, f engine.File) error {
	type transfer struct {
		EndToEndID string `xml:"PmtId>EndToEndId"`
		Amount     string `xml:"IntrBkSttlmAmt"`
		Account    string `xml:"DbtrAcct>Id>Othr>Id"`
	}
	var doc struct {
		CustomerID string     `xml:"FIToFICstmrCdtTrf>GrpHdr>MsgId"`
		BankID     string     `xml:"FICdtTrf>GrpHdr>MsgId"`
		Customer   []transfer `xml:"FIToFICstmrCdtTrf>CdtTrfTxInf"`
		Bank       []transfer `xml:"FICdtTrf>CdtTrfTxInf"`
	}
	if err := xml.Unmarshal(f.Data, &doc); err != nil {
		return err
	}
	list := append(doc.Customer, doc.Bank...)
	if len(list) != 1 {
		return fmt.Errorf("the simulated bank takes one transfer per message, got %d", len(list))
	}
	t, id := list[0], doc.CustomerID+doc.BankID
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[id] {
		return nil
	}
	code, reason := "ACSC", ""
	if strings.HasSuffix(strings.ReplaceAll(t.Amount, ".", ""), s.refuses) {
		code, reason = "RJCT", "<StsRsnInf><Rsn><Cd>AM09</Cd></Rsn><AddtlInf>Simulated refusal</AddtlInf></StsRsnInf>"
	} else {
		amount, currency, err := s.cost(ctx, t.EndToEndID)
		if err != nil {
			return err
		}
		s.answer("camt.054.001.08", "N"+id, fmt.Sprintf(`<BkToCstmrDbtCdtNtfctn><GrpHdr><MsgId>N%[1]s</MsgId><CreDtTm>%[2]s</CreDtTm></GrpHdr><Ntfctn><Id>1</Id><Acct><Id><Othr><Id>%[3]s</Id></Othr></Id></Acct>`+
			`<Ntry><Amt Ccy="%[4]s">%[5]s</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><Dt>%[6]s</Dt></BookgDt><AcctSvcrRef>SIM-%[7]s</AcctSvcrRef><BkTxCd><Prtry><Cd>TRF</Cd></Prtry></BkTxCd>`+
			`<NtryDtls><TxDtls><Refs><EndToEndId>%[8]s</EndToEndId></Refs></TxDtls></NtryDtls></Ntry></Ntfctn></BkToCstmrDbtCdtNtfctn>`,
			id, s.now().UTC().Format("2006-01-02T15:04:05Z"), t.Account, currency, amount, s.now().UTC().Format(time.DateOnly), id[:min(len(id), 8)], t.EndToEndID))
	}
	s.answer("pacs.002.001.10", "S"+id, fmt.Sprintf(`<FIToFIPmtStsRpt><GrpHdr><MsgId>S%[1]s</MsgId><CreDtTm>%[2]s</CreDtTm></GrpHdr><OrgnlGrpInfAndSts><OrgnlMsgId>%[1]s</OrgnlMsgId><OrgnlMsgNmId>pacs.009.001.08</OrgnlMsgNmId></OrgnlGrpInfAndSts>`+
		`<TxInfAndSts><OrgnlEndToEndId>%[3]s</OrgnlEndToEndId><TxSts>%[4]s</TxSts>%[5]s</TxInfAndSts></FIToFIPmtStsRpt>`, id, s.now().UTC().Format("2006-01-02T15:04:05Z"), t.EndToEndID, code, reason))
	s.seen[id] = true
	return nil
}

func (s *Simulator) answer(kind, name, body string) {
	s.files = append(s.files, engine.File{Name: name + ".xml", Data: []byte(xml.Header + `<Document xmlns="` + namespace + kind + `">` + body + "</Document>")})
}

func (s *Simulator) Receive(context.Context) ([]engine.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]engine.File(nil), s.files...), nil
}

func (s *Simulator) Done(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, f := range s.files {
		if f.Name == name {
			s.files = append(s.files[:i], s.files[i+1:]...)
			break
		}
	}
	return nil
}

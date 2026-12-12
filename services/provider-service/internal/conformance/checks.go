package conformance

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"payment-gateway/go-callbackauth"
	"payment-gateway/go-money"
	"payment-gateway/provider-service/internal/domain"
)

const (
	defaultRef  = "0192d1c0-5b1e-7c44-9a3f-2f6c1d7e8b90" // our reference, unless the case was recorded with another
	originalRef = "ORIGINAL-1"                           // the partner's reference of the payment being refunded
	otherAmount = "1.11"
)

func (tc testCase) ref() string {
	if tc.Ref != "" {
		return tc.Ref
	}
	return defaultRef
}

func compact(ref string) string { return strings.ReplaceAll(ref, "-", "") }

func (tc testCase) fill(s string) string {
	return strings.NewReplacer("{{ref}}", tc.ref(), "{{refCompact}}", compact(tc.ref())).Replace(s)
}

type check struct {
	name, capability string
	uses             string // the case it needs
	fault            fault
	callback         bool // only for rails whose partner sends callbacks
	run              func(*subject) error
}

const (
	failed  = domain.StatusFailed
	success = domain.StatusSuccess
	unknown = domain.StatusUnknown
)

var checks = append(append(append([]check{
	{name: "collect_success", uses: "collect_success", capability: domain.OpCollect, run: settlesWithReference(success)},
	{name: "collect_declined", uses: "collect_declined", capability: domain.OpCollect, run: settles(failed)},
	{name: "collect_insufficient_funds", uses: "collect_insufficient_funds", capability: domain.OpCollect, run: settles(failed)},
	{name: "collect_rejected", uses: "collect_rejected", capability: domain.OpCollect, run: refuses},
	{name: "callback_after_timeout", uses: "collect_success", capability: domain.OpCollect, fault: noAnswer, callback: true, run: lateCallback},
	{name: "callback_wrong_amount", uses: "collect_success", capability: domain.OpCollect, callback: true, run: wrongAmount},
	{name: "callback_forged", uses: "collect_success", capability: domain.OpCollect, callback: true, run: forged},

	{name: "payout_success", uses: "payout_success", capability: domain.OpPayout, run: settlesWithReference(success)},
	{name: "payout_declined", uses: "payout_declined", capability: domain.OpPayout, run: settles(failed)},
	{name: "payout_insufficient_funds", uses: "payout_insufficient_funds", capability: domain.OpPayout, run: settles(failed)},
	{name: "payout_invalid_number", uses: "payout_success", capability: domain.OpPayout, run: invalidNumber},

	{name: "refund_full", uses: "refund_full", capability: domain.OpRefund, run: settles(success)},
	{name: "refund_partial", uses: "refund_partial", capability: domain.OpRefund, run: settles(success)},
	{name: "refund_after_window", uses: "refund_after_window", capability: domain.OpRefund, run: settles(failed)},
	{name: "refund_without_original", uses: "refund_full", capability: domain.OpRefund, run: refundWithoutOriginal},

	{name: "query_success", uses: "query_success", capability: domain.OpQuery, run: answers(success)},
	{name: "query_declined", uses: "query_declined", capability: domain.OpQuery, run: answers(failed)},
	{name: "query_unknown_reference", uses: "query_unknown_reference", capability: domain.OpQuery, run: unresolved},
	{name: "query_partner_down", uses: "query_success", capability: domain.OpQuery, fault: down, run: answers(unknown)},

	{name: "name_match", uses: "name_match", capability: domain.OpNameCheck, run: nameIs(domain.NameMatches)},
	{name: "name_mismatch", uses: "name_mismatch", capability: domain.OpNameCheck, run: nameIs(domain.NameDiffers)},
},
	lostAnswers("collect", domain.OpCollect, "collect_success")...),
	lostAnswers("payout", domain.OpPayout, "payout_success")...),
	lostAnswers("refund", domain.OpRefund, "refund_full")...)

// lostAnswers: what every money operation must do when the partner does not
// answer, or is asked twice.
func lostAnswers(prefix, op, uses string) []check {
	out := []check{
		{name: prefix + "_timeout", capability: op, uses: uses, fault: noAnswer, run: statusUnknown},
		{name: prefix + "_partner_error", capability: op, uses: uses, fault: serverError, run: statusUnknown},
		{name: prefix + "_partner_down", capability: op, uses: uses, fault: down, run: notAccepted},
	}
	if op != domain.OpRefund {
		out = append(out, check{name: prefix + "_duplicate", capability: op, uses: prefix + "_duplicate", run: duplicate})
	}
	return out
}

func knownCase(name string) bool {
	for _, c := range checks {
		if c.uses == name {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Running one case
// ---------------------------------------------------------------------------

func (s *subject) party(msisdn string) domain.Party {
	return domain.Party{Msisdn: msisdn, Country: s.kit.file.Country}
}

func (s *subject) send() (domain.Result, error) { return s.sendTo(s.tc.Msisdn) }

func (s *subject) sendTo(msisdn string) (domain.Result, error) {
	ref, cur := s.tc.ref(), s.kit.file.Currency
	switch s.op {
	case domain.OpCollect:
		return s.adapter.Collect(s.ctx, domain.CollectRequest{Ref: ref, Amount: s.tc.Amount, Currency: cur, Payer: s.party(msisdn)})
	case domain.OpPayout:
		return s.adapter.Payout(s.ctx, domain.PayoutRequest{Ref: ref, Amount: s.tc.Amount, Currency: cur, Payee: s.party(msisdn)})
	case domain.OpRefund:
		return s.adapter.Refund(s.ctx, domain.RefundRequest{Ref: ref, OriginalExternalRef: originalRef, Amount: s.tc.Amount, Currency: cur})
	}
	return domain.Result{}, fmt.Errorf("%s moves no money", s.op)
}

// final follows an accepted operation to its end, the way the gateway would:
// by callback, by posted result, or by asking.
func (s *subject) final(r domain.Result) (domain.Result, error) {
	if r.Status != domain.StatusPending {
		return r, nil
	}
	if s.op == domain.OpCollect && r.ExternalRef == "" && r.RedirectURL == "" {
		return r, errors.New("accepted without a reference or a page for the payer")
	}
	if s.tc.Callback != nil {
		ev, err := s.notify()
		return domain.Result{Status: ev.Status, ExternalRef: ev.ExternalRef}, err
	}
	if s.tc.Result != "" {
		p, ok := s.adapter.(domain.ResultParser)
		if !ok {
			return r, errors.New("the case has a posted result but the adapter reads none")
		}
		res, err := p.ParseResult(s.op, s.tc.ref(), []byte(s.tc.fill(string(s.tc.Result))))
		if err != nil {
			return r, err
		}
		if res != nil {
			_ = s.results.Save(s.ctx, res)
		}
	} else if !s.adapter.Capabilities().Can(domain.OpQuery) {
		return r, errors.New("the final outcome cannot be learned: no callback, result or status query")
	}
	q, _ := s.query(s.op, r.ExternalRef)
	return q, nil
}

func (s *subject) query(op, externalRef string) (domain.Result, error) {
	return s.adapter.QueryStatus(s.ctx, domain.QueryRequest{Operation: op, Ref: s.tc.ref(), ExternalRef: externalRef})
}

// notify verifies the case's callback and checks that it is about our payment.
func (s *subject) notify() (domain.CallbackEvent, error) {
	req, err := s.callbackRequest(string(s.tc.Callback.Body))
	if err != nil {
		return domain.CallbackEvent{}, err
	}
	ev, err := s.adapter.VerifyCallback(s.ctx, req)
	if err != nil {
		return ev, fmt.Errorf("callback refused: %w", err)
	}
	if compact(ev.Ref) != compact(s.tc.ref()) {
		return ev, fmt.Errorf("callback is for %q, want %s", ev.Ref, s.tc.ref())
	}
	if ev.Status == success {
		paid, err := money.ParseMajor(ev.PaidAmount, s.kit.file.Currency)
		if err != nil || paid != s.tc.Amount {
			return ev, fmt.Errorf("callback says %q was paid, want %d minor units", ev.PaidAmount, s.tc.Amount)
		}
		if ev.Currency != "" && ev.Currency != s.kit.file.Currency {
			return ev, fmt.Errorf("callback currency %s, want %s", ev.Currency, s.kit.file.Currency)
		}
	}
	return ev, nil
}

// callbackRequest builds the callback with the given body, authenticated as the
// partner would. A recorded callback carries its own signature.
func (s *subject) callbackRequest(body string) (domain.CallbackRequest, error) {
	cb := s.tc.Callback
	req := domain.CallbackRequest{Headers: http.Header{}, Query: url.Values{}}
	for k, v := range cb.Headers {
		req.Headers.Set(k, v)
	}
	body = s.tc.fill(body)
	switch cb.Sign {
	case "":
	case "RSA_BODY":
		var fields map[string]any
		dec := json.NewDecoder(strings.NewReader(body))
		dec.UseNumber()
		if err := dec.Decode(&fields); err != nil {
			return req, err
		}
		h := sha256.Sum256([]byte(callbackauth.SignString(fields, "sign", "sign_type")))
		sig, err := rsa.SignPKCS1v15(rand.Reader, s.kit.key, crypto.SHA256, h[:])
		if err != nil {
			return req, err
		}
		fields["sign"], fields["sign_type"] = base64.StdEncoding.EncodeToString(sig), "SHA256WithRSA"
		signed, err := json.Marshal(fields)
		if err != nil {
			return req, err
		}
		body = string(signed)
	case "HMAC_HEADER":
		req.Headers.Set(cb.Header, callbackauth.HMACHex([]byte(body), s.kit.file.Config[cb.SecretKey]))
	case "REQUEST_URL":
		sent, _ := s.partner.seen()
		if len(sent) == 0 {
			return req, errors.New("no money request was sent")
		}
		var fields map[string]any
		_ = json.Unmarshal([]byte(sent[len(sent)-1]), &fields)
		raw, _ := fields[cb.URLField].(string)
		u, err := url.Parse(raw)
		if err != nil || raw == "" {
			return req, fmt.Errorf("the request has no callback URL in %s", cb.URLField)
		}
		req.Query = u.Query()
	default:
		return req, fmt.Errorf("unknown callback signing %q", cb.Sign)
	}
	req.Body = []byte(body)
	return req, nil
}

// ---------------------------------------------------------------------------
// The checks
// ---------------------------------------------------------------------------

func want(r domain.Result, err error, status string) error {
	if r.Status != status {
		return fmt.Errorf("status %s, want %s (%v)", r.Status, status, err)
	}
	return nil
}

func settles(status string) func(*subject) error {
	return func(s *subject) error {
		first, sendErr := s.send()
		r, err := s.final(first)
		if err != nil {
			return err
		}
		return want(r, sendErr, status)
	}
}

// settlesWithReference: the success must also carry the partner's reference,
// and the request must carry ours, or neither side can match the other.
func settlesWithReference(status string) func(*subject) error {
	return func(s *subject) error {
		first, sendErr := s.send()
		r, err := s.final(first)
		if err != nil {
			return err
		}
		if err := want(r, sendErr, status); err != nil {
			return err
		}
		if r.ExternalRef == "" {
			return errors.New("success without the partner's reference")
		}
		sent, _ := s.partner.seen()
		for _, body := range sent {
			if !strings.Contains(body, s.tc.ref()) && !strings.Contains(body, compact(s.tc.ref())) {
				return errors.New("the request does not carry our reference")
			}
		}
		return nil
	}
}

func refuses(s *subject) error {
	r, err := s.send()
	return want(r, err, failed)
}

// statusUnknown: the request may have arrived, so it is neither done nor failed.
func statusUnknown(s *subject) error {
	r, err := s.send()
	if sent, _ := s.partner.seen(); len(sent) == 0 {
		return fmt.Errorf("the money request was never sent (%v)", err)
	}
	return want(r, err, unknown)
}

func notAccepted(s *subject) error {
	r, err := s.send()
	if err == nil || (r.Status != unknown && r.Status != failed) {
		return fmt.Errorf("status %s err=%v with the partner down, want FAILED or UNKNOWN", r.Status, err)
	}
	return nil
}

// duplicate: sending the same operation twice must not look like a failure (the
// first one may still complete) nor like a second operation.
func duplicate(s *subject) error {
	a, err := s.send()
	if err != nil {
		return err
	}
	b, err := s.send()
	if b.Status == failed {
		return fmt.Errorf("the repeat is reported FAILED while the first may complete (%v)", err)
	}
	if b.ExternalRef != "" && b.ExternalRef != a.ExternalRef {
		return fmt.Errorf("the repeat got a new reference: %s, then %s", a.ExternalRef, b.ExternalRef)
	}
	return nil
}

func lateCallback(s *subject) error {
	if err := statusUnknown(s); err != nil {
		return err
	}
	ev, err := s.notify()
	return errors.Join(err, want(domain.Result{Status: ev.Status}, err, success))
}

// wrongAmount: the event must report what the partner says was paid, never
// what we asked for. payment-service then refuses it.
func wrongAmount(s *subject) error {
	if _, err := s.send(); err != nil {
		return err
	}
	cb := s.tc.Callback
	body := strings.Replace(string(cb.Body), cb.PaidAmount, otherAmount, 1)
	if cb.PaidAmount == "" || body == string(cb.Body) {
		return errors.New("the case must say how the paid amount is written in the callback")
	}
	req, err := s.callbackRequest(body)
	if err != nil {
		return err
	}
	ev, err := s.adapter.VerifyCallback(s.ctx, req)
	if cb.Sign == "" { // a recorded signature no longer fits the changed body
		return refusedSignature(err)
	}
	if err != nil || ev.PaidAmount != otherAmount {
		return fmt.Errorf("amount read as %q, want %s (%v)", ev.PaidAmount, otherAmount, err)
	}
	return nil
}

// forged: a callback changed on the way, or meant for another payment.
func forged(s *subject) error {
	if _, err := s.send(); err != nil {
		return err
	}
	req, err := s.callbackRequest(string(s.tc.Callback.Body))
	if err != nil {
		return err
	}
	other := uuid.NewString()
	change := func(v string) string {
		return strings.NewReplacer(s.tc.ref(), other, compact(s.tc.ref()), compact(other)).Replace(v)
	}
	body := []byte(change(string(req.Body)))
	changed := !bytes.Equal(body, req.Body)
	req.Body = body
	for _, vs := range req.Query {
		for i := range vs {
			changed = changed || change(vs[i]) != vs[i]
			vs[i] = change(vs[i])
		}
	}
	if !changed {
		return errors.New("our reference is nowhere in the callback")
	}
	_, err = s.adapter.VerifyCallback(s.ctx, req)
	return refusedSignature(err)
}

func refusedSignature(err error) error {
	if errors.Is(err, callbackauth.ErrInvalidSignature) || errors.Is(err, callbackauth.ErrMissingSignature) {
		return nil
	}
	return fmt.Errorf("a changed callback was not refused for its signature (err=%v)", err)
}

func invalidNumber(s *subject) error {
	r, err := s.sendTo("12")
	if sent, _ := s.partner.seen(); len(sent) > 0 {
		return errors.New("a payout to an impossible number was sent to the partner")
	}
	return want(r, err, failed)
}

func refundWithoutOriginal(s *subject) error {
	r, err := s.adapter.Refund(s.ctx, domain.RefundRequest{Ref: s.tc.ref(), Amount: s.tc.Amount, Currency: s.kit.file.Currency})
	return want(r, err, failed)
}

func answers(status string) func(*subject) error {
	return func(s *subject) error {
		externalRef := originalRef
		if s.kit.simulated() { // it answers only for operations it has seen
			s.op = domain.OpCollect
			r, err := s.send()
			if err != nil {
				return err
			}
			externalRef = r.ExternalRef
		}
		r, err := s.query(domain.OpCollect, externalRef)
		return want(r, err, status)
	}
}

// unresolved: an unknown reference proves nothing, so the operation stays open.
func unresolved(s *subject) error {
	r, err := s.query(domain.OpCollect, "NO-SUCH-REFERENCE")
	if r.Status != unknown && r.Status != domain.StatusPending {
		return fmt.Errorf("status %s for an unknown reference, want UNKNOWN or PENDING (%v)", r.Status, err)
	}
	return nil
}

func nameIs(match domain.NameMatch) func(*subject) error {
	return func(s *subject) error {
		c, ok := s.adapter.(domain.NameChecker)
		if !ok {
			return errors.New("the adapter lists NAME_CHECK but does not implement it")
		}
		r, err := c.NameCheck(s.ctx, domain.NameCheckRequest{Destination: s.party(s.tc.Msisdn), Name: s.tc.Name})
		if err != nil || r.Match != match {
			return fmt.Errorf("match %q, want %s (%v)", r.Match, match, err)
		}
		return nil
	}
}

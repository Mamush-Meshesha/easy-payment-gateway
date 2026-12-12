// Package conformance is the test kit every rail must pass before it takes LIVE
// money. It runs the production adapter against a partner's answers (cases/)
// and checks what matters for money: a refusal is FAILED, a lost answer is
// UNKNOWN, a forged callback is refused.
//
// Cases captured from the partner certify a rail. Cases written from
// documentation only catch regressions: they show what we believe the partner
// answers, not what it does answer.
package conformance

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"

	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
)

var ErrNoCases = errors.New("there are no conformance cases for this rail, scheme and currency")

type Outcome string

const (
	Pass    Outcome = "PASS"
	Fail    Outcome = "FAIL"
	Missing Outcome = "MISSING" // the partner's answer for this case is not known yet
)

type Result struct {
	Check      string
	Capability string
	Outcome    Outcome
	Recorded   bool // checked against an answer captured from the partner
	Detail     string
}

type Report struct {
	Results []Result
	// Certified lists the capabilities whose every check passed on recorded answers.
	Certified []string
}

// Run executes every check for what the adapter says it can do.
func Run(ctx context.Context, provider, scheme, currency string) (*Report, error) {
	files, err := loadCases()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(files, func(f caseFile) bool {
		return f.Provider == strings.ToLower(provider) && f.Scheme == strings.ToLower(scheme) && f.Currency == strings.ToUpper(currency)
	})
	if i < 0 {
		return nil, ErrNoCases
	}
	return run(ctx, files[i])
}

func run(ctx context.Context, f caseFile) (*Report, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	k := &kit{file: f, key: key}
	sub, err := k.subject(ctx, testCase{}, noFault)
	if err != nil {
		return nil, err
	}
	defer sub.close()
	can := sub.adapter.Capabilities()
	if !k.simulated() && !slices.Contains(can.Schemes, f.Scheme) {
		return nil, fmt.Errorf("%w: the adapter does not serve %s", ErrNoCases, f.Scheme)
	}

	rep := &Report{}
	for _, op := range can.Operations {
		proven := !k.simulated()
		ran := false
		for _, c := range checks {
			if c.capability != op {
				continue
			}
			r := k.one(ctx, c)
			if r == nil {
				continue
			}
			ran = true
			proven = proven && r.Outcome == Pass && r.Recorded
			rep.Results = append(rep.Results, *r)
		}
		if ran && proven {
			rep.Certified = append(rep.Certified, op)
		}
	}
	return rep, nil
}

type kit struct {
	file caseFile
	key  *rsa.PrivateKey // stands in for both our key and the partner's
}

// simulated: our own sandbox, which answers in process and can never be certified.
func (k *kit) simulated() bool { return strings.HasPrefix(k.file.Provider, integration.SandboxPrefix) }

func (k *kit) one(ctx context.Context, c check) *Result {
	tc, ok := k.file.Cases[c.uses]
	r := &Result{Check: c.name, Capability: c.capability, Recorded: ok && tc.RecordedAt != "", Outcome: Pass}
	switch {
	case !ok:
		r.Outcome, r.Detail = Missing, "no case "+c.uses
		return r
	case c.callback && tc.Callback == nil, c.fault != noFault && k.simulated():
		return nil // does not apply to this rail
	}
	s, err := k.subject(ctx, tc, c.fault)
	if err == nil {
		defer s.close()
		s.op = c.capability
		err = c.run(s)
		if _, problems := s.partner.seen(); err == nil && len(problems) > 0 {
			err = errors.New(strings.Join(problems, "; "))
		}
	}
	if err != nil {
		r.Outcome, r.Detail = Fail, err.Error()
	}
	return r
}

// subject is one adapter, freshly built from configuration, with its own partner.
type subject struct {
	kit     *kit
	ctx     context.Context
	op      string // capability under test
	tc      testCase
	adapter domain.ProviderAdapter
	partner *partner
	results *integration.MemoryResults
}

func (s *subject) close() { s.partner.close() }

func (k *kit) subject(ctx context.Context, tc testCase, f fault) (*subject, error) {
	p, err := startPartner(append(slices.Clone(k.file.Common), tc.HTTP...), f, tc.fill)
	if err != nil {
		return nil, err
	}
	s := &subject{kit: k, ctx: ctx, tc: tc, partner: p, results: integration.NewMemoryResults()}
	// Only the case file configures the adapter: nothing is read from the
	// environment, and no request can leave this machine.
	var problem error
	reg, err := integration.RegistryFromEnv(func(name string) string {
		v := k.file.Config[name]
		if strings.HasSuffix(name, "_BASE_URL") && v != "{{base}}" {
			problem = fmt.Errorf("%s must be {{base}}", name)
		}
		return k.config(v, p.url)
	})
	if err = errors.Join(problem, err); err == nil {
		env := "LIVE"
		if k.simulated() {
			env = "TEST"
		}
		s.adapter, err = reg.UseResultStore(s.results).For(k.file.Provider, env)
	}
	if err != nil {
		p.close()
		return nil, err
	}
	return s, nil
}

func (k *kit) config(v, base string) string {
	switch v {
	case "{{base}}":
		return base
	case "{{privateKey}}":
		return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k.key)}))
	case "{{publicKey}}":
		return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&k.key.PublicKey)}))
	}
	return v
}

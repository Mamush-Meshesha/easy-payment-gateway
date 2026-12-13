package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

// collectionRails asks routing-service which rails can collect p, best first,
// and points p at the first one. Without an answer the payment goes to the
// provider it already names: routing not configured or not reachable, or a
// method that is not in the catalog or has no certified rail yet. A LIVE
// cross-border payment has no such fallback. A refusal (method switched off,
// amount outside its limits) is returned as ErrRailRefused.
func (o *PaymentOrchestratorImpl) collectionRails(ctx context.Context, p *domain.Payment) (*domain.Rails, error) {
	named := &domain.Rails{}
	if o.routing == nil {
		return named, nil
	}
	req := domain.RailRequest{
		Method: cmp.Or(p.Scheme, p.PaymentMethod), Country: p.PayerCountry, Currency: p.Currency, Amount: p.Amount, Environment: p.Environment,
	}
	if p.ProviderID != nil && *p.ProviderID != uuid.Nil {
		req.ProviderID = p.ProviderID.String()
	}
	rails, err := o.routing.ResolveRails(ctx, req)
	switch {
	case errors.Is(err, domain.ErrRailRefused):
		return nil, err
	case err != nil && p.CorridorID != "" && !strings.EqualFold(p.Environment, "TEST"):
		return nil, fmt.Errorf("%w: %v", domain.ErrRailRefused, err)
	case err != nil:
		log.Printf("[ROUTING] payment %s keeps provider %s: %v", p.ID, p.ProviderID, err)
		return named, nil
	}
	if p.CorridorID != "" && p.Scheme != "" && !slices.Contains(rails.Codes, p.PaymentMethod) {
		// The corridor's provider collects, whatever else serves the payer's scheme.
		if !strings.EqualFold(p.Environment, "TEST") {
			return nil, fmt.Errorf("%w: %s does not collect %s", domain.ErrRailRefused, p.PaymentMethod, p.Scheme)
		}
		rails.Codes = []string{p.PaymentMethod} // a sandbox plays every scheme
	}
	o.useRail(p, rails.Codes[0])
	return rails, nil
}

// useRail points the payment at a rail. A cross-border payment's method is its
// collection provider; a domestic one keeps the method the payer chose.
func (o *PaymentOrchestratorImpl) useRail(p *domain.Payment, code string) {
	id := domain.ProviderIDForCode(code)
	p.ProviderID, p.ProviderRef = &id, ""
	if p.CorridorID != "" {
		p.PaymentMethod = code
	}
}

// collect starts the collection of p, which is PROCESSING and stored. It moves
// to the next rail only when a rail definitely refused before the payer could
// be debited. No answer, PENDING and UNKNOWN end the search: a second request
// could charge the payer twice. The next rail is stored before it is called, so
// callbacks and status queries go to the rail that was asked last.
func (o *PaymentOrchestratorImpl) collect(ctx context.Context, p *domain.Payment, rails *domain.Rails) (domain.ProviderResult, error) {
	number, err := p.PayerMsisdn.Number(ctx)
	if err != nil { // nothing was asked of the provider yet
		log.Printf("[COLLECT] payment %s: %v", p.ID, err)
		return domain.ProviderResult{Status: "FAILED"}, nil
	}
	payer := domain.Payer{Msisdn: number, Country: p.PayerCountry}
	for i := 0; ; i++ {
		start := time.Now()
		res, err := o.provider.InitiatePayment(ctx, p.ID, *p.ProviderID, p.Amount, p.Currency, p.Environment, payer, rails.Scheme)
		refused := err == nil && res.Status == "FAILED" && res.TryAnotherRail
		if i < len(rails.Codes) {
			o.routing.RecordRailResult(ctx, domain.RailResult{
				Rail: rails.Codes[i], Environment: p.Environment, OK: err == nil && res.Status != "UNKNOWN" && !refused, Latency: time.Since(start),
			})
		}
		if !refused || i+1 >= len(rails.Codes) {
			return res, err
		}
		next := rails.Codes[i+1]
		log.Printf("[ROUTING] payment %s: rail %s refused, trying %s", p.ID, rails.Codes[i], next)
		o.useRail(p, next)
		if err := o.transitionState(ctx, p, domain.StateProcessing, fmt.Sprintf("Rail %s refused, trying %s", rails.Codes[i], next), nil); err != nil {
			// Not stored, so the next rail must not be called. The last one refused.
			log.Printf("[ROUTING] payment %s: cannot store the next rail: %v", p.ID, err)
			return res, nil
		}
	}
}

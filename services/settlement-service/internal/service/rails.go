package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"payment-gateway/settlement-service/internal/domain"
)

// payoutRails asks routing-service which rails can make the payout, best first.
// When it has none, or does not answer, a mobile money payout goes to the
// provider its destination names. A bank destination names only a scheme, so it
// needs a rail: domain.ErrRailRefused when there is none, any other error when
// asking again later may help.
func (s *SettlementServiceImpl) payoutRails(ctx context.Context, p *domain.Payout) (*domain.Rails, error) {
	named := &domain.Rails{Codes: []string{p.ProviderCode}}
	bank := p.DestinationMethod == domain.MethodBank
	if bank {
		named = &domain.Rails{Scheme: p.ProviderCode, Codes: []string{""}} // TEST: provider-service plays the scheme
	}
	if s.rails == nil {
		return named, nil
	}
	rails, err := s.rails.ResolveRails(ctx, p)
	switch {
	case err == nil:
		return rails, nil
	case errors.Is(err, domain.ErrRailRefused):
		return nil, err
	case bank && errors.Is(err, domain.ErrNoRail):
		return nil, fmt.Errorf("%w: %v", domain.ErrRailRefused, err)
	case bank:
		return nil, err
	}
	log.Printf("[ROUTING] payout %s keeps provider %s: %v", p.ID, p.ProviderCode, err)
	return named, nil
}

// pay sends the payout, moving to the next rail only when a rail definitely
// refused and moved nothing. No answer, PENDING and UNKNOWN end the search: a
// second request could pay twice. Each rail is stored before it is called, so
// status queries go to the rail that was asked last.
func (s *SettlementServiceImpl) pay(ctx context.Context, p *domain.Payout, rails *domain.Rails) (domain.PayoutResult, error) {
	req := domain.PayoutRequest{
		ReferenceID: p.ID.String(), Amount: p.Amount, Currency: p.Currency, Environment: p.Environment,
		Method: p.DestinationMethod, Scheme: rails.Scheme, Country: p.DestinationCountry,
		Account: p.DestinationToken, BankCode: p.DestinationBank, AccountName: p.DestinationName,
	}
	last := domain.PayoutResult{Status: domain.ProviderStatusFailed}
	for i, rail := range rails.Codes {
		if err := s.repo.SetPayoutRail(ctx, p.ID, rail); err != nil {
			// Not stored, so this rail must not be called; nothing has been paid.
			return last, fmt.Errorf("store rail %q: %w", rail, err)
		}
		p.Rail, req.Rail = rail, rail
		start := time.Now()
		res, err := s.provider.InitiatePayout(ctx, req)
		refused := err == nil && res.Status == domain.ProviderStatusFailed && res.TryAnotherRail
		if s.rails != nil && rail != "" {
			s.rails.RecordRailResult(ctx, rail, p.Environment, err == nil && res.Status != domain.ProviderStatusUnknown && !refused, time.Since(start))
		}
		if !refused {
			return res, err
		}
		if i+1 < len(rails.Codes) {
			log.Printf("[ROUTING] payout %s: rail %s refused, trying %s", p.ID, rail, rails.Codes[i+1])
		}
		last = res
	}
	return last, nil
}

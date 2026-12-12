package engine

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// ErrNoOfficialRate: the law wants the official rate on the quote, and its
// source has no fresh one.
var ErrNoOfficialRate = errors.New("no fresh official rate")

// OfficialRate is the rate an official source (a central bank) gives for a
// conversion. It is shown next to the locked rate and does not change it.
type OfficialRate struct {
	Currency string `json:"currency"` // whose official rate it is
	Source   string `json:"source"`
	Rate     string `json:"rate"`
}

// officialRate is what the source itself says about src→tgt. A central bank
// often gives its currency against the pivot only; the other half then comes
// from the market.
func (e *FXEngine) officialRate(src, tgt string, o OfficialRate) (*big.Rat, error) {
	cur, source := strings.ToUpper(o.Currency), strings.ToLower(strings.TrimSpace(o.Source))
	missing := fmt.Errorf("%w: %s from %s", ErrNoOfficialRate, cur, source)
	if cur != src && cur != tgt {
		return nil, missing
	}
	rate, err := e.readingOf(source, src, tgt)
	if rate != nil || err != nil {
		return rate, err
	}
	pivot := e.cfg.Pivot
	if pivot == "" || pivot == src || pivot == tgt {
		return nil, missing
	}
	var own *big.Rat
	var rest *Quote
	if cur == src {
		if own, err = e.readingOf(source, src, pivot); err == nil && own != nil {
			rest, err = e.direct(pivot, tgt)
		}
	} else {
		if own, err = e.readingOf(source, pivot, tgt); err == nil && own != nil {
			rest, err = e.direct(src, pivot)
		}
	}
	if err != nil {
		return nil, err
	}
	if own == nil {
		return nil, missing
	}
	return own.Mul(own, rest.BaseRate), nil
}

// readingOf is one source's fresh rate for src→tgt, or nil.
func (e *FXEngine) readingOf(source, src, tgt string) (*big.Rat, error) {
	m, err := e.market(src, tgt)
	if errors.Is(err, ErrUnsupportedCurrencyPair) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, r := range m.readings {
		if r.Source == source && r.State != ReadingStale {
			return new(big.Rat).Set(r.Rate), nil // an outlier too: it is official, whatever the market says
		}
	}
	return nil, nil
}

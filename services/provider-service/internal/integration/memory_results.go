package integration

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"payment-gateway/provider-service/internal/domain"
)

// MemoryResults is an AsyncResultStore for tests and the conformance kit.
type MemoryResults struct {
	mu sync.Mutex
	m  map[string]domain.AsyncResult
}

func NewMemoryResults() *MemoryResults { return &MemoryResults{m: map[string]domain.AsyncResult{}} }

func (s *MemoryResults) Save(_ context.Context, r *domain.AsyncResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[r.Ref]; !ok {
		s.m[r.Ref] = *r
	}
	return nil
}

func (s *MemoryResults) Get(_ context.Context, ref string) (*domain.AsyncResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.m[ref]; ok {
		return &r, nil
	}
	return nil, nil
}

func (s *MemoryResults) Booked(_ context.Context, provider, currency string, before time.Time) ([]domain.AsyncResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.AsyncResult
	for _, r := range s.m {
		if r.Provider == provider && r.Currency == currency && r.Status == domain.StatusSuccess && r.ReceivedAt.Before(before) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b domain.AsyncResult) int {
		return cmp.Or(a.ReceivedAt.Compare(b.ReceivedAt), cmp.Compare(a.Ref, b.Ref))
	})
	return out, nil
}

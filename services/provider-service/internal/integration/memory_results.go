package integration

import (
	"context"
	"sync"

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

package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"payment-gateway/dispute-service/internal/domain"
	"payment-gateway/dispute-service/internal/service"
)

// memRepo keeps disputes in memory; only what the handler uses is implemented.
type memRepo struct {
	domain.DisputeRepository
	disputes map[uuid.UUID]*domain.Dispute
}

func (r *memRepo) GetDispute(id uuid.UUID) (*domain.Dispute, error) {
	if d, ok := r.disputes[id]; ok {
		return d, nil
	}
	return nil, domain.ErrDisputeNotFound
}

func (r *memRepo) ListEvidence(uuid.UUID) ([]*domain.Evidence, error) { return nil, nil }

func (r *memRepo) TransitionStatus(id uuid.UUID, from []domain.DisputeStatus, to domain.DisputeStatus) (bool, error) {
	d := r.disputes[id]
	for _, f := range from {
		if d != nil && d.Status == f {
			d.Status = to
			return true, nil
		}
	}
	return false, nil
}

func (r *memRepo) ListDisputes(m uuid.UUID, env string, _, _ int) ([]*domain.Dispute, int64, error) {
	var out []*domain.Dispute
	for _, d := range r.disputes {
		if d.MerchantID == m && d.Environment == env {
			out = append(out, d)
		}
	}
	return out, int64(len(out)), nil
}

func TestDisputeAPI_IsScopedToMerchantAndEnvironment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	owner, other := uuid.New(), uuid.New()
	d := &domain.Dispute{ID: uuid.New(), MerchantID: owner, Environment: "TEST", Status: domain.DisputeStatusNeedsResponse}
	repo := &memRepo{disputes: map[uuid.UUID]*domain.Dispute{d.ID: d}}
	h := NewDisputeHandler(service.NewDisputeOrchestrator(repo, nil, nil, nil), repo)

	r := gin.New()
	r.GET("/disputes", h.ListDisputes)
	r.GET("/disputes/:id", h.GetDispute)
	r.POST("/disputes/:id/accept", h.AcceptDispute)

	call := func(method, path string, merchant uuid.UUID, env string) int {
		req := httptest.NewRequest(method, path, nil)
		if merchant != uuid.Nil {
			req.Header.Set("X-Merchant-Id", merchant.String())
		}
		req.Header.Set("X-Environment", env)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	path := "/disputes/" + d.ID.String()

	cases := []struct {
		name     string
		method   string
		path     string
		merchant uuid.UUID
		env      string
		want     int
	}{
		{"list without merchant", http.MethodGet, "/disputes", uuid.Nil, "TEST", http.StatusBadRequest},
		{"list without environment", http.MethodGet, "/disputes", owner, "", http.StatusBadRequest},
		{"list own", http.MethodGet, "/disputes", owner, "TEST", http.StatusOK},
		{"another merchant's dispute", http.MethodGet, path, other, "TEST", http.StatusNotFound},
		{"own dispute in the other environment", http.MethodGet, path, owner, "LIVE", http.StatusNotFound},
		{"another merchant cannot accept", http.MethodPost, path + "/accept", other, "TEST", http.StatusNotFound},
		{"own dispute", http.MethodGet, path, owner, "TEST", http.StatusOK},
		{"accept", http.MethodPost, path + "/accept", owner, "TEST", http.StatusOK},
		{"accept again", http.MethodPost, path + "/accept", owner, "TEST", http.StatusConflict},
	}
	for _, c := range cases {
		if got := call(c.method, c.path, c.merchant, c.env); got != c.want {
			t.Errorf("%s: want %d, got %d", c.name, c.want, got)
		}
	}
}

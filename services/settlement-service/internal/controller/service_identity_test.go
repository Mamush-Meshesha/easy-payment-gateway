package handler

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
)

func tlsFor(spiffe string) *tls.ConnectionState {
	u, _ := url.Parse(spiffe)
	cert := &x509.Certificate{URIs: []*url.URL{u}}
	return &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{cert}}}
}

func TestRequireServiceIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", RequireServiceIdentity("admin-service"), func(c *gin.Context) { c.Status(http.StatusOK) })

	cases := []struct {
		name string
		tls  *tls.ConnectionState
		want int
	}{
		{"no TLS", nil, http.StatusUnauthorized},
		{"TLS without verified chain", &tls.ConnectionState{}, http.StatusUnauthorized},
		{"foreign trust domain", tlsFor("spiffe://other/ns/local/sa/admin-service"), http.StatusUnauthorized},
		{"service not allowed", tlsFor("spiffe://payment-gateway/ns/local/sa/payment-service"), http.StatusForbidden},
		{"allowed service", tlsFor("spiffe://payment-gateway/ns/local/sa/admin-service"), http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			req.TLS = tc.tls
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}

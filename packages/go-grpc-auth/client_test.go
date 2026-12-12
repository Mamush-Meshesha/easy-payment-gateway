package grpcauth

import (
	"errors"
	"testing"
)

func TestMissingCertificatesNeedExplicitDevOptIn(t *testing.T) {
	cases := []struct {
		name, allow, env string
		wantPlaintext    bool
	}{
		{"nothing set", "", "", false},
		{"opt-in in development", "true", "development", true},
		{"opt-in with no environment", "true", "", true},
		{"opt-in refused in staging", "true", "staging", false},
		{"opt-in refused in production", "true", "PRODUCTION", false},
		{"other value is not an opt-in", "yes", "development", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ALLOW_INSECURE_GRPC", c.allow)
			t.Setenv("ENVIRONMENT", c.env)
			for _, load := range []func(string, string, string) (interface{}, error){
				func(a, b, k string) (interface{}, error) { return LoadTLSCredentials(a, b, k) },
				func(a, b, k string) (interface{}, error) { return LoadServerTLSCredentials(a, b, k) },
			} {
				creds, err := load("", "", "")
				if c.wantPlaintext && (err != nil || creds == nil) {
					t.Fatalf("want plaintext credentials, got %v", err)
				}
				if !c.wantPlaintext && !errors.Is(err, ErrTLSRequired) {
					t.Fatalf("want ErrTLSRequired, got %v", err)
				}
			}
			if _, err := NewServerFromEnv(GlobalPolicy); c.wantPlaintext != (err == nil) {
				t.Fatalf("NewServerFromEnv: plaintext=%v err=%v", c.wantPlaintext, err)
			}
		})
	}
}

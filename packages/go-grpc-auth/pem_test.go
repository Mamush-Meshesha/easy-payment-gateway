package grpcauth

import (
	"os"
	"testing"
)

// MTLS_* settings work as file paths (compose) and as PEM contents (ECS).
func TestLoadersAcceptPathsAndPEMContents(t *testing.T) {
	const dir = "../../infra/certs/"
	ca, cert, key := dir+"ca.crt", dir+"payment-service.crt", dir+"payment-service.key"
	if _, err := os.Stat(ca); err != nil {
		t.Skip("dev certificates not generated")
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }

	for name, args := range map[string][3]string{
		"paths":    {ca, cert, key},
		"contents": {read(ca), read(cert), read(key)},
	} {
		if _, err := LoadTLSCredentials(args[0], args[1], args[2]); err != nil {
			t.Errorf("%s: client: %v", name, err)
		}
		if _, err := LoadServerTLSCredentials(args[0], args[1], args[2]); err != nil {
			t.Errorf("%s: server: %v", name, err)
		}
		if _, err := LoadHTTPServerMTLSConfig(args[0], args[1], args[2]); err != nil {
			t.Errorf("%s: https: %v", name, err)
		}
	}
	if _, err := LoadTLSCredentials("-----BEGIN CERTIFICATE-----\nnot base64\n-----END CERTIFICATE-----", cert, key); err == nil {
		t.Error("garbage CA contents must fail")
	}
}

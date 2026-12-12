package grpcauth

import (
	"os"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

// NewSecureServerOptions returns the gRPC ServerOptions that wire up, in order:
//  1. mTLS transport credentials
//  2. OTel stats handler (extracts trace context from incoming metadata before the interceptor fires)
//  3. AuthInterceptor (S2S SPIFFE + RequestContext extraction + Business Auth helpers)
//
// The OTel stats handler runs at the transport level — before unary interceptors —
// so the span is correctly available in context when the auth interceptor executes.
func NewSecureServerOptions(
	caCertPath, certPath, keyPath string,
	policy PolicyFunc,
) ([]grpc.ServerOption, error) {
	creds, err := LoadServerTLSCredentials(caCertPath, certPath, keyPath)
	if err != nil {
		return nil, err
	}

	return []grpc.ServerOption{
		grpc.Creds(creds),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.UnaryInterceptor(AuthInterceptor(policy)),
	}, nil
}

// NewSecureClientOptions returns gRPC DialOptions that wire up:
//  1. mTLS client credentials
//  2. OTel stats handler (injects traceparent into outgoing metadata automatically)
func NewSecureClientOptions(
	caCertPath, certPath, keyPath string,
) ([]grpc.DialOption, error) {
	creds, err := LoadTLSCredentials(caCertPath, certPath, keyPath)
	if err != nil {
		return nil, err
	}

	return []grpc.DialOption{
		grpc.WithTransportCredentials(creds),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	}, nil
}

// NewServerFromEnv builds the gRPC server every service uses: mTLS from
// MTLS_CA_CERT / MTLS_SERVER_CERT / MTLS_SERVER_KEY with the policy enforced.
// Missing or unreadable certificates are an error. Plaintext is used only when
// InsecureAllowed() (development), and then without SPIFFE identities.
func NewServerFromEnv(policy PolicyFunc, opts ...grpc.ServerOption) (*grpc.Server, error) {
	creds, err := LoadServerTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, err
	}
	if os.Getenv("MTLS_CA_CERT") == "" {
		// InsecureAllowed() was true, or LoadServerTLSCredentials would have failed.
		return grpc.NewServer(append(opts, grpc.Creds(creds), grpc.UnaryInterceptor(InsecureInterceptor()))...), nil
	}
	return grpc.NewServer(append(opts, grpc.Creds(creds), grpc.UnaryInterceptor(AuthInterceptor(policy)))...), nil
}

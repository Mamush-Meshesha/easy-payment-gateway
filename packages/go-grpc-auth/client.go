package grpcauth

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ErrTLSRequired: no CA certificate was configured and plaintext gRPC is not allowed.
var ErrTLSRequired = errors.New("grpc: mTLS certificates are required (set MTLS_CA_CERT, or ALLOW_INSECURE_GRPC=true outside staging/production)")

// InsecureAllowed reports whether plaintext gRPC may be used: only when
// ALLOW_INSECURE_GRPC=true and the environment is not staging or production.
// Anything else needs mTLS, so a missing setting can never turn TLS off.
func InsecureAllowed() bool {
	if os.Getenv("ALLOW_INSECURE_GRPC") != "true" {
		return false
	}
	env := strings.ToLower(os.Getenv("ENVIRONMENT"))
	return env != "production" && env != "staging"
}

func plaintextOrError() (credentials.TransportCredentials, error) {
	if InsecureAllowed() {
		return insecure.NewCredentials(), nil
	}
	return nil, ErrTLSRequired
}

// LoadTLSCredentials creates mTLS credentials using the given paths.
func LoadTLSCredentials(caCertFile, clientCertFile, clientKeyFile string) (credentials.TransportCredentials, error) {
	if caCertFile == "" {
		return plaintextOrError()
	}
	// Load certificate of the CA who signed server's certificate
	caCert, err := ReadPEM(caCertFile)
	if err != nil {
		return nil, fmt.Errorf("could not read CA certificate: %w", err)
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to append CA certificate")
	}

	// Load client's certificate and private key
	clientCert, err := loadKeyPair(clientCertFile, clientKeyFile)
	if err != nil {
		return nil, fmt.Errorf("could not load client key pair: %w", err)
	}

	// Create the credentials and return it
	config := &tls.Config{
		Certificates: []tls.Certificate{clientCert},
		RootCAs:      certPool,
	}

	return credentials.NewTLS(config), nil
}

// LoadServerTLSCredentials creates mTLS credentials for a server.
func LoadServerTLSCredentials(caCertFile, serverCertFile, serverKeyFile string) (credentials.TransportCredentials, error) {
	if caCertFile == "" {
		return plaintextOrError()
	}
	// Load certificate of the CA who signed client's certificate
	caCert, err := ReadPEM(caCertFile)
	if err != nil {
		return nil, fmt.Errorf("could not read CA certificate: %w", err)
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to append CA certificate")
	}

	// Load server's certificate and private key
	serverCert, err := loadKeyPair(serverCertFile, serverKeyFile)
	if err != nil {
		return nil, fmt.Errorf("could not load server key pair: %w", err)
	}

	// Create the credentials and return it
	config := &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    certPool,
	}

	return credentials.NewTLS(config), nil
}

// LoadHTTPServerMTLSConfig builds a TLS config for an internal HTTPS listener
// that only accepts clients with a certificate signed by our CA. Use
// IdentityFromTLSState on the request to decide which service is calling.
func LoadHTTPServerMTLSConfig(caCertFile, serverCertFile, serverKeyFile string) (*tls.Config, error) {
	if caCertFile == "" || serverCertFile == "" || serverKeyFile == "" {
		return nil, ErrTLSRequired
	}
	cert, err := loadKeyPair(serverCertFile, serverKeyFile)
	if err != nil {
		return nil, fmt.Errorf("load server certificate: %w", err)
	}
	ca, err := ReadPEM(caCertFile)
	if err != nil {
		return nil, fmt.Errorf("read CA certificate: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("CA certificate is not valid PEM")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// ReadPEM returns PEM data from an MTLS_* setting, which is either a file path
// (local and docker compose) or the PEM itself (ECS injects it from Secrets
// Manager). Contents are recognised by the PEM header.
func ReadPEM(pathOrPEM string) ([]byte, error) {
	if strings.HasPrefix(strings.TrimSpace(pathOrPEM), "-----BEGIN ") {
		return []byte(pathOrPEM), nil
	}
	return os.ReadFile(pathOrPEM)
}

func loadKeyPair(certPathOrPEM, keyPathOrPEM string) (tls.Certificate, error) {
	certPEM, err := ReadPEM(certPathOrPEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyPEM, err := ReadPEM(keyPathOrPEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(certPEM, keyPEM)
}

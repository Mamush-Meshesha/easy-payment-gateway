// Unit/e2e tests never dial real services: run every gRPC client and server
// in plaintext test mode, the same on a laptop, in a container and in CI.
// Production keeps the fail-closed mTLS rule (see packages/ts-grpc-auth).
process.env.NODE_ENV = 'test';
process.env.ALLOW_INSECURE_GRPC = 'true';
// Deterministic 32-byte test key (64 hex chars) for AES-256-GCM webhook secret encryption unit tests.
process.env.WEBHOOK_SECRET_ENCRYPTION_KEY =
  '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
for (const name of ['MTLS_CA_CERT', 'MTLS_SERVER_CERT', 'MTLS_SERVER_KEY', 'MTLS_CLIENT_CERT', 'MTLS_CLIENT_KEY']) {
  delete process.env[name];
}

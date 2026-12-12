import * as grpc from '@grpc/grpc-js';
import * as fs from 'fs';
import { TLSSocket } from 'tls';
import { RequestContext } from '@payment-gateway/protobuf/dist/generated/context';

export { RequestContext } from '@payment-gateway/protobuf/dist/generated/context';

export interface Identity {
  environment: string;
  serviceName: string;
}

export type PolicyFunc = (identity: Identity, fullMethod: string) => boolean;

// ─── Context Metadata Key ───────────────────────────────────────────────────
export const REQUEST_CONTEXT_METADATA_KEY = 'x-request-context';

/**
 * Serializes a RequestContext into a base64-encoded JSON string to inject into gRPC metadata.
 */
export function serializeRequestContext(ctx: RequestContext): string {
  const json = JSON.stringify(RequestContext.toJSON(ctx));
  return Buffer.from(json).toString('base64');
}

/**
 * Deserializes a RequestContext from a base64-encoded JSON string in gRPC metadata.
 * Returns null if not present.
 */
export function deserializeRequestContext(metadata: grpc.Metadata): RequestContext | null {
  const vals = metadata.get(REQUEST_CONTEXT_METADATA_KEY);
  if (!vals || vals.length === 0) {
    return null;
  }
  const raw = vals[0] as string;
  const decoded = Buffer.from(raw, 'base64').toString('utf-8');
  return RequestContext.fromJSON(JSON.parse(decoded));
}

/**
 * Business Authorization helper.
 * Enforces tenant isolation: USER context MUST match the targetMerchantId.
 */
export function requireMerchant(reqCtx: RequestContext | null, targetMerchantId: string): void {
  if (!reqCtx) {
    throw Object.assign(new Error('Missing request context for business authorization'), {
      code: grpc.status.INTERNAL,
    });
  }
  if (reqCtx.authType === 'USER') {
    if (reqCtx.merchantId !== targetMerchantId) {
      throw Object.assign(
        new Error(`Unauthorized tenant access: user belongs to merchant ${reqCtx.merchantId}, requested ${targetMerchantId}`),
        { code: grpc.status.PERMISSION_DENIED }
      );
    }
  }
}

// ─── Identity ────────────────────────────────────────────────────────────────

/**
 * Extracts SPIFFE identity from a gRPC call.
 */
export function extractIdentity(call: grpc.ServerUnaryCall<any, any>): Identity {
  const socket = (call as any).call?.stream?.session?.socket as TLSSocket | undefined;
  if (!socket || typeof socket.getPeerCertificate !== 'function') {
    // Without TLS there is no proof of who is calling: a caller name in the
    // metadata is only trusted in an explicitly allowed development setup.
    if (!insecureGrpcAllowed()) {
      throw new Error('mTLS is required: the connection has no client certificate');
    }
    const reqCtx = deserializeRequestContext(call.metadata);
    if (reqCtx && reqCtx.callerService) {
      return {
        environment: reqCtx.environment || 'LIVE',
        serviceName: reqCtx.callerService
      };
    }
    return {
      environment: 'LIVE',
      serviceName: 'insecure-caller'
    };
  }

  const cert = socket.getPeerCertificate();
  if (!cert || Object.keys(cert).length === 0) {
    throw new Error('Client certificate not found');
  }

  const san = cert.subjectaltname;
  if (!san) {
    throw new Error('No Subject Alternative Name (SAN) found in certificate');
  }

  const uris = san.split(', ').filter(s => s.startsWith('URI:spiffe://'));
  if (uris.length === 0) {
    throw new Error('No SPIFFE URI found in certificate SAN');
  }
  if (uris.length > 1) {
    throw new Error('Multiple SPIFFE URIs found in certificate');
  }

  const spiffeUri = uris[0].replace('URI:', '');
  const url = new URL(spiffeUri);

  if (url.hostname !== 'payment-gateway') {
    throw new Error(`Invalid SPIFFE trust domain: ${url.hostname}`);
  }

  const parts = url.pathname.replace(/^\/|\/$/g, '').split('/');
  if (parts.length !== 4 || parts[0] !== 'ns' || parts[2] !== 'sa') {
    throw new Error(`Invalid SPIFFE path format: ${url.pathname}`);
  }

  return {
    environment: parts[1],
    serviceName: parts[3]
  };
}

// ─── TLS Credential Factories ─────────────────────────────────────────────────

/**
 * Plaintext gRPC is allowed only with ALLOW_INSECURE_GRPC=true outside staging
 * and production (ENVIRONMENT or NODE_ENV). Anything else needs mTLS, so a
 * missing setting can never turn TLS off. Same rule as go-grpc-auth.
 */
export function insecureGrpcAllowed(): boolean {
  if (process.env.ALLOW_INSECURE_GRPC !== 'true') return false;
  const env = (process.env.ENVIRONMENT || process.env.NODE_ENV || '').toLowerCase();
  return env !== 'production' && env !== 'staging';
}

const TLS_REQUIRED =
  'gRPC mTLS certificates are required (MTLS_CA_CERT, MTLS_SERVER_CERT, MTLS_SERVER_KEY), or ALLOW_INSECURE_GRPC=true outside staging/production';

function certPaths(): [string, string, string] | null {
  const ca = process.env.MTLS_CA_CERT;
  const cert = process.env.MTLS_CLIENT_CERT || process.env.MTLS_SERVER_CERT;
  const key = process.env.MTLS_CLIENT_KEY || process.env.MTLS_SERVER_KEY;
  return ca && cert && key ? [ca, cert, key] : null;
}

/** Server credentials from MTLS_* env. Throws when certificates are missing or unreadable, unless plaintext is allowed. */
export function serverCredentialsFromEnv(): grpc.ServerCredentials {
  const ca = process.env.MTLS_CA_CERT;
  const cert = process.env.MTLS_SERVER_CERT;
  const key = process.env.MTLS_SERVER_KEY;
  if (ca && cert && key) return createServerCredentials(ca, cert, key);
  if (insecureGrpcAllowed()) return grpc.ServerCredentials.createInsecure();
  throw new Error(TLS_REQUIRED);
}

/** Client credentials from MTLS_* env. Throws when certificates are missing or unreadable, unless plaintext is allowed. */
export function clientCredentialsFromEnv(): grpc.ChannelCredentials {
  const paths = certPaths();
  if (paths) return createClientCredentials(...paths);
  if (insecureGrpcAllowed()) return grpc.credentials.createInsecure();
  throw new Error(TLS_REQUIRED);
}

/**
 * PEM data from an MTLS_* setting: a file path (local, docker compose) or the
 * PEM itself (ECS injects it from Secrets Manager), told apart by the header.
 */
export function readPem(pathOrPem: string): Buffer {
  return pathOrPem.trimStart().startsWith('-----BEGIN ') ? Buffer.from(pathOrPem) : fs.readFileSync(pathOrPem);
}

/** True when the setting holds PEM contents or names an existing file. */
export function pemAvailable(pathOrPem: string | undefined): boolean {
  return !!pathOrPem && (pathOrPem.trimStart().startsWith('-----BEGIN ') || fs.existsSync(pathOrPem));
}

export function createServerCredentials(caCertPath: string, serverCertPath: string, serverKeyPath: string): grpc.ServerCredentials {
  const caCert = readPem(caCertPath);
  const serverCert = readPem(serverCertPath);
  const serverKey = readPem(serverKeyPath);

  return grpc.ServerCredentials.createSsl(caCert, [{
    cert_chain: serverCert,
    private_key: serverKey
  }], true);
}

export function createClientCredentials(caCertPath: string, clientCertPath: string, clientKeyPath: string): grpc.ChannelCredentials {
  const caCert = readPem(caCertPath);
  const clientCert = readPem(clientCertPath);
  const clientKey = readPem(clientKeyPath);

  return grpc.credentials.createSsl(caCert, clientKey, clientCert);
}

// ─── Interceptor ─────────────────────────────────────────────────────────────

export function applyAuthInterceptor<ReqT, ResT>(
  handler: grpc.handleUnaryCall<ReqT, ResT>,
  policy: PolicyFunc,
  fullMethod: string
): grpc.handleUnaryCall<ReqT, ResT> {
  return (call, callback) => {
    let identity: Identity;
    try {
      identity = extractIdentity(call);
    } catch (err: any) {
      callback({ code: grpc.status.UNAUTHENTICATED, message: `authentication failed: ${err.message}` }, null);
      return;
    }

    if (!policy(identity, fullMethod)) {
      // An unidentified caller is let through only in an allowed plaintext dev setup.
      if (!(identity.serviceName === 'insecure-caller' && insecureGrpcAllowed())) {
        callback({ code: grpc.status.PERMISSION_DENIED, message: `service ${identity.serviceName} is not authorized to call ${fullMethod}` }, null);
        return;
      }
    }

    // Extract and validate RequestContext
    const reqCtx = deserializeRequestContext(call.metadata);
    if (reqCtx && reqCtx.callerService && reqCtx.callerService !== identity.serviceName) {
      callback({ code: grpc.status.PERMISSION_DENIED, message: `context spoofing detected: caller_service ${reqCtx.callerService} does not match SPIFFE identity ${identity.serviceName}` }, null);
      return;
    }

    // Attach context to call object for business handlers
    (call as any).requestContext = reqCtx;

    handler(call, callback);
  };
}



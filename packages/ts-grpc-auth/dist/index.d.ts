import * as grpc from '@grpc/grpc-js';
import { RequestContext } from '@payment-gateway/protobuf/dist/generated/context';
export { RequestContext } from '@payment-gateway/protobuf/dist/generated/context';
export interface Identity {
    environment: string;
    serviceName: string;
}
export type PolicyFunc = (identity: Identity, fullMethod: string) => boolean;
export declare const REQUEST_CONTEXT_METADATA_KEY = "x-request-context";
/**
 * Serializes a RequestContext into a base64-encoded JSON string to inject into gRPC metadata.
 */
export declare function serializeRequestContext(ctx: RequestContext): string;
/**
 * Deserializes a RequestContext from a base64-encoded JSON string in gRPC metadata.
 * Returns null if not present.
 */
export declare function deserializeRequestContext(metadata: grpc.Metadata): RequestContext | null;
/**
 * Business Authorization helper.
 * Enforces tenant isolation: USER context MUST match the targetMerchantId.
 */
export declare function requireMerchant(reqCtx: RequestContext | null, targetMerchantId: string): void;
/**
 * Extracts SPIFFE identity from a gRPC call.
 */
export declare function extractIdentity(call: grpc.ServerUnaryCall<any, any>): Identity;
/**
 * Plaintext gRPC is allowed only with ALLOW_INSECURE_GRPC=true outside staging
 * and production (ENVIRONMENT or NODE_ENV). Anything else needs mTLS, so a
 * missing setting can never turn TLS off. Same rule as go-grpc-auth.
 */
export declare function insecureGrpcAllowed(): boolean;
/** Server credentials from MTLS_* env. Throws when certificates are missing or unreadable, unless plaintext is allowed. */
export declare function serverCredentialsFromEnv(): grpc.ServerCredentials;
/** Client credentials from MTLS_* env. Throws when certificates are missing or unreadable, unless plaintext is allowed. */
export declare function clientCredentialsFromEnv(): grpc.ChannelCredentials;
/**
 * PEM data from an MTLS_* setting: a file path (local, docker compose) or the
 * PEM itself (ECS injects it from Secrets Manager), told apart by the header.
 */
export declare function readPem(pathOrPem: string): Buffer;
/** True when the setting holds PEM contents or names an existing file. */
export declare function pemAvailable(pathOrPem: string | undefined): boolean;
export declare function createServerCredentials(caCertPath: string, serverCertPath: string, serverKeyPath: string): grpc.ServerCredentials;
export declare function createClientCredentials(caCertPath: string, clientCertPath: string, clientKeyPath: string): grpc.ChannelCredentials;
export declare function applyAuthInterceptor<ReqT, ResT>(handler: grpc.handleUnaryCall<ReqT, ResT>, policy: PolicyFunc, fullMethod: string): grpc.handleUnaryCall<ReqT, ResT>;

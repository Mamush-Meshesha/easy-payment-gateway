import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "provider";
export interface ProviderInfo {
    id: string;
    code: string;
    name: string;
    /** ISO 3166-1 alpha-2; empty = international */
    country: string;
    /** ACTIVE or INACTIVE */
    status: string;
    /** currencies it collects */
    currencies: string[];
    supportsRefund: boolean;
    /** configured for LIVE payments (PROVIDERS_ENABLED) */
    liveEnabled: boolean;
    /** TEST payments go to its sandbox, not the generic mock */
    sandbox: boolean;
    /** why it was last paused or resumed */
    statusReason: string;
    /** unix ms; 0 = never changed */
    statusChangedAt: number;
    /** user id of the admin who changed it */
    statusChangedBy: string;
    /**
     * What its adapter can do: COLLECT, PAYOUT, REFUND, QUERY, NAME_CHECK, BALANCE.
     * Empty when the provider is only simulated.
     */
    operations: string[];
    /** scheme codes it serves (routing catalog) */
    schemes: string[];
    /** operations finish later (PENDING first) */
    async: boolean;
    /** 0 = not stated by the provider */
    refundWindowDays: number;
}
export interface GetBalanceRequest {
    /** id or code */
    providerId: string;
    /** TEST or LIVE */
    environment: string;
}
export interface CurrencyBalance {
    currency: string;
    /** minor units */
    amount: number;
}
export interface GetBalanceResponse {
    balances: CurrencyBalance[];
}
export interface RunConformanceRequest {
    /** code */
    providerId: string;
    /** scheme code of the routing catalog */
    scheme: string;
    currency: string;
}
export interface ConformanceCheck {
    name: string;
    capability: string;
    /** PASS | FAIL | MISSING (the partner's answer is not known yet) */
    outcome: string;
    /** checked against an answer captured from the partner */
    recorded: boolean;
    detail: string;
}
export interface RunConformanceResponse {
    checks: ConformanceCheck[];
    /** Capabilities whose every check passed on recorded answers. */
    certifiedCapabilities: string[];
}
/** A callback exactly as received over HTTP. */
export interface VerifyCallbackRequest {
    /** id or code */
    providerId: string;
    body: Buffer;
    headers: {
        [key: string]: string;
    };
    /** raw query string */
    query: string;
}
export interface VerifyCallbackRequest_HeadersEntry {
    key: string;
    value: string;
}
export interface VerifyCallbackResponse {
    outcome: VerifyCallbackResponse_Outcome;
    /** provider whose key verified the callback */
    providerId: string;
    /** our payment id */
    reference: string;
    /** SUCCESS or FAILED */
    status: string;
    /** provider's transaction reference */
    externalRef: string;
    /** major units, exactly as sent; empty = not sent */
    paidAmount: string;
    /** empty = not sent */
    currency: string;
    /** JSON body the provider expects when we accept the callback */
    ackAccepted: string;
    /** ... and when we refuse it; empty = no fixed format */
    ackRejected: string;
}
export declare enum VerifyCallbackResponse_Outcome {
    OUTCOME_UNSPECIFIED = 0,
    VERIFIED = 1,
    /** INVALID_SIGNATURE - missing or wrong */
    INVALID_SIGNATURE = 2,
    MALFORMED = 3,
    /** UNAVAILABLE - provider or its key not configured: it should deliver again later */
    UNAVAILABLE = 4,
    UNKNOWN_PROVIDER = 5,
    UNRECOGNIZED = -1
}
export declare function verifyCallbackResponse_OutcomeFromJSON(object: any): VerifyCallbackResponse_Outcome;
export declare function verifyCallbackResponse_OutcomeToJSON(object: VerifyCallbackResponse_Outcome): string;
export interface ListProvidersRequest {
}
export interface ListProvidersResponse {
    providers: ProviderInfo[];
}
export interface SetProviderStatusRequest {
    /** id or code */
    providerId: string;
    /** ACTIVE or INACTIVE */
    status: string;
    reason: string;
    actorId: string;
}
/**
 * Every operation answers with the same result shape.
 * status: SUCCESS (provider confirmed), PENDING (accepted, final state later),
 * FAILED (definitively not done), UNKNOWN (cannot tell: query the status).
 */
export interface ProviderResult {
    status: string;
    /** provider's reference for this operation */
    externalRef: string;
    /** provider cost in minor units of the request currency, if reported */
    fee: number;
    /** hosted page the payer must open, for redirect schemes */
    redirectUrl: string;
    /** FAILED before anything was sent or accepted, and another rail may succeed */
    tryAnotherRail: boolean;
}
export interface ProviderStatusRequest {
    providerId: string;
}
export interface ProviderStatusResponse {
    isActive: boolean;
    error: string;
}
/**
 * In every request below, an empty provider_id is allowed in TEST only: the
 * sandbox then plays the scheme.
 */
export interface InitiatePaymentRequest {
    paymentId: string;
    providerId: string;
    amount: number;
    currency: string;
    environment: string;
    /** payer's mobile number as entered; required by push-to-phone providers (M-Pesa STK) */
    payerMsisdn: string;
    /** ISO 3166-1 alpha-2, e.g. "ET"; used to normalise payer_msisdn */
    payerCountry: string;
    /** scheme code of the routing catalog; a rail that serves several schemes needs it */
    scheme: string;
}
export interface InitiatePaymentResponse {
    /** SUCCESS, PENDING, FAILED, UNKNOWN */
    status: string;
    externalRef: string;
    fee: number;
    redirectUrl: string;
    /** FAILED before anything was sent or accepted, and another rail may succeed */
    tryAnotherRail: boolean;
}
export interface InitiateRefundRequest {
    refundId: string;
    providerId: string;
    amount: number;
    currency: string;
    originalProviderId?: string | undefined;
    environment: string;
    /** provider's reference of the collected payment (e.g. M-Pesa receipt) */
    originalExternalRef: string;
}
export interface InitiateRefundResponse {
    /** SUCCESS, PENDING, FAILED, UNKNOWN */
    status: string;
    externalRef: string;
    fee: number;
}
export interface PayoutRequest {
    payoutId: string;
    providerId: string;
    amount: number;
    currency: string;
    environment: string;
    payeeMsisdn: string;
    /** ISO 3166-1 alpha-2 */
    payeeCountry: string;
    /** expected account holder; checked first when the provider can */
    payeeName: string;
    /** scheme code of the routing catalog, e.g. mtn_momo_gh or bank_ke */
    scheme: string;
    /** bank payouts: account number or IBAN, instead of payee_msisdn */
    payeeAccount: string;
    /** bank payouts: SWIFT or national bank code; empty with an IBAN */
    payeeBank: string;
}
export interface PayoutResponse {
    result: ProviderResult | undefined;
}
export interface QueryStatusRequest {
    providerId: string;
    /** COLLECT, PAYOUT or REFUND */
    operation: string;
    /** our ID (payment, payout or refund) */
    reference: string;
    /** provider's reference returned by the original call */
    externalRef: string;
    environment: string;
}
export interface QueryStatusResponse {
    result: ProviderResult | undefined;
}
export interface GetStatementRequest {
    /** UUID or code */
    providerId: string;
    environment: string;
    currency: string;
    /** RFC 3339; `to` is not included */
    from: string;
    to: string;
}
export interface StatementLine {
    references: string[];
    /** the money left our account */
    out: boolean;
    /** minor units, without the fee */
    amount: number;
    /** what the partner took for it */
    fee: number;
    at: string;
    text: string;
}
export interface GetStatementResponse {
    /** minor units */
    openingBalance: number;
    closingBalance: number;
    lines: StatementLine[];
}
export declare const ProviderInfo: MessageFns<ProviderInfo>;
export declare const GetBalanceRequest: MessageFns<GetBalanceRequest>;
export declare const CurrencyBalance: MessageFns<CurrencyBalance>;
export declare const GetBalanceResponse: MessageFns<GetBalanceResponse>;
export declare const RunConformanceRequest: MessageFns<RunConformanceRequest>;
export declare const ConformanceCheck: MessageFns<ConformanceCheck>;
export declare const RunConformanceResponse: MessageFns<RunConformanceResponse>;
export declare const VerifyCallbackRequest: MessageFns<VerifyCallbackRequest>;
export declare const VerifyCallbackRequest_HeadersEntry: MessageFns<VerifyCallbackRequest_HeadersEntry>;
export declare const VerifyCallbackResponse: MessageFns<VerifyCallbackResponse>;
export declare const ListProvidersRequest: MessageFns<ListProvidersRequest>;
export declare const ListProvidersResponse: MessageFns<ListProvidersResponse>;
export declare const SetProviderStatusRequest: MessageFns<SetProviderStatusRequest>;
export declare const ProviderResult: MessageFns<ProviderResult>;
export declare const ProviderStatusRequest: MessageFns<ProviderStatusRequest>;
export declare const ProviderStatusResponse: MessageFns<ProviderStatusResponse>;
export declare const InitiatePaymentRequest: MessageFns<InitiatePaymentRequest>;
export declare const InitiatePaymentResponse: MessageFns<InitiatePaymentResponse>;
export declare const InitiateRefundRequest: MessageFns<InitiateRefundRequest>;
export declare const InitiateRefundResponse: MessageFns<InitiateRefundResponse>;
export declare const PayoutRequest: MessageFns<PayoutRequest>;
export declare const PayoutResponse: MessageFns<PayoutResponse>;
export declare const QueryStatusRequest: MessageFns<QueryStatusRequest>;
export declare const QueryStatusResponse: MessageFns<QueryStatusResponse>;
export declare const GetStatementRequest: MessageFns<GetStatementRequest>;
export declare const StatementLine: MessageFns<StatementLine>;
export declare const GetStatementResponse: MessageFns<GetStatementResponse>;
export type ProviderServiceService = typeof ProviderServiceService;
export declare const ProviderServiceService: {
    readonly getProviderStatus: {
        readonly path: "/provider.ProviderService/GetProviderStatus";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ProviderStatusRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ProviderStatusRequest;
        readonly responseSerialize: (value: ProviderStatusResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ProviderStatusResponse;
    };
    readonly initiatePayment: {
        readonly path: "/provider.ProviderService/InitiatePayment";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: InitiatePaymentRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => InitiatePaymentRequest;
        readonly responseSerialize: (value: InitiatePaymentResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => InitiatePaymentResponse;
    };
    readonly initiateRefund: {
        readonly path: "/provider.ProviderService/InitiateRefund";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: InitiateRefundRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => InitiateRefundRequest;
        readonly responseSerialize: (value: InitiateRefundResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => InitiateRefundResponse;
    };
    /** Payout sends money to a payee's mobile money account. */
    readonly payout: {
        readonly path: "/provider.ProviderService/Payout";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: PayoutRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => PayoutRequest;
        readonly responseSerialize: (value: PayoutResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => PayoutResponse;
    };
    /** QueryStatus asks the provider for the final state of an earlier operation. */
    readonly queryStatus: {
        readonly path: "/provider.ProviderService/QueryStatus";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: QueryStatusRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => QueryStatusRequest;
        readonly responseSerialize: (value: QueryStatusResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => QueryStatusResponse;
    };
    /**
     * GetBalance reads the float a partner holds for us.
     * UNIMPLEMENTED: the partner's API does not offer it.
     */
    readonly getBalance: {
        readonly path: "/provider.ProviderService/GetBalance";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetBalanceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetBalanceRequest;
        readonly responseSerialize: (value: GetBalanceResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetBalanceResponse;
    };
    /** The partner's own record of our account from its API. UNIMPLEMENTED: it has none. */
    readonly getStatement: {
        readonly path: "/provider.ProviderService/GetStatement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetStatementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetStatementRequest;
        readonly responseSerialize: (value: GetStatementResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetStatementResponse;
    };
    /**
     * VerifyCallback authenticates a provider's payment callback and reads it. The
     * caller must still compare the paid amount with its own payment.
     */
    readonly verifyCallback: {
        readonly path: "/provider.ProviderService/VerifyCallback";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: VerifyCallbackRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => VerifyCallbackRequest;
        readonly responseSerialize: (value: VerifyCallbackResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => VerifyCallbackResponse;
    };
    /**
     * RunConformance runs the conformance kit for one scheme against the partner
     * answers kept with this build. It calls no partner and moves no money.
     * NOT_FOUND when there are no cases for it.
     */
    readonly runConformance: {
        readonly path: "/provider.ProviderService/RunConformance";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RunConformanceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RunConformanceRequest;
        readonly responseSerialize: (value: RunConformanceResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RunConformanceResponse;
    };
    /** The provider catalog with how each provider is served (admin console). */
    readonly listProviders: {
        readonly path: "/provider.ProviderService/ListProviders";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListProvidersRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListProvidersRequest;
        readonly responseSerialize: (value: ListProvidersResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListProvidersResponse;
    };
    /**
     * Pauses (INACTIVE) or resumes (ACTIVE) a provider. A paused provider takes no
     * new payments or payouts; refunds and status queries still go through.
     */
    readonly setProviderStatus: {
        readonly path: "/provider.ProviderService/SetProviderStatus";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SetProviderStatusRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SetProviderStatusRequest;
        readonly responseSerialize: (value: ProviderInfo) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ProviderInfo;
    };
};
export interface ProviderServiceServer extends UntypedServiceImplementation {
    getProviderStatus: handleUnaryCall<ProviderStatusRequest, ProviderStatusResponse>;
    initiatePayment: handleUnaryCall<InitiatePaymentRequest, InitiatePaymentResponse>;
    initiateRefund: handleUnaryCall<InitiateRefundRequest, InitiateRefundResponse>;
    /** Payout sends money to a payee's mobile money account. */
    payout: handleUnaryCall<PayoutRequest, PayoutResponse>;
    /** QueryStatus asks the provider for the final state of an earlier operation. */
    queryStatus: handleUnaryCall<QueryStatusRequest, QueryStatusResponse>;
    /**
     * GetBalance reads the float a partner holds for us.
     * UNIMPLEMENTED: the partner's API does not offer it.
     */
    getBalance: handleUnaryCall<GetBalanceRequest, GetBalanceResponse>;
    /** The partner's own record of our account from its API. UNIMPLEMENTED: it has none. */
    getStatement: handleUnaryCall<GetStatementRequest, GetStatementResponse>;
    /**
     * VerifyCallback authenticates a provider's payment callback and reads it. The
     * caller must still compare the paid amount with its own payment.
     */
    verifyCallback: handleUnaryCall<VerifyCallbackRequest, VerifyCallbackResponse>;
    /**
     * RunConformance runs the conformance kit for one scheme against the partner
     * answers kept with this build. It calls no partner and moves no money.
     * NOT_FOUND when there are no cases for it.
     */
    runConformance: handleUnaryCall<RunConformanceRequest, RunConformanceResponse>;
    /** The provider catalog with how each provider is served (admin console). */
    listProviders: handleUnaryCall<ListProvidersRequest, ListProvidersResponse>;
    /**
     * Pauses (INACTIVE) or resumes (ACTIVE) a provider. A paused provider takes no
     * new payments or payouts; refunds and status queries still go through.
     */
    setProviderStatus: handleUnaryCall<SetProviderStatusRequest, ProviderInfo>;
}
export interface ProviderServiceClient extends Client {
    getProviderStatus(request: ProviderStatusRequest, callback: (error: ServiceError | null, response: ProviderStatusResponse) => void): ClientUnaryCall;
    getProviderStatus(request: ProviderStatusRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ProviderStatusResponse) => void): ClientUnaryCall;
    getProviderStatus(request: ProviderStatusRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ProviderStatusResponse) => void): ClientUnaryCall;
    initiatePayment(request: InitiatePaymentRequest, callback: (error: ServiceError | null, response: InitiatePaymentResponse) => void): ClientUnaryCall;
    initiatePayment(request: InitiatePaymentRequest, metadata: Metadata, callback: (error: ServiceError | null, response: InitiatePaymentResponse) => void): ClientUnaryCall;
    initiatePayment(request: InitiatePaymentRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: InitiatePaymentResponse) => void): ClientUnaryCall;
    initiateRefund(request: InitiateRefundRequest, callback: (error: ServiceError | null, response: InitiateRefundResponse) => void): ClientUnaryCall;
    initiateRefund(request: InitiateRefundRequest, metadata: Metadata, callback: (error: ServiceError | null, response: InitiateRefundResponse) => void): ClientUnaryCall;
    initiateRefund(request: InitiateRefundRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: InitiateRefundResponse) => void): ClientUnaryCall;
    /** Payout sends money to a payee's mobile money account. */
    payout(request: PayoutRequest, callback: (error: ServiceError | null, response: PayoutResponse) => void): ClientUnaryCall;
    payout(request: PayoutRequest, metadata: Metadata, callback: (error: ServiceError | null, response: PayoutResponse) => void): ClientUnaryCall;
    payout(request: PayoutRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: PayoutResponse) => void): ClientUnaryCall;
    /** QueryStatus asks the provider for the final state of an earlier operation. */
    queryStatus(request: QueryStatusRequest, callback: (error: ServiceError | null, response: QueryStatusResponse) => void): ClientUnaryCall;
    queryStatus(request: QueryStatusRequest, metadata: Metadata, callback: (error: ServiceError | null, response: QueryStatusResponse) => void): ClientUnaryCall;
    queryStatus(request: QueryStatusRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: QueryStatusResponse) => void): ClientUnaryCall;
    /**
     * GetBalance reads the float a partner holds for us.
     * UNIMPLEMENTED: the partner's API does not offer it.
     */
    getBalance(request: GetBalanceRequest, callback: (error: ServiceError | null, response: GetBalanceResponse) => void): ClientUnaryCall;
    getBalance(request: GetBalanceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetBalanceResponse) => void): ClientUnaryCall;
    getBalance(request: GetBalanceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetBalanceResponse) => void): ClientUnaryCall;
    /** The partner's own record of our account from its API. UNIMPLEMENTED: it has none. */
    getStatement(request: GetStatementRequest, callback: (error: ServiceError | null, response: GetStatementResponse) => void): ClientUnaryCall;
    getStatement(request: GetStatementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetStatementResponse) => void): ClientUnaryCall;
    getStatement(request: GetStatementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetStatementResponse) => void): ClientUnaryCall;
    /**
     * VerifyCallback authenticates a provider's payment callback and reads it. The
     * caller must still compare the paid amount with its own payment.
     */
    verifyCallback(request: VerifyCallbackRequest, callback: (error: ServiceError | null, response: VerifyCallbackResponse) => void): ClientUnaryCall;
    verifyCallback(request: VerifyCallbackRequest, metadata: Metadata, callback: (error: ServiceError | null, response: VerifyCallbackResponse) => void): ClientUnaryCall;
    verifyCallback(request: VerifyCallbackRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: VerifyCallbackResponse) => void): ClientUnaryCall;
    /**
     * RunConformance runs the conformance kit for one scheme against the partner
     * answers kept with this build. It calls no partner and moves no money.
     * NOT_FOUND when there are no cases for it.
     */
    runConformance(request: RunConformanceRequest, callback: (error: ServiceError | null, response: RunConformanceResponse) => void): ClientUnaryCall;
    runConformance(request: RunConformanceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RunConformanceResponse) => void): ClientUnaryCall;
    runConformance(request: RunConformanceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RunConformanceResponse) => void): ClientUnaryCall;
    /** The provider catalog with how each provider is served (admin console). */
    listProviders(request: ListProvidersRequest, callback: (error: ServiceError | null, response: ListProvidersResponse) => void): ClientUnaryCall;
    listProviders(request: ListProvidersRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListProvidersResponse) => void): ClientUnaryCall;
    listProviders(request: ListProvidersRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListProvidersResponse) => void): ClientUnaryCall;
    /**
     * Pauses (INACTIVE) or resumes (ACTIVE) a provider. A paused provider takes no
     * new payments or payouts; refunds and status queries still go through.
     */
    setProviderStatus(request: SetProviderStatusRequest, callback: (error: ServiceError | null, response: ProviderInfo) => void): ClientUnaryCall;
    setProviderStatus(request: SetProviderStatusRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ProviderInfo) => void): ClientUnaryCall;
    setProviderStatus(request: SetProviderStatusRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ProviderInfo) => void): ClientUnaryCall;
}
export declare const ProviderServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): ProviderServiceClient;
    service: typeof ProviderServiceService;
    serviceName: string;
};
type Builtin = Date | Function | Uint8Array | string | number | boolean | undefined;
export type DeepPartial<T> = T extends Builtin ? T : T extends globalThis.Array<infer U> ? globalThis.Array<DeepPartial<U>> : T extends ReadonlyArray<infer U> ? ReadonlyArray<DeepPartial<U>> : T extends {} ? {
    [K in keyof T]?: DeepPartial<T[K]>;
} : Partial<T>;
type KeysOfUnion<T> = T extends T ? keyof T : never;
export type Exact<P, I extends P> = P extends Builtin ? P : P & {
    [K in keyof P]: Exact<P[K], I[K]>;
} & {
    [K in Exclude<keyof I, KeysOfUnion<P>>]: never;
};
export interface MessageFns<T> {
    encode(message: T, writer?: BinaryWriter): BinaryWriter;
    decode(input: BinaryReader | Uint8Array, length?: number): T;
    fromJSON(object: any): T;
    toJSON(message: T): unknown;
    create<I extends Exact<DeepPartial<T>, I>>(base?: I): T;
    fromPartial<I extends Exact<DeepPartial<T>, I>>(object: I): T;
}
export {};

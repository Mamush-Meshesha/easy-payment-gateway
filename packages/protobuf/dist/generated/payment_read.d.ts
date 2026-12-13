import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "payment_read";
export interface GetCorridorPaymentsRequest {
    /** RFC 3339, required */
    fromCreatedAt: string;
    /** RFC 3339, required; at most 366 days after from */
    toCreatedAt: string;
}
/** One collected cross-border payment. */
export interface CorridorPayment {
    paymentId: string;
    corridorId: string;
    /** minor units of currency, what the payer paid */
    amount: number;
    currency: string;
    /** false when a leg's cost cannot be converted exactly */
    costKnown: boolean;
    /** all-in leg costs in parts per million of amount, half up */
    costPpm: number;
    /** the PAYOUT leg completed */
    paidOut: boolean;
    /** collection start to payout completion, when paid_out */
    settlementSeconds: number;
    /** RFC 3339 */
    createdAt: string;
    /**
     * ACTUAL: every partner told its cost; MODEL: at least one is the expected
     * cost; PARTIAL: at least one is not known at all.
     */
    costBasis: string;
    marginKnown: boolean;
    /** expected when it was priced, before the partners' shares; minor units of currency */
    margin: number;
}
export interface ListInvoicesRequest {
    merchantId: string;
}
export interface InvoiceParty {
    name: string;
    country: string;
    taxId: string;
    address: string;
}
/** The fees of a month in one currency, less those given back for returned payments. */
export interface InvoiceLine {
    currency: string;
    taxCountry: string;
    payments: number;
    returned: number;
    volume: number;
    /** without tax, minor units */
    fee: number;
    tax: number;
}
export interface Invoice {
    id: string;
    number: string;
    /** YYYY-MM */
    period: string;
    /** RFC 3339 */
    issuedAt: string;
    seller: InvoiceParty | undefined;
    buyer: InvoiceParty | undefined;
    lines: InvoiceLine[];
}
export interface ListInvoicesResponse {
    invoices: Invoice[];
}
export interface GetCorridorPaymentsResponse {
    payments: CorridorPayment[];
    /** more payments than one answer holds: narrow the range */
    truncated: boolean;
}
/** Totals for the dashboard home over [from, to), in the caller's environment. */
export interface GetPaymentStatsRequest {
    /** empty = all merchants; super admins only */
    merchantId: string;
    /** RFC 3339, required */
    fromCreatedAt: string;
    /** RFC 3339, required; at most 366 days after from */
    toCreatedAt: string;
}
export interface CurrencyStats {
    currency: string;
    /** minor units */
    succeededAmount: number;
    succeededCount: number;
    /** minor units, on payments created in the range */
    refundedAmount: number;
    /** minor units */
    feeAmount: number;
}
export interface StatusCount {
    status: string;
    count: number;
}
export interface DailyVolume {
    /** YYYY-MM-DD, UTC */
    date: string;
    currency: string;
    /** minor units */
    succeededAmount: number;
    succeededCount: number;
    totalCount: number;
}
export interface GetPaymentStatsResponse {
    currencies: CurrencyStats[];
    statuses: StatusCount[];
    daily: DailyVolume[];
    methods: MethodStats[];
    providers: ProviderStats[];
}
/** Outcomes per provider (provider-service id). Payments not yet routed are left out. */
export interface ProviderStats {
    providerId: string;
    totalCount: number;
    succeededCount: number;
    failedCount: number;
}
/** Outcomes per payment method (letters and digits, upper case, e.g. CBEBIRR). */
export interface MethodStats {
    method: string;
    totalCount: number;
    succeededCount: number;
    /** FAILED only: cancelled and expired are the payer's choice */
    failedCount: number;
}
export interface PaymentFilter {
    /** Optional: filter by status string */
    status: string;
    /** Optional: filter by currency */
    currency: string;
    /** ISO8601 lower bound */
    fromCreatedAt: string;
    /** ISO8601 upper bound */
    toCreatedAt: string;
    /** Optional: e.g. TELEBIRR, CARD */
    paymentMethod: string;
    /** Optional: exact payment id or merchant reference */
    reference: string;
}
export interface GetPaymentsRequest {
    /** Must match RequestContext.merchant_id */
    merchantId: string;
    filter: PaymentFilter | undefined;
    /** Cursor-based pagination */
    afterCursor: string;
    /** Max results; server-side ceiling enforced */
    limit: number;
}
export interface PaymentSummary {
    paymentId: string;
    status: string;
    amount: number;
    currency: string;
    paymentMethod: string;
    createdAt: string;
    updatedAt: string;
    customerId: string;
    merchantReference: string;
    refundedAmount: number;
    /** Cross-border (empty for domestic payments). */
    isCrossBorder: boolean;
    settlementCurrency: string;
    /** minor units of settlement_currency */
    settlementAmount: number;
    /** locked rate, decimal string */
    fxRate: string;
    /** minor units of currency */
    feeAmount: number;
    settlementStatus: string;
    payerCountry: string;
    /** the part of fee_amount that is tax */
    taxAmount: number;
}
/** One step of a payment's journey: COLLECTION, FX, PAYOUT. */
export interface PaymentLegSummary {
    leg: string;
    status: string;
    providerCode: string;
    amount: number;
    currency: string;
    /** merchants see only the FX margin, not what partners charge us */
    costAmount: number;
    costCurrency: string;
    startedAt: string;
    /** empty until completed */
    completedAt: string;
    /** a SETTLEMENT that missed the banks' cut-off: when it can next go on */
    expectedAt: string;
}
export interface GetPaymentsResponse {
    payments: PaymentSummary[];
    nextCursor: string;
    hasMore: boolean;
}
export interface GetPaymentRequest {
    paymentId: string;
    /** Must match RequestContext.merchant_id */
    merchantId: string;
}
export interface GetPaymentResponse {
    payment: PaymentSummary | undefined;
    legs: PaymentLegSummary[];
}
export interface StatusHistoryEntry {
    status: string;
    reason: string;
    recordedAt: string;
}
export interface GetPaymentStatusHistoryRequest {
    paymentId: string;
    /** Must match RequestContext.merchant_id */
    merchantId: string;
}
export interface GetPaymentStatusHistoryResponse {
    entries: StatusHistoryEntry[];
}
export interface GetRefundsRequest {
    merchantId: string;
    /** Optional filter */
    paymentId: string;
    limit: number;
    offset: number;
}
export interface RefundSummary {
    id: string;
    paymentId: string;
    merchantId: string;
    amount: number;
    currency: string;
    status: string;
    reason: string;
    createdAt: string;
    updatedAt: string;
    /** cross-border: what it took from the merchant's balance */
    merchantAmount: number;
    merchantCurrency: string;
}
export interface GetRefundsResponse {
    refunds: RefundSummary[];
    total: number;
}
export declare const GetCorridorPaymentsRequest: MessageFns<GetCorridorPaymentsRequest>;
export declare const CorridorPayment: MessageFns<CorridorPayment>;
export declare const ListInvoicesRequest: MessageFns<ListInvoicesRequest>;
export declare const InvoiceParty: MessageFns<InvoiceParty>;
export declare const InvoiceLine: MessageFns<InvoiceLine>;
export declare const Invoice: MessageFns<Invoice>;
export declare const ListInvoicesResponse: MessageFns<ListInvoicesResponse>;
export declare const GetCorridorPaymentsResponse: MessageFns<GetCorridorPaymentsResponse>;
export declare const GetPaymentStatsRequest: MessageFns<GetPaymentStatsRequest>;
export declare const CurrencyStats: MessageFns<CurrencyStats>;
export declare const StatusCount: MessageFns<StatusCount>;
export declare const DailyVolume: MessageFns<DailyVolume>;
export declare const GetPaymentStatsResponse: MessageFns<GetPaymentStatsResponse>;
export declare const ProviderStats: MessageFns<ProviderStats>;
export declare const MethodStats: MessageFns<MethodStats>;
export declare const PaymentFilter: MessageFns<PaymentFilter>;
export declare const GetPaymentsRequest: MessageFns<GetPaymentsRequest>;
export declare const PaymentSummary: MessageFns<PaymentSummary>;
export declare const PaymentLegSummary: MessageFns<PaymentLegSummary>;
export declare const GetPaymentsResponse: MessageFns<GetPaymentsResponse>;
export declare const GetPaymentRequest: MessageFns<GetPaymentRequest>;
export declare const GetPaymentResponse: MessageFns<GetPaymentResponse>;
export declare const StatusHistoryEntry: MessageFns<StatusHistoryEntry>;
export declare const GetPaymentStatusHistoryRequest: MessageFns<GetPaymentStatusHistoryRequest>;
export declare const GetPaymentStatusHistoryResponse: MessageFns<GetPaymentStatusHistoryResponse>;
export declare const GetRefundsRequest: MessageFns<GetRefundsRequest>;
export declare const RefundSummary: MessageFns<RefundSummary>;
export declare const GetRefundsResponse: MessageFns<GetRefundsResponse>;
/**
 * BFF Read APIs for the Payment Service.
 * All RPCs require RequestContext to be present in gRPC metadata.
 * Handlers MUST call RequireMerchant(ctx, req.merchant_id) before querying the DB.
 */
export type PaymentReadServiceService = typeof PaymentReadServiceService;
export declare const PaymentReadServiceService: {
    readonly getPayments: {
        readonly path: "/payment_read.PaymentReadService/GetPayments";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPaymentsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPaymentsRequest;
        readonly responseSerialize: (value: GetPaymentsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPaymentsResponse;
    };
    readonly getPayment: {
        readonly path: "/payment_read.PaymentReadService/GetPayment";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPaymentRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPaymentRequest;
        readonly responseSerialize: (value: GetPaymentResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPaymentResponse;
    };
    readonly getPaymentStatusHistory: {
        readonly path: "/payment_read.PaymentReadService/GetPaymentStatusHistory";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPaymentStatusHistoryRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPaymentStatusHistoryRequest;
        readonly responseSerialize: (value: GetPaymentStatusHistoryResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPaymentStatusHistoryResponse;
    };
    readonly getRefunds: {
        readonly path: "/payment_read.PaymentReadService/GetRefunds";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetRefundsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetRefundsRequest;
        readonly responseSerialize: (value: GetRefundsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetRefundsResponse;
    };
    readonly getPaymentStats: {
        readonly path: "/payment_read.PaymentReadService/GetPaymentStats";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPaymentStatsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPaymentStatsRequest;
        readonly responseSerialize: (value: GetPaymentStatsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPaymentStatsResponse;
    };
    /**
     * Cross-border payments collected in a range, measured for the corridor KPIs.
     * Platform-wide: super admins only.
     */
    readonly getCorridorPayments: {
        readonly path: "/payment_read.PaymentReadService/GetCorridorPayments";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetCorridorPaymentsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetCorridorPaymentsRequest;
        readonly responseSerialize: (value: GetCorridorPaymentsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetCorridorPaymentsResponse;
    };
    /** The merchant's monthly invoices for our fees, newest first. */
    readonly listInvoices: {
        readonly path: "/payment_read.PaymentReadService/ListInvoices";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListInvoicesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListInvoicesRequest;
        readonly responseSerialize: (value: ListInvoicesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListInvoicesResponse;
    };
};
export interface PaymentReadServiceServer extends UntypedServiceImplementation {
    getPayments: handleUnaryCall<GetPaymentsRequest, GetPaymentsResponse>;
    getPayment: handleUnaryCall<GetPaymentRequest, GetPaymentResponse>;
    getPaymentStatusHistory: handleUnaryCall<GetPaymentStatusHistoryRequest, GetPaymentStatusHistoryResponse>;
    getRefunds: handleUnaryCall<GetRefundsRequest, GetRefundsResponse>;
    getPaymentStats: handleUnaryCall<GetPaymentStatsRequest, GetPaymentStatsResponse>;
    /**
     * Cross-border payments collected in a range, measured for the corridor KPIs.
     * Platform-wide: super admins only.
     */
    getCorridorPayments: handleUnaryCall<GetCorridorPaymentsRequest, GetCorridorPaymentsResponse>;
    /** The merchant's monthly invoices for our fees, newest first. */
    listInvoices: handleUnaryCall<ListInvoicesRequest, ListInvoicesResponse>;
}
export interface PaymentReadServiceClient extends Client {
    getPayments(request: GetPaymentsRequest, callback: (error: ServiceError | null, response: GetPaymentsResponse) => void): ClientUnaryCall;
    getPayments(request: GetPaymentsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPaymentsResponse) => void): ClientUnaryCall;
    getPayments(request: GetPaymentsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPaymentsResponse) => void): ClientUnaryCall;
    getPayment(request: GetPaymentRequest, callback: (error: ServiceError | null, response: GetPaymentResponse) => void): ClientUnaryCall;
    getPayment(request: GetPaymentRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPaymentResponse) => void): ClientUnaryCall;
    getPayment(request: GetPaymentRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPaymentResponse) => void): ClientUnaryCall;
    getPaymentStatusHistory(request: GetPaymentStatusHistoryRequest, callback: (error: ServiceError | null, response: GetPaymentStatusHistoryResponse) => void): ClientUnaryCall;
    getPaymentStatusHistory(request: GetPaymentStatusHistoryRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPaymentStatusHistoryResponse) => void): ClientUnaryCall;
    getPaymentStatusHistory(request: GetPaymentStatusHistoryRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPaymentStatusHistoryResponse) => void): ClientUnaryCall;
    getRefunds(request: GetRefundsRequest, callback: (error: ServiceError | null, response: GetRefundsResponse) => void): ClientUnaryCall;
    getRefunds(request: GetRefundsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetRefundsResponse) => void): ClientUnaryCall;
    getRefunds(request: GetRefundsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetRefundsResponse) => void): ClientUnaryCall;
    getPaymentStats(request: GetPaymentStatsRequest, callback: (error: ServiceError | null, response: GetPaymentStatsResponse) => void): ClientUnaryCall;
    getPaymentStats(request: GetPaymentStatsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPaymentStatsResponse) => void): ClientUnaryCall;
    getPaymentStats(request: GetPaymentStatsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPaymentStatsResponse) => void): ClientUnaryCall;
    /**
     * Cross-border payments collected in a range, measured for the corridor KPIs.
     * Platform-wide: super admins only.
     */
    getCorridorPayments(request: GetCorridorPaymentsRequest, callback: (error: ServiceError | null, response: GetCorridorPaymentsResponse) => void): ClientUnaryCall;
    getCorridorPayments(request: GetCorridorPaymentsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetCorridorPaymentsResponse) => void): ClientUnaryCall;
    getCorridorPayments(request: GetCorridorPaymentsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetCorridorPaymentsResponse) => void): ClientUnaryCall;
    /** The merchant's monthly invoices for our fees, newest first. */
    listInvoices(request: ListInvoicesRequest, callback: (error: ServiceError | null, response: ListInvoicesResponse) => void): ClientUnaryCall;
    listInvoices(request: ListInvoicesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListInvoicesResponse) => void): ClientUnaryCall;
    listInvoices(request: ListInvoicesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListInvoicesResponse) => void): ClientUnaryCall;
}
export declare const PaymentReadServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PaymentReadServiceClient;
    service: typeof PaymentReadServiceService;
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

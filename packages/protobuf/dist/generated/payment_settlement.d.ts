import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "payment_settlement";
export interface ListPayoutsDueRequest {
    /** TEST or LIVE */
    environment: string;
    /** the last payment of the previous page; empty = first page */
    afterPaymentId: string;
    /** 1 to 100 */
    limit: number;
}
export interface PayoutDue {
    paymentId: string;
    merchantId: string;
    /** minor units of currency: what the merchant was credited, after the fee */
    amount: number;
    currency: string;
    /** 1 for the first payout */
    attempt: number;
    /** RFC 3339; for attempt 2 and later. Before it, or when empty, only a */
    retryAt: string;
    /** changed payout destination is a reason to try again */
    timeoutMin: number;
}
export interface ListPayoutsDueResponse {
    payouts: PayoutDue[];
}
export interface GetUnpaidAmountRequest {
    merchantId: string;
    environment: string;
    currency: string;
}
export interface GetUnpaidAmountResponse {
    /** minor units; includes payments whose payout is in progress or failed */
    amount: number;
}
export interface RecordPayoutRequest {
    paymentId: string;
    /** PENDING, COMPLETED or FAILED */
    status: string;
    /** the rail that paid out */
    providerCode: string;
    /** the rail's reference */
    externalRef: string;
    /** what the rail charged, minor units of the settlement currency */
    fee: number;
    /** as in PayoutDue */
    attempt: number;
    /** the money has left the merchant's available balance */
    fundsHeld: boolean;
}
export interface RecordPayoutResponse {
}
export interface GetDisputeTermsRequest {
    paymentId: string;
    /** disputed, minor units of the payment's currency */
    amount: number;
}
export interface GetDisputeTermsResponse {
    merchantId: string;
    environment: string;
    /** what the payer paid in */
    currency: string;
    /** as chosen by the payer; with provider_id and payer_country it names the scheme */
    method: string;
    providerId: string;
    payerCountry: string;
    /** minor units of hold_currency */
    holdAmount: number;
    /** the merchant's settlement currency */
    holdCurrency: string;
    /** when they differ: 1 hold_currency = fx_rate of currency */
    fxRate: string;
    /** the merchant's free balance is enough for the hold */
    covered: boolean;
}
export interface ListSettlementsDueRequest {
    /** TEST or LIVE */
    environment: string;
    /** the last payment of the previous page; empty = first page */
    afterPaymentId: string;
    /** 1 to 100 */
    limit: number;
}
export interface SettlementDue {
    paymentId: string;
    corridorId: string;
    sourceCurrency: string;
    /** collected less the platform's fee: what there is to exchange */
    sourceAmount: number;
    targetCurrency: string;
    /** what the payout needs */
    targetAmount: number;
}
export interface ListSettlementsDueResponse {
    settlements: SettlementDue[];
}
export interface CompleteSettlementRequest {
    paymentId: string;
    /** the partner whose balance pays it out; empty in TEST without a pool */
    providerCode: string;
    /** the pool's ID */
    reference: string;
}
export interface CompleteSettlementResponse {
}
export interface ExpectSettlementRequest {
    paymentId: string;
    /** RFC 3339 */
    expectedAt: string;
}
export interface ExpectSettlementResponse {
}
export interface GetPayoutOutcomesRequest {
    /** at most 100 */
    paymentIds: string[];
}
export interface PayoutOutcome {
    paymentId: string;
    /** SETTLED, PAID_OUT, FAILED, RETURN_PENDING, RETURNED or RETURN_FAILED */
    settlementStatus: string;
    /** RFC 3339, when PAID_OUT */
    paidAt: string;
}
export interface GetPayoutOutcomesResponse {
    outcomes: PayoutOutcome[];
}
export interface ResolveReviewRequest {
    paymentId: string;
    release: boolean;
}
export interface ResolveReviewResponse {
    status: string;
}
export interface GetPaymentStatusesRequest {
    /** at most 500 */
    paymentIds: string[];
}
export interface PaymentStatusEntry {
    paymentId: string;
    status: string;
}
export interface GetPaymentStatusesResponse {
    payments: PaymentStatusEntry[];
}
export declare const ListPayoutsDueRequest: MessageFns<ListPayoutsDueRequest>;
export declare const PayoutDue: MessageFns<PayoutDue>;
export declare const ListPayoutsDueResponse: MessageFns<ListPayoutsDueResponse>;
export declare const GetUnpaidAmountRequest: MessageFns<GetUnpaidAmountRequest>;
export declare const GetUnpaidAmountResponse: MessageFns<GetUnpaidAmountResponse>;
export declare const RecordPayoutRequest: MessageFns<RecordPayoutRequest>;
export declare const RecordPayoutResponse: MessageFns<RecordPayoutResponse>;
export declare const GetDisputeTermsRequest: MessageFns<GetDisputeTermsRequest>;
export declare const GetDisputeTermsResponse: MessageFns<GetDisputeTermsResponse>;
export declare const ListSettlementsDueRequest: MessageFns<ListSettlementsDueRequest>;
export declare const SettlementDue: MessageFns<SettlementDue>;
export declare const ListSettlementsDueResponse: MessageFns<ListSettlementsDueResponse>;
export declare const CompleteSettlementRequest: MessageFns<CompleteSettlementRequest>;
export declare const CompleteSettlementResponse: MessageFns<CompleteSettlementResponse>;
export declare const ExpectSettlementRequest: MessageFns<ExpectSettlementRequest>;
export declare const ExpectSettlementResponse: MessageFns<ExpectSettlementResponse>;
export declare const GetPayoutOutcomesRequest: MessageFns<GetPayoutOutcomesRequest>;
export declare const PayoutOutcome: MessageFns<PayoutOutcome>;
export declare const GetPayoutOutcomesResponse: MessageFns<GetPayoutOutcomesResponse>;
export declare const ResolveReviewRequest: MessageFns<ResolveReviewRequest>;
export declare const ResolveReviewResponse: MessageFns<ResolveReviewResponse>;
export declare const GetPaymentStatusesRequest: MessageFns<GetPaymentStatusesRequest>;
export declare const PaymentStatusEntry: MessageFns<PaymentStatusEntry>;
export declare const GetPaymentStatusesResponse: MessageFns<GetPaymentStatusesResponse>;
/**
 * The payout side of cross-border payments, for settlement-service. Payouts are
 * created from payments whose SETTLEMENT leg completed; settlement-service
 * writes the PAYOUT leg and nothing else.
 */
export type PaymentSettlementServiceService = typeof PaymentSettlementServiceService;
export declare const PaymentSettlementServiceService: {
    /**
     * Settled payments of one environment that need a payout: the first one, or
     * another after a failed one.
     */
    readonly listPayoutsDue: {
        readonly path: "/payment_settlement.PaymentSettlementService/ListPayoutsDue";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListPayoutsDueRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListPayoutsDueRequest;
        readonly responseSerialize: (value: ListPayoutsDueResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListPayoutsDueResponse;
    };
    /** The part of a merchant's balance that cross-border payouts still have to pay. */
    readonly getUnpaidAmount: {
        readonly path: "/payment_settlement.PaymentSettlementService/GetUnpaidAmount";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetUnpaidAmountRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetUnpaidAmountRequest;
        readonly responseSerialize: (value: GetUnpaidAmountResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetUnpaidAmountResponse;
    };
    /**
     * Writes the PAYOUT leg. A payout must be recorded as PENDING, and accepted,
     * before any money is sent: that is what stops a payment from being paid out
     * and returned to its payer at once. Repeating the same status is harmless.
     * FAILED_PRECONDITION: the payment is not waiting for this payout.
     */
    readonly recordPayout: {
        readonly path: "/payment_settlement.PaymentSettlementService/RecordPayout";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordPayoutRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordPayoutRequest;
        readonly responseSerialize: (value: RecordPayoutResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordPayoutResponse;
    };
};
export interface PaymentSettlementServiceServer extends UntypedServiceImplementation {
    /**
     * Settled payments of one environment that need a payout: the first one, or
     * another after a failed one.
     */
    listPayoutsDue: handleUnaryCall<ListPayoutsDueRequest, ListPayoutsDueResponse>;
    /** The part of a merchant's balance that cross-border payouts still have to pay. */
    getUnpaidAmount: handleUnaryCall<GetUnpaidAmountRequest, GetUnpaidAmountResponse>;
    /**
     * Writes the PAYOUT leg. A payout must be recorded as PENDING, and accepted,
     * before any money is sent: that is what stops a payment from being paid out
     * and returned to its payer at once. Repeating the same status is harmless.
     * FAILED_PRECONDITION: the payment is not waiting for this payout.
     */
    recordPayout: handleUnaryCall<RecordPayoutRequest, RecordPayoutResponse>;
}
export interface PaymentSettlementServiceClient extends Client {
    /**
     * Settled payments of one environment that need a payout: the first one, or
     * another after a failed one.
     */
    listPayoutsDue(request: ListPayoutsDueRequest, callback: (error: ServiceError | null, response: ListPayoutsDueResponse) => void): ClientUnaryCall;
    listPayoutsDue(request: ListPayoutsDueRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListPayoutsDueResponse) => void): ClientUnaryCall;
    listPayoutsDue(request: ListPayoutsDueRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListPayoutsDueResponse) => void): ClientUnaryCall;
    /** The part of a merchant's balance that cross-border payouts still have to pay. */
    getUnpaidAmount(request: GetUnpaidAmountRequest, callback: (error: ServiceError | null, response: GetUnpaidAmountResponse) => void): ClientUnaryCall;
    getUnpaidAmount(request: GetUnpaidAmountRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetUnpaidAmountResponse) => void): ClientUnaryCall;
    getUnpaidAmount(request: GetUnpaidAmountRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetUnpaidAmountResponse) => void): ClientUnaryCall;
    /**
     * Writes the PAYOUT leg. A payout must be recorded as PENDING, and accepted,
     * before any money is sent: that is what stops a payment from being paid out
     * and returned to its payer at once. Repeating the same status is harmless.
     * FAILED_PRECONDITION: the payment is not waiting for this payout.
     */
    recordPayout(request: RecordPayoutRequest, callback: (error: ServiceError | null, response: RecordPayoutResponse) => void): ClientUnaryCall;
    recordPayout(request: RecordPayoutRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordPayoutResponse) => void): ClientUnaryCall;
    recordPayout(request: RecordPayoutRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordPayoutResponse) => void): ClientUnaryCall;
}
export declare const PaymentSettlementServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PaymentSettlementServiceClient;
    service: typeof PaymentSettlementServiceService;
    serviceName: string;
};
/** Payments under dispute, for dispute-service. */
export type PaymentDisputeServiceService = typeof PaymentDisputeServiceService;
export declare const PaymentDisputeServiceService: {
    /**
     * The facts of a disputed payment, and what to hold from the merchant now.
     * FAILED_PRECONDITION: the payment cannot be disputed for this amount.
     * UNAVAILABLE: no exchange rate now; ask again.
     */
    readonly getDisputeTerms: {
        readonly path: "/payment_settlement.PaymentDisputeService/GetDisputeTerms";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetDisputeTermsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetDisputeTermsRequest;
        readonly responseSerialize: (value: GetDisputeTermsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetDisputeTermsResponse;
    };
};
export interface PaymentDisputeServiceServer extends UntypedServiceImplementation {
    /**
     * The facts of a disputed payment, and what to hold from the merchant now.
     * FAILED_PRECONDITION: the payment cannot be disputed for this amount.
     * UNAVAILABLE: no exchange rate now; ask again.
     */
    getDisputeTerms: handleUnaryCall<GetDisputeTermsRequest, GetDisputeTermsResponse>;
}
export interface PaymentDisputeServiceClient extends Client {
    /**
     * The facts of a disputed payment, and what to hold from the merchant now.
     * FAILED_PRECONDITION: the payment cannot be disputed for this amount.
     * UNAVAILABLE: no exchange rate now; ask again.
     */
    getDisputeTerms(request: GetDisputeTermsRequest, callback: (error: ServiceError | null, response: GetDisputeTermsResponse) => void): ClientUnaryCall;
    getDisputeTerms(request: GetDisputeTermsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetDisputeTermsResponse) => void): ClientUnaryCall;
    getDisputeTerms(request: GetDisputeTermsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetDisputeTermsResponse) => void): ClientUnaryCall;
}
export declare const PaymentDisputeServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PaymentDisputeServiceClient;
    service: typeof PaymentDisputeServiceService;
    serviceName: string;
};
/**
 * Cross-border payments that wait for money in the merchant's country, for
 * liquidity-service. It completes the SETTLEMENT leg and nothing else.
 */
export type PaymentLiquidityServiceService = typeof PaymentLiquidityServiceService;
export declare const PaymentLiquidityServiceService: {
    /** Collected payments whose SETTLEMENT leg is pending. */
    readonly listSettlementsDue: {
        readonly path: "/payment_settlement.PaymentLiquidityService/ListSettlementsDue";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListSettlementsDueRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListSettlementsDueRequest;
        readonly responseSerialize: (value: ListSettlementsDueResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListSettlementsDueResponse;
    };
    /**
     * The money for the payment is there: its payout may start. Repeating is harmless.
     * FAILED_PRECONDITION: the payment has no pending settlement.
     */
    readonly completeSettlement: {
        readonly path: "/payment_settlement.PaymentLiquidityService/CompleteSettlement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CompleteSettlementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CompleteSettlementRequest;
        readonly responseSerialize: (value: CompleteSettlementResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CompleteSettlementResponse;
    };
    /**
     * When money for a payment that waits can next arrive; shown on its leg. Harmless
     * when it does not wait any more.
     */
    readonly expectSettlement: {
        readonly path: "/payment_settlement.PaymentLiquidityService/ExpectSettlement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ExpectSettlementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ExpectSettlementRequest;
        readonly responseSerialize: (value: ExpectSettlementResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ExpectSettlementResponse;
    };
    /** What became of settled payments. */
    readonly getPayoutOutcomes: {
        readonly path: "/payment_settlement.PaymentLiquidityService/GetPayoutOutcomes";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPayoutOutcomesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPayoutOutcomesRequest;
        readonly responseSerialize: (value: GetPayoutOutcomesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPayoutOutcomesResponse;
    };
};
export interface PaymentLiquidityServiceServer extends UntypedServiceImplementation {
    /** Collected payments whose SETTLEMENT leg is pending. */
    listSettlementsDue: handleUnaryCall<ListSettlementsDueRequest, ListSettlementsDueResponse>;
    /**
     * The money for the payment is there: its payout may start. Repeating is harmless.
     * FAILED_PRECONDITION: the payment has no pending settlement.
     */
    completeSettlement: handleUnaryCall<CompleteSettlementRequest, CompleteSettlementResponse>;
    /**
     * When money for a payment that waits can next arrive; shown on its leg. Harmless
     * when it does not wait any more.
     */
    expectSettlement: handleUnaryCall<ExpectSettlementRequest, ExpectSettlementResponse>;
    /** What became of settled payments. */
    getPayoutOutcomes: handleUnaryCall<GetPayoutOutcomesRequest, GetPayoutOutcomesResponse>;
}
export interface PaymentLiquidityServiceClient extends Client {
    /** Collected payments whose SETTLEMENT leg is pending. */
    listSettlementsDue(request: ListSettlementsDueRequest, callback: (error: ServiceError | null, response: ListSettlementsDueResponse) => void): ClientUnaryCall;
    listSettlementsDue(request: ListSettlementsDueRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListSettlementsDueResponse) => void): ClientUnaryCall;
    listSettlementsDue(request: ListSettlementsDueRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListSettlementsDueResponse) => void): ClientUnaryCall;
    /**
     * The money for the payment is there: its payout may start. Repeating is harmless.
     * FAILED_PRECONDITION: the payment has no pending settlement.
     */
    completeSettlement(request: CompleteSettlementRequest, callback: (error: ServiceError | null, response: CompleteSettlementResponse) => void): ClientUnaryCall;
    completeSettlement(request: CompleteSettlementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: CompleteSettlementResponse) => void): ClientUnaryCall;
    completeSettlement(request: CompleteSettlementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CompleteSettlementResponse) => void): ClientUnaryCall;
    /**
     * When money for a payment that waits can next arrive; shown on its leg. Harmless
     * when it does not wait any more.
     */
    expectSettlement(request: ExpectSettlementRequest, callback: (error: ServiceError | null, response: ExpectSettlementResponse) => void): ClientUnaryCall;
    expectSettlement(request: ExpectSettlementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ExpectSettlementResponse) => void): ClientUnaryCall;
    expectSettlement(request: ExpectSettlementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ExpectSettlementResponse) => void): ClientUnaryCall;
    /** What became of settled payments. */
    getPayoutOutcomes(request: GetPayoutOutcomesRequest, callback: (error: ServiceError | null, response: GetPayoutOutcomesResponse) => void): ClientUnaryCall;
    getPayoutOutcomes(request: GetPayoutOutcomesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPayoutOutcomesResponse) => void): ClientUnaryCall;
    getPayoutOutcomes(request: GetPayoutOutcomesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPayoutOutcomesResponse) => void): ClientUnaryCall;
}
export declare const PaymentLiquidityServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PaymentLiquidityServiceClient;
    service: typeof PaymentLiquidityServiceService;
    serviceName: string;
};
/**
 * compliance-service applies the decisions of its cases and learns how the
 * payments it checked ended.
 */
export type PaymentComplianceServiceService = typeof PaymentComplianceServiceService;
export declare const PaymentComplianceServiceService: {
    /**
     * Releases a held payment (it is collected now) or refuses it. Deciding a
     * payment that is no longer held changes nothing.
     */
    readonly resolveReview: {
        readonly path: "/payment_settlement.PaymentComplianceService/ResolveReview";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ResolveReviewRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ResolveReviewRequest;
        readonly responseSerialize: (value: ResolveReviewResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ResolveReviewResponse;
    };
    readonly getPaymentStatuses: {
        readonly path: "/payment_settlement.PaymentComplianceService/GetPaymentStatuses";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPaymentStatusesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPaymentStatusesRequest;
        readonly responseSerialize: (value: GetPaymentStatusesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPaymentStatusesResponse;
    };
};
export interface PaymentComplianceServiceServer extends UntypedServiceImplementation {
    /**
     * Releases a held payment (it is collected now) or refuses it. Deciding a
     * payment that is no longer held changes nothing.
     */
    resolveReview: handleUnaryCall<ResolveReviewRequest, ResolveReviewResponse>;
    getPaymentStatuses: handleUnaryCall<GetPaymentStatusesRequest, GetPaymentStatusesResponse>;
}
export interface PaymentComplianceServiceClient extends Client {
    /**
     * Releases a held payment (it is collected now) or refuses it. Deciding a
     * payment that is no longer held changes nothing.
     */
    resolveReview(request: ResolveReviewRequest, callback: (error: ServiceError | null, response: ResolveReviewResponse) => void): ClientUnaryCall;
    resolveReview(request: ResolveReviewRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ResolveReviewResponse) => void): ClientUnaryCall;
    resolveReview(request: ResolveReviewRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ResolveReviewResponse) => void): ClientUnaryCall;
    getPaymentStatuses(request: GetPaymentStatusesRequest, callback: (error: ServiceError | null, response: GetPaymentStatusesResponse) => void): ClientUnaryCall;
    getPaymentStatuses(request: GetPaymentStatusesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPaymentStatusesResponse) => void): ClientUnaryCall;
    getPaymentStatuses(request: GetPaymentStatusesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPaymentStatusesResponse) => void): ClientUnaryCall;
}
export declare const PaymentComplianceServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PaymentComplianceServiceClient;
    service: typeof PaymentComplianceServiceService;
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

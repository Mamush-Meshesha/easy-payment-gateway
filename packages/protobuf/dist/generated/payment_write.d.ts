import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "payment_write";
export interface RefundPaymentRequest {
    /** must equal RequestContext.merchant_id */
    merchantId: string;
    paymentId: string;
    /** minor units, > 0 */
    amount: number;
    reason: string;
    /** required; retries with the same key return the same refund */
    idempotencyKey: string;
    /** cross-border: refuse when it costs the merchant more than this; 0 = any */
    maxMerchantAmount: number;
}
export interface QuoteRefundRequest {
    merchantId: string;
    paymentId: string;
    /** minor units of the payment's currency */
    amount: number;
}
export interface QuoteRefundResponse {
    /** taken from the merchant's balance, minor units of merchant_currency */
    merchantAmount: number;
    merchantCurrency: string;
    /** cross-border: 1 merchant_currency = fx_rate of the payment's currency */
    fxRate: string;
    /** the merchant's free balance is enough */
    covered: boolean;
}
export interface RefundPaymentResponse {
    refundId: string;
    /** REQUESTED, PROCESSING, REFUNDED or FAILED */
    status: string;
    reason: string;
}
export interface ExecutePaymentRequest {
    merchantId: string;
    /** Can be empty if using default or redirect */
    paymentMethodId: string;
    amount: number;
    currency: string;
    idempotencyKey: string;
}
export interface ExecutePaymentResponse {
    paymentId: string;
    status: string;
}
export declare const RefundPaymentRequest: MessageFns<RefundPaymentRequest>;
export declare const QuoteRefundRequest: MessageFns<QuoteRefundRequest>;
export declare const QuoteRefundResponse: MessageFns<QuoteRefundResponse>;
export declare const RefundPaymentResponse: MessageFns<RefundPaymentResponse>;
export declare const ExecutePaymentRequest: MessageFns<ExecutePaymentRequest>;
export declare const ExecutePaymentResponse: MessageFns<ExecutePaymentResponse>;
export type PaymentWriteServiceService = typeof PaymentWriteServiceService;
export declare const PaymentWriteServiceService: {
    readonly executePayment: {
        readonly path: "/payment_write.PaymentWriteService/ExecutePayment";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ExecutePaymentRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ExecutePaymentRequest;
        readonly responseSerialize: (value: ExecutePaymentResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ExecutePaymentResponse;
    };
    /**
     * Refund for a merchant user signed in to the dashboard. The merchant and
     * environment come from the verified RequestContext, never from the caller.
     */
    readonly refundPayment: {
        readonly path: "/payment_write.PaymentWriteService/RefundPayment";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RefundPaymentRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RefundPaymentRequest;
        readonly responseSerialize: (value: RefundPaymentResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RefundPaymentResponse;
    };
    /** What a refund would cost the merchant now; nothing moves. Same scope as RefundPayment. */
    readonly quoteRefund: {
        readonly path: "/payment_write.PaymentWriteService/QuoteRefund";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: QuoteRefundRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => QuoteRefundRequest;
        readonly responseSerialize: (value: QuoteRefundResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => QuoteRefundResponse;
    };
};
export interface PaymentWriteServiceServer extends UntypedServiceImplementation {
    executePayment: handleUnaryCall<ExecutePaymentRequest, ExecutePaymentResponse>;
    /**
     * Refund for a merchant user signed in to the dashboard. The merchant and
     * environment come from the verified RequestContext, never from the caller.
     */
    refundPayment: handleUnaryCall<RefundPaymentRequest, RefundPaymentResponse>;
    /** What a refund would cost the merchant now; nothing moves. Same scope as RefundPayment. */
    quoteRefund: handleUnaryCall<QuoteRefundRequest, QuoteRefundResponse>;
}
export interface PaymentWriteServiceClient extends Client {
    executePayment(request: ExecutePaymentRequest, callback: (error: ServiceError | null, response: ExecutePaymentResponse) => void): ClientUnaryCall;
    executePayment(request: ExecutePaymentRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ExecutePaymentResponse) => void): ClientUnaryCall;
    executePayment(request: ExecutePaymentRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ExecutePaymentResponse) => void): ClientUnaryCall;
    /**
     * Refund for a merchant user signed in to the dashboard. The merchant and
     * environment come from the verified RequestContext, never from the caller.
     */
    refundPayment(request: RefundPaymentRequest, callback: (error: ServiceError | null, response: RefundPaymentResponse) => void): ClientUnaryCall;
    refundPayment(request: RefundPaymentRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RefundPaymentResponse) => void): ClientUnaryCall;
    refundPayment(request: RefundPaymentRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RefundPaymentResponse) => void): ClientUnaryCall;
    /** What a refund would cost the merchant now; nothing moves. Same scope as RefundPayment. */
    quoteRefund(request: QuoteRefundRequest, callback: (error: ServiceError | null, response: QuoteRefundResponse) => void): ClientUnaryCall;
    quoteRefund(request: QuoteRefundRequest, metadata: Metadata, callback: (error: ServiceError | null, response: QuoteRefundResponse) => void): ClientUnaryCall;
    quoteRefund(request: QuoteRefundRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: QuoteRefundResponse) => void): ClientUnaryCall;
}
export declare const PaymentWriteServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PaymentWriteServiceClient;
    service: typeof PaymentWriteServiceService;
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

import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "fx";
export interface ListExchangeRatesRequest {
}
export interface ListFxPositionsRequest {
    /** TEST or LIVE */
    environment: string;
}
export interface FxPosition {
    currency: string;
    /** minor units; positive = long: collected and not exchanged yet, negative = short */
    position: number;
    /** in either direction; 0 = none set */
    limit: number;
    /** OK, NEAR (80% of the limit), OVER or NO_LIMIT (LIVE conversions are refused) */
    state: string;
    /** who set the limit */
    updatedBy: string;
}
export interface ListFxPositionsResponse {
    positions: FxPosition[];
}
export interface SetPositionLimitRequest {
    environment: string;
    currency: string;
    /** minor units, above 0 */
    limit: number;
    actorId: string;
}
export interface SetPositionLimitResponse {
}
/**
 * The platform's margin on a corridor: spread_bps of the converted amount, at
 * least min_margin and at most max_margin. Converting back (refunds) costs the
 * same spread_bps, without the limits.
 */
export interface CorridorSpread {
    corridorId: string;
    /** the corridor's: what the payer pays */
    sourceCurrency: string;
    /** what the merchant is settled in */
    targetCurrency: string;
    /** 0 to 9999 */
    spreadBps: number;
    /** per payment, minor units of target_currency; 0 = none */
    minMargin: number;
    /** 0 = none */
    maxMargin: number;
    /** admin user id */
    updatedBy: string;
    /** output only, unix ms */
    updatedAt: number;
}
export interface RemoveExchangeRateSourceRequest {
    sourceCurrency: string;
    targetCurrency: string;
    source: string;
    /** admin user id */
    actorId: string;
}
export interface RemoveExchangeRateSourceResponse {
}
/** What one source says about a pair. */
export interface RateReading {
    source: string;
    rate: string;
    /** unix ms: when the source published it */
    observedAt: number;
    /** admin user id; empty for a feed */
    updatedBy: string;
    /** USED, STALE (too old) or OUTLIER (too far from the others) */
    state: string;
}
export interface ExchangeRate {
    sourceCurrency: string;
    targetCurrency: string;
    /** base (mid-market) rate: the median of the sources used, 1 source = rate target */
    rate: string;
    /** the sources used */
    source: string;
    /** unix ms: the oldest source used */
    updatedAt: number;
    /** quotes are refused; reason says why */
    stale: boolean;
    /** admin user id when one admin entry is all there is */
    updatedBy: string;
    /** empty while quotes are possible */
    reason: string;
    sources: RateReading[];
}
export interface ListExchangeRatesResponse {
    rates: ExchangeRate[];
    maxRateAgeSeconds: number;
    /** fresh sources that must agree */
    minSources: number;
    /** a source this far from the median is left out */
    outlierBandBps: number;
    spreads: CorridorSpread[];
    /** pairs no source gives are priced through this currency; empty = never */
    pivot: string;
}
export interface GetExchangeRateRequest {
    /** e.g. USD */
    sourceCurrency: string;
    /** e.g. EUR */
    targetCurrency: string;
}
export interface GetExchangeRateResponse {
    /** e.g. 0.92 */
    rate: number;
    /** Unix timestamp of the rate */
    timestamp: number;
    /** Source of the rate (e.g. "bloomberg", "fixer") */
    provider: string;
    /** Exact base rate as a decimal string */
    rateDecimal: string;
}
export interface LockExchangeRateRequest {
    sourceCurrency: string;
    targetCurrency: string;
    /** minor units of source_currency */
    amount: number;
    /** whose spread applies; in its direction, or back for a refund */
    corridorId: string;
    /** currency and source of each rate the quote must carry; refused when one is missing */
    officialRates: OfficialRate[];
    /** TEST or LIVE: whose currency positions count; anything but TEST is LIVE */
    environment: string;
    /**
     * Instead of amount: what the conversion must bring, in minor units of
     * target_currency. The amount is then the least that does, in whole units of
     * source_currency, because some wallets take no cents.
     */
    targetAmount: number;
}
/**
 * The rate an official source gives for the conversion. It is shown next to the
 * locked rate and does not change it.
 */
export interface OfficialRate {
    /** whose official rate it is */
    currency: string;
    source: string;
    /** output only: 1 source_currency = rate target_currency */
    rate: string;
}
export interface LockExchangeRateResponse {
    /** Unique ID to reference this locked rate during settlement */
    lockId: string;
    /** The guaranteed rate */
    rate: number;
    /** Unix timestamp when the lock expires */
    expiresAt: number;
    /** what the amount gets per unit, after the margin; converted_amount is exact */
    rateDecimal: string;
    /** amount converted at the locked rate, in target minor units */
    convertedAmount: number;
    /** platform FX margin on this amount, in target minor units */
    spreadCost: number;
    /** set when no source gives the pair: the currency it was priced through */
    pivot: string;
    officialRates: OfficialRate[];
    /** what is converted, in source minor units */
    amount: number;
}
export interface ConsumeExchangeRateLockRequest {
    lockId: string;
    sourceCurrency: string;
    targetCurrency: string;
    /** must equal the locked amount */
    amount: number;
    /** the payment the lock funds */
    reference: string;
    /** must be the locked one */
    corridorId: string;
}
export interface ConsumeExchangeRateLockResponse {
    rateDecimal: string;
    convertedAmount: number;
    spreadCost: number;
}
export interface SetExchangeRateRequest {
    sourceCurrency: string;
    targetCurrency: string;
    /** Decimal string, e.g. "124.50" (1 source = rate target) */
    rate: string;
    /** Where the rate comes from, e.g. "nbe-indicative" */
    source: string;
    /** admin user id who set it; empty for a feed */
    actorId: string;
}
export interface SetExchangeRateResponse {
    updatedAt: number;
}
export declare const ListExchangeRatesRequest: MessageFns<ListExchangeRatesRequest>;
export declare const ListFxPositionsRequest: MessageFns<ListFxPositionsRequest>;
export declare const FxPosition: MessageFns<FxPosition>;
export declare const ListFxPositionsResponse: MessageFns<ListFxPositionsResponse>;
export declare const SetPositionLimitRequest: MessageFns<SetPositionLimitRequest>;
export declare const SetPositionLimitResponse: MessageFns<SetPositionLimitResponse>;
export declare const CorridorSpread: MessageFns<CorridorSpread>;
export declare const RemoveExchangeRateSourceRequest: MessageFns<RemoveExchangeRateSourceRequest>;
export declare const RemoveExchangeRateSourceResponse: MessageFns<RemoveExchangeRateSourceResponse>;
export declare const RateReading: MessageFns<RateReading>;
export declare const ExchangeRate: MessageFns<ExchangeRate>;
export declare const ListExchangeRatesResponse: MessageFns<ListExchangeRatesResponse>;
export declare const GetExchangeRateRequest: MessageFns<GetExchangeRateRequest>;
export declare const GetExchangeRateResponse: MessageFns<GetExchangeRateResponse>;
export declare const LockExchangeRateRequest: MessageFns<LockExchangeRateRequest>;
export declare const OfficialRate: MessageFns<OfficialRate>;
export declare const LockExchangeRateResponse: MessageFns<LockExchangeRateResponse>;
export declare const ConsumeExchangeRateLockRequest: MessageFns<ConsumeExchangeRateLockRequest>;
export declare const ConsumeExchangeRateLockResponse: MessageFns<ConsumeExchangeRateLockResponse>;
export declare const SetExchangeRateRequest: MessageFns<SetExchangeRateRequest>;
export declare const SetExchangeRateResponse: MessageFns<SetExchangeRateResponse>;
/**
 * The FxService provides real-time Foreign Exchange rates and handles
 * Dynamic Currency Conversion (DCC) calculations for cross-border payments.
 */
export type FxServiceService = typeof FxServiceService;
export declare const FxServiceService: {
    /**
     * GetExchangeRate returns the current base (mid-market) rate. What a payment
     * gets is this less its corridor's spread: lock a rate to know it.
     */
    readonly getExchangeRate: {
        readonly path: "/fx.FxService/GetExchangeRate";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetExchangeRateRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetExchangeRateRequest;
        readonly responseSerialize: (value: GetExchangeRateResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetExchangeRateResponse;
    };
    /**
     * LockExchangeRate guarantees a conversion on a corridor for a limited time (e.g. 15 mins).
     * FAILED_PRECONDITION: the corridor has no spread, the sources do not
     * agree on a rate, or a currency is at its position limit.
     */
    readonly lockExchangeRate: {
        readonly path: "/fx.FxService/LockExchangeRate";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: LockExchangeRateRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => LockExchangeRateRequest;
        readonly responseSerialize: (value: LockExchangeRateResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => LockExchangeRateResponse;
    };
    /**
     * SetExchangeRate records what one source says about a pair (admin entry).
     * The rate payments use is the median of the fresh sources that agree.
     */
    readonly setExchangeRate: {
        readonly path: "/fx.FxService/SetExchangeRate";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SetExchangeRateRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SetExchangeRateRequest;
        readonly responseSerialize: (value: SetExchangeRateResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SetExchangeRateResponse;
    };
    /** RemoveExchangeRateSource forgets what one source said about a pair. */
    readonly removeExchangeRateSource: {
        readonly path: "/fx.FxService/RemoveExchangeRateSource";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RemoveExchangeRateSourceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RemoveExchangeRateSourceRequest;
        readonly responseSerialize: (value: RemoveExchangeRateSourceResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RemoveExchangeRateSourceResponse;
    };
    /**
     * ConsumeExchangeRateLock binds an unexpired lock to one payment, atomically.
     * A lock can fund one payment only; repeating the call for the same payment
     * returns the same answer.
     */
    readonly consumeExchangeRateLock: {
        readonly path: "/fx.FxService/ConsumeExchangeRateLock";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ConsumeExchangeRateLockRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ConsumeExchangeRateLockRequest;
        readonly responseSerialize: (value: ConsumeExchangeRateLockResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ConsumeExchangeRateLockResponse;
    };
    /** SetCorridorSpread sets the platform's margin on a corridor's conversions. */
    readonly setCorridorSpread: {
        readonly path: "/fx.FxService/SetCorridorSpread";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CorridorSpread) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CorridorSpread;
        readonly responseSerialize: (value: CorridorSpread) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CorridorSpread;
    };
    /** ListFxPositions shows how exposed the platform is in each currency. */
    readonly listFxPositions: {
        readonly path: "/fx.FxService/ListFxPositions";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListFxPositionsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListFxPositionsRequest;
        readonly responseSerialize: (value: ListFxPositionsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListFxPositionsResponse;
    };
    /**
     * SetPositionLimit sets how exposed it may get. Conversions that would go
     * further are refused; those that bring the position back are not.
     */
    readonly setPositionLimit: {
        readonly path: "/fx.FxService/SetPositionLimit";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SetPositionLimitRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SetPositionLimitRequest;
        readonly responseSerialize: (value: SetPositionLimitResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SetPositionLimitResponse;
    };
    /**
     * ListExchangeRates lists the base rates with their sources, the corridors'
     * spreads and the rules in force (admin console).
     */
    readonly listExchangeRates: {
        readonly path: "/fx.FxService/ListExchangeRates";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListExchangeRatesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListExchangeRatesRequest;
        readonly responseSerialize: (value: ListExchangeRatesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListExchangeRatesResponse;
    };
};
export interface FxServiceServer extends UntypedServiceImplementation {
    /**
     * GetExchangeRate returns the current base (mid-market) rate. What a payment
     * gets is this less its corridor's spread: lock a rate to know it.
     */
    getExchangeRate: handleUnaryCall<GetExchangeRateRequest, GetExchangeRateResponse>;
    /**
     * LockExchangeRate guarantees a conversion on a corridor for a limited time (e.g. 15 mins).
     * FAILED_PRECONDITION: the corridor has no spread, the sources do not
     * agree on a rate, or a currency is at its position limit.
     */
    lockExchangeRate: handleUnaryCall<LockExchangeRateRequest, LockExchangeRateResponse>;
    /**
     * SetExchangeRate records what one source says about a pair (admin entry).
     * The rate payments use is the median of the fresh sources that agree.
     */
    setExchangeRate: handleUnaryCall<SetExchangeRateRequest, SetExchangeRateResponse>;
    /** RemoveExchangeRateSource forgets what one source said about a pair. */
    removeExchangeRateSource: handleUnaryCall<RemoveExchangeRateSourceRequest, RemoveExchangeRateSourceResponse>;
    /**
     * ConsumeExchangeRateLock binds an unexpired lock to one payment, atomically.
     * A lock can fund one payment only; repeating the call for the same payment
     * returns the same answer.
     */
    consumeExchangeRateLock: handleUnaryCall<ConsumeExchangeRateLockRequest, ConsumeExchangeRateLockResponse>;
    /** SetCorridorSpread sets the platform's margin on a corridor's conversions. */
    setCorridorSpread: handleUnaryCall<CorridorSpread, CorridorSpread>;
    /** ListFxPositions shows how exposed the platform is in each currency. */
    listFxPositions: handleUnaryCall<ListFxPositionsRequest, ListFxPositionsResponse>;
    /**
     * SetPositionLimit sets how exposed it may get. Conversions that would go
     * further are refused; those that bring the position back are not.
     */
    setPositionLimit: handleUnaryCall<SetPositionLimitRequest, SetPositionLimitResponse>;
    /**
     * ListExchangeRates lists the base rates with their sources, the corridors'
     * spreads and the rules in force (admin console).
     */
    listExchangeRates: handleUnaryCall<ListExchangeRatesRequest, ListExchangeRatesResponse>;
}
export interface FxServiceClient extends Client {
    /**
     * GetExchangeRate returns the current base (mid-market) rate. What a payment
     * gets is this less its corridor's spread: lock a rate to know it.
     */
    getExchangeRate(request: GetExchangeRateRequest, callback: (error: ServiceError | null, response: GetExchangeRateResponse) => void): ClientUnaryCall;
    getExchangeRate(request: GetExchangeRateRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetExchangeRateResponse) => void): ClientUnaryCall;
    getExchangeRate(request: GetExchangeRateRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetExchangeRateResponse) => void): ClientUnaryCall;
    /**
     * LockExchangeRate guarantees a conversion on a corridor for a limited time (e.g. 15 mins).
     * FAILED_PRECONDITION: the corridor has no spread, the sources do not
     * agree on a rate, or a currency is at its position limit.
     */
    lockExchangeRate(request: LockExchangeRateRequest, callback: (error: ServiceError | null, response: LockExchangeRateResponse) => void): ClientUnaryCall;
    lockExchangeRate(request: LockExchangeRateRequest, metadata: Metadata, callback: (error: ServiceError | null, response: LockExchangeRateResponse) => void): ClientUnaryCall;
    lockExchangeRate(request: LockExchangeRateRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: LockExchangeRateResponse) => void): ClientUnaryCall;
    /**
     * SetExchangeRate records what one source says about a pair (admin entry).
     * The rate payments use is the median of the fresh sources that agree.
     */
    setExchangeRate(request: SetExchangeRateRequest, callback: (error: ServiceError | null, response: SetExchangeRateResponse) => void): ClientUnaryCall;
    setExchangeRate(request: SetExchangeRateRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SetExchangeRateResponse) => void): ClientUnaryCall;
    setExchangeRate(request: SetExchangeRateRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SetExchangeRateResponse) => void): ClientUnaryCall;
    /** RemoveExchangeRateSource forgets what one source said about a pair. */
    removeExchangeRateSource(request: RemoveExchangeRateSourceRequest, callback: (error: ServiceError | null, response: RemoveExchangeRateSourceResponse) => void): ClientUnaryCall;
    removeExchangeRateSource(request: RemoveExchangeRateSourceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RemoveExchangeRateSourceResponse) => void): ClientUnaryCall;
    removeExchangeRateSource(request: RemoveExchangeRateSourceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RemoveExchangeRateSourceResponse) => void): ClientUnaryCall;
    /**
     * ConsumeExchangeRateLock binds an unexpired lock to one payment, atomically.
     * A lock can fund one payment only; repeating the call for the same payment
     * returns the same answer.
     */
    consumeExchangeRateLock(request: ConsumeExchangeRateLockRequest, callback: (error: ServiceError | null, response: ConsumeExchangeRateLockResponse) => void): ClientUnaryCall;
    consumeExchangeRateLock(request: ConsumeExchangeRateLockRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ConsumeExchangeRateLockResponse) => void): ClientUnaryCall;
    consumeExchangeRateLock(request: ConsumeExchangeRateLockRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ConsumeExchangeRateLockResponse) => void): ClientUnaryCall;
    /** SetCorridorSpread sets the platform's margin on a corridor's conversions. */
    setCorridorSpread(request: CorridorSpread, callback: (error: ServiceError | null, response: CorridorSpread) => void): ClientUnaryCall;
    setCorridorSpread(request: CorridorSpread, metadata: Metadata, callback: (error: ServiceError | null, response: CorridorSpread) => void): ClientUnaryCall;
    setCorridorSpread(request: CorridorSpread, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CorridorSpread) => void): ClientUnaryCall;
    /** ListFxPositions shows how exposed the platform is in each currency. */
    listFxPositions(request: ListFxPositionsRequest, callback: (error: ServiceError | null, response: ListFxPositionsResponse) => void): ClientUnaryCall;
    listFxPositions(request: ListFxPositionsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListFxPositionsResponse) => void): ClientUnaryCall;
    listFxPositions(request: ListFxPositionsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListFxPositionsResponse) => void): ClientUnaryCall;
    /**
     * SetPositionLimit sets how exposed it may get. Conversions that would go
     * further are refused; those that bring the position back are not.
     */
    setPositionLimit(request: SetPositionLimitRequest, callback: (error: ServiceError | null, response: SetPositionLimitResponse) => void): ClientUnaryCall;
    setPositionLimit(request: SetPositionLimitRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SetPositionLimitResponse) => void): ClientUnaryCall;
    setPositionLimit(request: SetPositionLimitRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SetPositionLimitResponse) => void): ClientUnaryCall;
    /**
     * ListExchangeRates lists the base rates with their sources, the corridors'
     * spreads and the rules in force (admin console).
     */
    listExchangeRates(request: ListExchangeRatesRequest, callback: (error: ServiceError | null, response: ListExchangeRatesResponse) => void): ClientUnaryCall;
    listExchangeRates(request: ListExchangeRatesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListExchangeRatesResponse) => void): ClientUnaryCall;
    listExchangeRates(request: ListExchangeRatesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListExchangeRatesResponse) => void): ClientUnaryCall;
}
export declare const FxServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): FxServiceClient;
    service: typeof FxServiceService;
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

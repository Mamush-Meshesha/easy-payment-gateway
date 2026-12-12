import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "pricing.v1";
/**
 * One row of the price list. merchant_id "" = platform default for the
 * currency; payment_method "" = every method; min_volume = volume tier
 * (rolling volume in minor units at which the row starts to apply).
 */
export interface Price {
    id: string;
    merchantId: string;
    currency: string;
    paymentMethod: string;
    minVolume: number;
    /** 1 bp = 0.01% */
    rateBps: number;
    /** minor units of currency */
    fixedFee: number;
    /** unix ms */
    updatedAt: number;
    updatedBy: string;
}
export interface ListPricesRequest {
    /** "" = all */
    currency: string;
    /** "" = all */
    merchantId: string;
}
export interface ListPricesResponse {
    prices: Price[];
}
/**
 * The scope (merchant, currency, method, tier) identifies a row and cannot be
 * changed; delete the row and create another instead.
 */
export interface CreatePriceRequest {
    merchantId: string;
    currency: string;
    paymentMethod: string;
    minVolume: number;
    rateBps: number;
    fixedFee: number;
    actorId: string;
    reason: string;
}
export interface UpdatePriceRequest {
    id: string;
    rateBps: number;
    fixedFee: number;
    actorId: string;
    reason: string;
}
export interface DeletePriceRequest {
    id: string;
    actorId: string;
    reason: string;
}
export interface DeletePriceResponse {
}
export interface ListPriceChangesRequest {
    /** "" = all */
    currency: string;
    /** newest first; default 50, at most 200 */
    limit: number;
}
/**
 * before / after: the row as it was and as it became; unset for a create /
 * delete respectively.
 */
export interface PriceChange {
    id: string;
    priceId: string;
    /** CREATE | UPDATE | DELETE */
    action: string;
    before: Price | undefined;
    after: Price | undefined;
    actorId: string;
    reason: string;
    /** unix ms */
    changedAt: number;
}
export interface ListPriceChangesResponse {
    changes: PriceChange[];
}
export interface CalculateFeeRequest {
    merchantId: string;
    paymentMethod: string;
    amount: number;
    currency: string;
    /**
     * The merchant's succeeded volume in this currency over the caller's
     * rolling window (minor units); selects the volume tier.
     */
    rollingVolume: number;
}
export interface CalculateFeeResponse {
    totalFee: number;
    platformCut: number;
    merchantCut: number;
    appliedRules: string[];
}
export declare const Price: MessageFns<Price>;
export declare const ListPricesRequest: MessageFns<ListPricesRequest>;
export declare const ListPricesResponse: MessageFns<ListPricesResponse>;
export declare const CreatePriceRequest: MessageFns<CreatePriceRequest>;
export declare const UpdatePriceRequest: MessageFns<UpdatePriceRequest>;
export declare const DeletePriceRequest: MessageFns<DeletePriceRequest>;
export declare const DeletePriceResponse: MessageFns<DeletePriceResponse>;
export declare const ListPriceChangesRequest: MessageFns<ListPriceChangesRequest>;
export declare const PriceChange: MessageFns<PriceChange>;
export declare const ListPriceChangesResponse: MessageFns<ListPriceChangesResponse>;
export declare const CalculateFeeRequest: MessageFns<CalculateFeeRequest>;
export declare const CalculateFeeResponse: MessageFns<CalculateFeeResponse>;
export type PricingServiceService = typeof PricingServiceService;
export declare const PricingServiceService: {
    readonly calculateFee: {
        readonly path: "/pricing.v1.PricingService/CalculateFee";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CalculateFeeRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CalculateFeeRequest;
        readonly responseSerialize: (value: CalculateFeeResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CalculateFeeResponse;
    };
    /**
     * Price list administration (admin-service only). Every change is
     * recorded in the price history with the admin who made it.
     */
    readonly listPrices: {
        readonly path: "/pricing.v1.PricingService/ListPrices";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListPricesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListPricesRequest;
        readonly responseSerialize: (value: ListPricesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListPricesResponse;
    };
    readonly createPrice: {
        readonly path: "/pricing.v1.PricingService/CreatePrice";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CreatePriceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CreatePriceRequest;
        readonly responseSerialize: (value: Price) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Price;
    };
    readonly updatePrice: {
        readonly path: "/pricing.v1.PricingService/UpdatePrice";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: UpdatePriceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => UpdatePriceRequest;
        readonly responseSerialize: (value: Price) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Price;
    };
    readonly deletePrice: {
        readonly path: "/pricing.v1.PricingService/DeletePrice";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: DeletePriceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => DeletePriceRequest;
        readonly responseSerialize: (value: DeletePriceResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => DeletePriceResponse;
    };
    readonly listPriceChanges: {
        readonly path: "/pricing.v1.PricingService/ListPriceChanges";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListPriceChangesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListPriceChangesRequest;
        readonly responseSerialize: (value: ListPriceChangesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListPriceChangesResponse;
    };
};
export interface PricingServiceServer extends UntypedServiceImplementation {
    calculateFee: handleUnaryCall<CalculateFeeRequest, CalculateFeeResponse>;
    /**
     * Price list administration (admin-service only). Every change is
     * recorded in the price history with the admin who made it.
     */
    listPrices: handleUnaryCall<ListPricesRequest, ListPricesResponse>;
    createPrice: handleUnaryCall<CreatePriceRequest, Price>;
    updatePrice: handleUnaryCall<UpdatePriceRequest, Price>;
    deletePrice: handleUnaryCall<DeletePriceRequest, DeletePriceResponse>;
    listPriceChanges: handleUnaryCall<ListPriceChangesRequest, ListPriceChangesResponse>;
}
export interface PricingServiceClient extends Client {
    calculateFee(request: CalculateFeeRequest, callback: (error: ServiceError | null, response: CalculateFeeResponse) => void): ClientUnaryCall;
    calculateFee(request: CalculateFeeRequest, metadata: Metadata, callback: (error: ServiceError | null, response: CalculateFeeResponse) => void): ClientUnaryCall;
    calculateFee(request: CalculateFeeRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CalculateFeeResponse) => void): ClientUnaryCall;
    /**
     * Price list administration (admin-service only). Every change is
     * recorded in the price history with the admin who made it.
     */
    listPrices(request: ListPricesRequest, callback: (error: ServiceError | null, response: ListPricesResponse) => void): ClientUnaryCall;
    listPrices(request: ListPricesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListPricesResponse) => void): ClientUnaryCall;
    listPrices(request: ListPricesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListPricesResponse) => void): ClientUnaryCall;
    createPrice(request: CreatePriceRequest, callback: (error: ServiceError | null, response: Price) => void): ClientUnaryCall;
    createPrice(request: CreatePriceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Price) => void): ClientUnaryCall;
    createPrice(request: CreatePriceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Price) => void): ClientUnaryCall;
    updatePrice(request: UpdatePriceRequest, callback: (error: ServiceError | null, response: Price) => void): ClientUnaryCall;
    updatePrice(request: UpdatePriceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Price) => void): ClientUnaryCall;
    updatePrice(request: UpdatePriceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Price) => void): ClientUnaryCall;
    deletePrice(request: DeletePriceRequest, callback: (error: ServiceError | null, response: DeletePriceResponse) => void): ClientUnaryCall;
    deletePrice(request: DeletePriceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: DeletePriceResponse) => void): ClientUnaryCall;
    deletePrice(request: DeletePriceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: DeletePriceResponse) => void): ClientUnaryCall;
    listPriceChanges(request: ListPriceChangesRequest, callback: (error: ServiceError | null, response: ListPriceChangesResponse) => void): ClientUnaryCall;
    listPriceChanges(request: ListPriceChangesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListPriceChangesResponse) => void): ClientUnaryCall;
    listPriceChanges(request: ListPriceChangesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListPriceChangesResponse) => void): ClientUnaryCall;
}
export declare const PricingServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): PricingServiceClient;
    service: typeof PricingServiceService;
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

import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "pricing.v1";
/**
 * What a partner charges us for one part of a payment, in its currency:
 * amount × rate + fixed_fee + message_fee / payments_per_message.
 */
export interface Cost {
    /** COLLECTION | SETTLEMENT | PAYOUT */
    leg: string;
    /** provider code, or the settlement route (PAPSS, BANK) */
    partner: string;
    currency: string;
    rateBps: number;
    fixedFee: number;
    /** of one message to the partner */
    messageFee: number;
    /** how many payments usually share it; at least 1 */
    paymentsPerMessage: number;
}
/** Who gets which part of the fees of a corridor; the platform keeps the rest. */
export interface RevenueShare {
    /** "" = every corridor without its own */
    corridorId: string;
    lines: ShareLine[];
}
export interface ShareLine {
    /** e.g. ET, LICENSEE */
    party: string;
    /** of the fee, without tax */
    bps: number;
}
/** A tax on our fees for merchants of a country, added on top of the fee. */
export interface Tax {
    /** ISO 3166-1 alpha-2 */
    country: string;
    /** e.g. VAT */
    name: string;
    rateBps: number;
}
export interface Setting {
    cost?: Cost | undefined;
    share?: RevenueShare | undefined;
    tax?: Tax | undefined;
    /** this version ended the setting */
    removed: boolean;
    /** unix ms */
    changedAt: number;
    actorId: string;
    reason: string;
    id: number;
}
export interface ListSettingsRequest {
    /** COST | SHARE | TAX */
    kind: string;
    /** every version, newest first; else the ones in force */
    history: boolean;
    /** of the history; default 50, at most 200 */
    limit: number;
}
export interface ListSettingsResponse {
    settings: Setting[];
}
/** Sets value, or ends it when removed is set. */
export interface SaveSettingRequest {
    /** value, removed, actor_id and reason */
    setting: Setting | undefined;
}
export interface CostItem {
    leg: string;
    /** "" = not known yet: the dearest partner of the leg and currency */
    partner: string;
    currency: string;
    amount: number;
}
export interface EstimateCostsRequest {
    items: CostItem[];
}
export interface ItemCost {
    /** false: no cost is set for the item */
    known: boolean;
    amount: number;
    partner: string;
}
export interface EstimateCostsResponse {
    /** one per item, in order */
    costs: ItemCost[];
}
export interface SplitRevenueRequest {
    corridorId: string;
    /** without tax */
    fee: number;
}
export interface PartyAmount {
    party: string;
    amount: number;
}
export interface SplitRevenueResponse {
    /** without the platform's own part */
    parts: PartyAmount[];
}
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
    /** "" = every payment in the currency */
    corridorId: string;
    /** 0 = none */
    minFee: number;
    /** 0 = none */
    maxFee: number;
    /** sell at this price even when it costs us more */
    allowBelowCost: boolean;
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
 * The scope (merchant, corridor, currency, method, tier) identifies a row and cannot be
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
    corridorId: string;
    minFee: number;
    maxFee: number;
    allowBelowCost: boolean;
}
export interface UpdatePriceRequest {
    id: string;
    rateBps: number;
    fixedFee: number;
    actorId: string;
    reason: string;
    minFee: number;
    maxFee: number;
    allowBelowCost: boolean;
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
    /** cross-border only */
    corridorId: string;
    /** the merchant's country, whose taxes the fee carries; "" = none */
    taxCountry: string;
}
export interface CalculateFeeResponse {
    /** what the merchant pays, with tax */
    totalFee: number;
    /** the fee without tax */
    platformCut: number;
    merchantCut: number;
    appliedRules: string[];
    tax: number;
    allowBelowCost: boolean;
}
export declare const Cost: MessageFns<Cost>;
export declare const RevenueShare: MessageFns<RevenueShare>;
export declare const ShareLine: MessageFns<ShareLine>;
export declare const Tax: MessageFns<Tax>;
export declare const Setting: MessageFns<Setting>;
export declare const ListSettingsRequest: MessageFns<ListSettingsRequest>;
export declare const ListSettingsResponse: MessageFns<ListSettingsResponse>;
export declare const SaveSettingRequest: MessageFns<SaveSettingRequest>;
export declare const CostItem: MessageFns<CostItem>;
export declare const EstimateCostsRequest: MessageFns<EstimateCostsRequest>;
export declare const ItemCost: MessageFns<ItemCost>;
export declare const EstimateCostsResponse: MessageFns<EstimateCostsResponse>;
export declare const SplitRevenueRequest: MessageFns<SplitRevenueRequest>;
export declare const PartyAmount: MessageFns<PartyAmount>;
export declare const SplitRevenueResponse: MessageFns<SplitRevenueResponse>;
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
    /** What a payment will cost us: each item priced from the partner costs. */
    readonly estimateCosts: {
        readonly path: "/pricing.v1.PricingService/EstimateCosts";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: EstimateCostsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => EstimateCostsRequest;
        readonly responseSerialize: (value: EstimateCostsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => EstimateCostsResponse;
    };
    /** How a fee is shared with the partners of a corridor. */
    readonly splitRevenue: {
        readonly path: "/pricing.v1.PricingService/SplitRevenue";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SplitRevenueRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SplitRevenueRequest;
        readonly responseSerialize: (value: SplitRevenueResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SplitRevenueResponse;
    };
    /**
     * Partner costs, revenue shares and taxes (admin-service only). A change adds
     * a version; earlier ones are kept as the history.
     */
    readonly listSettings: {
        readonly path: "/pricing.v1.PricingService/ListSettings";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListSettingsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListSettingsRequest;
        readonly responseSerialize: (value: ListSettingsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListSettingsResponse;
    };
    readonly saveSetting: {
        readonly path: "/pricing.v1.PricingService/SaveSetting";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SaveSettingRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SaveSettingRequest;
        readonly responseSerialize: (value: Setting) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Setting;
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
    /** What a payment will cost us: each item priced from the partner costs. */
    estimateCosts: handleUnaryCall<EstimateCostsRequest, EstimateCostsResponse>;
    /** How a fee is shared with the partners of a corridor. */
    splitRevenue: handleUnaryCall<SplitRevenueRequest, SplitRevenueResponse>;
    /**
     * Partner costs, revenue shares and taxes (admin-service only). A change adds
     * a version; earlier ones are kept as the history.
     */
    listSettings: handleUnaryCall<ListSettingsRequest, ListSettingsResponse>;
    saveSetting: handleUnaryCall<SaveSettingRequest, Setting>;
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
    /** What a payment will cost us: each item priced from the partner costs. */
    estimateCosts(request: EstimateCostsRequest, callback: (error: ServiceError | null, response: EstimateCostsResponse) => void): ClientUnaryCall;
    estimateCosts(request: EstimateCostsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: EstimateCostsResponse) => void): ClientUnaryCall;
    estimateCosts(request: EstimateCostsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: EstimateCostsResponse) => void): ClientUnaryCall;
    /** How a fee is shared with the partners of a corridor. */
    splitRevenue(request: SplitRevenueRequest, callback: (error: ServiceError | null, response: SplitRevenueResponse) => void): ClientUnaryCall;
    splitRevenue(request: SplitRevenueRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SplitRevenueResponse) => void): ClientUnaryCall;
    splitRevenue(request: SplitRevenueRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SplitRevenueResponse) => void): ClientUnaryCall;
    /**
     * Partner costs, revenue shares and taxes (admin-service only). A change adds
     * a version; earlier ones are kept as the history.
     */
    listSettings(request: ListSettingsRequest, callback: (error: ServiceError | null, response: ListSettingsResponse) => void): ClientUnaryCall;
    listSettings(request: ListSettingsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListSettingsResponse) => void): ClientUnaryCall;
    listSettings(request: ListSettingsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListSettingsResponse) => void): ClientUnaryCall;
    saveSetting(request: SaveSettingRequest, callback: (error: ServiceError | null, response: Setting) => void): ClientUnaryCall;
    saveSetting(request: SaveSettingRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Setting) => void): ClientUnaryCall;
    saveSetting(request: SaveSettingRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Setting) => void): ClientUnaryCall;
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

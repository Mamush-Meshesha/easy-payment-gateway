import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "routing";
/**
 * One scheme in one currency; code and currency identify it. A scheme used in
 * two currencies has two rows, because limits and rails differ.
 */
export interface Scheme {
    /** ends with the country, e.g. mtn_momo_gh */
    code: string;
    /** ISO 4217 */
    currency: string;
    /** ISO 3166-1 alpha-2 */
    country: string;
    /** MOBILE_MONEY | BANK | CARD */
    type: string;
    name: string;
    /** COLLECT | PAYOUT | REFUND | QUERY | NAME_CHECK */
    capabilities: string[];
    /** per payment, minor units; 0 = none */
    minAmount: number;
    maxAmount: number;
    /** HH:MM in the country's time zone; "" = none */
    cutOff: string;
    enabled: boolean;
    /** best first */
    rails: SchemeRail[];
    /** send back unchanged; 0 creates */
    version: number;
    /** output only; empty for seeded rows */
    updatedBy: string;
    /** output only, RFC 3339 */
    updatedAt: string;
    /** how long a merchant has to answer a dispute; 0 = leave as it is */
    disputeResponseDays: number;
}
export interface SchemeRail {
    /** provider code */
    rail: string;
    /** what this rail can do; part of the scheme's */
    capabilities: string[];
    enabled: boolean;
    /** output only: passed the conformance kit; "" = not certified */
    certifiedAt: string;
}
export interface GetDisputeRulesRequest {
    /** as in ResolveRailsRequest */
    method: string;
    providerId: string;
    /** of the payer */
    country: string;
    currency: string;
}
/** NOT_FOUND: no single scheme of the catalog collected the payment. */
export interface GetDisputeRulesResponse {
    scheme: string;
    responseDays: number;
}
export interface ListSchemesRequest {
    /** "" = all */
    country: string;
}
export interface ListSchemesResponse {
    schemes: Scheme[];
}
export interface SaveSchemeRequest {
    scheme: Scheme | undefined;
    actorId: string;
    reason: string;
}
export interface RecordConformanceRequest {
    code: string;
    currency: string;
    rail: string;
    /** proven by the run */
    capabilities: string[];
    actorId: string;
    reason: string;
}
export interface ListSchemeChangesRequest {
    /** "" = all */
    code: string;
    /** newest first; default 50, at most 200 */
    limit: number;
}
export interface SchemeChange {
    id: string;
    /** absent when the scheme was created */
    before: Scheme | undefined;
    after: Scheme | undefined;
    actorId: string;
    reason: string;
    /** RFC 3339 */
    changedAt: string;
}
export interface ListSchemeChangesResponse {
    changes: SchemeChange[];
}
/**
 * iso2, iso3, name, phone_code and timezone are fixed facts; the rest can be
 * changed by an admin. "UNKNOWN" means nobody has reviewed it yet.
 */
export interface Country {
    /** ISO 3166-1 */
    iso2: string;
    iso3: string;
    name: string;
    /** calling code without "+" */
    phoneCode: string;
    /** IANA name */
    timezone: string;
    /** DISABLED | TEST_ONLY | LIVE */
    status: string;
    /** ISO 4217, primary first */
    currencies: string[];
    /** ISO 639, main first */
    languages: string[];
    regulator: string;
    /** UNKNOWN | NONE | ONBOARDING | LIVE */
    papssStatus: string;
    /** UNKNOWN | FREE | MANAGED | CONTROLLED */
    fxRegime: string;
    fxNotes: string;
    repatriationRules: string;
    /** UNKNOWN | PARTNER | OWN | SPONSOR_BANK */
    licenceRoute: string;
    /** who holds the licence */
    licensee: string;
    /** UNKNOWN | NONE | IN_COUNTRY | REGION */
    dataResidency: string;
    /** send back unchanged on update */
    version: number;
    /** output only; empty for seeded rows */
    updatedBy: string;
    /** output only, RFC 3339 */
    updatedAt: string;
    /**
     * Where the law wants the official rate on a quote: the name of the fx-service
     * source that publishes it, e.g. nbe. Empty = not required.
     */
    officialRateSource: string;
    /** the days banks work: MON, TUE, … */
    businessDays: string[];
    /** by date */
    holidays: Holiday[];
}
/** A day on which a country's banks are closed. */
export interface Holiday {
    /** YYYY-MM-DD, in the country */
    date: string;
    name: string;
}
export interface ListCountriesRequest {
}
export interface ListCountriesResponse {
    countries: Country[];
}
/** Replaces every changeable field of country.iso2. */
export interface UpdateCountryRequest {
    country: Country | undefined;
    actorId: string;
    reason: string;
}
export interface ListCountryChangesRequest {
    /** "" = all */
    iso2: string;
    /** newest first; default 50, at most 200 */
    limit: number;
}
export interface CountryChange {
    id: string;
    iso2: string;
    before: Country | undefined;
    after: Country | undefined;
    actorId: string;
    reason: string;
    /** RFC 3339 */
    changedAt: string;
}
export interface ListCountryChangesResponse {
    changes: CountryChange[];
}
export interface KpiBaseline {
    /** empty on create */
    id: string;
    corridorId: string;
    /** band, minor units of the corridor's src_currency, inclusive */
    minAmount: number;
    /** exclusive; 0 = no upper bound */
    maxAmount: number;
    /** the current route measured, e.g. "Bank wire via correspondent" */
    routeName: string;
    /** payer pays → merchant has the money */
    settlementTimeMinutes: number;
    /** all-in cost as basis points of the amount sent */
    totalCostBps: number;
    /** where the measurement comes from */
    source: string;
    /** YYYY-MM-DD */
    measuredOn: string;
    /** admin user id; required on upsert */
    updatedBy: string;
    /** output only, RFC 3339 */
    updatedAt: string;
}
export interface ListKpiBaselinesRequest {
}
export interface ListKpiBaselinesResponse {
    baselines: KpiBaseline[];
}
export interface DeleteKpiBaselineRequest {
    id: string;
}
export interface DeleteKpiBaselineResponse {
}
export interface Corridor {
    /** derived from the four keys below; ignored on upsert */
    id: string;
    /** payer's country, ISO 3166-1 alpha-2 */
    srcCountry: string;
    /** merchant's country */
    dstCountry: string;
    /** what the payer pays */
    srcCurrency: string;
    /** what the merchant is settled in */
    dstCurrency: string;
    /** provider code collecting in src_country */
    collectProvider: string;
    /** provider code paying out in dst_country */
    payoutProvider: string;
    enabled: boolean;
    /** minor units of src_currency; 0 = no minimum */
    minAmount: number;
    /** minor units of src_currency; 0 = no maximum */
    maxAmount: number;
    /** total per UTC day, minor units of src_currency; 0 = no limit */
    dailyLimit: number;
    /** settle by netting first (3.7) */
    nettingEnabled: boolean;
    /** output only: reserved against daily_limit this UTC day */
    usedToday: number;
    /** merchant's KYC tier needed for LIVE payments, 1 to 3; 0 = 1 */
    minKycTier: number;
    /** minutes the collecting provider is asked for an outcome; 0 = the default */
    collectTimeoutMin: number;
    /** the same for the paying-out provider; 0 = the default */
    payoutTimeoutMin: number;
    /** automatic retries of a failed payout, spread evenly over return_after_min */
    payoutRetries: number;
    /**
     * A corridor with a CONTROLLED country needs the regulator's or licensed
     * bank's approval of this currency route before it can be enabled.
     */
    fxApprovalRef: string;
    /** YYYY-MM-DD, the last day; empty = no end. LIVE payments stop after it */
    fxApprovedUntil: string;
    /** minutes after the first failed payout until the payer gets the money back; 0 = the default */
    returnAfterMin: number;
}
export interface ResolveCorridorRequest {
    merchantId: string;
    payerCountry: string;
    sourceCurrency: string;
    settlementCurrency: string;
    /** 0 with check_only: it is not known yet, so no limit is checked */
    amount: number;
    /** the reservation is idempotent per payment */
    paymentId: string;
    /** TEST or LIVE; anything else is treated as LIVE */
    environment: string;
    /** the merchant's KYC tier; not needed for TEST */
    kycTier: number;
    /** for a quote: every check, but nothing is reserved */
    checkOnly: boolean;
}
/** The law of a country on the corridor wants the official rate of its currency shown. */
export interface OfficialRateSource {
    currency: string;
    /** fx-service source name */
    source: string;
}
export interface ResolveCorridorResponse {
    corridor: Corridor | undefined;
    /** rates the quote must carry */
    officialRates: OfficialRateSource[];
}
export interface ListPayerOptionsRequest {
    merchantId: string;
    /** the merchant's, ISO 3166-1 alpha-2 */
    homeCountry: string;
    /** what the merchant is paid in */
    currency: string;
    /** TEST or LIVE; anything else is treated as LIVE */
    environment: string;
    kycTier: number;
}
export interface PayerMethod {
    /** of the scheme, e.g. mpesa_ke */
    code: string;
    name: string;
    /** MOBILE_MONEY, BANK or CARD */
    type: string;
    /** provider codes that collect for it */
    rails: string[];
}
export interface PayerOption {
    country: string;
    countryName: string;
    /** what the payer pays in */
    currency: string;
    /** empty for the merchant's own country */
    corridorId: string;
    methods: PayerMethod[];
    /** of the country, main first */
    languages: string[];
}
export interface ListPayerOptionsResponse {
    /** by name of the country */
    options: PayerOption[];
}
export interface ListCorridorsRequest {
    /** optional: only corridors enabled for this merchant */
    merchantId: string;
}
export interface ListCorridorsResponse {
    corridors: Corridor[];
}
export interface SetMerchantCorridorRequest {
    merchantId: string;
    corridorId: string;
    enabled: boolean;
}
export interface SetMerchantCorridorResponse {
}
export interface ResolveRailsRequest {
    /** scheme code (mtn_momo_gh), or provider code when it serves one scheme */
    method: string;
    /** optional provider UUID, used when method is not a scheme code */
    providerId: string;
    /** optional: of the payer or payee */
    country: string;
    currency: string;
    /** COLLECT or PAYOUT */
    direction: string;
    /** minor units */
    amount: number;
    /** TEST or LIVE; anything else is treated as LIVE */
    environment: string;
}
export interface RailChoice {
    /** provider code */
    rail: string;
    healthy: boolean;
}
export interface ResolveRailsResponse {
    /** the scheme's code, to send to the rail */
    scheme: string;
    /** best first, never empty */
    rails: RailChoice[];
}
export interface RecordRailResultRequest {
    rail: string;
    direction: string;
    environment: string;
    /** false: no answer, or refused for a reason of the rail's own */
    ok: boolean;
    latencyMs: number;
}
export interface RecordRailResultResponse {
}
export interface DetermineRouteRequest {
    /** The first 6-8 digits of the card (Bank Identification Number) */
    bin: string;
    /** Payment currency (e.g., USD, EUR, ETB) */
    currency: string;
    /** Payment amount in minor units */
    amount: number;
    /** To check merchant specific routing rules/preferences */
    merchantId: string;
}
export interface DetermineRouteResponse {
    /** The selected provider ID (e.g. telebirr, stripe, adyen) */
    providerId: string;
    /** Explanation for auditing (e.g. "lowest_cost", "fallback_routing") */
    routeReason: string;
    /** Estimated interchange/processing fee in minor units */
    estimatedFee: number;
}
export declare const Scheme: MessageFns<Scheme>;
export declare const SchemeRail: MessageFns<SchemeRail>;
export declare const GetDisputeRulesRequest: MessageFns<GetDisputeRulesRequest>;
export declare const GetDisputeRulesResponse: MessageFns<GetDisputeRulesResponse>;
export declare const ListSchemesRequest: MessageFns<ListSchemesRequest>;
export declare const ListSchemesResponse: MessageFns<ListSchemesResponse>;
export declare const SaveSchemeRequest: MessageFns<SaveSchemeRequest>;
export declare const RecordConformanceRequest: MessageFns<RecordConformanceRequest>;
export declare const ListSchemeChangesRequest: MessageFns<ListSchemeChangesRequest>;
export declare const SchemeChange: MessageFns<SchemeChange>;
export declare const ListSchemeChangesResponse: MessageFns<ListSchemeChangesResponse>;
export declare const Country: MessageFns<Country>;
export declare const Holiday: MessageFns<Holiday>;
export declare const ListCountriesRequest: MessageFns<ListCountriesRequest>;
export declare const ListCountriesResponse: MessageFns<ListCountriesResponse>;
export declare const UpdateCountryRequest: MessageFns<UpdateCountryRequest>;
export declare const ListCountryChangesRequest: MessageFns<ListCountryChangesRequest>;
export declare const CountryChange: MessageFns<CountryChange>;
export declare const ListCountryChangesResponse: MessageFns<ListCountryChangesResponse>;
export declare const KpiBaseline: MessageFns<KpiBaseline>;
export declare const ListKpiBaselinesRequest: MessageFns<ListKpiBaselinesRequest>;
export declare const ListKpiBaselinesResponse: MessageFns<ListKpiBaselinesResponse>;
export declare const DeleteKpiBaselineRequest: MessageFns<DeleteKpiBaselineRequest>;
export declare const DeleteKpiBaselineResponse: MessageFns<DeleteKpiBaselineResponse>;
export declare const Corridor: MessageFns<Corridor>;
export declare const ResolveCorridorRequest: MessageFns<ResolveCorridorRequest>;
export declare const OfficialRateSource: MessageFns<OfficialRateSource>;
export declare const ResolveCorridorResponse: MessageFns<ResolveCorridorResponse>;
export declare const ListPayerOptionsRequest: MessageFns<ListPayerOptionsRequest>;
export declare const PayerMethod: MessageFns<PayerMethod>;
export declare const PayerOption: MessageFns<PayerOption>;
export declare const ListPayerOptionsResponse: MessageFns<ListPayerOptionsResponse>;
export declare const ListCorridorsRequest: MessageFns<ListCorridorsRequest>;
export declare const ListCorridorsResponse: MessageFns<ListCorridorsResponse>;
export declare const SetMerchantCorridorRequest: MessageFns<SetMerchantCorridorRequest>;
export declare const SetMerchantCorridorResponse: MessageFns<SetMerchantCorridorResponse>;
export declare const ResolveRailsRequest: MessageFns<ResolveRailsRequest>;
export declare const RailChoice: MessageFns<RailChoice>;
export declare const ResolveRailsResponse: MessageFns<ResolveRailsResponse>;
export declare const RecordRailResultRequest: MessageFns<RecordRailResultRequest>;
export declare const RecordRailResultResponse: MessageFns<RecordRailResultResponse>;
export declare const DetermineRouteRequest: MessageFns<DetermineRouteRequest>;
export declare const DetermineRouteResponse: MessageFns<DetermineRouteResponse>;
/**
 * The RoutingService is responsible for dynamically selecting the best acquiring
 * bank or provider based on BIN metadata, cost, and historical success rates.
 */
export type RoutingServiceService = typeof RoutingServiceService;
export declare const RoutingServiceService: {
    /** DetermineRoute analyzes a card BIN and payment metadata to return the optimal provider route. */
    readonly determineRoute: {
        readonly path: "/routing.RoutingService/DetermineRoute";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: DetermineRouteRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => DetermineRouteRequest;
        readonly responseSerialize: (value: DetermineRouteResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => DetermineRouteResponse;
    };
    /**
     * Cross-border corridors (config, not code).
     * ResolveCorridor picks the corridor for a payment and reserves its amount
     * against the corridor's daily limit. Errors: NOT_FOUND (no corridor),
     * PERMISSION_DENIED (merchant not enabled), FAILED_PRECONDITION (corridor
     * disabled, a country not open for the payment's environment, or a LIVE payment
     * on a rail that is not certified or above the merchant's KYC tier),
     * OUT_OF_RANGE (amount or daily limit).
     */
    readonly resolveCorridor: {
        readonly path: "/routing.RoutingService/ResolveCorridor";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ResolveCorridorRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ResolveCorridorRequest;
        readonly responseSerialize: (value: ResolveCorridorResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ResolveCorridorResponse;
    };
    /**
     * ListPayerOptions returns where payers of a merchant can pay from, and how:
     * the corridors that take its payments now, and its own country. Amount
     * limits are checked when a payment is priced.
     */
    readonly listPayerOptions: {
        readonly path: "/routing.RoutingService/ListPayerOptions";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListPayerOptionsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListPayerOptionsRequest;
        readonly responseSerialize: (value: ListPayerOptionsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListPayerOptionsResponse;
    };
    readonly upsertCorridor: {
        readonly path: "/routing.RoutingService/UpsertCorridor";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: Corridor) => Buffer;
        readonly requestDeserialize: (value: Buffer) => Corridor;
        readonly responseSerialize: (value: Corridor) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Corridor;
    };
    readonly listCorridors: {
        readonly path: "/routing.RoutingService/ListCorridors";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListCorridorsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListCorridorsRequest;
        readonly responseSerialize: (value: ListCorridorsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListCorridorsResponse;
    };
    readonly setMerchantCorridor: {
        readonly path: "/routing.RoutingService/SetMerchantCorridor";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SetMerchantCorridorRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SetMerchantCorridorRequest;
        readonly responseSerialize: (value: SetMerchantCorridorResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SetMerchantCorridorResponse;
    };
    /**
     * KPI baselines: what the current route costs and takes, per corridor and
     * amount band, to compare the gateway against. Errors: INVALID_ARGUMENT,
     * NOT_FOUND (corridor or baseline), ALREADY_EXISTS (same band and route).
     */
    readonly listKpiBaselines: {
        readonly path: "/routing.RoutingService/ListKpiBaselines";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListKpiBaselinesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListKpiBaselinesRequest;
        readonly responseSerialize: (value: ListKpiBaselinesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListKpiBaselinesResponse;
    };
    readonly upsertKpiBaseline: {
        readonly path: "/routing.RoutingService/UpsertKpiBaseline";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: KpiBaseline) => Buffer;
        readonly requestDeserialize: (value: Buffer) => KpiBaseline;
        readonly responseSerialize: (value: KpiBaseline) => Buffer;
        readonly responseDeserialize: (value: Buffer) => KpiBaseline;
    };
    readonly deleteKpiBaseline: {
        readonly path: "/routing.RoutingService/DeleteKpiBaseline";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: DeleteKpiBaselineRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => DeleteKpiBaselineRequest;
        readonly responseSerialize: (value: DeleteKpiBaselineResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => DeleteKpiBaselineResponse;
    };
    /**
     * ResolveRails returns the rails that can move an amount, in the order to try
     * them. LIVE needs a certified rail. Errors: NOT_FOUND (the method is not one
     * scheme of the catalog, or has no certified rail), FAILED_PRECONDITION
     * (scheme or all its rails switched off), OUT_OF_RANGE (the scheme's limits).
     */
    readonly resolveRails: {
        readonly path: "/routing.RoutingService/ResolveRails";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ResolveRailsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ResolveRailsRequest;
        readonly responseSerialize: (value: ResolveRailsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ResolveRailsResponse;
    };
    /** RecordRailResult reports how a rail answered; its health orders the rails. */
    readonly recordRailResult: {
        readonly path: "/routing.RoutingService/RecordRailResult";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordRailResultRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordRailResultRequest;
        readonly responseSerialize: (value: RecordRailResultResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordRailResultResponse;
    };
    /**
     * Country registry: what is known about each country and whether payments
     * may touch it. Errors: INVALID_ARGUMENT, NOT_FOUND, FAILED_PRECONDITION
     * (not ready for the status asked), ABORTED (changed since it was read).
     */
    readonly listCountries: {
        readonly path: "/routing.RoutingService/ListCountries";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListCountriesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListCountriesRequest;
        readonly responseSerialize: (value: ListCountriesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListCountriesResponse;
    };
    readonly updateCountry: {
        readonly path: "/routing.RoutingService/UpdateCountry";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: UpdateCountryRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => UpdateCountryRequest;
        readonly responseSerialize: (value: Country) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Country;
    };
    readonly listCountryChanges: {
        readonly path: "/routing.RoutingService/ListCountryChanges";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListCountryChangesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListCountryChangesRequest;
        readonly responseSerialize: (value: ListCountryChangesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListCountryChangesResponse;
    };
    /**
     * Scheme catalog: the wallets and bank transfers of each country and the
     * rails (provider codes) that serve them. SaveScheme creates (version 0) or
     * replaces. Errors: INVALID_ARGUMENT, NOT_FOUND, ABORTED (changed since it
     * was read, or already exists).
     * The dispute rules of the scheme a payment was collected through.
     */
    readonly getDisputeRules: {
        readonly path: "/routing.RoutingService/GetDisputeRules";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetDisputeRulesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetDisputeRulesRequest;
        readonly responseSerialize: (value: GetDisputeRulesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetDisputeRulesResponse;
    };
    readonly listSchemes: {
        readonly path: "/routing.RoutingService/ListSchemes";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListSchemesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListSchemesRequest;
        readonly responseSerialize: (value: ListSchemesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListSchemesResponse;
    };
    readonly saveScheme: {
        readonly path: "/routing.RoutingService/SaveScheme";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SaveSchemeRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SaveSchemeRequest;
        readonly responseSerialize: (value: Scheme) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Scheme;
    };
    /**
     * RecordConformance stores the result of a conformance run for one rail of a
     * scheme: certified when capabilities cover everything the rail does there,
     * otherwise its certificate is removed.
     */
    readonly recordConformance: {
        readonly path: "/routing.RoutingService/RecordConformance";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordConformanceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordConformanceRequest;
        readonly responseSerialize: (value: Scheme) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Scheme;
    };
    readonly listSchemeChanges: {
        readonly path: "/routing.RoutingService/ListSchemeChanges";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListSchemeChangesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListSchemeChangesRequest;
        readonly responseSerialize: (value: ListSchemeChangesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListSchemeChangesResponse;
    };
};
export interface RoutingServiceServer extends UntypedServiceImplementation {
    /** DetermineRoute analyzes a card BIN and payment metadata to return the optimal provider route. */
    determineRoute: handleUnaryCall<DetermineRouteRequest, DetermineRouteResponse>;
    /**
     * Cross-border corridors (config, not code).
     * ResolveCorridor picks the corridor for a payment and reserves its amount
     * against the corridor's daily limit. Errors: NOT_FOUND (no corridor),
     * PERMISSION_DENIED (merchant not enabled), FAILED_PRECONDITION (corridor
     * disabled, a country not open for the payment's environment, or a LIVE payment
     * on a rail that is not certified or above the merchant's KYC tier),
     * OUT_OF_RANGE (amount or daily limit).
     */
    resolveCorridor: handleUnaryCall<ResolveCorridorRequest, ResolveCorridorResponse>;
    /**
     * ListPayerOptions returns where payers of a merchant can pay from, and how:
     * the corridors that take its payments now, and its own country. Amount
     * limits are checked when a payment is priced.
     */
    listPayerOptions: handleUnaryCall<ListPayerOptionsRequest, ListPayerOptionsResponse>;
    upsertCorridor: handleUnaryCall<Corridor, Corridor>;
    listCorridors: handleUnaryCall<ListCorridorsRequest, ListCorridorsResponse>;
    setMerchantCorridor: handleUnaryCall<SetMerchantCorridorRequest, SetMerchantCorridorResponse>;
    /**
     * KPI baselines: what the current route costs and takes, per corridor and
     * amount band, to compare the gateway against. Errors: INVALID_ARGUMENT,
     * NOT_FOUND (corridor or baseline), ALREADY_EXISTS (same band and route).
     */
    listKpiBaselines: handleUnaryCall<ListKpiBaselinesRequest, ListKpiBaselinesResponse>;
    upsertKpiBaseline: handleUnaryCall<KpiBaseline, KpiBaseline>;
    deleteKpiBaseline: handleUnaryCall<DeleteKpiBaselineRequest, DeleteKpiBaselineResponse>;
    /**
     * ResolveRails returns the rails that can move an amount, in the order to try
     * them. LIVE needs a certified rail. Errors: NOT_FOUND (the method is not one
     * scheme of the catalog, or has no certified rail), FAILED_PRECONDITION
     * (scheme or all its rails switched off), OUT_OF_RANGE (the scheme's limits).
     */
    resolveRails: handleUnaryCall<ResolveRailsRequest, ResolveRailsResponse>;
    /** RecordRailResult reports how a rail answered; its health orders the rails. */
    recordRailResult: handleUnaryCall<RecordRailResultRequest, RecordRailResultResponse>;
    /**
     * Country registry: what is known about each country and whether payments
     * may touch it. Errors: INVALID_ARGUMENT, NOT_FOUND, FAILED_PRECONDITION
     * (not ready for the status asked), ABORTED (changed since it was read).
     */
    listCountries: handleUnaryCall<ListCountriesRequest, ListCountriesResponse>;
    updateCountry: handleUnaryCall<UpdateCountryRequest, Country>;
    listCountryChanges: handleUnaryCall<ListCountryChangesRequest, ListCountryChangesResponse>;
    /**
     * Scheme catalog: the wallets and bank transfers of each country and the
     * rails (provider codes) that serve them. SaveScheme creates (version 0) or
     * replaces. Errors: INVALID_ARGUMENT, NOT_FOUND, ABORTED (changed since it
     * was read, or already exists).
     * The dispute rules of the scheme a payment was collected through.
     */
    getDisputeRules: handleUnaryCall<GetDisputeRulesRequest, GetDisputeRulesResponse>;
    listSchemes: handleUnaryCall<ListSchemesRequest, ListSchemesResponse>;
    saveScheme: handleUnaryCall<SaveSchemeRequest, Scheme>;
    /**
     * RecordConformance stores the result of a conformance run for one rail of a
     * scheme: certified when capabilities cover everything the rail does there,
     * otherwise its certificate is removed.
     */
    recordConformance: handleUnaryCall<RecordConformanceRequest, Scheme>;
    listSchemeChanges: handleUnaryCall<ListSchemeChangesRequest, ListSchemeChangesResponse>;
}
export interface RoutingServiceClient extends Client {
    /** DetermineRoute analyzes a card BIN and payment metadata to return the optimal provider route. */
    determineRoute(request: DetermineRouteRequest, callback: (error: ServiceError | null, response: DetermineRouteResponse) => void): ClientUnaryCall;
    determineRoute(request: DetermineRouteRequest, metadata: Metadata, callback: (error: ServiceError | null, response: DetermineRouteResponse) => void): ClientUnaryCall;
    determineRoute(request: DetermineRouteRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: DetermineRouteResponse) => void): ClientUnaryCall;
    /**
     * Cross-border corridors (config, not code).
     * ResolveCorridor picks the corridor for a payment and reserves its amount
     * against the corridor's daily limit. Errors: NOT_FOUND (no corridor),
     * PERMISSION_DENIED (merchant not enabled), FAILED_PRECONDITION (corridor
     * disabled, a country not open for the payment's environment, or a LIVE payment
     * on a rail that is not certified or above the merchant's KYC tier),
     * OUT_OF_RANGE (amount or daily limit).
     */
    resolveCorridor(request: ResolveCorridorRequest, callback: (error: ServiceError | null, response: ResolveCorridorResponse) => void): ClientUnaryCall;
    resolveCorridor(request: ResolveCorridorRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ResolveCorridorResponse) => void): ClientUnaryCall;
    resolveCorridor(request: ResolveCorridorRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ResolveCorridorResponse) => void): ClientUnaryCall;
    /**
     * ListPayerOptions returns where payers of a merchant can pay from, and how:
     * the corridors that take its payments now, and its own country. Amount
     * limits are checked when a payment is priced.
     */
    listPayerOptions(request: ListPayerOptionsRequest, callback: (error: ServiceError | null, response: ListPayerOptionsResponse) => void): ClientUnaryCall;
    listPayerOptions(request: ListPayerOptionsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListPayerOptionsResponse) => void): ClientUnaryCall;
    listPayerOptions(request: ListPayerOptionsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListPayerOptionsResponse) => void): ClientUnaryCall;
    upsertCorridor(request: Corridor, callback: (error: ServiceError | null, response: Corridor) => void): ClientUnaryCall;
    upsertCorridor(request: Corridor, metadata: Metadata, callback: (error: ServiceError | null, response: Corridor) => void): ClientUnaryCall;
    upsertCorridor(request: Corridor, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Corridor) => void): ClientUnaryCall;
    listCorridors(request: ListCorridorsRequest, callback: (error: ServiceError | null, response: ListCorridorsResponse) => void): ClientUnaryCall;
    listCorridors(request: ListCorridorsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListCorridorsResponse) => void): ClientUnaryCall;
    listCorridors(request: ListCorridorsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListCorridorsResponse) => void): ClientUnaryCall;
    setMerchantCorridor(request: SetMerchantCorridorRequest, callback: (error: ServiceError | null, response: SetMerchantCorridorResponse) => void): ClientUnaryCall;
    setMerchantCorridor(request: SetMerchantCorridorRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SetMerchantCorridorResponse) => void): ClientUnaryCall;
    setMerchantCorridor(request: SetMerchantCorridorRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SetMerchantCorridorResponse) => void): ClientUnaryCall;
    /**
     * KPI baselines: what the current route costs and takes, per corridor and
     * amount band, to compare the gateway against. Errors: INVALID_ARGUMENT,
     * NOT_FOUND (corridor or baseline), ALREADY_EXISTS (same band and route).
     */
    listKpiBaselines(request: ListKpiBaselinesRequest, callback: (error: ServiceError | null, response: ListKpiBaselinesResponse) => void): ClientUnaryCall;
    listKpiBaselines(request: ListKpiBaselinesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListKpiBaselinesResponse) => void): ClientUnaryCall;
    listKpiBaselines(request: ListKpiBaselinesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListKpiBaselinesResponse) => void): ClientUnaryCall;
    upsertKpiBaseline(request: KpiBaseline, callback: (error: ServiceError | null, response: KpiBaseline) => void): ClientUnaryCall;
    upsertKpiBaseline(request: KpiBaseline, metadata: Metadata, callback: (error: ServiceError | null, response: KpiBaseline) => void): ClientUnaryCall;
    upsertKpiBaseline(request: KpiBaseline, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: KpiBaseline) => void): ClientUnaryCall;
    deleteKpiBaseline(request: DeleteKpiBaselineRequest, callback: (error: ServiceError | null, response: DeleteKpiBaselineResponse) => void): ClientUnaryCall;
    deleteKpiBaseline(request: DeleteKpiBaselineRequest, metadata: Metadata, callback: (error: ServiceError | null, response: DeleteKpiBaselineResponse) => void): ClientUnaryCall;
    deleteKpiBaseline(request: DeleteKpiBaselineRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: DeleteKpiBaselineResponse) => void): ClientUnaryCall;
    /**
     * ResolveRails returns the rails that can move an amount, in the order to try
     * them. LIVE needs a certified rail. Errors: NOT_FOUND (the method is not one
     * scheme of the catalog, or has no certified rail), FAILED_PRECONDITION
     * (scheme or all its rails switched off), OUT_OF_RANGE (the scheme's limits).
     */
    resolveRails(request: ResolveRailsRequest, callback: (error: ServiceError | null, response: ResolveRailsResponse) => void): ClientUnaryCall;
    resolveRails(request: ResolveRailsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ResolveRailsResponse) => void): ClientUnaryCall;
    resolveRails(request: ResolveRailsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ResolveRailsResponse) => void): ClientUnaryCall;
    /** RecordRailResult reports how a rail answered; its health orders the rails. */
    recordRailResult(request: RecordRailResultRequest, callback: (error: ServiceError | null, response: RecordRailResultResponse) => void): ClientUnaryCall;
    recordRailResult(request: RecordRailResultRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordRailResultResponse) => void): ClientUnaryCall;
    recordRailResult(request: RecordRailResultRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordRailResultResponse) => void): ClientUnaryCall;
    /**
     * Country registry: what is known about each country and whether payments
     * may touch it. Errors: INVALID_ARGUMENT, NOT_FOUND, FAILED_PRECONDITION
     * (not ready for the status asked), ABORTED (changed since it was read).
     */
    listCountries(request: ListCountriesRequest, callback: (error: ServiceError | null, response: ListCountriesResponse) => void): ClientUnaryCall;
    listCountries(request: ListCountriesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListCountriesResponse) => void): ClientUnaryCall;
    listCountries(request: ListCountriesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListCountriesResponse) => void): ClientUnaryCall;
    updateCountry(request: UpdateCountryRequest, callback: (error: ServiceError | null, response: Country) => void): ClientUnaryCall;
    updateCountry(request: UpdateCountryRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Country) => void): ClientUnaryCall;
    updateCountry(request: UpdateCountryRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Country) => void): ClientUnaryCall;
    listCountryChanges(request: ListCountryChangesRequest, callback: (error: ServiceError | null, response: ListCountryChangesResponse) => void): ClientUnaryCall;
    listCountryChanges(request: ListCountryChangesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListCountryChangesResponse) => void): ClientUnaryCall;
    listCountryChanges(request: ListCountryChangesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListCountryChangesResponse) => void): ClientUnaryCall;
    /**
     * Scheme catalog: the wallets and bank transfers of each country and the
     * rails (provider codes) that serve them. SaveScheme creates (version 0) or
     * replaces. Errors: INVALID_ARGUMENT, NOT_FOUND, ABORTED (changed since it
     * was read, or already exists).
     * The dispute rules of the scheme a payment was collected through.
     */
    getDisputeRules(request: GetDisputeRulesRequest, callback: (error: ServiceError | null, response: GetDisputeRulesResponse) => void): ClientUnaryCall;
    getDisputeRules(request: GetDisputeRulesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetDisputeRulesResponse) => void): ClientUnaryCall;
    getDisputeRules(request: GetDisputeRulesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetDisputeRulesResponse) => void): ClientUnaryCall;
    listSchemes(request: ListSchemesRequest, callback: (error: ServiceError | null, response: ListSchemesResponse) => void): ClientUnaryCall;
    listSchemes(request: ListSchemesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListSchemesResponse) => void): ClientUnaryCall;
    listSchemes(request: ListSchemesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListSchemesResponse) => void): ClientUnaryCall;
    saveScheme(request: SaveSchemeRequest, callback: (error: ServiceError | null, response: Scheme) => void): ClientUnaryCall;
    saveScheme(request: SaveSchemeRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Scheme) => void): ClientUnaryCall;
    saveScheme(request: SaveSchemeRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Scheme) => void): ClientUnaryCall;
    /**
     * RecordConformance stores the result of a conformance run for one rail of a
     * scheme: certified when capabilities cover everything the rail does there,
     * otherwise its certificate is removed.
     */
    recordConformance(request: RecordConformanceRequest, callback: (error: ServiceError | null, response: Scheme) => void): ClientUnaryCall;
    recordConformance(request: RecordConformanceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Scheme) => void): ClientUnaryCall;
    recordConformance(request: RecordConformanceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Scheme) => void): ClientUnaryCall;
    listSchemeChanges(request: ListSchemeChangesRequest, callback: (error: ServiceError | null, response: ListSchemeChangesResponse) => void): ClientUnaryCall;
    listSchemeChanges(request: ListSchemeChangesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListSchemeChangesResponse) => void): ClientUnaryCall;
    listSchemeChanges(request: ListSchemeChangesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListSchemeChangesResponse) => void): ClientUnaryCall;
}
export declare const RoutingServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): RoutingServiceClient;
    service: typeof RoutingServiceService;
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

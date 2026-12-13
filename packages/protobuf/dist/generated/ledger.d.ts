import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "ledger";
export interface RecordJournalEntryRequest {
    referenceType: string;
    referenceId: string;
    currency: string;
    lines: JournalLineRequest[];
    providerId: string;
    providerTransactionId: string;
    environment: string;
}
export interface JournalLineRequest {
    accountId: string;
    /** "DEBIT" or "CREDIT" */
    direction: string;
    amount: number;
    /**
     * Instead of account_id: a platform account group (PROVIDER_RECEIVABLE,
     * PLATFORM_REVENUE, DISPUTE_HOLD, FX_POSITION, PAYER_RETURN_PAYABLE), resolved to the system
     * account for the entry's currency and environment.
     */
    accountGroup: string;
    /** refuse the entry if the account holds less than amount */
    noOverdraft: boolean;
    /**
     * For REVENUE_SHARE_PAYABLE and TAX_PAYABLE, which have one account per
     * holder: the party (e.g. LICENSEE) or the country (e.g. ET).
     */
    holder: string;
}
export interface RecordCrossBorderEntryRequest {
    paymentId: string;
    merchantId: string;
    environment: string;
    providerId: string;
    providerTransactionId: string;
    /** collected from the payer */
    sourceCurrency: string;
    /** minor units of source_currency */
    sourceAmount: number;
    /** minor units of source_currency, kept by the platform */
    platformFee: number;
    /** the merchant's settlement currency */
    targetCurrency: string;
    /** source_amount converted at the locked rate (minor units) */
    targetAmount: number;
    fxLockId: string;
    /** the part of platform_fee that is tax */
    taxAmount: number;
    /** whose tax it is; required with tax_amount */
    taxCountry: string;
}
export interface RecordCrossBorderEntryResponse {
    success: boolean;
    error: string;
    /** credited to the merchant, minor units of target_currency */
    merchantCredit: number;
}
export interface ListFxPositionsRequest {
    /** TEST or LIVE */
    environment: string;
}
export interface CurrencyPosition {
    currency: string;
    /** of the asset account FX_POSITION, minor units: negative = collected and not exchanged yet */
    balance: number;
}
export interface ListFxPositionsResponse {
    positions: CurrencyPosition[];
}
export interface RecordFxTradeRequest {
    /** UUID chosen by the caller */
    tradeId: string;
    environment: string;
    soldCurrency: string;
    /** minor units */
    soldAmount: number;
    boughtCurrency: string;
    boughtAmount: number;
    /** the bank's reference of the deal */
    bankReference: string;
}
/**
 * INVALID_ARGUMENT: amounts, currencies or the reference are missing.
 * ALREADY_EXISTS: the trade_id is booked with other amounts.
 */
export interface RecordFxTradeResponse {
}
export interface ListPayablesRequest {
    /** TEST or LIVE */
    environment: string;
}
export interface Payable {
    /** REVENUE_SHARE_PAYABLE or TAX_PAYABLE */
    accountGroup: string;
    /** the party or the country */
    holder: string;
    currency: string;
    /** owed, minor units */
    balance: number;
}
export interface ListPayablesResponse {
    payables: Payable[];
}
export interface PayPayableRequest {
    /** UUID chosen by the caller */
    paymentId: string;
    environment: string;
    accountGroup: string;
    holder: string;
    currency: string;
    /** minor units */
    amount: number;
    bankReference: string;
}
/**
 * INVALID_ARGUMENT: something is missing. FAILED_PRECONDITION: more than is owed.
 * ALREADY_EXISTS: the payment_id is booked with another amount.
 */
export interface PayPayableResponse {
}
export interface RecordReturnRequest {
    paymentId: string;
    step: RecordReturnRequest_Step;
}
export declare enum RecordReturnRequest_Step {
    STEP_UNSPECIFIED = 0,
    /** OWED - take the credit back from the merchant; the platform owes the payer the full amount */
    OWED = 1,
    /** PAID - the provider returned the money to the payer */
    PAID = 2,
    UNRECOGNIZED = -1
}
export declare function recordReturnRequest_StepFromJSON(object: any): RecordReturnRequest_Step;
export declare function recordReturnRequest_StepToJSON(object: RecordReturnRequest_Step): string;
/**
 * NOT_FOUND: the payment is not posted as cross-border, or PAID before OWED.
 * FAILED_PRECONDITION: the merchant no longer has the money.
 */
export interface RecordReturnResponse {
}
export interface RecordJournalEntryResponse {
    success: boolean;
    error: string;
    journalEntryId: string;
    /** a no_overdraft line was not covered; nothing was posted */
    insufficientFunds: boolean;
}
export interface GetLedgerEntriesRequest {
    providerId: string;
    providerTransactionIds: string[];
}
export interface GetLedgerEntriesResponse {
    entries: LedgerEntry[];
}
export interface ReserveFundsRequest {
    merchantId: string;
    currency: string;
    amount: number;
    /** Settlement ID */
    referenceId: string;
    environment: string;
}
export interface ReserveFundsResponse {
    status: string;
}
export interface ReleaseReservedFundsRequest {
    merchantId: string;
    currency: string;
    amount: number;
    /** Settlement ID */
    originalReferenceId: string;
    environment: string;
}
export interface ReleaseReservedFundsResponse {
    status: string;
}
export interface CompleteSettlementRequest {
    merchantId: string;
    currency: string;
    amount: number;
    /** Settlement ID */
    originalReferenceId: string;
    environment: string;
}
export interface CompleteSettlementResponse {
    status: string;
}
export interface GetOrCreateMerchantAccountRequest {
    merchantId: string;
    currency: string;
    environment: string;
    /** e.g. "MERCHANT_PAYABLE", "SETTLEMENT_RESERVE", "DISPUTE_HOLD" */
    accountGroup: string;
}
export interface GetOrCreateMerchantAccountResponse {
    accountId: string;
    name: string;
    accountType: string;
    accountGroup: string;
    currency: string;
    balanceMinorUnits: number;
}
export interface LedgerEntry {
    journalEntryId: string;
    referenceType: string;
    referenceId: string;
    providerId: string;
    providerTransactionId: string;
    amount: number;
    currency: string;
    effectiveAt: string;
    /**
     * What the entry did to the requesting merchant's balances; empty when the
     * request names no merchant. amount above is the entry's total size.
     */
    changes: BalanceChange[];
}
export interface BalanceChange {
    /** MERCHANT_PAYABLE, SETTLEMENT_RESERVE or SETTLED */
    accountGroup: string;
    /** signed change in minor units */
    amount: number;
}
export interface GetLedgerBalancesRequest {
    /** Must match RequestContext.merchant_id */
    merchantId: string;
    /** Optional: filter by currency */
    currency: string;
}
export interface AccountBalance {
    accountId: string;
    accountType: string;
    accountGroup: string;
    currency: string;
    balanceMinorUnits: number;
}
export interface GetLedgerBalancesResponse {
    balances: AccountBalance[];
}
export interface GetLedgerEntriesPaginatedRequest {
    /** Must match RequestContext.merchant_id */
    merchantId: string;
    /** Optional filter */
    currency: string;
    /** Cursor-based pagination; empty = first page */
    afterCursor: string;
    /** Max results per page; server enforces ceiling */
    limit: number;
}
export interface GetLedgerEntriesPaginatedResponse {
    entries: LedgerEntry[];
    /** Empty if no more pages */
    nextCursor: string;
    hasMore: boolean;
}
/**
 * Statement Messages
 * All amounts are minor units of currency, from journal lines created in
 * [from, to). Available balance = the merchant's MERCHANT_PAYABLE account, and
 * closing_balance = opening_balance + payments_net - refunds - reserved
 *                   + released + other, exactly.
 */
export interface GetMerchantStatementRequest {
    merchantId: string;
    /** LIVE or TEST */
    environment: string;
    currency: string;
    /** RFC 3339, inclusive */
    from: string;
    /** RFC 3339, exclusive */
    to: string;
}
export interface GetMerchantStatementResponse {
    /** available balance at from */
    openingBalance: number;
    /** available balance at to */
    closingBalance: number;
    /** credited by payments (after fees) */
    paymentsNet: number;
    paymentsCount: number;
    /** platform fees charged in this currency on the merchant's payments */
    fees: number;
    /** debited by refunds */
    refunds: number;
    /** moved to payouts in progress */
    reserved: number;
    /** returned from failed payouts */
    released: number;
    /** payouts completed (from the reserve; informational) */
    paidOut: number;
    /** any other movement of the available balance (signed) */
    other: number;
}
/**
 * One amount moved between two accounts of the platform. PARTNER_BALANCE is the
 * partner's own; the others exist once per currency: PROVIDER_RECEIVABLE,
 * PAYOUTS_CONFIRMED, TREASURY_FLOAT, PARTNER_COST, PARTNER_SUSPENSE, PARTNER_OPENING.
 */
export interface PartnerEntry {
    /** a repeated one changes nothing */
    referenceId: string;
    environment: string;
    partner: string;
    currency: string;
    /** minor units, above 0 */
    amount: number;
    debitGroup: string;
    creditGroup: string;
}
export interface RecordPartnerEntriesRequest {
    /** at most 500 */
    entries: PartnerEntry[];
}
/** INVALID_ARGUMENT: something is missing. ALREADY_EXISTS: booked with other figures. */
export interface RecordPartnerEntriesResponse {
}
export interface GetPartnerBalanceRequest {
    environment: string;
    partner: string;
    currency: string;
}
export interface GetPartnerBalanceResponse {
    balance: number;
}
export declare const RecordJournalEntryRequest: MessageFns<RecordJournalEntryRequest>;
export declare const JournalLineRequest: MessageFns<JournalLineRequest>;
export declare const RecordCrossBorderEntryRequest: MessageFns<RecordCrossBorderEntryRequest>;
export declare const RecordCrossBorderEntryResponse: MessageFns<RecordCrossBorderEntryResponse>;
export declare const ListFxPositionsRequest: MessageFns<ListFxPositionsRequest>;
export declare const CurrencyPosition: MessageFns<CurrencyPosition>;
export declare const ListFxPositionsResponse: MessageFns<ListFxPositionsResponse>;
export declare const RecordFxTradeRequest: MessageFns<RecordFxTradeRequest>;
export declare const RecordFxTradeResponse: MessageFns<RecordFxTradeResponse>;
export declare const ListPayablesRequest: MessageFns<ListPayablesRequest>;
export declare const Payable: MessageFns<Payable>;
export declare const ListPayablesResponse: MessageFns<ListPayablesResponse>;
export declare const PayPayableRequest: MessageFns<PayPayableRequest>;
export declare const PayPayableResponse: MessageFns<PayPayableResponse>;
export declare const RecordReturnRequest: MessageFns<RecordReturnRequest>;
export declare const RecordReturnResponse: MessageFns<RecordReturnResponse>;
export declare const RecordJournalEntryResponse: MessageFns<RecordJournalEntryResponse>;
export declare const GetLedgerEntriesRequest: MessageFns<GetLedgerEntriesRequest>;
export declare const GetLedgerEntriesResponse: MessageFns<GetLedgerEntriesResponse>;
export declare const ReserveFundsRequest: MessageFns<ReserveFundsRequest>;
export declare const ReserveFundsResponse: MessageFns<ReserveFundsResponse>;
export declare const ReleaseReservedFundsRequest: MessageFns<ReleaseReservedFundsRequest>;
export declare const ReleaseReservedFundsResponse: MessageFns<ReleaseReservedFundsResponse>;
export declare const CompleteSettlementRequest: MessageFns<CompleteSettlementRequest>;
export declare const CompleteSettlementResponse: MessageFns<CompleteSettlementResponse>;
export declare const GetOrCreateMerchantAccountRequest: MessageFns<GetOrCreateMerchantAccountRequest>;
export declare const GetOrCreateMerchantAccountResponse: MessageFns<GetOrCreateMerchantAccountResponse>;
export declare const LedgerEntry: MessageFns<LedgerEntry>;
export declare const BalanceChange: MessageFns<BalanceChange>;
export declare const GetLedgerBalancesRequest: MessageFns<GetLedgerBalancesRequest>;
export declare const AccountBalance: MessageFns<AccountBalance>;
export declare const GetLedgerBalancesResponse: MessageFns<GetLedgerBalancesResponse>;
export declare const GetLedgerEntriesPaginatedRequest: MessageFns<GetLedgerEntriesPaginatedRequest>;
export declare const GetLedgerEntriesPaginatedResponse: MessageFns<GetLedgerEntriesPaginatedResponse>;
export declare const GetMerchantStatementRequest: MessageFns<GetMerchantStatementRequest>;
export declare const GetMerchantStatementResponse: MessageFns<GetMerchantStatementResponse>;
export declare const PartnerEntry: MessageFns<PartnerEntry>;
export declare const RecordPartnerEntriesRequest: MessageFns<RecordPartnerEntriesRequest>;
export declare const RecordPartnerEntriesResponse: MessageFns<RecordPartnerEntriesResponse>;
export declare const GetPartnerBalanceRequest: MessageFns<GetPartnerBalanceRequest>;
export declare const GetPartnerBalanceResponse: MessageFns<GetPartnerBalanceResponse>;
export type LedgerServiceService = typeof LedgerServiceService;
export declare const LedgerServiceService: {
    readonly recordJournalEntry: {
        readonly path: "/ledger.LedgerService/RecordJournalEntry";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordJournalEntryRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordJournalEntryRequest;
        readonly responseSerialize: (value: RecordJournalEntryResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordJournalEntryResponse;
    };
    /**
     * RecordCrossBorderEntry posts a cross-border payment as two entries in one
     * transaction, each balanced in its own currency, linked through FX_POSITION.
     */
    readonly recordCrossBorderEntry: {
        readonly path: "/ledger.LedgerService/RecordCrossBorderEntry";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordCrossBorderEntryRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordCrossBorderEntryRequest;
        readonly responseSerialize: (value: RecordCrossBorderEntryResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordCrossBorderEntryResponse;
    };
    /**
     * RecordReturn books a cross-border payment going back to its payer after the
     * payout failed for good. Both steps are idempotent by payment.
     */
    readonly recordReturn: {
        readonly path: "/ledger.LedgerService/RecordReturn";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordReturnRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordReturnRequest;
        readonly responseSerialize: (value: RecordReturnResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordReturnResponse;
    };
    /** ListFxPositions returns the FX_POSITION balance of every currency. */
    readonly listFxPositions: {
        readonly path: "/ledger.LedgerService/ListFxPositions";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListFxPositionsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListFxPositionsRequest;
        readonly responseSerialize: (value: ListFxPositionsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListFxPositionsResponse;
    };
    /**
     * RecordFxTrade books a currency exchange that treasury made at a bank. It
     * brings the positions of both currencies back. Idempotent by trade_id.
     */
    readonly recordFxTrade: {
        readonly path: "/ledger.LedgerService/RecordFxTrade";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordFxTradeRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordFxTradeRequest;
        readonly responseSerialize: (value: RecordFxTradeResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordFxTradeResponse;
    };
    /**
     * ListPayables returns what the platform owes its partners (revenue shares)
     * and the tax offices.
     */
    readonly listPayables: {
        readonly path: "/ledger.LedgerService/ListPayables";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListPayablesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListPayablesRequest;
        readonly responseSerialize: (value: ListPayablesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListPayablesResponse;
    };
    /** PayPayable books a bank payment of such a debt. Idempotent by payment_id. */
    readonly payPayable: {
        readonly path: "/ledger.LedgerService/PayPayable";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: PayPayableRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => PayPayableRequest;
        readonly responseSerialize: (value: PayPayableResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => PayPayableResponse;
    };
    readonly getLedgerEntriesByReferences: {
        readonly path: "/ledger.LedgerService/GetLedgerEntriesByReferences";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLedgerEntriesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLedgerEntriesRequest;
        readonly responseSerialize: (value: GetLedgerEntriesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetLedgerEntriesResponse;
    };
    /** Books what partners' statements say, for reconciliation-service. */
    readonly recordPartnerEntries: {
        readonly path: "/ledger.LedgerService/RecordPartnerEntries";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordPartnerEntriesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordPartnerEntriesRequest;
        readonly responseSerialize: (value: RecordPartnerEntriesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RecordPartnerEntriesResponse;
    };
    readonly getPartnerBalance: {
        readonly path: "/ledger.LedgerService/GetPartnerBalance";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPartnerBalanceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPartnerBalanceRequest;
        readonly responseSerialize: (value: GetPartnerBalanceResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetPartnerBalanceResponse;
    };
    /** Settlement Financial Operations */
    readonly reserveFunds: {
        readonly path: "/ledger.LedgerService/ReserveFunds";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ReserveFundsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ReserveFundsRequest;
        readonly responseSerialize: (value: ReserveFundsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ReserveFundsResponse;
    };
    readonly releaseReservedFunds: {
        readonly path: "/ledger.LedgerService/ReleaseReservedFunds";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ReleaseReservedFundsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ReleaseReservedFundsRequest;
        readonly responseSerialize: (value: ReleaseReservedFundsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ReleaseReservedFundsResponse;
    };
    readonly completeSettlement: {
        readonly path: "/ledger.LedgerService/CompleteSettlement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CompleteSettlementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CompleteSettlementRequest;
        readonly responseSerialize: (value: CompleteSettlementResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CompleteSettlementResponse;
    };
    /**
     * GetMerchantStatement sums a merchant's ledger for a period, for settlement
     * calculations and statements (settlement-service only).
     */
    readonly getMerchantStatement: {
        readonly path: "/ledger.LedgerService/GetMerchantStatement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetMerchantStatementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetMerchantStatementRequest;
        readonly responseSerialize: (value: GetMerchantStatementResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetMerchantStatementResponse;
    };
    /** Merchant Account Management */
    readonly getOrCreateMerchantAccount: {
        readonly path: "/ledger.LedgerService/GetOrCreateMerchantAccount";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetOrCreateMerchantAccountRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetOrCreateMerchantAccountRequest;
        readonly responseSerialize: (value: GetOrCreateMerchantAccountResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetOrCreateMerchantAccountResponse;
    };
    /** BFF Read APIs — caller MUST provide valid RequestContext with merchant_id */
    readonly getLedgerBalances: {
        readonly path: "/ledger.LedgerService/GetLedgerBalances";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLedgerBalancesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLedgerBalancesRequest;
        readonly responseSerialize: (value: GetLedgerBalancesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetLedgerBalancesResponse;
    };
    readonly getLedgerEntriesPaginated: {
        readonly path: "/ledger.LedgerService/GetLedgerEntriesPaginated";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLedgerEntriesPaginatedRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLedgerEntriesPaginatedRequest;
        readonly responseSerialize: (value: GetLedgerEntriesPaginatedResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetLedgerEntriesPaginatedResponse;
    };
};
export interface LedgerServiceServer extends UntypedServiceImplementation {
    recordJournalEntry: handleUnaryCall<RecordJournalEntryRequest, RecordJournalEntryResponse>;
    /**
     * RecordCrossBorderEntry posts a cross-border payment as two entries in one
     * transaction, each balanced in its own currency, linked through FX_POSITION.
     */
    recordCrossBorderEntry: handleUnaryCall<RecordCrossBorderEntryRequest, RecordCrossBorderEntryResponse>;
    /**
     * RecordReturn books a cross-border payment going back to its payer after the
     * payout failed for good. Both steps are idempotent by payment.
     */
    recordReturn: handleUnaryCall<RecordReturnRequest, RecordReturnResponse>;
    /** ListFxPositions returns the FX_POSITION balance of every currency. */
    listFxPositions: handleUnaryCall<ListFxPositionsRequest, ListFxPositionsResponse>;
    /**
     * RecordFxTrade books a currency exchange that treasury made at a bank. It
     * brings the positions of both currencies back. Idempotent by trade_id.
     */
    recordFxTrade: handleUnaryCall<RecordFxTradeRequest, RecordFxTradeResponse>;
    /**
     * ListPayables returns what the platform owes its partners (revenue shares)
     * and the tax offices.
     */
    listPayables: handleUnaryCall<ListPayablesRequest, ListPayablesResponse>;
    /** PayPayable books a bank payment of such a debt. Idempotent by payment_id. */
    payPayable: handleUnaryCall<PayPayableRequest, PayPayableResponse>;
    getLedgerEntriesByReferences: handleUnaryCall<GetLedgerEntriesRequest, GetLedgerEntriesResponse>;
    /** Books what partners' statements say, for reconciliation-service. */
    recordPartnerEntries: handleUnaryCall<RecordPartnerEntriesRequest, RecordPartnerEntriesResponse>;
    getPartnerBalance: handleUnaryCall<GetPartnerBalanceRequest, GetPartnerBalanceResponse>;
    /** Settlement Financial Operations */
    reserveFunds: handleUnaryCall<ReserveFundsRequest, ReserveFundsResponse>;
    releaseReservedFunds: handleUnaryCall<ReleaseReservedFundsRequest, ReleaseReservedFundsResponse>;
    completeSettlement: handleUnaryCall<CompleteSettlementRequest, CompleteSettlementResponse>;
    /**
     * GetMerchantStatement sums a merchant's ledger for a period, for settlement
     * calculations and statements (settlement-service only).
     */
    getMerchantStatement: handleUnaryCall<GetMerchantStatementRequest, GetMerchantStatementResponse>;
    /** Merchant Account Management */
    getOrCreateMerchantAccount: handleUnaryCall<GetOrCreateMerchantAccountRequest, GetOrCreateMerchantAccountResponse>;
    /** BFF Read APIs — caller MUST provide valid RequestContext with merchant_id */
    getLedgerBalances: handleUnaryCall<GetLedgerBalancesRequest, GetLedgerBalancesResponse>;
    getLedgerEntriesPaginated: handleUnaryCall<GetLedgerEntriesPaginatedRequest, GetLedgerEntriesPaginatedResponse>;
}
export interface LedgerServiceClient extends Client {
    recordJournalEntry(request: RecordJournalEntryRequest, callback: (error: ServiceError | null, response: RecordJournalEntryResponse) => void): ClientUnaryCall;
    recordJournalEntry(request: RecordJournalEntryRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordJournalEntryResponse) => void): ClientUnaryCall;
    recordJournalEntry(request: RecordJournalEntryRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordJournalEntryResponse) => void): ClientUnaryCall;
    /**
     * RecordCrossBorderEntry posts a cross-border payment as two entries in one
     * transaction, each balanced in its own currency, linked through FX_POSITION.
     */
    recordCrossBorderEntry(request: RecordCrossBorderEntryRequest, callback: (error: ServiceError | null, response: RecordCrossBorderEntryResponse) => void): ClientUnaryCall;
    recordCrossBorderEntry(request: RecordCrossBorderEntryRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordCrossBorderEntryResponse) => void): ClientUnaryCall;
    recordCrossBorderEntry(request: RecordCrossBorderEntryRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordCrossBorderEntryResponse) => void): ClientUnaryCall;
    /**
     * RecordReturn books a cross-border payment going back to its payer after the
     * payout failed for good. Both steps are idempotent by payment.
     */
    recordReturn(request: RecordReturnRequest, callback: (error: ServiceError | null, response: RecordReturnResponse) => void): ClientUnaryCall;
    recordReturn(request: RecordReturnRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordReturnResponse) => void): ClientUnaryCall;
    recordReturn(request: RecordReturnRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordReturnResponse) => void): ClientUnaryCall;
    /** ListFxPositions returns the FX_POSITION balance of every currency. */
    listFxPositions(request: ListFxPositionsRequest, callback: (error: ServiceError | null, response: ListFxPositionsResponse) => void): ClientUnaryCall;
    listFxPositions(request: ListFxPositionsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListFxPositionsResponse) => void): ClientUnaryCall;
    listFxPositions(request: ListFxPositionsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListFxPositionsResponse) => void): ClientUnaryCall;
    /**
     * RecordFxTrade books a currency exchange that treasury made at a bank. It
     * brings the positions of both currencies back. Idempotent by trade_id.
     */
    recordFxTrade(request: RecordFxTradeRequest, callback: (error: ServiceError | null, response: RecordFxTradeResponse) => void): ClientUnaryCall;
    recordFxTrade(request: RecordFxTradeRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordFxTradeResponse) => void): ClientUnaryCall;
    recordFxTrade(request: RecordFxTradeRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordFxTradeResponse) => void): ClientUnaryCall;
    /**
     * ListPayables returns what the platform owes its partners (revenue shares)
     * and the tax offices.
     */
    listPayables(request: ListPayablesRequest, callback: (error: ServiceError | null, response: ListPayablesResponse) => void): ClientUnaryCall;
    listPayables(request: ListPayablesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListPayablesResponse) => void): ClientUnaryCall;
    listPayables(request: ListPayablesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListPayablesResponse) => void): ClientUnaryCall;
    /** PayPayable books a bank payment of such a debt. Idempotent by payment_id. */
    payPayable(request: PayPayableRequest, callback: (error: ServiceError | null, response: PayPayableResponse) => void): ClientUnaryCall;
    payPayable(request: PayPayableRequest, metadata: Metadata, callback: (error: ServiceError | null, response: PayPayableResponse) => void): ClientUnaryCall;
    payPayable(request: PayPayableRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: PayPayableResponse) => void): ClientUnaryCall;
    getLedgerEntriesByReferences(request: GetLedgerEntriesRequest, callback: (error: ServiceError | null, response: GetLedgerEntriesResponse) => void): ClientUnaryCall;
    getLedgerEntriesByReferences(request: GetLedgerEntriesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetLedgerEntriesResponse) => void): ClientUnaryCall;
    getLedgerEntriesByReferences(request: GetLedgerEntriesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetLedgerEntriesResponse) => void): ClientUnaryCall;
    /** Books what partners' statements say, for reconciliation-service. */
    recordPartnerEntries(request: RecordPartnerEntriesRequest, callback: (error: ServiceError | null, response: RecordPartnerEntriesResponse) => void): ClientUnaryCall;
    recordPartnerEntries(request: RecordPartnerEntriesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RecordPartnerEntriesResponse) => void): ClientUnaryCall;
    recordPartnerEntries(request: RecordPartnerEntriesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RecordPartnerEntriesResponse) => void): ClientUnaryCall;
    getPartnerBalance(request: GetPartnerBalanceRequest, callback: (error: ServiceError | null, response: GetPartnerBalanceResponse) => void): ClientUnaryCall;
    getPartnerBalance(request: GetPartnerBalanceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetPartnerBalanceResponse) => void): ClientUnaryCall;
    getPartnerBalance(request: GetPartnerBalanceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetPartnerBalanceResponse) => void): ClientUnaryCall;
    /** Settlement Financial Operations */
    reserveFunds(request: ReserveFundsRequest, callback: (error: ServiceError | null, response: ReserveFundsResponse) => void): ClientUnaryCall;
    reserveFunds(request: ReserveFundsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ReserveFundsResponse) => void): ClientUnaryCall;
    reserveFunds(request: ReserveFundsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ReserveFundsResponse) => void): ClientUnaryCall;
    releaseReservedFunds(request: ReleaseReservedFundsRequest, callback: (error: ServiceError | null, response: ReleaseReservedFundsResponse) => void): ClientUnaryCall;
    releaseReservedFunds(request: ReleaseReservedFundsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ReleaseReservedFundsResponse) => void): ClientUnaryCall;
    releaseReservedFunds(request: ReleaseReservedFundsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ReleaseReservedFundsResponse) => void): ClientUnaryCall;
    completeSettlement(request: CompleteSettlementRequest, callback: (error: ServiceError | null, response: CompleteSettlementResponse) => void): ClientUnaryCall;
    completeSettlement(request: CompleteSettlementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: CompleteSettlementResponse) => void): ClientUnaryCall;
    completeSettlement(request: CompleteSettlementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CompleteSettlementResponse) => void): ClientUnaryCall;
    /**
     * GetMerchantStatement sums a merchant's ledger for a period, for settlement
     * calculations and statements (settlement-service only).
     */
    getMerchantStatement(request: GetMerchantStatementRequest, callback: (error: ServiceError | null, response: GetMerchantStatementResponse) => void): ClientUnaryCall;
    getMerchantStatement(request: GetMerchantStatementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetMerchantStatementResponse) => void): ClientUnaryCall;
    getMerchantStatement(request: GetMerchantStatementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetMerchantStatementResponse) => void): ClientUnaryCall;
    /** Merchant Account Management */
    getOrCreateMerchantAccount(request: GetOrCreateMerchantAccountRequest, callback: (error: ServiceError | null, response: GetOrCreateMerchantAccountResponse) => void): ClientUnaryCall;
    getOrCreateMerchantAccount(request: GetOrCreateMerchantAccountRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetOrCreateMerchantAccountResponse) => void): ClientUnaryCall;
    getOrCreateMerchantAccount(request: GetOrCreateMerchantAccountRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetOrCreateMerchantAccountResponse) => void): ClientUnaryCall;
    /** BFF Read APIs — caller MUST provide valid RequestContext with merchant_id */
    getLedgerBalances(request: GetLedgerBalancesRequest, callback: (error: ServiceError | null, response: GetLedgerBalancesResponse) => void): ClientUnaryCall;
    getLedgerBalances(request: GetLedgerBalancesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetLedgerBalancesResponse) => void): ClientUnaryCall;
    getLedgerBalances(request: GetLedgerBalancesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetLedgerBalancesResponse) => void): ClientUnaryCall;
    getLedgerEntriesPaginated(request: GetLedgerEntriesPaginatedRequest, callback: (error: ServiceError | null, response: GetLedgerEntriesPaginatedResponse) => void): ClientUnaryCall;
    getLedgerEntriesPaginated(request: GetLedgerEntriesPaginatedRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetLedgerEntriesPaginatedResponse) => void): ClientUnaryCall;
    getLedgerEntriesPaginated(request: GetLedgerEntriesPaginatedRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetLedgerEntriesPaginatedResponse) => void): ClientUnaryCall;
}
export declare const LedgerServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): LedgerServiceClient;
    service: typeof LedgerServiceService;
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

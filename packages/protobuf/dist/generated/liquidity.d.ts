import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "liquidity";
export interface ListPoolsRequest {
    /** TEST or LIVE */
    environment: string;
}
export interface Pool {
    /** output only */
    id: string;
    environment: string;
    /** ISO 3166-1 alpha-2 */
    country: string;
    currency: string;
    /** provider code of who holds the money */
    partner: string;
    /** minor units; below it treasury is asked for more */
    minBalance: number;
    /** what to fill it up to */
    targetBalance: number;
    /** above it money lies idle; 0 = no limit */
    maxBalance: number;
    enabled: boolean;
    /** Output only: */
    balance: number;
    /** RFC 3339; empty = never read */
    balanceAt: string;
    /** promised to payments that are not in the balance yet */
    committed: number;
    /** balance less committed */
    available: number;
    /** OK, LOW, HIGH, STALE (balance too old: pays nothing) or OFF */
    state: string;
    /** the partner's API gives it */
    reportsBalance: boolean;
    /** who changes it (input), who last did (output) */
    actorId: string;
}
/** Payments of one currency that wait for money. */
export interface Waiting {
    country: string;
    currency: string;
    amount: number;
    payments: number;
    /** RFC 3339 */
    oldest: string;
}
export interface ListPoolsResponse {
    pools: Pool[];
    waiting: Waiting[];
}
export interface RecordBalanceRequest {
    poolId: string;
    /** minor units */
    balance: number;
    actorId: string;
}
/**
 * One movement of money between two countries: what is left of the payments of a
 * cycle after both directions were set off against each other.
 */
export interface Instruction {
    id: string;
    environment: string;
    fromCountry: string;
    fromCurrency: string;
    fromAmount: number;
    toCountry: string;
    toCurrency: string;
    toAmount: number;
    /** PAPSS, BANK or HOLD (no channel is set up) */
    route: string;
    /** OPEN, SENT (the bank has it), CONFIRMED or REJECTED */
    status: string;
    /** how many it settles */
    payments: number;
    reference: string;
    /** as executed, when CONFIRMED */
    soldAmount: number;
    boughtAmount: number;
    resolvedBy: string;
    resolvedAt: string;
    createdAt: string;
    /** when the bank got it */
    sentAt: string;
    /** ISO 20022 status code, e.g. ACSP, ACSC or RJCT */
    bankStatus: string;
    /** why a bank refused it, also after it went to the next route */
    bankReason: string;
    /** why it could not be sent yet, e.g. a missing bank account */
    sendProblem: string;
    /** RFC 3339; while it waits for the bank's next opening */
    settleAt: string;
}
export interface BankAccount {
    environment: string;
    /** ISO 3166-1 alpha-2 */
    country: string;
    currency: string;
    /** the account holder */
    name: string;
    bic: string;
    /** IBAN or the bank's own number */
    account: string;
    /** who changes it (input), who last did (output) */
    actorId: string;
    /**
     * When the bank takes instructions, HH:MM in the country's time. LIVE needs
     * both; a TEST account without them is never closed.
     */
    opensAt: string;
    cutOff: string;
}
export interface ListBankAccountsRequest {
    environment: string;
}
export interface ListBankAccountsResponse {
    accounts: BankAccount[];
}
export interface ListInstructionsRequest {
    environment: string;
    /** empty = all */
    status: string;
    /** 1 to 100 */
    limit: number;
}
export interface ListInstructionsResponse {
    instructions: Instruction[];
}
export interface ResolveInstructionRequest {
    id: string;
    /** CONFIRMED or REJECTED */
    outcome: string;
    /** the bank's, or why it was rejected */
    reference: string;
    /** CONFIRMED: what the bank took, minor units of from_currency */
    soldAmount: number;
    /** and what arrived, minor units of to_currency */
    boughtAmount: number;
    actorId: string;
}
export declare const ListPoolsRequest: MessageFns<ListPoolsRequest>;
export declare const Pool: MessageFns<Pool>;
export declare const Waiting: MessageFns<Waiting>;
export declare const ListPoolsResponse: MessageFns<ListPoolsResponse>;
export declare const RecordBalanceRequest: MessageFns<RecordBalanceRequest>;
export declare const Instruction: MessageFns<Instruction>;
export declare const BankAccount: MessageFns<BankAccount>;
export declare const ListBankAccountsRequest: MessageFns<ListBankAccountsRequest>;
export declare const ListBankAccountsResponse: MessageFns<ListBankAccountsResponse>;
export declare const ListInstructionsRequest: MessageFns<ListInstructionsRequest>;
export declare const ListInstructionsResponse: MessageFns<ListInstructionsResponse>;
export declare const ResolveInstructionRequest: MessageFns<ResolveInstructionRequest>;
/**
 * Money in each country to pay merchants out of, and the movements between
 * countries that keep it there. For the admin console; the work itself runs on
 * its own: payments are covered from pools, and both directions are netted.
 */
export type LiquidityServiceService = typeof LiquidityServiceService;
export declare const LiquidityServiceService: {
    readonly listPools: {
        readonly path: "/liquidity.LiquidityService/ListPools";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListPoolsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListPoolsRequest;
        readonly responseSerialize: (value: ListPoolsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListPoolsResponse;
    };
    /**
     * Creates a pool or changes its thresholds. Its environment, country, currency
     * and partner identify it.
     */
    readonly savePool: {
        readonly path: "/liquidity.LiquidityService/SavePool";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: Pool) => Buffer;
        readonly requestDeserialize: (value: Buffer) => Pool;
        readonly responseSerialize: (value: Pool) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Pool;
    };
    /**
     * Records the balance of a partner that does not report it (from its statement).
     * FAILED_PRECONDITION: this partner reports it itself.
     */
    readonly recordBalance: {
        readonly path: "/liquidity.LiquidityService/RecordBalance";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RecordBalanceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RecordBalanceRequest;
        readonly responseSerialize: (value: Pool) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Pool;
    };
    /** The platform's bank accounts: money leaves one and arrives on the other. */
    readonly listBankAccounts: {
        readonly path: "/liquidity.LiquidityService/ListBankAccounts";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListBankAccountsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListBankAccountsRequest;
        readonly responseSerialize: (value: ListBankAccountsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListBankAccountsResponse;
    };
    readonly saveBankAccount: {
        readonly path: "/liquidity.LiquidityService/SaveBankAccount";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: BankAccount) => Buffer;
        readonly requestDeserialize: (value: Buffer) => BankAccount;
        readonly responseSerialize: (value: BankAccount) => Buffer;
        readonly responseDeserialize: (value: Buffer) => BankAccount;
    };
    readonly listInstructions: {
        readonly path: "/liquidity.LiquidityService/ListInstructions";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListInstructionsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListInstructionsRequest;
        readonly responseSerialize: (value: ListInstructionsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListInstructionsResponse;
    };
    /**
     * CONFIRMED books the exchange in the ledger. REJECTED puts its payments into
     * the next netting cycle. ALREADY_EXISTS: it was resolved before.
     * FAILED_PRECONDITION: the bank has it, so it cannot be rejected here.
     */
    readonly resolveInstruction: {
        readonly path: "/liquidity.LiquidityService/ResolveInstruction";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ResolveInstructionRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ResolveInstructionRequest;
        readonly responseSerialize: (value: Instruction) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Instruction;
    };
};
export interface LiquidityServiceServer extends UntypedServiceImplementation {
    listPools: handleUnaryCall<ListPoolsRequest, ListPoolsResponse>;
    /**
     * Creates a pool or changes its thresholds. Its environment, country, currency
     * and partner identify it.
     */
    savePool: handleUnaryCall<Pool, Pool>;
    /**
     * Records the balance of a partner that does not report it (from its statement).
     * FAILED_PRECONDITION: this partner reports it itself.
     */
    recordBalance: handleUnaryCall<RecordBalanceRequest, Pool>;
    /** The platform's bank accounts: money leaves one and arrives on the other. */
    listBankAccounts: handleUnaryCall<ListBankAccountsRequest, ListBankAccountsResponse>;
    saveBankAccount: handleUnaryCall<BankAccount, BankAccount>;
    listInstructions: handleUnaryCall<ListInstructionsRequest, ListInstructionsResponse>;
    /**
     * CONFIRMED books the exchange in the ledger. REJECTED puts its payments into
     * the next netting cycle. ALREADY_EXISTS: it was resolved before.
     * FAILED_PRECONDITION: the bank has it, so it cannot be rejected here.
     */
    resolveInstruction: handleUnaryCall<ResolveInstructionRequest, Instruction>;
}
export interface LiquidityServiceClient extends Client {
    listPools(request: ListPoolsRequest, callback: (error: ServiceError | null, response: ListPoolsResponse) => void): ClientUnaryCall;
    listPools(request: ListPoolsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListPoolsResponse) => void): ClientUnaryCall;
    listPools(request: ListPoolsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListPoolsResponse) => void): ClientUnaryCall;
    /**
     * Creates a pool or changes its thresholds. Its environment, country, currency
     * and partner identify it.
     */
    savePool(request: Pool, callback: (error: ServiceError | null, response: Pool) => void): ClientUnaryCall;
    savePool(request: Pool, metadata: Metadata, callback: (error: ServiceError | null, response: Pool) => void): ClientUnaryCall;
    savePool(request: Pool, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Pool) => void): ClientUnaryCall;
    /**
     * Records the balance of a partner that does not report it (from its statement).
     * FAILED_PRECONDITION: this partner reports it itself.
     */
    recordBalance(request: RecordBalanceRequest, callback: (error: ServiceError | null, response: Pool) => void): ClientUnaryCall;
    recordBalance(request: RecordBalanceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Pool) => void): ClientUnaryCall;
    recordBalance(request: RecordBalanceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Pool) => void): ClientUnaryCall;
    /** The platform's bank accounts: money leaves one and arrives on the other. */
    listBankAccounts(request: ListBankAccountsRequest, callback: (error: ServiceError | null, response: ListBankAccountsResponse) => void): ClientUnaryCall;
    listBankAccounts(request: ListBankAccountsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListBankAccountsResponse) => void): ClientUnaryCall;
    listBankAccounts(request: ListBankAccountsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListBankAccountsResponse) => void): ClientUnaryCall;
    saveBankAccount(request: BankAccount, callback: (error: ServiceError | null, response: BankAccount) => void): ClientUnaryCall;
    saveBankAccount(request: BankAccount, metadata: Metadata, callback: (error: ServiceError | null, response: BankAccount) => void): ClientUnaryCall;
    saveBankAccount(request: BankAccount, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: BankAccount) => void): ClientUnaryCall;
    listInstructions(request: ListInstructionsRequest, callback: (error: ServiceError | null, response: ListInstructionsResponse) => void): ClientUnaryCall;
    listInstructions(request: ListInstructionsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListInstructionsResponse) => void): ClientUnaryCall;
    listInstructions(request: ListInstructionsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListInstructionsResponse) => void): ClientUnaryCall;
    /**
     * CONFIRMED books the exchange in the ledger. REJECTED puts its payments into
     * the next netting cycle. ALREADY_EXISTS: it was resolved before.
     * FAILED_PRECONDITION: the bank has it, so it cannot be rejected here.
     */
    resolveInstruction(request: ResolveInstructionRequest, callback: (error: ServiceError | null, response: Instruction) => void): ClientUnaryCall;
    resolveInstruction(request: ResolveInstructionRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Instruction) => void): ClientUnaryCall;
    resolveInstruction(request: ResolveInstructionRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Instruction) => void): ClientUnaryCall;
}
export declare const LiquidityServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): LiquidityServiceClient;
    service: typeof LiquidityServiceService;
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

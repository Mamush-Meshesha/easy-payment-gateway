import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "reconciliation";
export interface ListMovementsRequest {
    /** TEST or LIVE */
    environment: string;
    /** changed_at and id of the last one seen; empty = from the first */
    after: string;
    afterId: string;
    /** 1 to 500 */
    limit: number;
}
export interface Movement {
    /** unique with its kind */
    id: string;
    /** COLLECTION, PAYOUT, REFUND, RETURN, TRANSFER; SETTLEMENT has no money at a partner */
    kind: string;
    paymentId: string;
    /** cross-border payments */
    corridorId: string;
    /** provider code or ID, or the bank's BIC */
    partner: string;
    /** the money left our account */
    out: boolean;
    /** minor units */
    amount: number;
    currency: string;
    /** any of them may be on the statement */
    references: string[];
    /** ended without money moving */
    failed: boolean;
    /** RFC 3339 with fractions: when the money moved */
    at: string;
    /** the place in the list */
    changedAt: string;
}
export interface ListMovementsResponse {
    movements: Movement[];
}
export interface LegCost {
    /** COLLECTION or PAYOUT */
    leg: string;
    /** what the partner's statement says it charged */
    amount: number;
    currency: string;
}
export interface ReconciledPayment {
    paymentId: string;
    /** RFC 3339 */
    at: string;
    costs: LegCost[];
}
export interface MarkReconciledRequest {
    /** at most 200; repeating is harmless */
    payments: ReconciledPayment[];
}
export interface MarkReconciledResponse {
}
export interface AccountKey {
    environment: string;
    partner: string;
    currency: string;
}
export interface Account {
    key: AccountKey | undefined;
    /** JSON: how the partner's CSV is read; empty = the standard columns */
    format: string;
    /** how long a movement may be missing on the statements */
    lateAfterHours: number;
    /** its statements come from the partner's API every day */
    pull: boolean;
    /** of the first statement */
    startsAt: string;
    /** of the last statement */
    coveredTo: string;
    /** the last closing balance the partner gave */
    statementBalance: number;
    balanceGiven: boolean;
    /** the first opening balance and every line since */
    bookBalance: number;
    /** the same in the ledger */
    ledgerBalance: number;
    ledgerKnown: boolean;
    openBreaks: number;
    /** movements not on a statement yet */
    waiting: number;
    oldestWaiting: string;
    /** why the last statement could not be had */
    problem: string;
}
export interface ListAccountsRequest {
    environment: string;
}
export interface ListAccountsResponse {
    accounts: Account[];
}
export interface SaveAccountRequest {
    key: AccountKey | undefined;
    format: string;
    lateAfterHours: number;
    pull: boolean;
    actorId: string;
}
export interface LoadStatementRequest {
    key: AccountKey | undefined;
    fileName: string;
    /** CSV, MT940, camt.053 or camt.054 */
    content: Buffer;
    /** For files that do not say it themselves. RFC 3339; `to` is not included. */
    from: string;
    to: string;
    /** major units */
    openingBalance: string;
    closingBalance: string;
    actorId: string;
}
export interface FetchStatementRequest {
    key: AccountKey | undefined;
    actorId: string;
}
export interface Statement {
    id: string;
    key: AccountKey | undefined;
    /** FILE or API */
    source: string;
    fileName: string;
    from: string;
    to: string;
    lines: number;
    matched: number;
    /** found on it */
    breaks: number;
    closingGiven: boolean;
    closingBalance: number;
    /** closing balance less our book */
    difference: number;
    actorId: string;
    createdAt: string;
}
export interface ListStatementsRequest {
    environment: string;
    /** optional, as the currency */
    partner: string;
    currency: string;
    limit: number;
}
export interface ListStatementsResponse {
    statements: Statement[];
}
export interface BreakEvent {
    /** OPENED, ASSIGNED, NOTE, PROPOSED, DECIDED, CLOSED */
    kind: string;
    actorId: string;
    text: string;
    at: string;
}
export interface Break {
    id: string;
    key: AccountKey | undefined;
    /** MISSING_AT_PARTNER, UNKNOWN_HERE, AMOUNT_MISMATCH, STATUS_MISMATCH, DUPLICATE, BALANCE */
    kind: string;
    /** OPEN, PROPOSED, RESOLVED */
    status: string;
    movementKind: string;
    paymentId: string;
    reference: string;
    out: boolean;
    ourAmount: number;
    theirAmount: number;
    summary: string;
    assigneeId: string;
    proposal: string;
    proposedBy: string;
    /** ACCEPT, COST, FLOAT or ARRIVED */
    resolution: string;
    resolvedBy: string;
    occurredAt: string;
    createdAt: string;
    closedAt: string;
    /** only in GetBreak, as the events */
    decisions: string[];
    events: BreakEvent[];
}
export interface ListBreaksRequest {
    environment: string;
    /** WAITING = OPEN and PROPOSED; empty = all */
    status: string;
    kind: string;
    partner: string;
    limit: number;
    offset: number;
}
export interface ListBreaksResponse {
    breaks: Break[];
    total: number;
}
export interface GetBreakRequest {
    id: string;
}
export interface AssignBreakRequest {
    id: string;
    assigneeId: string;
    actorId: string;
}
export interface AddBreakNoteRequest {
    id: string;
    text: string;
    actorId: string;
}
export interface DecideBreakRequest {
    id: string;
    decision: string;
    reason: string;
    actorId: string;
}
export interface GetProofRequest {
    environment: string;
    /** RFC 3339; by when the payer paid; `to` is not included */
    from: string;
    to: string;
}
export interface ProofRow {
    /** UTC */
    day: string;
    /** empty = domestic */
    corridorId: string;
    payments: number;
    /** every leg is on the partners' statements */
    reconciled: number;
    /** of those, without any break */
    clean: number;
    /** with a break nobody has resolved */
    broken: number;
    waiting: number;
}
export interface GetProofResponse {
    rows: ProofRow[];
}
export declare const ListMovementsRequest: MessageFns<ListMovementsRequest>;
export declare const Movement: MessageFns<Movement>;
export declare const ListMovementsResponse: MessageFns<ListMovementsResponse>;
export declare const LegCost: MessageFns<LegCost>;
export declare const ReconciledPayment: MessageFns<ReconciledPayment>;
export declare const MarkReconciledRequest: MessageFns<MarkReconciledRequest>;
export declare const MarkReconciledResponse: MessageFns<MarkReconciledResponse>;
export declare const AccountKey: MessageFns<AccountKey>;
export declare const Account: MessageFns<Account>;
export declare const ListAccountsRequest: MessageFns<ListAccountsRequest>;
export declare const ListAccountsResponse: MessageFns<ListAccountsResponse>;
export declare const SaveAccountRequest: MessageFns<SaveAccountRequest>;
export declare const LoadStatementRequest: MessageFns<LoadStatementRequest>;
export declare const FetchStatementRequest: MessageFns<FetchStatementRequest>;
export declare const Statement: MessageFns<Statement>;
export declare const ListStatementsRequest: MessageFns<ListStatementsRequest>;
export declare const ListStatementsResponse: MessageFns<ListStatementsResponse>;
export declare const BreakEvent: MessageFns<BreakEvent>;
export declare const Break: MessageFns<Break>;
export declare const ListBreaksRequest: MessageFns<ListBreaksRequest>;
export declare const ListBreaksResponse: MessageFns<ListBreaksResponse>;
export declare const GetBreakRequest: MessageFns<GetBreakRequest>;
export declare const AssignBreakRequest: MessageFns<AssignBreakRequest>;
export declare const AddBreakNoteRequest: MessageFns<AddBreakNoteRequest>;
export declare const DecideBreakRequest: MessageFns<DecideBreakRequest>;
export declare const GetProofRequest: MessageFns<GetProofRequest>;
export declare const ProofRow: MessageFns<ProofRow>;
export declare const GetProofResponse: MessageFns<GetProofResponse>;
/**
 * What a service believes happened to money at a partner. payment-, settlement-
 * and liquidity-service each serve their own; reconciliation-service compares
 * them with the partners' statements.
 */
export type MovementSourceService = typeof MovementSourceService;
export declare const MovementSourceService: {
    /** Movements that ended, oldest change first. One may come again when it changes. */
    readonly listMovements: {
        readonly path: "/reconciliation.MovementSource/ListMovements";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListMovementsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListMovementsRequest;
        readonly responseSerialize: (value: ListMovementsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListMovementsResponse;
    };
};
export interface MovementSourceServer extends UntypedServiceImplementation {
    /** Movements that ended, oldest change first. One may come again when it changes. */
    listMovements: handleUnaryCall<ListMovementsRequest, ListMovementsResponse>;
}
export interface MovementSourceClient extends Client {
    /** Movements that ended, oldest change first. One may come again when it changes. */
    listMovements(request: ListMovementsRequest, callback: (error: ServiceError | null, response: ListMovementsResponse) => void): ClientUnaryCall;
    listMovements(request: ListMovementsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListMovementsResponse) => void): ClientUnaryCall;
    listMovements(request: ListMovementsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListMovementsResponse) => void): ClientUnaryCall;
}
export declare const MovementSourceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): MovementSourceClient;
    service: typeof MovementSourceService;
    serviceName: string;
};
/** payment-service: payments whose every leg is on the partners' statements. */
export type ReconciledPaymentsService = typeof ReconciledPaymentsService;
export declare const ReconciledPaymentsService: {
    readonly markReconciled: {
        readonly path: "/reconciliation.ReconciledPayments/MarkReconciled";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: MarkReconciledRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => MarkReconciledRequest;
        readonly responseSerialize: (value: MarkReconciledResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => MarkReconciledResponse;
    };
};
export interface ReconciledPaymentsServer extends UntypedServiceImplementation {
    markReconciled: handleUnaryCall<MarkReconciledRequest, MarkReconciledResponse>;
}
export interface ReconciledPaymentsClient extends Client {
    markReconciled(request: MarkReconciledRequest, callback: (error: ServiceError | null, response: MarkReconciledResponse) => void): ClientUnaryCall;
    markReconciled(request: MarkReconciledRequest, metadata: Metadata, callback: (error: ServiceError | null, response: MarkReconciledResponse) => void): ClientUnaryCall;
    markReconciled(request: MarkReconciledRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: MarkReconciledResponse) => void): ClientUnaryCall;
}
export declare const ReconciledPaymentsClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): ReconciledPaymentsClient;
    service: typeof ReconciledPaymentsService;
    serviceName: string;
};
/** Statements, breaks and the daily close, for the admin console. */
export type ReconciliationServiceService = typeof ReconciliationServiceService;
export declare const ReconciliationServiceService: {
    readonly listAccounts: {
        readonly path: "/reconciliation.ReconciliationService/ListAccounts";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListAccountsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListAccountsRequest;
        readonly responseSerialize: (value: ListAccountsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListAccountsResponse;
    };
    /** How an account's statements are read. The account itself comes with its first movement or statement. */
    readonly saveAccount: {
        readonly path: "/reconciliation.ReconciliationService/SaveAccount";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SaveAccountRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SaveAccountRequest;
        readonly responseSerialize: (value: Account) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Account;
    };
    readonly loadStatement: {
        readonly path: "/reconciliation.ReconciliationService/LoadStatement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: LoadStatementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => LoadStatementRequest;
        readonly responseSerialize: (value: Statement) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Statement;
    };
    /** Asks the partner's API for everything since the last statement. */
    readonly fetchStatement: {
        readonly path: "/reconciliation.ReconciliationService/FetchStatement";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: FetchStatementRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => FetchStatementRequest;
        readonly responseSerialize: (value: Statement) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Statement;
    };
    readonly listStatements: {
        readonly path: "/reconciliation.ReconciliationService/ListStatements";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListStatementsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListStatementsRequest;
        readonly responseSerialize: (value: ListStatementsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListStatementsResponse;
    };
    readonly listBreaks: {
        readonly path: "/reconciliation.ReconciliationService/ListBreaks";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListBreaksRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListBreaksRequest;
        readonly responseSerialize: (value: ListBreaksResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListBreaksResponse;
    };
    readonly getBreak: {
        readonly path: "/reconciliation.ReconciliationService/GetBreak";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetBreakRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetBreakRequest;
        readonly responseSerialize: (value: Break) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Break;
    };
    readonly assignBreak: {
        readonly path: "/reconciliation.ReconciliationService/AssignBreak";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: AssignBreakRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => AssignBreakRequest;
        readonly responseSerialize: (value: Break) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Break;
    };
    readonly addBreakNote: {
        readonly path: "/reconciliation.ReconciliationService/AddBreakNote";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: AddBreakNoteRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => AddBreakNoteRequest;
        readonly responseSerialize: (value: Break) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Break;
    };
    /** A decision that posts to the ledger takes two people. */
    readonly decideBreak: {
        readonly path: "/reconciliation.ReconciliationService/DecideBreak";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: DecideBreakRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => DecideBreakRequest;
        readonly responseSerialize: (value: Break) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Break;
    };
    /** Payments settled end to end, per corridor and day. */
    readonly getProof: {
        readonly path: "/reconciliation.ReconciliationService/GetProof";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetProofRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetProofRequest;
        readonly responseSerialize: (value: GetProofResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetProofResponse;
    };
};
export interface ReconciliationServiceServer extends UntypedServiceImplementation {
    listAccounts: handleUnaryCall<ListAccountsRequest, ListAccountsResponse>;
    /** How an account's statements are read. The account itself comes with its first movement or statement. */
    saveAccount: handleUnaryCall<SaveAccountRequest, Account>;
    loadStatement: handleUnaryCall<LoadStatementRequest, Statement>;
    /** Asks the partner's API for everything since the last statement. */
    fetchStatement: handleUnaryCall<FetchStatementRequest, Statement>;
    listStatements: handleUnaryCall<ListStatementsRequest, ListStatementsResponse>;
    listBreaks: handleUnaryCall<ListBreaksRequest, ListBreaksResponse>;
    getBreak: handleUnaryCall<GetBreakRequest, Break>;
    assignBreak: handleUnaryCall<AssignBreakRequest, Break>;
    addBreakNote: handleUnaryCall<AddBreakNoteRequest, Break>;
    /** A decision that posts to the ledger takes two people. */
    decideBreak: handleUnaryCall<DecideBreakRequest, Break>;
    /** Payments settled end to end, per corridor and day. */
    getProof: handleUnaryCall<GetProofRequest, GetProofResponse>;
}
export interface ReconciliationServiceClient extends Client {
    listAccounts(request: ListAccountsRequest, callback: (error: ServiceError | null, response: ListAccountsResponse) => void): ClientUnaryCall;
    listAccounts(request: ListAccountsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListAccountsResponse) => void): ClientUnaryCall;
    listAccounts(request: ListAccountsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListAccountsResponse) => void): ClientUnaryCall;
    /** How an account's statements are read. The account itself comes with its first movement or statement. */
    saveAccount(request: SaveAccountRequest, callback: (error: ServiceError | null, response: Account) => void): ClientUnaryCall;
    saveAccount(request: SaveAccountRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Account) => void): ClientUnaryCall;
    saveAccount(request: SaveAccountRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Account) => void): ClientUnaryCall;
    loadStatement(request: LoadStatementRequest, callback: (error: ServiceError | null, response: Statement) => void): ClientUnaryCall;
    loadStatement(request: LoadStatementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Statement) => void): ClientUnaryCall;
    loadStatement(request: LoadStatementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Statement) => void): ClientUnaryCall;
    /** Asks the partner's API for everything since the last statement. */
    fetchStatement(request: FetchStatementRequest, callback: (error: ServiceError | null, response: Statement) => void): ClientUnaryCall;
    fetchStatement(request: FetchStatementRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Statement) => void): ClientUnaryCall;
    fetchStatement(request: FetchStatementRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Statement) => void): ClientUnaryCall;
    listStatements(request: ListStatementsRequest, callback: (error: ServiceError | null, response: ListStatementsResponse) => void): ClientUnaryCall;
    listStatements(request: ListStatementsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListStatementsResponse) => void): ClientUnaryCall;
    listStatements(request: ListStatementsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListStatementsResponse) => void): ClientUnaryCall;
    listBreaks(request: ListBreaksRequest, callback: (error: ServiceError | null, response: ListBreaksResponse) => void): ClientUnaryCall;
    listBreaks(request: ListBreaksRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListBreaksResponse) => void): ClientUnaryCall;
    listBreaks(request: ListBreaksRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListBreaksResponse) => void): ClientUnaryCall;
    getBreak(request: GetBreakRequest, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    getBreak(request: GetBreakRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    getBreak(request: GetBreakRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    assignBreak(request: AssignBreakRequest, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    assignBreak(request: AssignBreakRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    assignBreak(request: AssignBreakRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    addBreakNote(request: AddBreakNoteRequest, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    addBreakNote(request: AddBreakNoteRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    addBreakNote(request: AddBreakNoteRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    /** A decision that posts to the ledger takes two people. */
    decideBreak(request: DecideBreakRequest, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    decideBreak(request: DecideBreakRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    decideBreak(request: DecideBreakRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Break) => void): ClientUnaryCall;
    /** Payments settled end to end, per corridor and day. */
    getProof(request: GetProofRequest, callback: (error: ServiceError | null, response: GetProofResponse) => void): ClientUnaryCall;
    getProof(request: GetProofRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetProofResponse) => void): ClientUnaryCall;
    getProof(request: GetProofRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetProofResponse) => void): ClientUnaryCall;
}
export declare const ReconciliationServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): ReconciliationServiceClient;
    service: typeof ReconciliationServiceService;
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

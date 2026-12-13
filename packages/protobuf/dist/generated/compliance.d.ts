import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientUnaryCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "compliance";
/** A person as the payer or merchant gave it. Never logged. */
export interface Person {
    name: string;
    /** YYYY-MM-DD */
    birthDate: string;
    address: string;
    idNumber: string;
    /** MSISDN */
    phone: string;
}
export interface CheckPaymentRequest {
    paymentId: string;
    /** TEST or LIVE */
    environment: string;
    merchantId: string;
    payer: Person | undefined;
    /** ISO 3166-1 alpha-2 */
    payerCountry: string;
    /** minor units of currency, what the payer pays */
    amount: number;
    currency: string;
    crossBorder: boolean;
    /** minor units of merchant_currency */
    merchantAmount: number;
    merchantCurrency: string;
    /** risk-service wants a person to look at it */
    reviewReason: string;
}
export interface CheckPaymentResponse {
    /** ALLOW, REVIEW (hold it until the case is decided) or REFUSE */
    action: string;
    /** why it is refused, e.g. payer_details_required */
    code: string;
    /** safe to show to the merchant and the payer */
    message: string;
    /** the payer details that are missing */
    missing: string[];
    /** for REVIEW */
    caseId: string;
}
export interface CheckLimitRequest {
    environment: string;
    merchantId: string;
    merchantAmount: number;
    merchantCurrency: string;
    /** For a cross-border payment: what the payer pays, and from where. */
    payerCountry: string;
    amount: number;
    currency: string;
}
export interface CheckLimitResponse {
    allowed: boolean;
    message: string;
    /** What CheckPayment will ask about the payer: payer.name, payerPhone, payer.birthDate. */
    payerDetails: string[];
}
export interface CheckMerchantRequest {
    merchantId: string;
}
export interface CheckMerchantResponse {
    /** false: a case is open, or was decided against it */
    clear: boolean;
    caseId: string;
}
export interface SanctionsList {
    /** e.g. UN */
    code: string;
    name: string;
    /** SANCTIONS or PEP */
    kind: string;
    /** UN_XML, OFAC_SDN_XML, EU_XML, UK_XML, CSV */
    format: string;
    /** "" = uploaded by hand */
    url: string;
    /** payments touching these need it; empty = all */
    countries: string[];
    /** older than this: no new LIVE payments */
    maxAgeHours: number;
    /** 0 to 100, how alike names must be */
    threshold: number;
    enabled: boolean;
    version: number;
    entries: number;
    /** last complete read, RFC 3339 */
    checkedAt: string;
    lastError: string;
    stale: boolean;
    actorId: string;
}
export interface ListListsRequest {
}
export interface ListListsResponse {
    lists: SanctionsList[];
}
export interface RefreshListRequest {
    code: string;
    /** a file uploaded by hand; "" = read it from the publisher */
    content: string;
    /** take it although it lost many entries */
    acceptSmaller: boolean;
    actorId: string;
}
export interface SearchNameRequest {
    name: string;
    birthDate: string;
}
export interface Match {
    listCode: string;
    ref: string;
    /** the listed name */
    name: string;
    programme: string;
    score: number;
    birthYears: number[];
}
export interface SearchNameResponse {
    matches: Match[];
}
export interface CaseEvent {
    /** OPENED, ASSIGNED, NOTE, PROPOSED, DECIDED, APPLIED */
    kind: string;
    /** "" = the system */
    actorId: string;
    text: string;
    at: string;
}
export interface Case {
    id: string;
    environment: string;
    /** SANCTIONS, PEP, MONITORING, RISK */
    kind: string;
    /** PAYMENT or MERCHANT */
    subject: string;
    paymentId: string;
    merchantId: string;
    amount: number;
    currency: string;
    /** the payment waits for the decision */
    held: boolean;
    /** OPEN, PROPOSED, RELEASED, REJECTED, REPORTED */
    status: string;
    /** the decision that waits for a second person */
    proposed: string;
    proposedBy: string;
    assigneeId: string;
    /** releasing it takes two people; only in GetCase */
    needsSecond: boolean;
    createdAt: string;
    closedAt: string;
    summary: string;
    /** Only in GetCase. */
    person: Person | undefined;
    matches: Match[];
    rules: string[];
    events: CaseEvent[];
}
export interface ListCasesRequest {
    environment: string;
    /** "" = all; WAITING = OPEN and PROPOSED */
    status: string;
    assigneeId: string;
    limit: number;
    offset: number;
}
export interface ListCasesResponse {
    cases: Case[];
    total: number;
}
export interface GetCaseRequest {
    id: string;
    /** who looks at the personal data; kept */
    actorId: string;
}
export interface AssignCaseRequest {
    id: string;
    assigneeId: string;
    actorId: string;
}
export interface AddCaseNoteRequest {
    id: string;
    text: string;
    actorId: string;
}
export interface DecideCaseRequest {
    id: string;
    /** RELEASE, REJECT or REPORT (reject, and tell the authority) */
    decision: string;
    reason: string;
    actorId: string;
}
export interface MonitoringRule {
    /** VELOCITY, STRUCTURING, UNUSUAL_CORRIDOR, RAPID_IN_OUT, ROUND_AMOUNTS */
    kind: string;
    name: string;
    count: number;
    windowMinutes: number;
    /** STRUCTURING: how close below the limit */
    withinPercent: number;
    /** ROUND_AMOUNTS: major units */
    roundTo: number;
    score: number;
    enabled: boolean;
    actorId: string;
}
/** What a payer's country asks for. Amounts are minor units of currency. */
export interface CountryRule {
    country: string;
    currency: string;
    /** payer details are needed from this amount; 0 = always */
    travelFrom: number;
    /** reported as a large payment; 0 = not reported */
    largeFrom: number;
    /** releasing a case takes two people; 0 = always */
    secondFrom: number;
    /** personal data is deleted after this */
    retentionDays: number;
    actorId: string;
}
/** What a verified business may take. Amounts are minor units of currency. */
export interface TierLimit {
    /** of the business */
    country: string;
    tier: number;
    currency: string;
    perPayment: number;
    perMonth: number;
    actorId: string;
}
export interface ReportColumn {
    header: string;
    field: string;
    required: boolean;
}
/** How a licensee or authority wants a report. */
export interface ReportFormat {
    country: string;
    /** SUSPICIOUS, LARGE, VOLUMES, TRAVEL */
    kind: string;
    delimiter: string;
    /** ISO, DMY or YMD */
    dateFormat: string;
    columns: ReportColumn[];
    actorId: string;
}
export interface GetPolicyRequest {
}
export interface Policy {
    rules: MonitoringRule[];
    countries: CountryRule[];
    tiers: TierLimit[];
    formats: ReportFormat[];
    alertScore: number;
    holdScore: number;
    /** field → the kinds of report it is in */
    reportFields: {
        [key: string]: string;
    };
}
export interface Policy_ReportFieldsEntry {
    key: string;
    value: string;
}
export interface ExportReportRequest {
    environment: string;
    country: string;
    kind: string;
    /** RFC 3339 */
    from: string;
    to: string;
    actorId: string;
}
export interface ExportReportResponse {
    fileName: string;
    /** CSV */
    content: string;
    rows: number;
    /** not empty: the file does not meet its format, and content is empty */
    problems: string[];
}
export declare const Person: MessageFns<Person>;
export declare const CheckPaymentRequest: MessageFns<CheckPaymentRequest>;
export declare const CheckPaymentResponse: MessageFns<CheckPaymentResponse>;
export declare const CheckLimitRequest: MessageFns<CheckLimitRequest>;
export declare const CheckLimitResponse: MessageFns<CheckLimitResponse>;
export declare const CheckMerchantRequest: MessageFns<CheckMerchantRequest>;
export declare const CheckMerchantResponse: MessageFns<CheckMerchantResponse>;
export declare const SanctionsList: MessageFns<SanctionsList>;
export declare const ListListsRequest: MessageFns<ListListsRequest>;
export declare const ListListsResponse: MessageFns<ListListsResponse>;
export declare const RefreshListRequest: MessageFns<RefreshListRequest>;
export declare const SearchNameRequest: MessageFns<SearchNameRequest>;
export declare const Match: MessageFns<Match>;
export declare const SearchNameResponse: MessageFns<SearchNameResponse>;
export declare const CaseEvent: MessageFns<CaseEvent>;
export declare const Case: MessageFns<Case>;
export declare const ListCasesRequest: MessageFns<ListCasesRequest>;
export declare const ListCasesResponse: MessageFns<ListCasesResponse>;
export declare const GetCaseRequest: MessageFns<GetCaseRequest>;
export declare const AssignCaseRequest: MessageFns<AssignCaseRequest>;
export declare const AddCaseNoteRequest: MessageFns<AddCaseNoteRequest>;
export declare const DecideCaseRequest: MessageFns<DecideCaseRequest>;
export declare const MonitoringRule: MessageFns<MonitoringRule>;
export declare const CountryRule: MessageFns<CountryRule>;
export declare const TierLimit: MessageFns<TierLimit>;
export declare const ReportColumn: MessageFns<ReportColumn>;
export declare const ReportFormat: MessageFns<ReportFormat>;
export declare const GetPolicyRequest: MessageFns<GetPolicyRequest>;
export declare const Policy: MessageFns<Policy>;
export declare const Policy_ReportFieldsEntry: MessageFns<Policy_ReportFieldsEntry>;
export declare const ExportReportRequest: MessageFns<ExportReportRequest>;
export declare const ExportReportResponse: MessageFns<ExportReportResponse>;
/**
 * ComplianceService screens payers and merchants, watches payments and keeps
 * the cases people decide on.
 */
export type ComplianceServiceService = typeof ComplianceServiceService;
export declare const ComplianceServiceService: {
    /**
     * payment-service asks before it collects a payment. The same payment gets
     * the same answer.
     */
    readonly checkPayment: {
        readonly path: "/compliance.ComplianceService/CheckPayment";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CheckPaymentRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CheckPaymentRequest;
        readonly responseSerialize: (value: CheckPaymentResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CheckPaymentResponse;
    };
    /** payment-service asks whether a merchant may take an amount, for a quote. */
    readonly checkLimit: {
        readonly path: "/compliance.ComplianceService/CheckLimit";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CheckLimitRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CheckLimitRequest;
        readonly responseSerialize: (value: CheckLimitResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CheckLimitResponse;
    };
    /** merchant-service asks before it verifies a business. */
    readonly checkMerchant: {
        readonly path: "/compliance.ComplianceService/CheckMerchant";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CheckMerchantRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CheckMerchantRequest;
        readonly responseSerialize: (value: CheckMerchantResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CheckMerchantResponse;
    };
    /** Admin console, through admin-service. */
    readonly listLists: {
        readonly path: "/compliance.ComplianceService/ListLists";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListListsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListListsRequest;
        readonly responseSerialize: (value: ListListsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListListsResponse;
    };
    readonly saveList: {
        readonly path: "/compliance.ComplianceService/SaveList";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SanctionsList) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SanctionsList;
        readonly responseSerialize: (value: SanctionsList) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SanctionsList;
    };
    /** Reads the list from its publisher now, or from content. */
    readonly refreshList: {
        readonly path: "/compliance.ComplianceService/RefreshList";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RefreshListRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RefreshListRequest;
        readonly responseSerialize: (value: SanctionsList) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SanctionsList;
    };
    readonly searchName: {
        readonly path: "/compliance.ComplianceService/SearchName";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SearchNameRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SearchNameRequest;
        readonly responseSerialize: (value: SearchNameResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SearchNameResponse;
    };
    readonly listCases: {
        readonly path: "/compliance.ComplianceService/ListCases";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListCasesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListCasesRequest;
        readonly responseSerialize: (value: ListCasesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListCasesResponse;
    };
    readonly getCase: {
        readonly path: "/compliance.ComplianceService/GetCase";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetCaseRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetCaseRequest;
        readonly responseSerialize: (value: Case) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Case;
    };
    readonly assignCase: {
        readonly path: "/compliance.ComplianceService/AssignCase";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: AssignCaseRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => AssignCaseRequest;
        readonly responseSerialize: (value: Case) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Case;
    };
    readonly addCaseNote: {
        readonly path: "/compliance.ComplianceService/AddCaseNote";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: AddCaseNoteRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => AddCaseNoteRequest;
        readonly responseSerialize: (value: Case) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Case;
    };
    readonly decideCase: {
        readonly path: "/compliance.ComplianceService/DecideCase";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: DecideCaseRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => DecideCaseRequest;
        readonly responseSerialize: (value: Case) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Case;
    };
    readonly getPolicy: {
        readonly path: "/compliance.ComplianceService/GetPolicy";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetPolicyRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetPolicyRequest;
        readonly responseSerialize: (value: Policy) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Policy;
    };
    readonly saveRule: {
        readonly path: "/compliance.ComplianceService/SaveRule";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: MonitoringRule) => Buffer;
        readonly requestDeserialize: (value: Buffer) => MonitoringRule;
        readonly responseSerialize: (value: MonitoringRule) => Buffer;
        readonly responseDeserialize: (value: Buffer) => MonitoringRule;
    };
    readonly saveCountryRule: {
        readonly path: "/compliance.ComplianceService/SaveCountryRule";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: CountryRule) => Buffer;
        readonly requestDeserialize: (value: Buffer) => CountryRule;
        readonly responseSerialize: (value: CountryRule) => Buffer;
        readonly responseDeserialize: (value: Buffer) => CountryRule;
    };
    readonly saveTierLimit: {
        readonly path: "/compliance.ComplianceService/SaveTierLimit";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: TierLimit) => Buffer;
        readonly requestDeserialize: (value: Buffer) => TierLimit;
        readonly responseSerialize: (value: TierLimit) => Buffer;
        readonly responseDeserialize: (value: Buffer) => TierLimit;
    };
    readonly saveReportFormat: {
        readonly path: "/compliance.ComplianceService/SaveReportFormat";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ReportFormat) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ReportFormat;
        readonly responseSerialize: (value: ReportFormat) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ReportFormat;
    };
    readonly exportReport: {
        readonly path: "/compliance.ComplianceService/ExportReport";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ExportReportRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ExportReportRequest;
        readonly responseSerialize: (value: ExportReportResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ExportReportResponse;
    };
};
export interface ComplianceServiceServer extends UntypedServiceImplementation {
    /**
     * payment-service asks before it collects a payment. The same payment gets
     * the same answer.
     */
    checkPayment: handleUnaryCall<CheckPaymentRequest, CheckPaymentResponse>;
    /** payment-service asks whether a merchant may take an amount, for a quote. */
    checkLimit: handleUnaryCall<CheckLimitRequest, CheckLimitResponse>;
    /** merchant-service asks before it verifies a business. */
    checkMerchant: handleUnaryCall<CheckMerchantRequest, CheckMerchantResponse>;
    /** Admin console, through admin-service. */
    listLists: handleUnaryCall<ListListsRequest, ListListsResponse>;
    saveList: handleUnaryCall<SanctionsList, SanctionsList>;
    /** Reads the list from its publisher now, or from content. */
    refreshList: handleUnaryCall<RefreshListRequest, SanctionsList>;
    searchName: handleUnaryCall<SearchNameRequest, SearchNameResponse>;
    listCases: handleUnaryCall<ListCasesRequest, ListCasesResponse>;
    getCase: handleUnaryCall<GetCaseRequest, Case>;
    assignCase: handleUnaryCall<AssignCaseRequest, Case>;
    addCaseNote: handleUnaryCall<AddCaseNoteRequest, Case>;
    decideCase: handleUnaryCall<DecideCaseRequest, Case>;
    getPolicy: handleUnaryCall<GetPolicyRequest, Policy>;
    saveRule: handleUnaryCall<MonitoringRule, MonitoringRule>;
    saveCountryRule: handleUnaryCall<CountryRule, CountryRule>;
    saveTierLimit: handleUnaryCall<TierLimit, TierLimit>;
    saveReportFormat: handleUnaryCall<ReportFormat, ReportFormat>;
    exportReport: handleUnaryCall<ExportReportRequest, ExportReportResponse>;
}
export interface ComplianceServiceClient extends Client {
    /**
     * payment-service asks before it collects a payment. The same payment gets
     * the same answer.
     */
    checkPayment(request: CheckPaymentRequest, callback: (error: ServiceError | null, response: CheckPaymentResponse) => void): ClientUnaryCall;
    checkPayment(request: CheckPaymentRequest, metadata: Metadata, callback: (error: ServiceError | null, response: CheckPaymentResponse) => void): ClientUnaryCall;
    checkPayment(request: CheckPaymentRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CheckPaymentResponse) => void): ClientUnaryCall;
    /** payment-service asks whether a merchant may take an amount, for a quote. */
    checkLimit(request: CheckLimitRequest, callback: (error: ServiceError | null, response: CheckLimitResponse) => void): ClientUnaryCall;
    checkLimit(request: CheckLimitRequest, metadata: Metadata, callback: (error: ServiceError | null, response: CheckLimitResponse) => void): ClientUnaryCall;
    checkLimit(request: CheckLimitRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CheckLimitResponse) => void): ClientUnaryCall;
    /** merchant-service asks before it verifies a business. */
    checkMerchant(request: CheckMerchantRequest, callback: (error: ServiceError | null, response: CheckMerchantResponse) => void): ClientUnaryCall;
    checkMerchant(request: CheckMerchantRequest, metadata: Metadata, callback: (error: ServiceError | null, response: CheckMerchantResponse) => void): ClientUnaryCall;
    checkMerchant(request: CheckMerchantRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CheckMerchantResponse) => void): ClientUnaryCall;
    /** Admin console, through admin-service. */
    listLists(request: ListListsRequest, callback: (error: ServiceError | null, response: ListListsResponse) => void): ClientUnaryCall;
    listLists(request: ListListsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListListsResponse) => void): ClientUnaryCall;
    listLists(request: ListListsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListListsResponse) => void): ClientUnaryCall;
    saveList(request: SanctionsList, callback: (error: ServiceError | null, response: SanctionsList) => void): ClientUnaryCall;
    saveList(request: SanctionsList, metadata: Metadata, callback: (error: ServiceError | null, response: SanctionsList) => void): ClientUnaryCall;
    saveList(request: SanctionsList, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SanctionsList) => void): ClientUnaryCall;
    /** Reads the list from its publisher now, or from content. */
    refreshList(request: RefreshListRequest, callback: (error: ServiceError | null, response: SanctionsList) => void): ClientUnaryCall;
    refreshList(request: RefreshListRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SanctionsList) => void): ClientUnaryCall;
    refreshList(request: RefreshListRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SanctionsList) => void): ClientUnaryCall;
    searchName(request: SearchNameRequest, callback: (error: ServiceError | null, response: SearchNameResponse) => void): ClientUnaryCall;
    searchName(request: SearchNameRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SearchNameResponse) => void): ClientUnaryCall;
    searchName(request: SearchNameRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SearchNameResponse) => void): ClientUnaryCall;
    listCases(request: ListCasesRequest, callback: (error: ServiceError | null, response: ListCasesResponse) => void): ClientUnaryCall;
    listCases(request: ListCasesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListCasesResponse) => void): ClientUnaryCall;
    listCases(request: ListCasesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListCasesResponse) => void): ClientUnaryCall;
    getCase(request: GetCaseRequest, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    getCase(request: GetCaseRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    getCase(request: GetCaseRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    assignCase(request: AssignCaseRequest, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    assignCase(request: AssignCaseRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    assignCase(request: AssignCaseRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    addCaseNote(request: AddCaseNoteRequest, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    addCaseNote(request: AddCaseNoteRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    addCaseNote(request: AddCaseNoteRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    decideCase(request: DecideCaseRequest, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    decideCase(request: DecideCaseRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    decideCase(request: DecideCaseRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Case) => void): ClientUnaryCall;
    getPolicy(request: GetPolicyRequest, callback: (error: ServiceError | null, response: Policy) => void): ClientUnaryCall;
    getPolicy(request: GetPolicyRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Policy) => void): ClientUnaryCall;
    getPolicy(request: GetPolicyRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Policy) => void): ClientUnaryCall;
    saveRule(request: MonitoringRule, callback: (error: ServiceError | null, response: MonitoringRule) => void): ClientUnaryCall;
    saveRule(request: MonitoringRule, metadata: Metadata, callback: (error: ServiceError | null, response: MonitoringRule) => void): ClientUnaryCall;
    saveRule(request: MonitoringRule, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: MonitoringRule) => void): ClientUnaryCall;
    saveCountryRule(request: CountryRule, callback: (error: ServiceError | null, response: CountryRule) => void): ClientUnaryCall;
    saveCountryRule(request: CountryRule, metadata: Metadata, callback: (error: ServiceError | null, response: CountryRule) => void): ClientUnaryCall;
    saveCountryRule(request: CountryRule, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: CountryRule) => void): ClientUnaryCall;
    saveTierLimit(request: TierLimit, callback: (error: ServiceError | null, response: TierLimit) => void): ClientUnaryCall;
    saveTierLimit(request: TierLimit, metadata: Metadata, callback: (error: ServiceError | null, response: TierLimit) => void): ClientUnaryCall;
    saveTierLimit(request: TierLimit, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: TierLimit) => void): ClientUnaryCall;
    saveReportFormat(request: ReportFormat, callback: (error: ServiceError | null, response: ReportFormat) => void): ClientUnaryCall;
    saveReportFormat(request: ReportFormat, metadata: Metadata, callback: (error: ServiceError | null, response: ReportFormat) => void): ClientUnaryCall;
    saveReportFormat(request: ReportFormat, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ReportFormat) => void): ClientUnaryCall;
    exportReport(request: ExportReportRequest, callback: (error: ServiceError | null, response: ExportReportResponse) => void): ClientUnaryCall;
    exportReport(request: ExportReportRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ExportReportResponse) => void): ClientUnaryCall;
    exportReport(request: ExportReportRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ExportReportResponse) => void): ClientUnaryCall;
}
export declare const ComplianceServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): ComplianceServiceClient;
    service: typeof ComplianceServiceService;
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

import type { RiskAction, RuleCondition } from '@/lib/risk';
import { baseApi } from './baseApi';
import type { KycProfile, KycStatus } from './kycApi';

export type HealthStatus = 'ok' | 'slow' | 'down' | 'unchecked';

export interface ComponentHealth {
  id: string;
  name: string;
  group: 'infrastructure' | 'service' | 'worker';
  /** On the path of a payment: if it is down, payments fail. */
  critical: boolean;
  check: 'postgres' | 'redis' | 'http' | 'tcp' | 'none';
  status: HealthStatus;
  latencyMs: number | null;
  /** Why it is down or unchecked. */
  detail: string | null;
}

export interface SystemHealth {
  checkedAt: string;
  /** Slower than this is reported as slow. */
  slowMs: number;
  components: ComponentHealth[];
}

export interface AdminMerchantRow {
  id: string;
  legalName: string;
  displayName: string;
  status: string;
  country: string;
  createdAt: string;
  kycStatus: string | null;
}

export interface AdminMerchantPage {
  data: AdminMerchantRow[];
  total: number;
  page: number;
  limit: number;
  totalPages: number;
}

export interface MerchantStatusChange {
  id: string;
  fromStatus: string;
  toStatus: string;
  reason: string;
  actorId: string;
  createdAt: string;
}

export interface AdminMerchant {
  id: string;
  legalName: string;
  displayName: string;
  status: string;
  country: string;
  defaultCurrency: string;
  createdAt: string;
  kyc: { id: string; status: string; submittedAt: string | null; verifiedAt: string | null; rejectionReason: string | null } | null;
  liveEnabled: boolean;
  /** 0 = not verified. */
  kycTier: 0 | KycTier;
  integration: { activeKeys: { TEST: number; LIVE: number }; webhooks: { TEST: number; LIVE: number } };
  /** Statuses an admin may move this merchant to now. */
  allowedStatuses: string[];
  history: MerchantStatusChange[];
}

/** How deeply a business was checked. */
export type KycTier = 1 | 2 | 3;

interface KycMerchant {
  id: string;
  legalName: string;
  displayName: string | null;
  status: string;
  country: string;
}

export interface KycQueueRow {
  id: string;
  status: KycStatus;
  businessName: string | null;
  businessType: string | null;
  country: string | null;
  submittedAt: string | null;
  reviewedAt: string | null;
  updatedAt: string;
  documentCount: number;
  merchant: KycMerchant;
}

export interface KycQueuePage {
  data: KycQueueRow[];
  total: number;
  page: number;
  limit: number;
  totalPages: number;
}

/** A submission as the merchant sees it, plus who it belongs to and the last review. */
export interface AdminKycProfile extends KycProfile {
  /** Counts only while VERIFIED. */
  tier: KycTier;
  merchant: KycMerchant;
  reviewedAt: string | null;
  reviewedBy: string | null;
}

/** A provider in the catalog, and how it is served. */
export interface AdminProvider {
  id: string;
  code: string;
  name: string;
  country: string | null;
  status: 'ACTIVE' | 'INACTIVE';
  currencies: string[];
  supportsRefund: boolean;
  /** Configured for live payments. */
  liveEnabled: boolean;
  /** Test payments go to its own sandbox rather than the generic simulator. */
  sandbox: boolean;
  /** What its adapter can do (COLLECT, PAYOUT, REFUND, QUERY, NAME_CHECK, BALANCE); empty when only simulated. */
  operations: string[];
  statusReason: string | null;
  statusChangedAt: string | null;
  statusChangedBy: string | null;
}

/** A cross-border route. Amounts are minor units of srcCurrency; 0 means no limit. */
export interface Corridor {
  id: string;
  srcCountry: string;
  dstCountry: string;
  srcCurrency: string;
  dstCurrency: string;
  collectProvider: string;
  payoutProvider: string;
  enabled: boolean;
  minAmount: number;
  maxAmount: number;
  dailyLimit: number;
  /** Reserved against dailyLimit this UTC day. */
  usedToday: number;
  nettingEnabled: boolean;
  /** Merchant KYC tier needed for live payments. */
  minKycTier: KycTier;
  /** Minutes the provider is asked for an outcome before it needs a person. */
  collectTimeoutMin: number;
  payoutTimeoutMin: number;
  /** Automatic retries of a failed payout, spread over returnAfterMin. */
  payoutRetries: number;
  /** Minutes after the first failed payout until the payer gets the money back. */
  returnAfterMin: number;
  /** The regulator's or bank's approval of the currency route; needed when a country on it has controlled currency. */
  fxApprovalRef: string;
  /** YYYY-MM-DD, the last day; null = no end. */
  fxApprovedUntil: string | null;
}

export type CorridorInput = Omit<Corridor, 'id' | 'usedToday'>;

export interface FxRate {
  sourceCurrency: string;
  targetCurrency: string;
  /** Base (mid-market) rate as a decimal string: 1 source = rate target. */
  rate: string;
  /** The sources used. */
  source: string;
  /** As old as the oldest source used. */
  updatedAt: string;
  /** Quotes are refused; `reason` says why. */
  stale: boolean;
  reason: string | null;
  updatedBy: string | null;
  sources: FxRateSource[];
}

/** What one source says about a pair. */
export interface FxRateSource {
  source: string;
  rate: string;
  /** When the source published it. */
  observedAt: string;
  /** The admin who entered it; null for a feed. */
  updatedBy: string | null;
  state: 'USED' | 'STALE' | 'OUTLIER';
}

/** The platform's margin on a corridor's conversions. Without one, nothing can be quoted on it. */
export interface CorridorSpread {
  corridorId: string;
  sourceCurrency: string;
  targetCurrency: string;
  spreadBps: number;
  /** Per payment, minor units of targetCurrency; 0 = no limit. */
  minMargin: number;
  maxMargin: number;
  updatedBy: string | null;
  updatedAt: string;
}

/** The platform's open position in a currency. Minor units. */
export interface FxPosition {
  currency: string;
  /** Positive: collected and not exchanged yet. Negative: paid for and not bought yet. */
  position: number;
  /** In either direction; null = none set. */
  limit: number | null;
  /** OVER pauses new quotes that add to it; NO_LIMIT refuses all LIVE ones. */
  state: 'OK' | 'NEAR' | 'OVER' | 'NO_LIMIT';
  updatedBy: string | null;
}

/** Money one partner holds for the platform in one country and currency. Amounts are minor units. */
export interface LiquidityPool {
  id: string;
  environment: 'TEST' | 'LIVE';
  country: string;
  currency: string;
  /** Provider code of who holds the money. */
  partner: string;
  minBalance: number;
  targetBalance: number;
  maxBalance: number | null;
  enabled: boolean;
  balance: number;
  balanceAt: string | null;
  /** Promised to payments that are not in the balance yet. */
  committed: number;
  /** balance less committed */
  available: number;
  state: 'OK' | 'LOW' | 'HIGH' | 'STALE' | 'OFF';
  /** The partner's API gives the balance; else it is entered from its statement. */
  reportsBalance: boolean;
  updatedBy: string | null;
}

/** Payments of one currency that no pool can pay yet. */
export interface LiquidityWaiting {
  country: string;
  currency: string;
  amount: number;
  payments: number;
  oldest: string;
}

/** One movement of money between two countries: the rest of a netting cycle. */
export interface SettlementInstruction {
  id: string;
  environment: 'TEST' | 'LIVE';
  from: { country: string; currency: string; amount: number };
  to: { country: string; currency: string; amount: number };
  /** HOLD: no bank is set up for it yet. */
  route: 'PAPSS' | 'BANK' | 'HOLD';
  status: 'OPEN' | 'SENT' | 'CONFIRMED' | 'REJECTED';
  payments: number;
  sentAt: string | null;
  /** ISO 20022 status of the bank: ACSP, ACSC, RJCT, … */
  bankStatus: string | null;
  /** Why a bank refused it, also after it went to the next route. */
  bankReason: string | null;
  /** Why it could not be sent yet, e.g. a missing bank account. */
  sendProblem: string | null;
  /** When the bank next takes it, while it waits for that. */
  settleAt: string | null;
  reference: string | null;
  soldAmount: number | null;
  boughtAmount: number | null;
  resolvedBy: string | null;
  resolvedAt: string | null;
  createdAt: string;
}

/** The platform's bank account in a country: instructions take money from one and bring it to the other. */
export interface SettlementAccount {
  environment: 'TEST' | 'LIVE';
  country: string;
  currency: string;
  name: string;
  bic: string;
  account: string;
  /** When the bank takes instructions, HH:MM in the country's time. LIVE needs both. */
  opensAt: string | null;
  cutOff: string | null;
  updatedBy: string | null;
}

/** A currency exchange made at a bank. Amounts are minor units; `id` makes a repeated request harmless. */
export interface FxTrade {
  id: string;
  environment: 'TEST' | 'LIVE';
  soldCurrency: string;
  soldAmount: number;
  boughtCurrency: string;
  boughtAmount: number;
  bankReference: string;
}

export interface FxRates {
  rates: FxRate[];
  spreads: CorridorSpread[];
  maxRateAgeSeconds: number;
  /** Fresh sources that must agree. */
  minSources: number;
  /** A source this far from the median is left out. */
  outlierBandBps: number;
  /** Pairs no source gives are priced through this currency. */
  pivot: string | null;
}

/** What the current route costs and takes, per corridor and amount band. */
export interface KpiBaseline {
  id: string;
  corridorId: string;
  /** Band in minor units of the corridor's payer currency; max exclusive, 0 = none. */
  minAmount: number;
  maxAmount: number;
  routeName: string;
  settlementTimeMinutes: number;
  /** All-in cost in basis points of the amount sent. */
  totalCostBps: number;
  source: string;
  measuredOn: string;
  updatedBy: string;
  updatedAt: string;
}

export type KpiBaselineInput = Omit<KpiBaseline, 'id' | 'updatedBy' | 'updatedAt'>;

export interface KpiSpread {
  median: number;
  p90: number;
}

/** The gateway's collected cross-border payments in a range. */
export interface KpiSample {
  payments: number;
  /** Paid out to the merchant: settled end to end. */
  paidOut: number;
  /** Payments whose all-in cost was measured exactly. */
  costKnown: number;
  /** Of those, payments whose cost is what the partners charged, not what was expected. */
  costActual: number;
  settlementSeconds: KpiSpread | null;
  /** All-in cost in parts per million of the amount. */
  costPpm: KpiSpread | null;
  /** Expected margin in minor units of the payer's currency, before the partners' shares. */
  margin: { payments: number; total: number; ppm: number } | null;
}

export interface CorridorKpis {
  from: string;
  to: string;
  environment: 'TEST' | 'LIVE';
  /** More payments than one answer holds. */
  truncated: boolean;
  corridors: { corridor: Corridor; sample: KpiSample; baselines: { baseline: KpiBaseline; sample: KpiSample }[] }[];
  unknownCorridorPayments: number;
}

/** A platform-wide risk rule (risk-service). */
export interface RiskRule {
  id: string;
  name: string;
  priority: number;
  condition: RuleCondition;
  action: RiskAction;
  stopProcessing: boolean;
  isActive: boolean;
  createdBy: string;
  updatedBy: string;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export type RiskRuleInput = Pick<RiskRule, 'name' | 'priority' | 'condition' | 'action' | 'stopProcessing'>;

/** One row of the price list (pricing-service). Amounts in minor units of `currency`. */
export interface Price {
  id: string;
  /** null = the platform default for the currency. */
  merchantId: string | null;
  currency: string;
  /** null = every payment method. */
  paymentMethod: string | null;
  /** Volume tier: applies once the merchant's rolling volume reaches this. */
  minVolume: number;
  /** 1 bp = 0.01%. */
  rateBps: number;
  fixedFee: number;
  updatedAt: string;
  updatedBy: string | null;
  /** null = every payment in the currency. */
  corridorId: string | null;
  /** The least and the highest fee; null = none. */
  minFee: number | null;
  maxFee: number | null;
  /** Payments are taken at this price even when they cost more than they earn. */
  allowBelowCost: boolean;
}

/** The part of a price that can change. */
export type PriceCharges = Pick<Price, 'rateBps' | 'fixedFee' | 'allowBelowCost'> & { minFee: number; maxFee: number };

/** What a partner charges for one part of a payment. */
export interface PartnerCost {
  leg: 'COLLECTION' | 'SETTLEMENT' | 'PAYOUT';
  partner: string;
  currency: string;
  rateBps: number;
  fixedFee: number;
  messageFee: number;
  paymentsPerMessage: number;
}

/** Who gets which part of a corridor's fees. */
export interface RevenueShare {
  corridorId: string | null;
  lines: { party: string; bps: number }[];
}

export interface FeeTax {
  country: string;
  name: string;
  rateBps: number;
}

export interface PricingValues {
  COST: PartnerCost;
  SHARE: RevenueShare;
  TAX: FeeTax;
}

export interface PricingSetting<T = unknown> {
  id: number;
  value: T;
  removed: boolean;
  changedAt: string;
  actorId: string;
  reason: string;
}

/** What the platform owes a partner or a tax office. */
export interface Payable {
  kind: 'SHARE' | 'TAX';
  holder: string;
  currency: string;
  balance: number;
}

export type PriceInput = Pick<Price, 'currency' | 'minVolume'> & PriceCharges & {
  corridorId: string;
  merchantId: string;
  paymentMethod: string;
  reason: string;
};

export interface PriceChange {
  id: string;
  priceId: string;
  action: 'CREATE' | 'UPDATE' | 'DELETE';
  before: Price | null;
  after: Price | null;
  actorId: string;
  reason: string | null;
  changedAt: string;
}

export type CountryStatus = 'DISABLED' | 'TEST_ONLY' | 'LIVE';

/** One row of the country registry (routing-service). "UNKNOWN" = not reviewed yet. */
export interface Country {
  iso2: string;
  iso3: string;
  name: string;
  phoneCode: string;
  timezone: string;
  status: CountryStatus;
  /** Primary first. */
  currencies: string[];
  languages: string[];
  regulator: string;
  papssStatus: string;
  fxRegime: string;
  /** Where the law wants the official rate on quotes: the rate source that publishes it. Empty = not required. */
  officialRateSource: string;
  fxNotes: string;
  repatriationRules: string;
  licenceRoute: string;
  licensee: string;
  dataResidency: string;
  /** The days banks work: MON, TUE, … */
  businessDays: string[];
  /** Days on which banks are closed, by date (YYYY-MM-DD). */
  holidays: { date: string; name: string }[];
  /** Sent back on update, so an out-of-date form is refused. */
  version: number;
  updatedBy: string | null;
  updatedAt: string;
}

export type CountryInput = Omit<Country, 'iso3' | 'name' | 'phoneCode' | 'timezone' | 'updatedBy' | 'updatedAt'> & { reason: string };

export interface CountryChange {
  id: string;
  country: string;
  before: Country;
  after: Country;
  actorId: string;
  reason: string;
  changedAt: string;
}

/** The answer to a change that may need a second administrator: with an approvalId, it waits for one. */
export type MaybeApproval = { approvalId?: string } | null;

export interface Approval {
  id: string;
  kind: 'FX_TRADE' | 'POSITION_LIMIT' | 'FX_RATE' | 'PAYABLE_PAYMENT' | 'RETURN_PAID';
  environment: 'TEST' | 'LIVE' | null;
  /** The request as the service gets it (snake_case, amounts as text in minor units). */
  payload: Record<string, string>;
  status: 'PENDING' | 'APPLYING' | 'APPROVED' | 'REJECTED' | 'FAILED';
  requestedBy: string;
  requestedAt: string;
  expiresAt: string;
  decidedBy: string | null;
  decidedAt: string | null;
  note: string | null;
}

export const CAPABILITIES = ['COLLECT', 'PAYOUT', 'REFUND', 'QUERY', 'NAME_CHECK'] as const;

/** A partner connection that can serve a scheme. */
export interface SchemeRail {
  rail: string;
  capabilities: string[];
  enabled: boolean;
  /** Set by the conformance run only; LIVE needs it. */
  certifiedAt: string | null;
}

/** A way to pay in one country, e.g. M-Pesa in Kenya. Limits in minor units; 0 = none. */
export interface Scheme {
  code: string;
  currency: string;
  country: string;
  type: string;
  name: string;
  capabilities: string[];
  minAmount: number;
  maxAmount: number;
  cutOff: string | null;
  disputeResponseDays: number;
  enabled: boolean;
  /** Best first. */
  rails: SchemeRail[];
  version: number;
  updatedBy: string | null;
  updatedAt: string;
}

export interface CertifyResult {
  certified: boolean;
  summary: string;
  checks: { name: string; capability: string; outcome: string; recorded: boolean; detail: string | null }[];
}

export const adminApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getSystemHealth: builder.query<SystemHealth, void>({
      query: () => '/admin/system/health',
    }),
    getMerchantCount: builder.query<number, void>({
      query: () => ({ url: '/admin/merchants', params: { limit: 1 } }),
      transformResponse: (r: { total?: number | string }) => Number(r.total ?? 0),
      providesTags: ['Merchant'],
    }),
    getAdminMerchants: builder.query<AdminMerchantPage, { status?: string; q?: string; page: number; limit: number }>({
      query: (params) => ({ url: '/admin/merchants', params }),
      providesTags: ['Merchant'],
    }),
    getAdminMerchant: builder.query<AdminMerchant, string>({
      query: (id) => `/admin/merchants/${encodeURIComponent(id)}`,
      providesTags: (_r, _e, id) => [{ type: 'Merchant', id }],
    }),
    changeMerchantStatus: builder.mutation<AdminMerchant, { id: string; status: string; reason: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/merchants/${encodeURIComponent(id)}/status`, method: 'POST', body }),
      invalidatesTags: ['Merchant'],
    }),
    getKycQueue: builder.query<KycQueuePage, { status?: string | undefined; q?: string | undefined; page?: number; limit?: number }>({
      query: (params) => ({ url: '/admin/kyc', params }),
      providesTags: ['Kyc'],
    }),
    getProviders: builder.query<AdminProvider[], void>({
      query: () => '/admin/providers',
      transformResponse: (r: { data: AdminProvider[] }) => r.data,
      providesTags: ['Provider'],
    }),
    setProviderStatus: builder.mutation<AdminProvider, { id: string; status: AdminProvider['status']; reason: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/providers/${encodeURIComponent(id)}/status`, method: 'PUT', body }),
      invalidatesTags: ['Provider'],
    }),
    getCorridors: builder.query<Corridor[], { merchantId?: string } | void>({
      query: (arg) => ({ url: '/admin/corridors', params: arg?.merchantId ? { merchantId: arg.merchantId } : undefined }),
      transformResponse: (r: { data: Corridor[] }) => r.data,
      providesTags: ['Corridor'],
    }),
    upsertCorridor: builder.mutation<Corridor, CorridorInput>({
      query: (body) => ({ url: '/admin/corridors', method: 'PUT', body }),
      invalidatesTags: ['Corridor'],
    }),
    setMerchantCorridor: builder.mutation<void, { corridorId: string; merchantId: string; enabled: boolean }>({
      query: ({ corridorId, merchantId, enabled }) => ({
        url: `/admin/corridors/${encodeURIComponent(corridorId)}/merchants/${encodeURIComponent(merchantId)}`,
        method: 'PUT',
        body: { enabled },
      }),
      invalidatesTags: ['Corridor'],
    }),
    getFxRates: builder.query<FxRates, void>({
      query: () => '/admin/fx/rates',
      providesTags: ['FxRate'],
    }),
    getLiquidityPools: builder.query<{ pools: LiquidityPool[]; waiting: LiquidityWaiting[] }, string>({
      query: (environment) => ({ url: '/admin/liquidity/pools', params: { environment } }),
      providesTags: ['Liquidity'],
    }),
    saveLiquidityPool: builder.mutation<LiquidityPool, Pick<LiquidityPool, 'environment' | 'country' | 'currency' | 'partner' | 'minBalance' | 'targetBalance' | 'maxBalance' | 'enabled'>>({
      query: (body) => ({ url: '/admin/liquidity/pools', method: 'PUT', body }),
      invalidatesTags: ['Liquidity'],
    }),
    recordPoolBalance: builder.mutation<LiquidityPool, { id: string; balance: number }>({
      query: ({ id, balance }) => ({ url: `/admin/liquidity/pools/${id}/balance`, method: 'PUT', body: { balance } }),
      invalidatesTags: ['Liquidity'],
    }),
    getSettlementInstructions: builder.query<SettlementInstruction[], string>({
      query: (environment) => ({ url: '/admin/liquidity/instructions', params: { environment } }),
      transformResponse: (r: { data: SettlementInstruction[] }) => r.data,
      providesTags: ['Liquidity'],
    }),
    getSettlementAccounts: builder.query<SettlementAccount[], string>({
      query: (environment) => ({ url: '/admin/liquidity/accounts', params: { environment } }),
      transformResponse: (r: { data: SettlementAccount[] }) => r.data,
      providesTags: ['Liquidity'],
    }),
    saveSettlementAccount: builder.mutation<SettlementAccount, Omit<SettlementAccount, 'updatedBy'>>({
      query: (body) => ({ url: '/admin/liquidity/accounts', method: 'PUT', body }),
      invalidatesTags: ['Liquidity'],
    }),
    resolveInstruction: builder.mutation<SettlementInstruction, { id: string; outcome: 'CONFIRMED' | 'REJECTED'; reference: string; soldAmount?: number; boughtAmount?: number }>({
      query: ({ id, ...body }) => ({ url: `/admin/liquidity/instructions/${id}/resolve`, method: 'POST', body }),
      invalidatesTags: ['Liquidity', 'FxPosition'],
    }),
    getFxPositions: builder.query<FxPosition[], string>({
      query: (environment) => ({ url: '/admin/fx/positions', params: { environment } }),
      transformResponse: (r: { data: FxPosition[] }) => r.data,
      providesTags: ['FxPosition'],
    }),
    setPositionLimit: builder.mutation<MaybeApproval, { environment: string; currency: string; limit: number }>({
      query: ({ environment, currency, limit }) => ({ url: `/admin/fx/positions/${environment}/${currency}/limit`, method: 'PUT', body: { limit } }),
      invalidatesTags: ['FxPosition', 'Approval'],
    }),
    recordFxTrade: builder.mutation<MaybeApproval, FxTrade>({
      query: (body) => ({ url: '/admin/fx/trades', method: 'POST', body }),
      invalidatesTags: ['FxPosition', 'Approval'],
    }),
    setCorridorSpread: builder.mutation<CorridorSpread, { corridorId: string; spreadBps: number; minMargin: number; maxMargin: number }>({
      query: ({ corridorId, ...body }) => ({ url: `/admin/corridors/${corridorId}/fx-spread`, method: 'PUT', body }),
      invalidatesTags: ['FxRate'],
    }),
    removeFxRateSource: builder.mutation<void, { source: string; target: string; name: string }>({
      query: ({ source, target, name }) => ({ url: `/admin/fx/rates/${source}/${target}/sources/${encodeURIComponent(name)}`, method: 'DELETE' }),
      invalidatesTags: ['FxRate'],
    }),
    setFxRate: builder.mutation<MaybeApproval, { source: string; target: string; rate: string; from: string }>({
      query: ({ source, target, rate, from }) => ({
        url: `/admin/fx/rates/${encodeURIComponent(source)}/${encodeURIComponent(target)}`,
        method: 'PUT',
        body: { rate, source: from },
      }),
      invalidatesTags: ['FxRate', 'Approval'],
    }),
    getCorridorKpis: builder.query<CorridorKpis, { from: string; to: string }>({
      query: (params) => ({ url: '/admin/kpis/corridors', params }),
      providesTags: ['KpiBaseline'],
    }),
    saveKpiBaseline: builder.mutation<KpiBaseline, KpiBaselineInput & { id?: string }>({
      query: ({ id, ...body }) => (id ? { url: `/admin/kpis/baselines/${encodeURIComponent(id)}`, method: 'PUT', body } : { url: '/admin/kpis/baselines', method: 'POST', body }),
      invalidatesTags: ['KpiBaseline'],
    }),
    deleteKpiBaseline: builder.mutation<void, string>({
      query: (id) => ({ url: `/admin/kpis/baselines/${encodeURIComponent(id)}`, method: 'DELETE' }),
      invalidatesTags: ['KpiBaseline'],
    }),
    getRiskRules: builder.query<RiskRule[], void>({
      query: () => '/admin/risk/rules',
      transformResponse: (r: { rules: RiskRule[] | null }) => r.rules ?? [],
      providesTags: ['RiskRule'],
    }),
    createRiskRule: builder.mutation<RiskRule, RiskRuleInput>({
      query: (body) => ({ url: '/admin/risk/rules', method: 'POST', body }),
      invalidatesTags: ['RiskRule'],
    }),
    setRiskRuleActive: builder.mutation<RiskRule, { id: string; active: boolean }>({
      query: ({ id, active }) => ({ url: `/admin/risk/rules/${encodeURIComponent(id)}/active`, method: 'PATCH', body: { active } }),
      invalidatesTags: ['RiskRule'],
    }),
    getCountries: builder.query<Country[], void>({
      query: () => '/admin/countries',
      transformResponse: (r: { data: Country[] }) => r.data,
      providesTags: ['Country'],
    }),
    getCountryHistory: builder.query<CountryChange[], { country?: string; limit?: number }>({
      query: (params) => ({ url: '/admin/countries/history', params }),
      transformResponse: (r: { data: CountryChange[] }) => r.data,
      providesTags: ['Country'],
    }),
    updateCountry: builder.mutation<Country, CountryInput>({
      query: ({ iso2, ...body }) => ({ url: `/admin/countries/${encodeURIComponent(iso2)}`, method: 'PUT', body }),
      invalidatesTags: ['Country'],
    }),
    getPrices: builder.query<Price[], { currency?: string } | void>({
      query: (arg) => ({ url: '/admin/prices', params: arg?.currency ? { currency: arg.currency } : undefined }),
      transformResponse: (r: { data: Price[] }) => r.data,
      providesTags: ['Price'],
    }),
    getPriceHistory: builder.query<PriceChange[], { currency: string; limit?: number }>({
      query: (params) => ({ url: '/admin/prices/history', params }),
      transformResponse: (r: { data: PriceChange[] }) => r.data,
      providesTags: ['Price'],
    }),
    createPrice: builder.mutation<Price, PriceInput>({
      query: (body) => ({ url: '/admin/prices', method: 'POST', body }),
      invalidatesTags: ['Price'],
    }),
    updatePrice: builder.mutation<Price, PriceCharges & { id: string; reason: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/prices/${encodeURIComponent(id)}`, method: 'PUT', body }),
      invalidatesTags: ['Price'],
    }),
    deletePrice: builder.mutation<void, { id: string; reason: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/prices/${encodeURIComponent(id)}`, method: 'DELETE', body }),
      invalidatesTags: ['Price'],
    }),
    getPricingSettings: builder.query<PricingSetting[], { kind: keyof PricingValues; history?: boolean }>({
      query: (params) => ({ url: '/admin/pricing/settings', params }),
      transformResponse: (r: { data: PricingSetting[] }) => r.data,
      providesTags: ['PricingSetting'],
    }),
    savePricingSetting: builder.mutation<PricingSetting, { kind: keyof PricingValues; value: unknown; removed?: boolean; reason: string }>({
      query: (body) => ({ url: '/admin/pricing/settings', method: 'PUT', body }),
      invalidatesTags: ['PricingSetting'],
    }),
    getPayables: builder.query<Payable[], string>({
      query: (environment) => ({ url: '/admin/payables', params: { environment } }),
      transformResponse: (r: { data: Payable[] }) => r.data,
      providesTags: ['Payable'],
    }),
    payPayable: builder.mutation<MaybeApproval, Omit<Payable, 'balance'> & { id: string; environment: string; amount: number; bankReference: string }>({
      query: (body) => ({ url: '/admin/payables/payments', method: 'POST', body }),
      invalidatesTags: ['Payable', 'Approval'],
    }),
    getApprovals: builder.query<{ waiting: Approval[]; decided: Approval[] }, void>({
      query: () => '/admin/approvals',
      providesTags: ['Approval'],
    }),
    decideApproval: builder.mutation<Approval, { id: string; approve: boolean; note?: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/approvals/${encodeURIComponent(id)}/decision`, method: 'POST', body }),
      // It may have changed any of these.
      invalidatesTags: ['Approval', 'FxPosition', 'FxRate', 'Payable', 'Payment'],
    }),
    resolveReturn: builder.mutation<MaybeApproval, { paymentId: string; environment: string; action: 'RETRY' | 'PAID'; bankReference?: string }>({
      query: ({ paymentId, ...body }) => ({ url: `/admin/returns/${encodeURIComponent(paymentId)}`, method: 'POST', body }),
      invalidatesTags: ['Payment', 'Approval'],
    }),
    getSchemes: builder.query<Scheme[], void>({
      query: () => '/admin/schemes',
      transformResponse: (r: { data: Scheme[] }) => r.data,
      providesTags: ['Scheme'],
    }),
    saveScheme: builder.mutation<Scheme, Omit<Scheme, 'updatedBy' | 'updatedAt'> & { reason: string }>({
      query: ({ code, currency, ...body }) => ({ url: `/admin/schemes/${encodeURIComponent(code)}/${encodeURIComponent(currency)}`, method: 'PUT', body }),
      invalidatesTags: ['Scheme'],
    }),
    certifyRail: builder.mutation<CertifyResult, { code: string; currency: string; rail: string; reason: string }>({
      query: ({ code, currency, ...body }) => ({ url: `/admin/schemes/${encodeURIComponent(code)}/${encodeURIComponent(currency)}/certify`, method: 'POST', body }),
      invalidatesTags: ['Scheme'],
    }),
    getKycReview: builder.query<AdminKycProfile, string>({
      query: (id) => `/admin/kyc/${encodeURIComponent(id)}`,
      providesTags: ['Kyc'],
    }),
    approveKyc: builder.mutation<AdminKycProfile, { id: string; tier: KycTier }>({
      query: ({ id, tier }) => ({ url: `/admin/kyc/${encodeURIComponent(id)}/approve`, method: 'POST', body: { tier } }),
      invalidatesTags: ['Kyc', 'Merchant'],
    }),
    setKycTier: builder.mutation<AdminKycProfile, { id: string; tier: KycTier }>({
      query: ({ id, tier }) => ({ url: `/admin/kyc/${encodeURIComponent(id)}/tier`, method: 'PUT', body: { tier } }),
      invalidatesTags: ['Kyc', 'Merchant'],
    }),
    rejectKyc: builder.mutation<AdminKycProfile, { id: string; reason: string; documentIds: string[] }>({
      query: ({ id, ...body }) => ({ url: `/admin/kyc/${encodeURIComponent(id)}/reject`, method: 'POST', body }),
      invalidatesTags: ['Kyc', 'Merchant'],
    }),
  }),
});

export const {
  useGetApprovalsQuery,
  useDecideApprovalMutation,
  useResolveReturnMutation,
  useGetSchemesQuery,
  useSaveSchemeMutation,
  useCertifyRailMutation,
  useGetSystemHealthQuery,
  useGetMerchantCountQuery,
  useGetKycQueueQuery,
  useGetProvidersQuery,
  useGetCorridorsQuery,
  useUpsertCorridorMutation,
  useSetMerchantCorridorMutation,
  useGetFxRatesQuery,
  useSetFxRateMutation,
  useGetFxPositionsQuery,
  useGetLiquidityPoolsQuery,
  useSaveLiquidityPoolMutation,
  useRecordPoolBalanceMutation,
  useGetSettlementInstructionsQuery,
  useResolveInstructionMutation,
  useGetSettlementAccountsQuery,
  useSaveSettlementAccountMutation,
  useSetPositionLimitMutation,
  useRecordFxTradeMutation,
  useSetCorridorSpreadMutation,
  useRemoveFxRateSourceMutation,
  useSetProviderStatusMutation,
  useGetKycReviewQuery,
  useGetRiskRulesQuery,
  useCreateRiskRuleMutation,
  useSetRiskRuleActiveMutation,
  useGetCorridorKpisQuery,
  useSaveKpiBaselineMutation,
  useDeleteKpiBaselineMutation,
  useApproveKycMutation,
  useSetKycTierMutation,
  useRejectKycMutation,
  useGetAdminMerchantsQuery,
  useGetAdminMerchantQuery,
  useChangeMerchantStatusMutation,
  useGetCountriesQuery,
  useGetCountryHistoryQuery,
  useUpdateCountryMutation,
  useGetPricesQuery,
  useGetPriceHistoryQuery,
  useCreatePriceMutation,
  useUpdatePriceMutation,
  useDeletePriceMutation,
  useGetPricingSettingsQuery,
  useSavePricingSettingMutation,
  useGetPayablesQuery,
  usePayPayableMutation,
} = adminApi;

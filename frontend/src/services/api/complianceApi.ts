import type { Decision } from '@/lib/compliance';
import { baseApi } from './baseApi';

export interface ScreeningList {
  code: string;
  name: string;
  kind: 'SANCTIONS' | 'PEP';
  format: string;
  /** null = its file is uploaded by hand. */
  url: string | null;
  /** Payments touching these countries need it; empty = all payments. */
  countries: string[];
  maxAgeHours: number;
  threshold: number;
  enabled: boolean;
  version: number;
  entries: number;
  checkedAt: string | null;
  lastError: string | null;
  stale: boolean;
}

export interface ListMatch {
  list: string;
  ref: string;
  name: string;
  programme: string | null;
  score: number;
  birthYears: number[];
}

export interface ComplianceCase {
  id: string;
  environment: 'TEST' | 'LIVE';
  kind: string;
  subject: 'PAYMENT' | 'MERCHANT';
  paymentId: string | null;
  merchantId: string | null;
  amount: number;
  currency: string | null;
  /** The payment waits for the decision. */
  held: boolean;
  status: string;
  proposed: Decision | null;
  proposedBy: string | null;
  assigneeId: string | null;
  createdAt: string;
  closedAt: string | null;
  summary: string;
}

export interface FullCase extends ComplianceCase {
  /** Releasing it takes two people. */
  needsSecond: boolean;
  person: { name: string | null; birthDate: string | null; address: string | null; idNumber: string | null; phone: string | null } | null;
  matches: ListMatch[];
  rules: string[];
  events: { kind: string; actorId: string | null; text: string; at: string }[];
}

export interface MonitoringRule {
  kind: string;
  name: string;
  count: number;
  windowMinutes: number;
  withinPercent: number;
  roundTo: number;
  score: number;
  enabled: boolean;
}

export interface CountryRule {
  country: string;
  currency: string;
  travelFrom: number;
  largeFrom: number;
  secondFrom: number;
  retentionDays: number;
}

export interface TierLimit {
  country: string;
  tier: number;
  currency: string;
  perPayment: number;
  perMonth: number;
}

export interface ReportFormat {
  country: string;
  kind: string;
  delimiter: string;
  dateFormat: string;
  columns: { header: string; field: string; required: boolean }[];
}

export interface CompliancePolicy {
  rules: MonitoringRule[];
  countries: CountryRule[];
  tiers: TierLimit[];
  formats: ReportFormat[];
  alertScore: number;
  holdScore: number;
  /** Field → the kinds of report that have it. */
  reportFields: Record<string, string>;
}

export interface ReportFile {
  fileName: string;
  content: string;
  rows: number;
  problems: string[];
}

/** A publisher's whole list is read while we wait. */
const LIST_TIMEOUT_MS = 55_000;

export const complianceApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getScreeningLists: builder.query<ScreeningList[], void>({
      query: () => '/admin/compliance/lists',
      transformResponse: (r: { data: ScreeningList[] }) => r.data,
      providesTags: ['ScreeningList'],
    }),
    saveScreeningList: builder.mutation<ScreeningList, Pick<ScreeningList, 'code' | 'name' | 'kind' | 'format' | 'url' | 'countries' | 'maxAgeHours' | 'threshold' | 'enabled'>>({
      query: ({ code, ...body }) => ({ url: `/admin/compliance/lists/${encodeURIComponent(code)}`, method: 'PUT', body }),
      invalidatesTags: ['ScreeningList'],
    }),
    /** Without `content` it is read from its publisher. */
    refreshScreeningList: builder.mutation<ScreeningList, { code: string; content?: string; acceptSmaller?: boolean }>({
      query: ({ code, content, acceptSmaller }) => ({
        url: `/admin/compliance/lists/${encodeURIComponent(code)}/refresh`,
        method: 'POST',
        params: { acceptSmaller: acceptSmaller || undefined },
        ...(content ? { body: new Blob([content]), headers: { 'Content-Type': 'text/plain' } } : {}),
      }),
      extraOptions: { timeoutMs: LIST_TIMEOUT_MS },
      invalidatesTags: ['ScreeningList'],
    }),
    searchScreeningName: builder.mutation<ListMatch[], { name: string; birthDate?: string }>({
      query: (body) => ({ url: '/admin/compliance/search', method: 'POST', body }),
      transformResponse: (r: { data: ListMatch[] }) => r.data,
    }),
    getComplianceCases: builder.query<{ data: ComplianceCase[]; total: number }, { environment: string; status?: string; limit: number; offset: number }>({
      query: (params) => ({ url: '/admin/compliance/cases', params }),
      providesTags: ['ComplianceCase'],
    }),
    getComplianceCase: builder.query<FullCase, string>({
      query: (id) => `/admin/compliance/cases/${encodeURIComponent(id)}`,
      providesTags: ['ComplianceCase'],
    }),
    assignComplianceCase: builder.mutation<FullCase, { id: string; assigneeId: string }>({
      query: ({ id, assigneeId }) => ({ url: `/admin/compliance/cases/${encodeURIComponent(id)}/assignee`, method: 'PUT', body: { assigneeId } }),
      invalidatesTags: ['ComplianceCase'],
    }),
    addComplianceNote: builder.mutation<FullCase, { id: string; text: string }>({
      query: ({ id, text }) => ({ url: `/admin/compliance/cases/${encodeURIComponent(id)}/notes`, method: 'POST', body: { text } }),
      invalidatesTags: ['ComplianceCase'],
    }),
    decideComplianceCase: builder.mutation<FullCase, { id: string; decision: Decision; reason: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/compliance/cases/${encodeURIComponent(id)}/decision`, method: 'POST', body }),
      invalidatesTags: ['ComplianceCase', 'Merchant'],
    }),
    getCompliancePolicy: builder.query<CompliancePolicy, void>({
      query: () => '/admin/compliance/policy',
      providesTags: ['CompliancePolicy'],
    }),
    saveMonitoringRule: builder.mutation<MonitoringRule, MonitoringRule>({
      query: ({ kind, ...body }) => ({ url: `/admin/compliance/rules/${encodeURIComponent(kind)}`, method: 'PUT', body }),
      invalidatesTags: ['CompliancePolicy'],
    }),
    saveCountryRule: builder.mutation<CountryRule, CountryRule>({
      query: ({ country, ...body }) => ({ url: `/admin/compliance/countries/${encodeURIComponent(country)}`, method: 'PUT', body }),
      invalidatesTags: ['CompliancePolicy'],
    }),
    saveTierLimit: builder.mutation<TierLimit, TierLimit>({
      query: (body) => ({ url: '/admin/compliance/limits', method: 'PUT', body }),
      invalidatesTags: ['CompliancePolicy'],
    }),
    saveReportFormat: builder.mutation<ReportFormat, ReportFormat>({
      query: (body) => ({ url: '/admin/compliance/formats', method: 'PUT', body }),
      invalidatesTags: ['CompliancePolicy'],
    }),
    exportComplianceReport: builder.mutation<ReportFile, { environment: string; country: string; kind: string; from: string; to: string }>({
      query: (body) => ({ url: '/admin/compliance/reports', method: 'POST', body }),
    }),
  }),
});

export const {
  useGetScreeningListsQuery,
  useSaveScreeningListMutation,
  useRefreshScreeningListMutation,
  useSearchScreeningNameMutation,
  useGetComplianceCasesQuery,
  useGetComplianceCaseQuery,
  useAssignComplianceCaseMutation,
  useAddComplianceNoteMutation,
  useDecideComplianceCaseMutation,
  useGetCompliancePolicyQuery,
  useSaveMonitoringRuleMutation,
  useSaveCountryRuleMutation,
  useSaveTierLimitMutation,
  useSaveReportFormatMutation,
  useExportComplianceReportMutation,
} = complianceApi;

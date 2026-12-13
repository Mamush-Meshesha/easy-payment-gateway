import type { Resolution } from '@/lib/reconciliation';
import { baseApi } from './baseApi';

/** One of our accounts at a partner. Amounts are minor units. */
export interface AccountKey {
  environment: 'TEST' | 'LIVE';
  /** Provider code, or a bank's BIC. */
  partner: string;
  currency: string;
}

export interface PartnerAccount extends AccountKey {
  /** How its CSV is read, as JSON; null = the standard columns. */
  format: string | null;
  lateAfterHours: number;
  /** Its statements are fetched every day. */
  pull: boolean;
  startsAt: string | null;
  coveredTo: string | null;
  statementBalance: number | null;
  bookBalance: number;
  ledgerBalance: number | null;
  openBreaks: number;
  waiting: number;
  oldestWaiting: string | null;
  problem: string | null;
}

export interface PartnerStatement extends AccountKey {
  id: string;
  source: 'FILE' | 'API';
  fileName: string | null;
  from: string;
  to: string;
  lines: number;
  matched: number;
  breaks: number;
  closingBalance: number | null;
  difference: number;
  actorId: string | null;
  createdAt: string;
}

export interface ReconBreak extends AccountKey {
  id: string;
  kind: string;
  status: string;
  movementKind: string | null;
  paymentId: string | null;
  reference: string | null;
  out: boolean;
  ourAmount: number;
  theirAmount: number;
  summary: string;
  assigneeId: string | null;
  proposal: Resolution | null;
  proposedBy: string | null;
  resolution: string | null;
  resolvedBy: string | null;
  occurredAt: string;
  createdAt: string;
  closedAt: string | null;
}

export interface FullBreak extends ReconBreak {
  decisions: Resolution[];
  events: { kind: string; actorId: string | null; text: string; at: string }[];
}

/** The payments collected on one UTC day in one corridor. */
export interface ProofRow {
  day: string;
  corridorId: string | null;
  payments: number;
  reconciled: number;
  clean: number;
  broken: number;
  waiting: number;
}

export interface StatementUpload extends AccountKey {
  file: File;
  from?: string;
  to?: string;
  /** Major units, as typed. */
  openingBalance?: string;
  closingBalance?: string;
}

/** A large statement is matched while we wait. */
const STATEMENT_TIMEOUT_MS = 55_000;

export const reconciliationApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getPartnerAccounts: builder.query<PartnerAccount[], string>({
      query: (environment) => ({ url: '/admin/reconciliation/accounts', params: { environment } }),
      transformResponse: (r: { data: PartnerAccount[] }) => r.data,
      providesTags: ['Reconciliation'],
    }),
    savePartnerAccount: builder.mutation<PartnerAccount, AccountKey & { format: string; lateAfterHours: number; pull: boolean }>({
      query: (body) => ({ url: '/admin/reconciliation/accounts', method: 'PUT', body }),
      invalidatesTags: ['Reconciliation'],
    }),
    getStatements: builder.query<PartnerStatement[], { environment: string; limit: number }>({
      query: (params) => ({ url: '/admin/reconciliation/statements', params }),
      transformResponse: (r: { data: PartnerStatement[] }) => r.data,
      providesTags: ['Reconciliation'],
    }),
    uploadStatement: builder.mutation<PartnerStatement, StatementUpload>({
      query: ({ file, ...params }) => ({
        url: '/admin/reconciliation/statements',
        method: 'POST',
        params: { ...params, fileName: file.name },
        body: new Blob([file]),
        headers: { 'Content-Type': 'application/octet-stream' },
      }),
      extraOptions: { timeoutMs: STATEMENT_TIMEOUT_MS },
      invalidatesTags: ['Reconciliation'],
    }),
    fetchStatement: builder.mutation<PartnerStatement, AccountKey>({
      query: ({ environment, partner, currency }) => ({ url: '/admin/reconciliation/statements/fetch', method: 'POST', body: { environment, partner, currency } }),
      extraOptions: { timeoutMs: STATEMENT_TIMEOUT_MS },
      invalidatesTags: ['Reconciliation'],
    }),
    getBreaks: builder.query<{ data: ReconBreak[]; total: number }, { environment: string; status?: string; kind?: string; limit: number; offset: number }>({
      query: (params) => ({ url: '/admin/reconciliation/breaks', params }),
      providesTags: ['Reconciliation'],
    }),
    getBreak: builder.query<FullBreak, string>({
      query: (id) => `/admin/reconciliation/breaks/${encodeURIComponent(id)}`,
      providesTags: ['Reconciliation'],
    }),
    assignBreak: builder.mutation<FullBreak, { id: string; assigneeId: string }>({
      query: ({ id, assigneeId }) => ({ url: `/admin/reconciliation/breaks/${encodeURIComponent(id)}/assignee`, method: 'PUT', body: { assigneeId } }),
      invalidatesTags: ['Reconciliation'],
    }),
    addBreakNote: builder.mutation<FullBreak, { id: string; text: string }>({
      query: ({ id, text }) => ({ url: `/admin/reconciliation/breaks/${encodeURIComponent(id)}/notes`, method: 'POST', body: { text } }),
      invalidatesTags: ['Reconciliation'],
    }),
    decideBreak: builder.mutation<FullBreak, { id: string; decision: Resolution; reason: string }>({
      query: ({ id, ...body }) => ({ url: `/admin/reconciliation/breaks/${encodeURIComponent(id)}/decision`, method: 'POST', body }),
      invalidatesTags: ['Reconciliation'],
    }),
    getProof: builder.query<ProofRow[], { environment: string; from: string; to: string }>({
      query: (params) => ({ url: '/admin/reconciliation/proof', params }),
      transformResponse: (r: { data: ProofRow[] }) => r.data,
      providesTags: ['Reconciliation'],
    }),
  }),
});

export const {
  useGetPartnerAccountsQuery,
  useSavePartnerAccountMutation,
  useGetStatementsQuery,
  useUploadStatementMutation,
  useFetchStatementMutation,
  useGetBreaksQuery,
  useGetBreakQuery,
  useAssignBreakMutation,
  useAddBreakNoteMutation,
  useDecideBreakMutation,
  useGetProofQuery,
} = reconciliationApi;

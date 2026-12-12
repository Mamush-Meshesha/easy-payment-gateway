import { http } from '@/lib/http';
import { baseApi } from './baseApi';

export type KycStatus = 'PENDING' | 'UNDER_REVIEW' | 'VERIFIED' | 'REJECTED';

/** The fields a merchant fills in; the server ignores anything else. */
export interface KycFields {
  country: string | null;
  businessType: string | null;
  businessName: string | null;
  registrationNo: string | null;
  taxId: string | null;
  websiteUrl: string | null;
  supportEmail: string | null;
  addressLine1: string | null;
  city: string | null;
  state: string | null;
  postalCode: string | null;
  expectedVolume: string | null;
  representativeName: string | null;
  representativeDob: string | null;
}

export interface KycDocument {
  id: string;
  documentType: string;
  fileName: string | null;
  contentType: string | null;
  sizeBytes: number | null;
  verificationStatus: string;
  rejectionReason: string | null;
  createdAt: string;
}

export interface RequiredDocument {
  type: string;
  label: string;
  description: string;
}

export interface KycProfile extends KycFields {
  id: string;
  status: KycStatus;
  editable: boolean;
  /** Labels of what is still needed before submitting. */
  missing: string[];
  requiredDocuments: RequiredDocument[];
  documents: KycDocument[];
  rejectionReason: string | null;
  submittedAt: string | null;
  verifiedAt: string | null;
  updatedAt: string;
}

export interface KycOptions {
  countries: { code: string; name: string; taxId: { label: string; pattern: string; hint: string } }[];
  businessTypes: { code: string; label: string; description: string }[];
  expectedVolumes: string[];
  acceptedContentTypes: string[];
  maxDocumentBytes: number;
  uploadsEnabled: boolean;
}

const kyc = (merchantId: string) => `/merchants/${encodeURIComponent(merchantId)}/kyc`;

export const kycApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getKycOptions: builder.query<KycOptions, void>({
      query: () => '/merchants/kyc/options',
    }),
    getKyc: builder.query<KycProfile, string>({
      query: (merchantId) => kyc(merchantId),
      providesTags: ['Kyc'],
    }),
    saveKyc: builder.mutation<KycProfile, { merchantId: string; fields: Partial<KycFields> }>({
      query: ({ merchantId, fields }) => ({ url: kyc(merchantId), method: 'PATCH', body: fields }),
      invalidatesTags: ['Kyc'],
    }),
    uploadKycDocument: builder.mutation<KycProfile, { merchantId: string; documentType: string; file: File }>({
      query: ({ merchantId, documentType, file }) => ({
        url: `${kyc(merchantId)}/documents`,
        method: 'POST',
        params: { type: documentType, name: file.name },
        headers: { 'Content-Type': file.type },
        body: file,
      }),
      invalidatesTags: ['Kyc'],
    }),
    removeKycDocument: builder.mutation<KycProfile, { merchantId: string; documentId: string }>({
      query: ({ merchantId, documentId }) => ({
        url: `${kyc(merchantId)}/documents/${encodeURIComponent(documentId)}`,
        method: 'DELETE',
      }),
      invalidatesTags: ['Kyc'],
    }),
    submitKyc: builder.mutation<KycProfile, string>({
      query: (merchantId) => ({ url: `${kyc(merchantId)}/submit`, method: 'POST' }),
      invalidatesTags: ['Kyc'],
    }),
  }),
  overrideExisting: false,
});

export const {
  useGetKycOptionsQuery,
  useGetKycQuery,
  useSaveKycMutation,
  useUploadKycDocumentMutation,
  useRemoveKycDocumentMutation,
  useSubmitKycMutation,
} = kycApi;

/**
 * Opens an uploaded document in a new tab. The file needs the session's
 * token, so it is fetched here and shown from a short-lived object URL.
 */
export async function openKycDocument(path: string) {
  const tab = window.open('', '_blank');
  const res = await http(`/api/v1${path}`);
  if (!res.ok) {
    tab?.close();
    throw new Error('Could not open the document');
  }
  const url = URL.createObjectURL(await res.blob());
  if (tab) tab.location.href = url;
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

export const merchantDocumentPath = (merchantId: string, documentId: string) =>
  `${kyc(merchantId)}/documents/${encodeURIComponent(documentId)}`;

import { baseApi } from './baseApi';

/** Roles an owner or admin can hand out; ownership is never granted here. */
export const ASSIGNABLE_ROLES = ['MERCHANT_ADMIN', 'MERCHANT_DEV', 'MERCHANT_MEMBER'] as const;
export type AssignableRole = (typeof ASSIGNABLE_ROLES)[number];

/** The team that runs the platform, where a merchant id would be. */
export const PLATFORM_TEAM = 'platform';
export type TeamRole = AssignableRole | 'SUPER_ADMIN';

export interface TeamMember {
  userId: string;
  email: string | null;
  role: string;
  status: string;
  joinedAt: string;
  lastLoginAt: string | null;
}

export interface PendingInvitation {
  id: string;
  email: string;
  role: TeamRole;
  createdAt: string;
  expiresAt: string;
}

export interface Team {
  members: TeamMember[];
  invitations: PendingInvitation[];
}

/** Returned once: the token is the credential in the invitation link. */
export interface CreatedInvitation {
  invitation: PendingInvitation;
  token: string;
}

export interface InvitationPreview {
  email: string;
  role: TeamRole;
  merchantName: string | null;
  expiresAt: string;
  hasAccount: boolean;
}

const team = (merchantId: string) => `/auth/merchants/${encodeURIComponent(merchantId)}`;

/** The link the invited person opens; the token never leaves this page otherwise. */
export const invitationLink = (token: string) => `${window.location.origin}/invite/${encodeURIComponent(token)}`;

export const teamApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getTeam: builder.query<Team, string>({
      query: (merchantId) => `${team(merchantId)}/members`,
      providesTags: ['Team'],
    }),
    inviteMember: builder.mutation<CreatedInvitation, { merchantId: string; email: string; role: TeamRole }>({
      query: ({ merchantId, ...body }) => ({ url: `${team(merchantId)}/invitations`, method: 'POST', body }),
      invalidatesTags: ['Team'],
    }),
    revokeInvitation: builder.mutation<void, { merchantId: string; invitationId: string }>({
      query: ({ merchantId, invitationId }) => ({
        url: `${team(merchantId)}/invitations/${encodeURIComponent(invitationId)}`,
        method: 'DELETE',
      }),
      invalidatesTags: ['Team'],
    }),
    changeMemberRole: builder.mutation<void, { merchantId: string; userId: string; role: AssignableRole }>({
      query: ({ merchantId, userId, role }) => ({
        url: `${team(merchantId)}/members/${encodeURIComponent(userId)}`,
        method: 'PATCH',
        body: { role },
      }),
      invalidatesTags: ['Team'],
    }),
    removeMember: builder.mutation<void, { merchantId: string; userId: string }>({
      query: ({ merchantId, userId }) => ({
        url: `${team(merchantId)}/members/${encodeURIComponent(userId)}`,
        method: 'DELETE',
      }),
      invalidatesTags: ['Team'],
    }),
    getInvitation: builder.query<InvitationPreview, string>({
      query: (token) => `/auth/invitations/${encodeURIComponent(token)}`,
    }),
    acceptInvitation: builder.mutation<{ email: string }, { token: string; password: string }>({
      query: (body) => ({ url: '/auth/invitations/accept', method: 'POST', body }),
    }),
  }),
  overrideExisting: false,
});

export const {
  useGetTeamQuery,
  useInviteMemberMutation,
  useRevokeInvitationMutation,
  useChangeMemberRoleMutation,
  useRemoveMemberMutation,
  useGetInvitationQuery,
  useAcceptInvitationMutation,
} = teamApi;

/** Mirrors auth-service: owners manage every non-owner role, admins only developers and viewers. */
export function manageableRoles(role: string | undefined): readonly AssignableRole[] {
  if (role === 'MERCHANT_OWNER' || role === 'SUPER_ADMIN') return ASSIGNABLE_ROLES;
  if (role === 'MERCHANT_ADMIN') return ['MERCHANT_DEV', 'MERCHANT_MEMBER'];
  return [];
}

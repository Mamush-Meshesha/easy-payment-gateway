import { Ellipsis, MailPlus, UserPlus } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { ConfirmDialog, EmptyState, ErrorState, PageLoader, Panel } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { formatDate, formatRelative } from '@/lib/format';
import { roleLabel } from '@/lib/permissions';
import {
  invitationLink,
  manageableRoles,
  PLATFORM_TEAM,
  useChangeMemberRoleMutation,
  useGetTeamQuery,
  useRemoveMemberMutation,
  useRevokeInvitationMutation,
  type AssignableRole,
  type CreatedInvitation,
  type PendingInvitation,
  type TeamMember,
  type TeamRole,
} from '@/services/api/teamApi';
import { OneTimeSecret } from '../developers/OneTimeSecret';
import { InviteDialog } from './InviteDialog';

const ROLE_HELP: Record<string, string> = {
  SUPER_ADMIN: 'Everything, for every merchant',
  MERCHANT_OWNER: 'Everything, including where payouts go',
  MERCHANT_ADMIN: 'Everything except payout destinations',
  MERCHANT_DEV: 'API keys, webhooks and developer tools',
  MERCHANT_MEMBER: 'Read-only: payments and balances',
};

type Pending =
  | { kind: 'remove'; member: TeamMember }
  | { kind: 'revoke'; invitation: PendingInvitation }
  | null;

/** The people of one business, or of the platform itself. */
export default function TeamTab({ platform = false }: { platform?: boolean }) {
  const { user, membership } = useSession();
  const merchantId = platform ? PLATFORM_TEAM : (user?.merchantId ?? '');
  const { data, isLoading, error, refetch } = useGetTeamQuery(merchantId, { skip: !merchantId });
  const [changeRole] = useChangeMemberRoleMutation();
  const [removeMember, { isLoading: removing }] = useRemoveMemberMutation();
  const [revokeInvitation, { isLoading: revoking }] = useRevokeInvitationMutation();
  const [inviting, setInviting] = useState(false);
  const [created, setCreated] = useState<CreatedInvitation | null>(null);
  const [pending, setPending] = useState<Pending>(null);

  const changeable = platform ? [] : manageableRoles(user?.role === 'SUPER_ADMIN' ? 'SUPER_ADMIN' : membership?.role);
  const allowed: readonly TeamRole[] = platform ? ['SUPER_ADMIN'] : changeable;

  if (isLoading) return <PageLoader />;
  if (error || !data) return <ErrorState error={error} onRetry={refetch} />;

  const canManage = (m: TeamMember) => m.userId !== user?.id && allowed.includes(m.role as TeamRole);

  const setRole = async (m: TeamMember, role: AssignableRole) => {
    try {
      await changeRole({ merchantId, userId: m.userId, role }).unwrap();
      toast.success(`${m.email} is now ${roleLabel(role).toLowerCase()}. It applies from their next sign-in or token refresh.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const confirm = async () => {
    if (!pending) return;
    try {
      if (pending.kind === 'remove') {
        await removeMember({ merchantId, userId: pending.member.userId }).unwrap();
        toast.success(`${pending.member.email} no longer has access.`);
      } else {
        await revokeInvitation({ merchantId, invitationId: pending.invitation.id }).unwrap();
        toast.success('Invitation revoked. The link no longer works.');
      }
      setPending(null);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <div className="grid max-w-4xl gap-6">
      <Panel
        title="Members"
        description={platform ? 'People who run the platform. Some decisions, such as releasing a held payment, take two of them.' : 'People who can sign in to this business.'}
        actions={
          allowed.length > 0 && (
            <Button size="sm" onClick={() => setInviting(true)}>
              <UserPlus /> Invite
            </Button>
          )
        }
        flush
      >
        <ul className="divide-y">
          {data.members.map((m) => (
            <li key={m.userId} className="flex items-center gap-3 px-4 py-3 sm:px-5">
              <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-semibold uppercase" aria-hidden>
                {(m.email ?? '?').slice(0, 2)}
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-medium">
                  {m.email ?? 'No email'}
                  {m.userId === user?.id && <span className="ml-1.5 text-xs font-normal text-muted-foreground">(you)</span>}
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  <span className="font-medium text-foreground">{roleLabel(m.role)}</span>
                  <span className="hidden sm:inline"> · {ROLE_HELP[m.role] ?? ''}</span>
                  {' · '}
                  {m.lastLoginAt ? `Active ${formatRelative(m.lastLoginAt)}` : 'Never signed in'}
                </p>
              </div>
              {canManage(m) && (
                <DropdownMenu>
                  <DropdownMenuTrigger
                    render={<Button variant="ghost" size="icon-sm" aria-label={`Manage ${m.email}`} />}
                  >
                    <Ellipsis />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-52">
                    {changeable.length > 0 && (
                      <>
                        <DropdownMenuGroup>
                          <DropdownMenuLabel>Change role</DropdownMenuLabel>
                          {changeable
                            .filter((r) => r !== m.role)
                            .map((r) => (
                              <DropdownMenuItem key={r} onClick={() => setRole(m, r)}>
                                Make {roleLabel(r).toLowerCase()}
                              </DropdownMenuItem>
                            ))}
                        </DropdownMenuGroup>
                        <DropdownMenuSeparator />
                      </>
                    )}
                    <DropdownMenuItem variant="destructive" onClick={() => setPending({ kind: 'remove', member: m })}>
                      Remove from team
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </li>
          ))}
        </ul>
      </Panel>

      <Panel title="Pending invitations" description="Links that have not been used yet. Each works once." flush>
        {data.invitations.length === 0 ? (
          <EmptyState icon={MailPlus} title="No pending invitations" description="Invite someone to send them a one-time link." className="py-8" />
        ) : (
          <ul className="divide-y">
            {data.invitations.map((inv) => (
              <li key={inv.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 sm:px-5">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{inv.email}</p>
                  <p className="text-xs text-muted-foreground">
                    {roleLabel(inv.role)} · expires {formatDate(inv.expiresAt)}
                  </p>
                </div>
                {allowed.includes(inv.role) && (
                  <Button variant="outline" size="sm" onClick={() => setPending({ kind: 'revoke', invitation: inv })}>
                    Revoke
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Panel>

      {inviting && (
        <InviteDialog
          merchantId={merchantId}
          roles={allowed}
          roleHelp={ROLE_HELP}
          onClose={() => setInviting(false)}
          onCreated={(c) => {
            setInviting(false);
            setCreated(c);
          }}
        />
      )}

      {created && (
        <OneTimeSecret
          title={`Invitation link for ${created.invitation.email}`}
          description={`Send this link to them yourself. It makes them ${roleLabel(created.invitation.role).toLowerCase()}, works once, and expires ${formatDate(created.invitation.expiresAt)}.`}
          secret={invitationLink(created.token)}
          onClose={() => setCreated(null)}
        />
      )}

      {pending && (
        <ConfirmDialog
          title={pending.kind === 'remove' ? `Remove ${pending.member.email}?` : `Revoke the invitation for ${pending.invitation.email}?`}
          description={
            pending.kind === 'remove'
              ? `They lose access to ${platform ? 'the platform' : 'this business'}. A session they already have open stops working when its short-lived access token expires.`
              : 'The link stops working. You can invite them again later.'
          }
          confirmLabel={pending.kind === 'remove' ? 'Remove' : 'Revoke'}
          destructive
          busy={removing || revoking}
          onConfirm={confirm}
          onClose={() => setPending(null)}
        />
      )}
    </div>
  );
}

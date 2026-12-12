import { useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { PageLoader } from '@/components/patterns';
import { describeError } from '@/lib/errors';
import { formatDate } from '@/lib/format';
import { roleLabel } from '@/lib/permissions';
import { useAcceptInvitationMutation, useGetInvitationQuery } from '@/services/api/teamApi';

/** Same minimum auth-service enforces. */
const MIN_PASSWORD = 8;

export default function AcceptInvitation() {
  const { token = '' } = useParams();
  const navigate = useNavigate();
  const { data, isLoading, error } = useGetInvitationQuery(token, { skip: !token });
  const [accept, { isLoading: accepting }] = useAcceptInvitationMutation();
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');

  const newAccount = data && !data.hasAccount;
  const valid = password.length >= MIN_PASSWORD && (!newAccount || password === confirm);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!valid || accepting) return;
    try {
      const { email } = await accept({ token, password }).unwrap();
      toast.success(`You joined ${data?.merchantName ?? 'the team'}. Sign in as ${email} to continue.`);
      navigate('/login', { replace: true });
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <main className="flex min-h-svh items-center justify-center bg-muted/40 p-4">
      <div className="w-full max-w-sm rounded-xl border bg-card p-6 shadow-sm">
        <p className="mb-4 text-sm font-semibold text-primary">EasyPay</p>
        {isLoading ? (
          <PageLoader label="Checking your invitation…" />
        ) : error || !data ? (
          <>
            <h1 className="text-lg font-semibold">This invitation can't be used</h1>
            <p className="mt-2 text-sm text-muted-foreground">
              {describeError(error).message || 'It may have expired, been revoked, or already been used.'} Ask whoever invited you to send a new
              link.
            </p>
            <Button className="mt-6 w-full" variant="outline" nativeButton={false} render={<Link to="/login" />}>
              Go to sign in
            </Button>
          </>
        ) : (
          <form onSubmit={submit} className="grid gap-4">
            <div>
              <h1 className="text-lg font-semibold">Join {data.merchantName ?? 'the team'}</h1>
              <p className="mt-1 text-sm text-muted-foreground">
                You're invited as <span className="font-medium text-foreground">{roleLabel(data.role).toLowerCase()}</span>. The link
                expires {formatDate(data.expiresAt)}.
              </p>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="invite-email">Email</Label>
              <Input id="invite-email" value={data.email} readOnly />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="invite-password">{newAccount ? 'Choose a password' : 'Your password'}</Label>
              <Input
                id="invite-password"
                type="password"
                autoComplete={newAccount ? 'new-password' : 'current-password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoFocus
              />
              <p className="text-xs text-muted-foreground">
                {newAccount ? `At least ${MIN_PASSWORD} characters.` : 'You already have an account: confirm it is you.'}
              </p>
            </div>
            {newAccount && (
              <div className="grid gap-1.5">
                <Label htmlFor="invite-confirm">Confirm password</Label>
                <Input
                  id="invite-confirm"
                  type="password"
                  autoComplete="new-password"
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  aria-invalid={confirm.length > 0 && confirm !== password}
                />
              </div>
            )}
            <Button type="submit" disabled={!valid || accepting}>
              {accepting ? 'Joining…' : newAccount ? 'Create account and join' : 'Join team'}
            </Button>
          </form>
        )}
      </div>
    </main>
  );
}

import { useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { describeError } from '@/lib/errors';
import { roleLabel } from '@/lib/permissions';
import { useInviteMemberMutation, type AssignableRole, type CreatedInvitation } from '@/services/api/teamApi';

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

interface Props {
  merchantId: string;
  /** The roles the current user may hand out. */
  roles: readonly AssignableRole[];
  roleHelp: Record<string, string>;
  onClose: () => void;
  onCreated: (created: CreatedInvitation) => void;
}

export function InviteDialog({ merchantId, roles, roleHelp, onClose, onCreated }: Props) {
  const [email, setEmail] = useState('');
  // Least access by default: the last role offered is the narrowest.
  const [role, setRole] = useState<AssignableRole>(roles[roles.length - 1]);
  const [invite, { isLoading }] = useInviteMemberMutation();
  const valid = EMAIL.test(email.trim());

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!valid || isLoading) return;
    try {
      onCreated(await invite({ merchantId, email: email.trim(), role }).unwrap());
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Invite a team member</DialogTitle>
            <DialogDescription>You get a one-time link to send them. They sign in, or create an account, with this email.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-1.5">
            <Label htmlFor="invite-email">Email</Label>
            <Input id="invite-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="invite-role">Role</Label>
            <Select value={role} onValueChange={(v) => v && setRole(v as AssignableRole)}>
              <SelectTrigger id="invite-role" className="w-full">
                <SelectValue>{roleLabel(role)}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                {roles.map((r) => (
                  <SelectItem key={r} value={r}>
                    {roleLabel(r)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">{roleHelp[role]}</p>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!valid || isLoading}>
              {isLoading ? 'Creating…' : 'Create invitation'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

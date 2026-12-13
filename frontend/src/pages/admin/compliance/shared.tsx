import type { ReactNode } from 'react';
import toast from 'react-hot-toast';
import { useNavigate } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { cn } from '@/lib/utils';

const VIEWS = [
  { value: 'cases', label: 'Cases', to: '/admin/compliance' },
  { value: 'lists', label: 'Lists', to: '/admin/compliance/lists' },
  { value: 'rules', label: 'Rules and limits', to: '/admin/compliance/rules' },
  { value: 'reports', label: 'Reports', to: '/admin/compliance/reports' },
] as const;

export function ComplianceTabs({ current }: { current: (typeof VIEWS)[number]['value'] }) {
  const navigate = useNavigate();
  return (
    <Tabs value={current} onValueChange={(v) => navigate(VIEWS.find((t) => t.value === v)!.to)} className="mb-4 overflow-x-auto">
      <TabsList>
        {VIEWS.map((t) => (
          <TabsTrigger key={t.value} value={t.value} className="px-3">
            {t.label}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}

/** Who did something: the signed-in admin, another one, or the system. */
export function Actor({ id }: { id: string | null }) {
  const { user } = useSession();
  if (!id) return <>the system</>;
  return id === user?.id ? <>you</> : <span title={id}>admin {id.slice(0, 8)}</span>;
}

/** A labelled text field. */
export function Field({ id, label, hint, className, ...input }: { id: string; label: string; hint?: ReactNode } & React.ComponentProps<typeof Input>) {
  return (
    <div className={cn('grid content-start gap-1.5', className)}>
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} aria-describedby={hint ? `${id}-hint` : undefined} {...input} />
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  );
}

export function SelectField({ id, label, value, onChange, items, disabled }: { id: string; label: string; value: string; onChange: (v: string) => void; items: { value: string; label: string }[]; disabled?: boolean }) {
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} onValueChange={(v) => onChange(String(v))} items={items} disabled={disabled}>
        <SelectTrigger id={id} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {items.map((i) => (
            <SelectItem key={i.value} value={i.value}>
              {i.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

interface FormDialogProps {
  title: string;
  description: ReactNode;
  children: ReactNode;
  busy: boolean;
  ready: boolean;
  /** Saves; a refusal is shown and the dialog stays open. */
  save: () => Promise<unknown>;
  /** Said when it is saved; without it, save() says something itself. */
  saved?: string;
  submitLabel?: string;
  destructive?: boolean;
  onClose: () => void;
}

export function FormDialog({ title, description, children, busy, ready, save, saved, submitLabel = 'Save', destructive, onClose }: FormDialogProps) {
  const submit = async () => {
    try {
      await save();
      if (saved) toast.success(saved);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button variant={destructive ? 'destructive' : 'default'} onClick={submit} disabled={!ready || busy}>
            {busy ? 'Saving…' : submitLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

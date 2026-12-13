import { TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { CopyButton } from '@/components/patterns';

interface OneTimeSecretProps {
  title: string;
  description: string;
  secret: string;
  onClose: () => void;
}

/**
 * Shows a secret the server returns only once (API key, signing secret).
 * Closing needs an explicit "I saved it", so it is not lost by a stray click.
 */
export function OneTimeSecret({ title, description, secret, onClose }: OneTimeSecretProps) {
  const [saved, setSaved] = useState(false);
  return (
    <Dialog open onOpenChange={(o) => !o && saved && onClose()}>
      <DialogContent className="sm:max-w-lg" showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <div className="flex items-center gap-2 rounded-lg border bg-muted/50 p-3">
          <code className="min-w-0 flex-1 font-mono text-xs break-all select-all">{secret}</code>
          <CopyButton value={secret} />
        </div>
        <p className="flex items-start gap-2 text-xs text-warning-foreground dark:text-warning">
          <TriangleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />
          This is the only time it is shown. Store it in your secret manager, never in code or a public repository.
        </p>
        <label className="flex items-center gap-2 text-sm">
          <Checkbox checked={saved} onCheckedChange={(v) => setSaved(Boolean(v))} />
          I have saved it somewhere safe
        </label>
        <DialogFooter>
          <Button onClick={onClose} disabled={!saved}>
            Done
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

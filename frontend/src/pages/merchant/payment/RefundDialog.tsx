import { useRef, useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { Money } from '@/components/patterns';
import { describeError } from '@/lib/errors';
import { currencyExponent, formatMoney, toMinorUnits } from '@/lib/format';
import { useDebounced } from '@/hooks/useDebounced';
import { useGetRefundQuoteQuery, useRefundPaymentMutation } from '@/services/api/paymentApi';

interface RefundDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  paymentId: string;
  currency: string;
  /** Most that can still be refunded, in minor units. */
  refundable: number;
  /** The refund is paid for in another currency, so its cost is shown before it is confirmed. */
  crossBorder: boolean;
}

function toMajor(minor: number, currency: string): string {
  const exp = currencyExponent(currency) ?? 0;
  return (minor / 10 ** exp).toFixed(exp);
}

export function RefundDialog({ open, onOpenChange, paymentId, currency, refundable, crossBorder }: RefundDialogProps) {
  const [amount, setAmount] = useState(() => toMajor(refundable, currency));
  const [reason, setReason] = useState('');
  const [refund, { isLoading }] = useRefundPaymentMutation();
  // One key per distinct request: a retry of the same request reuses it, so it can never refund twice.
  const attempt = useRef<{ payload: string; key: string } | null>(null);

  const minor = toMinorUnits(amount, currency);
  const invalid = minor === null || minor <= 0 || minor > refundable;
  const quoted = useDebounced(minor, 400);
  const quote = useGetRefundQuoteQuery({ paymentId, amount: quoted ?? 0 }, { skip: !crossBorder || invalid || quoted !== minor });
  const cost = crossBorder && !invalid && quoted === minor && !quote.isFetching ? quote.currentData : undefined;
  const canSubmit = !invalid && reason.trim().length > 0 && !isLoading && (!crossBorder || cost?.covered === true);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!canSubmit || minor === null) return;
    const payload = `${minor}|${reason.trim()}|${cost?.merchantAmount ?? ''}`;
    if (attempt.current?.payload !== payload) attempt.current = { payload, key: crypto.randomUUID() };
    try {
      const res = await refund({ paymentId, amount: minor, reason: reason.trim(), maxMerchantAmount: cost?.merchantAmount, idempotencyKey: attempt.current.key }).unwrap();
      attempt.current = null;
      toast.success(
        res.status === 'REFUNDED'
          ? `Refunded ${formatMoney(minor, currency)}`
          : `Refund of ${formatMoney(minor, currency)} submitted. The provider is confirming it.`,
      );
      onOpenChange(false);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Refund payment</DialogTitle>
            <DialogDescription>
              Up to <Money amount={refundable} currency={currency} /> can be refunded. Refunds go back to the payer and cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="refund-amount">Amount ({currency})</Label>
            <Input
              id="refund-amount"
              inputMode="decimal"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              aria-invalid={amount !== '' && invalid}
              autoFocus
            />
            {amount !== '' && invalid && (
              <p className="text-xs text-destructive">Enter an amount above zero and at most {formatMoney(refundable, currency)}.</p>
            )}
          </div>
          {crossBorder && !invalid && (
            <p role="status" className={`text-sm ${quote.error || cost?.covered === false ? 'text-destructive' : 'text-muted-foreground'}`}>
              {quote.error ? (
                describeError(quote.error).message
              ) : cost ? (
                <>
                  Costs you <Money amount={cost.merchantAmount} currency={cost.merchantCurrency} /> from your balance, at today’s rate.
                  {!cost.covered && ' Your balance does not cover it.'}
                </>
              ) : (
                'Getting today’s rate…'
              )}
            </p>
          )}
          <div className="grid gap-2">
            <Label htmlFor="refund-reason">Reason</Label>
            <Textarea
              id="refund-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="e.g. Customer returned the item"
              maxLength={500}
              rows={3}
            />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isLoading}>
              Cancel
            </Button>
            <Button type="submit" variant="destructive" disabled={!canSubmit}>
              {isLoading ? 'Refunding…' : minor && !invalid ? `Refund ${formatMoney(minor, currency)}` : 'Refund'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

import type { ColumnDef } from '@tanstack/react-table';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useSearchParams } from 'react-router-dom';
import { ConfirmDialog, DataTable, DateTime, EmptyState, PageHeader, Panel } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { describeError } from '@/lib/errors';
import { SUPPORTED_CURRENCIES, formatMoney, toMajorUnits, toMinorUnits } from '@/lib/format';
import {
  useCreatePriceMutation,
  useDeletePriceMutation,
  useGetAdminMerchantQuery,
  useGetPriceHistoryQuery,
  useGetPricesQuery,
  useUpdatePriceMutation,
  type Price,
  type PriceChange,
} from '@/services/api/adminApi';

const MIN_REASON = 5;
const MAX_REASON = 500;
const MAX_BPS = 10000;
const HISTORY_LIMIT = 20;
/** Example payment shown in the dialogs, in major units of the currency. */
const EXAMPLE_AMOUNT = '1000';
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const METHOD = /^[A-Z0-9_]{1,50}$/;

/** "2.9" → 290 basis points, exactly (no floating point); null if invalid. */
function percentToBps(v: string): number | null {
  const m = /^\s*(\d{1,3})(?:\.(\d{0,2}))?\s*$/.exec(v);
  if (!m) return null;
  const bps = Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
  return bps <= MAX_BPS ? bps : null;
}

const bpsToPercent = (bps: number) => `${Math.floor(bps / 100)}.${String(bps % 100).padStart(2, '0')}`;

/** The fee pricing-service charges: rate rounded half-up, plus the fixed fee, never above the amount. */
function feeFor(amount: number, rateBps: number, fixedFee: number): number {
  return Math.min(Math.floor((amount * rateBps + MAX_BPS / 2) / MAX_BPS) + fixedFee, amount);
}

const describeFee = (p: Pick<Price, 'rateBps' | 'fixedFee' | 'currency'>) =>
  p.fixedFee ? `${bpsToPercent(p.rateBps)}% + ${formatMoney(p.fixedFee, p.currency)}` : `${bpsToPercent(p.rateBps)}%`;

const isDefault = (p: Price) => !p.merchantId && !p.paymentMethod && p.minVolume === 0;

const reasonValid = (r: string) => r.trim().length >= MIN_REASON;

export default function PriceList() {
  const [params, setParams] = useSearchParams();
  const prices = useGetPricesQuery();
  const [dialog, setDialog] = useState<{ kind: 'add' } | { kind: 'edit' | 'delete'; price: Price } | null>(null);

  const currencies = useMemo(() => [...new Set((prices.data ?? []).map((p) => p.currency))].sort(), [prices.data]);
  const currency = params.get('currency') && currencies.includes(params.get('currency')!) ? params.get('currency')! : currencies[0];
  const rows = useMemo(() => (prices.data ?? []).filter((p) => p.currency === currency), [prices.data, currency]);
  const hasDefault = rows.some(isDefault);

  const columns = useMemo<ColumnDef<Price>[]>(
    () => [
      {
        id: 'merchant',
        header: 'Applies to',
        meta: { primary: true },
        accessorFn: (p) => p.merchantId ?? '',
        cell: ({ row }) => (row.original.merchantId ? <MerchantName id={row.original.merchantId} /> : <span className="font-medium">Every merchant</span>),
      },
      {
        id: 'method',
        header: 'Method',
        accessorFn: (p) => p.paymentMethod ?? '',
        cell: ({ row }) => (row.original.paymentMethod ? <span className="font-mono text-xs">{row.original.paymentMethod}</span> : <span className="text-muted-foreground">Every method</span>),
      },
      {
        accessorKey: 'minVolume',
        header: 'Volume tier',
        cell: ({ row }) =>
          row.original.minVolume ? (
            <span className="tabular-nums">From {formatMoney(row.original.minVolume, row.original.currency)}</span>
          ) : (
            <span className="text-muted-foreground">From the first payment</span>
          ),
      },
      {
        id: 'fee',
        header: 'Fee',
        accessorFn: (p) => p.rateBps,
        cell: ({ row }) => <span className="font-medium tabular-nums">{describeFee(row.original)}</span>,
      },
      {
        accessorKey: 'updatedAt',
        header: 'Last change',
        meta: { hideOnMobile: true },
        cell: ({ row }) => (
          <span className="grid text-xs">
            <DateTime value={row.original.updatedAt} />
            <span className="text-muted-foreground">{row.original.updatedBy ? `by ${row.original.updatedBy.slice(0, 8)}` : 'seeded'}</span>
          </span>
        ),
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <span className="flex justify-end gap-2">
            <Button variant="outline" size="sm" onClick={() => setDialog({ kind: 'edit', price: row.original })}>
              Edit
            </Button>
            <Button variant="ghost" size="sm" onClick={() => setDialog({ kind: 'delete', price: row.original })}>
              Delete
            </Button>
          </span>
        ),
      },
    ],
    [],
  );

  return (
    <>
      <PageHeader
        title="Pricing"
        description="What merchants pay per successful payment. The most specific row wins: a merchant's own price over the default, a named method over every method, then the highest volume tier the merchant has reached recently."
        actions={<Button onClick={() => setDialog({ kind: 'add' })}>Add price</Button>}
      />
      {!prices.isLoading && !prices.error && currencies.length === 0 ? (
        <EmptyState
          title="No prices yet"
          description="Payments complete only in currencies that have a price; the others wait until one is added."
          action={<Button onClick={() => setDialog({ kind: 'add' })}>Add the first price</Button>}
        />
      ) : (
        <div className="grid gap-4">
          {currencies.length > 0 && (
            <Tabs value={currency} onValueChange={(v) => setParams({ currency: String(v) }, { replace: true })}>
              <TabsList>
                {currencies.map((c) => (
                  <TabsTrigger key={c} value={c} className="px-3">
                    {c}
                  </TabsTrigger>
                ))}
              </TabsList>
            </Tabs>
          )}
          {currency && !hasDefault && (
            <p className="rounded-lg border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
              {currency} has no default price: payments from merchants and methods no row covers stay pending until one is added.
            </p>
          )}
          <DataTable
            columns={columns}
            data={rows}
            loading={prices.isLoading}
            error={prices.error}
            onRetry={prices.refetch}
            getRowId={(p) => p.id}
            empty={{ title: 'No prices in this currency' }}
          />
          {currency && <History currency={currency} />}
        </div>
      )}
      {dialog?.kind === 'add' && (
        <AddDialog defaultCurrency={currency} onAdded={(c) => setParams({ currency: c }, { replace: true })} onClose={() => setDialog(null)} />
      )}
      {dialog?.kind === 'edit' && <EditDialog price={dialog.price} onClose={() => setDialog(null)} />}
      {dialog?.kind === 'delete' && (
        <DeleteDialog price={dialog.price} lastDefault={isDefault(dialog.price) && rows.filter(isDefault).length === 1} onClose={() => setDialog(null)} />
      )}
    </>
  );
}

function MerchantName({ id }: { id: string }) {
  const merchant = useGetAdminMerchantQuery(id);
  return (
    <Link to={`/admin/merchants/${encodeURIComponent(id)}`} className="grid hover:underline">
      <span className="font-medium">{merchant.data?.displayName || merchant.data?.legalName || 'Merchant'}</span>
      <span className="font-mono text-xs text-muted-foreground">{id.slice(0, 8)}</span>
    </Link>
  );
}

const ACTION_LABEL: Record<PriceChange['action'], string> = { CREATE: 'Added', UPDATE: 'Changed', DELETE: 'Deleted' };

function History({ currency }: { currency: string }) {
  const history = useGetPriceHistoryQuery({ currency, limit: HISTORY_LIMIT });
  const changes = history.data ?? [];
  return (
    <Panel title="Recent changes" description={`The last ${HISTORY_LIMIT} changes to ${currency} prices, newest first. Kept permanently.`} flush>
      {history.error ? (
        <p className="p-4 text-sm text-muted-foreground">The history could not be loaded.</p>
      ) : changes.length === 0 ? (
        <p className="p-4 text-sm text-muted-foreground">{history.isLoading ? 'Loading…' : 'No changes recorded yet.'}</p>
      ) : (
        <ul className="divide-y">
          {changes.map((c) => {
            const row = c.after ?? c.before;
            return (
              <li key={c.id} className="grid gap-0.5 px-4 py-3 text-sm sm:px-5">
                <span>
                  <span className="font-medium">{ACTION_LABEL[c.action]}</span>{' '}
                  {row && (
                    <span className="text-muted-foreground">
                      {row.merchantId ? `merchant ${row.merchantId.slice(0, 8)}` : 'every merchant'} · {row.paymentMethod ?? 'every method'}
                      {row.minVolume ? ` · from ${formatMoney(row.minVolume, row.currency)}` : ''}
                    </span>
                  )}
                  {': '}
                  <span className="tabular-nums">
                    {c.before && c.after ? `${describeFee(c.before)} → ${describeFee(c.after)}` : row ? describeFee(row) : ''}
                  </span>
                </span>
                <span className="text-xs text-muted-foreground">
                  <DateTime value={c.changedAt} /> · by {c.actorId.slice(0, 8)}
                  {c.reason ? ` · ${c.reason}` : ''}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </Panel>
  );
}

function ReasonField({ id, value, onChange }: { id: string; value: string; onChange: (v: string) => void }) {
  return (
    <div className="grid gap-1.5 sm:col-span-2">
      <Label htmlFor={id}>Reason</Label>
      <Textarea id={id} value={value} maxLength={MAX_REASON} rows={2} onChange={(e) => onChange(e.target.value)} placeholder="e.g. Pricing agreed in the merchant's contract" />
      <p className="text-xs text-muted-foreground">At least {MIN_REASON} characters. Kept in the price history with your user ID.</p>
    </div>
  );
}

/** Fee inputs shared by add and edit; returns the parsed values or null. */
function useCharges(currency: string, initial?: Price) {
  const [rate, setRate] = useState(initial ? bpsToPercent(initial.rateBps) : '');
  const [fixed, setFixed] = useState(initial ? toMajorUnits(initial.fixedFee, initial.currency) : '');
  const rateBps = percentToBps(rate);
  const fixedFee = fixed.trim() === '' ? 0 : toMinorUnits(fixed, currency);
  const valid = rateBps !== null && fixedFee !== null && fixedFee >= 0;
  const example = toMinorUnits(EXAMPLE_AMOUNT, currency);
  const fields = (
    <>
      <div className="grid gap-1.5">
        <Label htmlFor="p-rate">Rate (%)</Label>
        <Input id="p-rate" inputMode="decimal" value={rate} onChange={(e) => setRate(e.target.value)} placeholder="2.90" />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="p-fixed">Fixed fee{currency ? ` (${currency})` : ''}</Label>
        <Input id="p-fixed" inputMode="decimal" value={fixed} onChange={(e) => setFixed(e.target.value)} placeholder="0" disabled={!currency} />
      </div>
      {valid && example !== null && (
        <p className="text-sm text-muted-foreground sm:col-span-2">
          On a {formatMoney(example, currency)} payment the fee is {formatMoney(feeFor(example, rateBps, fixedFee), currency)}.
        </p>
      )}
    </>
  );
  return { fields, valid, rateBps: rateBps ?? 0, fixedFee: fixedFee ?? 0, rateProblem: rate.trim() !== '' && rateBps === null };
}

function AddDialog({ defaultCurrency, onAdded, onClose }: { defaultCurrency: string | undefined; onAdded: (currency: string) => void; onClose: () => void }) {
  const [create, { isLoading }] = useCreatePriceMutation();
  const [currency, setCurrency] = useState(defaultCurrency ?? '');
  const [merchantId, setMerchantId] = useState('');
  const [method, setMethod] = useState('');
  const [tier, setTier] = useState('');
  const [reason, setReason] = useState('');
  const charges = useCharges(currency);
  const minVolume = tier.trim() === '' ? 0 : toMinorUnits(tier, currency);

  const problems = [
    !currency ? 'Choose a currency' : null,
    merchantId.trim() && !UUID.test(merchantId.trim()) ? 'The merchant is a merchant ID (from the merchant page), or empty for every merchant' : null,
    method.trim() && !METHOD.test(method.trim()) ? 'The method is letters, digits or _, e.g. TELEBIRR' : null,
    minVolume === null || minVolume < 0 ? `The volume tier is an amount in ${currency || 'the currency'}` : null,
    charges.rateProblem ? 'The rate is a percentage between 0 and 100 with up to 2 decimals' : null,
    !charges.valid ? 'Enter the rate and fixed fee' : null,
    !reasonValid(reason) ? 'Give a reason' : null,
  ].filter(Boolean) as string[];

  const items = SUPPORTED_CURRENCIES.map((c) => ({ value: c, label: c }));

  const submit = async () => {
    try {
      await create({
        currency,
        merchantId: merchantId.trim(),
        paymentMethod: method.trim(),
        minVolume: minVolume ?? 0,
        rateBps: charges.rateBps,
        fixedFee: charges.fixedFee,
        reason: reason.trim(),
      }).unwrap();
      toast.success(`${currency} price added.`);
      onAdded(currency);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Add a price</DialogTitle>
          <DialogDescription>Applies to payments completed from now on. Leave merchant and method empty for the currency's default.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="p-currency">Currency</Label>
            <Select value={currency} onValueChange={(v) => setCurrency(String(v))} items={items}>
              <SelectTrigger id="p-currency" className="w-full">
                <SelectValue placeholder="Currency" />
              </SelectTrigger>
              <SelectContent>
                {items.map((c) => (
                  <SelectItem key={c.value} value={c.value}>
                    {c.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="p-method">Payment method</Label>
            <Input id="p-method" value={method} maxLength={50} onChange={(e) => setMethod(e.target.value.toUpperCase())} placeholder="Every method" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="p-merchant">Merchant ID</Label>
            <Input id="p-merchant" value={merchantId} onChange={(e) => setMerchantId(e.target.value)} placeholder="Every merchant" className="font-mono" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="p-tier">Volume tier{currency ? ` (${currency})` : ''}</Label>
            <Input id="p-tier" inputMode="decimal" value={tier} onChange={(e) => setTier(e.target.value)} placeholder="From the first payment" disabled={!currency} />
          </div>
          {charges.fields}
          <ReasonField id="p-reason" value={reason} onChange={setReason} />
        </div>
        {problems.length > 0 && <p className="text-sm text-muted-foreground">{problems[0]}.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={problems.length > 0 || isLoading}>
            {isLoading ? 'Saving…' : 'Add price'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function EditDialog({ price, onClose }: { price: Price; onClose: () => void }) {
  const [update, { isLoading }] = useUpdatePriceMutation();
  const [reason, setReason] = useState('');
  const charges = useCharges(price.currency, price);
  const unchanged = charges.rateBps === price.rateBps && charges.fixedFee === price.fixedFee;
  const ready = charges.valid && !unchanged && reasonValid(reason);

  const submit = async () => {
    try {
      await update({ id: price.id, rateBps: charges.rateBps, fixedFee: charges.fixedFee, reason: reason.trim() }).unwrap();
      toast.success('Price changed.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Change {price.currency} price</DialogTitle>
          <DialogDescription>
            Now {describeFee(price)}. Applies to payments completed from now on; completed payments keep their fee. To change who or what it applies to, add a new price and delete this one.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          {charges.fields}
          <ReasonField id="p-edit-reason" value={reason} onChange={setReason} />
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Saving…' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function DeleteDialog({ price, lastDefault, onClose }: { price: Price; lastDefault: boolean; onClose: () => void }) {
  const [remove, { isLoading }] = useDeletePriceMutation();
  const [reason, setReason] = useState('');
  const [asking, setAsking] = useState(true);

  const submit = async () => {
    try {
      await remove({ id: price.id, reason: reason.trim() }).unwrap();
      toast.success('Price deleted.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  if (!asking) {
    return (
      <ConfirmDialog
        title={`Delete this ${price.currency} price?`}
        description={
          lastDefault
            ? `It is the only default price for ${price.currency}: payments in ${price.currency} that no other row covers will stay pending until a new price is added.`
            : 'Payments it covered fall back to the next most specific price.'
        }
        confirmLabel="Delete price"
        destructive
        busy={isLoading}
        onConfirm={submit}
        onClose={onClose}
      />
    );
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Delete {describeFee(price)}?</DialogTitle>
          <DialogDescription>The row is removed; the history keeps it, with your reason.</DialogDescription>
        </DialogHeader>
        <ReasonField id="p-delete-reason" value={reason} onChange={setReason} />
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={() => setAsking(false)} disabled={!reasonValid(reason)}>
            Continue
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

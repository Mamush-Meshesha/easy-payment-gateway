import type { ColumnDef } from '@tanstack/react-table';
import { useState, type ReactNode } from 'react';
import toast from 'react-hot-toast';
import { CurrencySelect } from '@/components/common/CurrencySelect';
import { DataTable, DateTime, PageHeader, Panel } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { describeError } from '@/lib/errors';
import { formatMoney, toMajorUnits, toMinorUnits } from '@/lib/format';
import { MAX_BPS, bpsToPercent, percentToBps, reasonValid } from '@/lib/pricing';
import {
  useGetCountriesQuery,
  useGetPricingSettingsQuery,
  useSavePricingSettingMutation,
  type FeeTax,
  type PartnerCost,
  type PricingSetting,
  type PricingValues,
  type RevenueShare,
} from '@/services/api/adminApi';
import { CorridorName, CorridorSelect, PricingTabs, ReasonField, type PricingView } from './fields';

type Kind = keyof PricingValues;

const LEGS: { value: PartnerCost['leg']; label: string }[] = [
  { value: 'COLLECTION', label: 'Collecting from the payer' },
  { value: 'SETTLEMENT', label: 'Moving money between countries' },
  { value: 'PAYOUT', label: 'Paying the merchant' },
];
const legLabel = (leg: string) => LEGS.find((l) => l.value === leg)?.label ?? leg;

function describeCost(c: PartnerCost): string {
  const parts = c.rateBps || !(c.fixedFee || c.messageFee) ? [`${bpsToPercent(c.rateBps)}%`] : [];
  if (c.fixedFee) parts.push(formatMoney(c.fixedFee, c.currency));
  if (c.messageFee) parts.push(`${formatMoney(c.messageFee, c.currency)} per message${c.paymentsPerMessage > 1 ? ` shared by ${c.paymentsPerMessage} payments` : ''}`);
  return parts.join(' + ');
}

interface View<K extends Kind> {
  kind: K;
  view: PricingView;
  title: string;
  description: string;
  add: string;
  empty: { title: string; description: string };
  /** What identifies a row, and what it says. */
  what: (v: PricingValues[K]) => ReactNode;
  says: (v: PricingValues[K]) => ReactNode;
  Form: (props: { value: PricingValues[K] | null; onChange: (v: PricingValues[K] | null) => void }) => ReactNode;
}

const COSTS: View<'COST'> = {
  kind: 'COST',
  view: 'costs',
  title: 'Partner costs',
  description:
    'What each partner charges us. Every payment is checked against them before the payer is asked: one that would lose money is refused unless its price allows it. A live cross-border payment needs the cost of all three steps.',
  add: 'Add cost',
  empty: { title: 'No partner costs yet', description: 'Without them the margin of a payment is unknown, and live cross-border payments are refused.' },
  what: (c) => (
    <span className="grid">
      <span className="font-medium">
        {c.partner} · {c.currency}
      </span>
      <span className="text-xs text-muted-foreground">{legLabel(c.leg)}</span>
    </span>
  ),
  says: describeCost,
  Form: CostForm,
};

const SHARES: View<'SHARE'> = {
  kind: 'SHARE',
  view: 'shares',
  title: 'Revenue shares',
  description: 'Which part of the fee, without tax, goes to the partners of a corridor. It is booked when the merchant has been paid; the platform keeps the rest and the exchange margin.',
  add: 'Add share',
  empty: { title: 'No revenue shares yet', description: 'The platform keeps the whole fee.' },
  what: (s) => <CorridorName id={s.corridorId} any="Every corridor without its own" />,
  says: (s) => s.lines.map((l) => `${l.party} ${bpsToPercent(l.bps)}%`).join(', '),
  Form: ShareForm,
};

const TAXES: View<'TAX'> = {
  kind: 'TAX',
  view: 'taxes',
  title: 'Taxes on fees',
  description: "Added on top of our fee for merchants of a country, shown on their quotes, payments and monthly invoices, and kept apart in the ledger until you pay the tax office.",
  add: 'Add tax',
  empty: { title: 'No taxes yet', description: 'Merchants are charged fees without tax.' },
  what: (t) => (
    <span className="font-medium">
      {t.country} · {t.name}
    </span>
  ),
  says: (t) => `${bpsToPercent(t.rateBps)}%`,
  Form: TaxForm,
};

export const PartnerCosts = () => <SettingsPage view={COSTS} />;
export const RevenueShares = () => <SettingsPage view={SHARES} />;
export const FeeTaxes = () => <SettingsPage view={TAXES} />;

function SettingsPage<K extends Kind>({ view }: { view: View<K> }) {
  const current = useGetPricingSettingsQuery({ kind: view.kind });
  const history = useGetPricingSettingsQuery({ kind: view.kind, history: true });
  const [dialog, setDialog] = useState<{ value: PricingValues[K] | null; remove?: boolean } | null>(null);
  const rows = current.data as PricingSetting<PricingValues[K]>[] | undefined;
  const changes = (history.data ?? []) as PricingSetting<PricingValues[K]>[];

  const columns: ColumnDef<PricingSetting<PricingValues[K]>>[] = [
    { id: 'what', header: 'Applies to', meta: { primary: true }, cell: ({ row }) => view.what(row.original.value) },
    { id: 'says', header: view.kind === 'SHARE' ? 'Partners' : 'Charge', cell: ({ row }) => <span className="tabular-nums">{view.says(row.original.value)}</span> },
    { accessorKey: 'changedAt', header: 'Since', meta: { hideOnMobile: true }, cell: ({ row }) => <DateTime value={row.original.changedAt} /> },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row }) => (
        <span className="flex justify-end gap-2">
          <Button variant="outline" size="sm" onClick={() => setDialog({ value: row.original.value })}>
            Edit
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setDialog({ value: row.original.value, remove: true })}>
            End
          </Button>
        </span>
      ),
    },
  ];

  return (
    <>
      <PageHeader title={view.title} description={view.description} actions={<Button onClick={() => setDialog({ value: null })}>{view.add}</Button>} />
      <PricingTabs current={view.view} />
      <div className="grid gap-4">
        <DataTable columns={columns} data={rows} loading={current.isLoading} error={current.error} onRetry={current.refetch} getRowId={(s) => String(s.id)} empty={view.empty} />
        <Panel title="Changes" description="Newest first. Kept permanently." flush>
          {changes.length === 0 ? (
            <p className="p-4 text-sm text-muted-foreground">{history.error ? 'The history could not be loaded.' : history.isLoading ? 'Loading…' : 'No changes yet.'}</p>
          ) : (
            <ul className="divide-y">
              {changes.map((c) => (
                <li key={c.id} className="grid gap-0.5 px-4 py-3 text-sm sm:px-5">
                  <span className="flex flex-wrap items-baseline gap-x-2">
                    {view.what(c.value)}
                    <span className="text-muted-foreground">{c.removed ? 'ended' : view.says(c.value)}</span>
                  </span>
                  <span className="text-xs text-muted-foreground">
                    <DateTime value={c.changedAt} /> · by {c.actorId.slice(0, 8)} · {c.reason}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Panel>
      </div>
      {dialog && <SettingDialog view={view} initial={dialog.value} remove={dialog.remove ?? false} onClose={() => setDialog(null)} />}
    </>
  );
}

function SettingDialog<K extends Kind>({ view, initial, remove, onClose }: { view: View<K>; initial: PricingValues[K] | null; remove: boolean; onClose: () => void }) {
  const [save, { isLoading }] = useSavePricingSettingMutation();
  const [value, setValue] = useState(initial);
  const [reason, setReason] = useState('');

  const submit = async () => {
    try {
      await save({ kind: view.kind, value, removed: remove, reason: reason.trim() }).unwrap();
      toast.success(remove ? 'Ended.' : 'Saved.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{remove ? 'End this?' : initial ? `Change: ${view.title.toLowerCase()}` : view.add}</DialogTitle>
          <DialogDescription>
            {remove ? 'It stops applying to new payments now. The history keeps it.' : 'Applies to payments made from now on. Saving what already exists for the same scope replaces it.'}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          {remove && initial ? (
            <p className="text-sm sm:col-span-2">
              {view.what(initial)} <span className="text-muted-foreground">{view.says(initial)}</span>
            </p>
          ) : (
            <view.Form value={initial} onChange={setValue} />
          )}
          <ReasonField id="s-reason" value={reason} onChange={setReason} />
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button variant={remove ? 'destructive' : 'default'} onClick={submit} disabled={!value || !reasonValid(reason) || isLoading}>
            {isLoading ? 'Saving…' : remove ? 'End it' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Field({ id, label, hint, wide, children }: { id: string; label: string; hint?: string; wide?: boolean; children: ReactNode }) {
  return (
    <div className={wide ? 'grid gap-1.5 sm:col-span-2' : 'grid gap-1.5'}>
      <Label htmlFor={id}>{label}</Label>
      {children}
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

function CostForm({ value, onChange }: { value: PartnerCost | null; onChange: (v: PartnerCost | null) => void }) {
  const major = (v: number | undefined) => (value && v ? toMajorUnits(v, value.currency) : '');
  const [f, setF] = useState({
    leg: value?.leg ?? 'COLLECTION',
    partner: value?.partner ?? '',
    currency: value?.currency ?? '',
    rate: value ? bpsToPercent(value.rateBps) : '',
    fixed: major(value?.fixedFee),
    message: major(value?.messageFee),
    shared: String(value?.paymentsPerMessage ?? 1),
  });
  const set = (k: keyof typeof f, v: string) => {
    const next = { ...f, [k]: v };
    setF(next);
    const rateBps = percentToBps(next.rate);
    const [fixedFee, messageFee] = [next.fixed, next.message].map((x) => (x.trim() === '' ? 0 : toMinorUnits(x, next.currency)));
    const paymentsPerMessage = /^\d+$/.test(next.shared) ? Number(next.shared) : 0;
    const ok = /^[A-Z0-9_-]{1,50}$/.test(next.partner) && next.currency && rateBps !== null && fixedFee !== null && messageFee !== null && fixedFee >= 0 && messageFee >= 0 && paymentsPerMessage > 0;
    onChange(ok ? { leg: next.leg as PartnerCost['leg'], partner: next.partner, currency: next.currency, rateBps, fixedFee, messageFee, paymentsPerMessage } : null);
  };
  const locked = value !== null;
  return (
    <>
      <Field id="c-leg" label="What for">
        <Select value={f.leg} onValueChange={(v) => set('leg', String(v))} items={LEGS} disabled={locked}>
          <SelectTrigger id="c-leg" className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {LEGS.map((l) => (
              <SelectItem key={l.value} value={l.value}>
                {l.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field id="c-partner" label="Partner" hint={f.leg === 'SETTLEMENT' ? 'PAPSS or BANK' : 'The provider’s code, e.g. MPESA_KE'}>
        <Input id="c-partner" value={f.partner} maxLength={50} disabled={locked} onChange={(e) => set('partner', e.target.value.toUpperCase())} />
      </Field>
      <Field id="c-currency" label="Charged in" hint={f.leg === 'SETTLEMENT' ? 'The payer’s currency' : undefined}>
        <CurrencySelect id="c-currency" value={f.currency} onChange={(v) => set('currency', v)} disabled={locked} />
      </Field>
      <Field id="c-rate" label="Rate (%)">
        <Input id="c-rate" inputMode="decimal" value={f.rate} onChange={(e) => set('rate', e.target.value)} placeholder="1.00" />
      </Field>
      <Field id="c-fixed" label="Per payment">
        <Input id="c-fixed" inputMode="decimal" value={f.fixed} disabled={!f.currency} onChange={(e) => set('fixed', e.target.value)} placeholder="0" />
      </Field>
      <Field id="c-message" label="Per message">
        <Input id="c-message" inputMode="decimal" value={f.message} disabled={!f.currency} onChange={(e) => set('message', e.target.value)} placeholder="0" />
      </Field>
      <Field id="c-shared" label="Payments that share a message" hint="Netting puts many payments in one bank message. Use a careful guess: fewer makes the cost higher." wide>
        <Input id="c-shared" inputMode="numeric" value={f.shared} onChange={(e) => set('shared', e.target.value)} />
      </Field>
    </>
  );
}

function ShareForm({ value, onChange }: { value: RevenueShare | null; onChange: (v: RevenueShare | null) => void }) {
  const [corridorId, setCorridorId] = useState(value?.corridorId ?? '');
  const [lines, setLines] = useState(value?.lines.map((l) => ({ party: l.party, percent: bpsToPercent(l.bps) })) ?? [{ party: '', percent: '' }]);
  const update = (corridor: string, next: typeof lines) => {
    setCorridorId(corridor);
    setLines(next);
    const parsed = next.map((l) => ({ party: l.party, bps: percentToBps(l.percent) ?? 0 }));
    const ok = parsed.length > 0 && parsed.every((l) => /^[A-Z0-9_-]{1,50}$/.test(l.party) && l.bps > 0) && new Set(parsed.map((l) => l.party)).size === parsed.length;
    onChange(ok && parsed.reduce((n, l) => n + l.bps, 0) <= MAX_BPS ? { corridorId: corridor || null, lines: parsed } : null);
  };
  const setLine = (i: number, change: Partial<(typeof lines)[number]>) => update(corridorId, lines.map((l, j) => (j === i ? { ...l, ...change } : l)));
  const left = MAX_BPS - lines.reduce((n, l) => n + (percentToBps(l.percent) ?? 0), 0);
  return (
    <>
      <Field id="r-corridor" label="Corridor" wide>
        {value ? <CorridorName id={value.corridorId} any="Every corridor without its own" /> : <CorridorSelect id="r-corridor" value={corridorId} onChange={(v) => update(v, lines)} anyLabel="Every corridor without its own" />}
      </Field>
      {lines.map((l, i) => (
        <div key={i} className="flex items-end gap-2 sm:col-span-2">
          <div className="grid flex-1 gap-1.5">
            <Label htmlFor={`r-party-${i}`}>Partner</Label>
            <Input id={`r-party-${i}`} value={l.party} maxLength={50} placeholder="LICENSEE" onChange={(e) => setLine(i, { party: e.target.value.toUpperCase() })} />
          </div>
          <div className="grid w-28 gap-1.5">
            <Label htmlFor={`r-part-${i}`}>Part (%)</Label>
            <Input id={`r-part-${i}`} inputMode="decimal" value={l.percent} placeholder="20" onChange={(e) => setLine(i, { percent: e.target.value })} />
          </div>
          <Button variant="ghost" disabled={lines.length === 1} onClick={() => update(corridorId, lines.filter((_, j) => j !== i))}>
            Remove
          </Button>
        </div>
      ))}
      <div className="flex items-center justify-between gap-2 sm:col-span-2">
        <Button variant="outline" size="sm" onClick={() => update(corridorId, [...lines, { party: '', percent: '' }])}>
          Add partner
        </Button>
        <p className={left < 0 ? 'text-sm text-destructive' : 'text-sm text-muted-foreground'}>{left < 0 ? 'More than the whole fee' : `The platform keeps ${bpsToPercent(left)}%`}</p>
      </div>
    </>
  );
}

function TaxForm({ value, onChange }: { value: FeeTax | null; onChange: (v: FeeTax | null) => void }) {
  const countries = useGetCountriesQuery();
  const [f, setF] = useState({ country: value?.country ?? '', name: value?.name ?? '', rate: value ? bpsToPercent(value.rateBps) : '' });
  const set = (k: keyof typeof f, v: string) => {
    const next = { ...f, [k]: v };
    setF(next);
    const rateBps = percentToBps(next.rate);
    onChange(next.country && next.name.trim() && rateBps !== null ? { country: next.country, name: next.name.trim(), rateBps } : null);
  };
  const items = (countries.data ?? []).map((c) => ({ value: c.iso2, label: c.name }));
  return (
    <>
      <Field id="t-country" label="Merchant’s country">
        <Select value={f.country} onValueChange={(v) => set('country', String(v))} items={items} disabled={value !== null}>
          <SelectTrigger id="t-country" className="w-full">
            <SelectValue placeholder="Country" />
          </SelectTrigger>
          <SelectContent>
            {items.map((c) => (
              <SelectItem key={c.value} value={c.value}>
                {c.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field id="t-name" label="Name">
        <Input id="t-name" value={f.name} maxLength={40} placeholder="VAT" disabled={value !== null} onChange={(e) => set('name', e.target.value)} />
      </Field>
      <Field id="t-rate" label="Rate (%)" hint="Check it with a tax adviser in the country." wide>
        <Input id="t-rate" inputMode="decimal" value={f.rate} placeholder="15" onChange={(e) => set('rate', e.target.value)} />
      </Field>
    </>
  );
}

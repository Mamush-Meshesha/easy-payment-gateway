import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { CurrencySelect } from '@/components/common/CurrencySelect';
import { DataTable, Money, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { isCountryCode, wholeNumber } from '@/lib/compliance';
import { toMajorUnits, toMinorUnits } from '@/lib/format';
import {
  useGetCompliancePolicyQuery,
  useSaveCountryRuleMutation,
  useSaveMonitoringRuleMutation,
  useSaveTierLimitMutation,
  type CountryRule,
  type MonitoringRule,
  type TierLimit,
} from '@/services/api/complianceApi';
import { ComplianceTabs, Field, FormDialog, SelectField } from './shared';

const DAY = 24 * 60;
const span = (minutes: number) => (minutes % DAY === 0 ? `${minutes / DAY} day${minutes === DAY ? '' : 's'}` : minutes % 60 === 0 ? `${minutes / 60} hour${minutes === 60 ? '' : 's'}` : `${minutes} minutes`);

/** Which numbers a kind of rule uses, and what it says with them. */
const RULES: Record<string, { uses: (keyof MonitoringRule)[]; says: (r: MonitoringRule) => string }> = {
  VELOCITY: { uses: ['count', 'windowMinutes'], says: (r) => `${r.count} payments within ${span(r.windowMinutes)}` },
  STRUCTURING: { uses: ['count', 'windowMinutes', 'withinPercent'], says: (r) => `${r.count} payments within ${span(r.windowMinutes)}, up to ${r.withinPercent}% below the limit for payer details` },
  UNUSUAL_CORRIDOR: { uses: ['count'], says: (r) => `After ${r.count} payments to the merchant` },
  RAPID_IN_OUT: { uses: ['windowMinutes'], says: (r) => `Within ${span(r.windowMinutes)}` },
  ROUND_AMOUNTS: { uses: ['count', 'windowMinutes', 'roundTo'], says: (r) => `${r.count} payments within ${span(r.windowMinutes)} in whole ${r.roundTo.toLocaleString()}s` },
};
const ALL: (keyof MonitoringRule)[] = ['count', 'windowMinutes', 'withinPercent', 'roundTo'];

type Dialog = { kind: 'rule'; value: MonitoringRule } | { kind: 'country'; value: CountryRule | null } | { kind: 'limit'; value: TierLimit | null };

export default function Rules() {
  const policy = useGetCompliancePolicyQuery();
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const p = policy.data;
  const table = { loading: policy.isLoading, error: policy.error, onRetry: policy.refetch, className: 'rounded-none border-0' };

  const edit = (open: () => void) => (
    <Button variant="outline" size="sm" onClick={open}>
      Edit
    </Button>
  );
  const rules: ColumnDef<MonitoringRule>[] = [
    {
      accessorKey: 'name',
      header: 'Rule',
      meta: { primary: true },
      cell: ({ row }) => (
        <span className="grid whitespace-normal">
          <span className="font-medium">{row.original.name}</span>
          <span className="text-xs text-muted-foreground">{RULES[row.original.kind]?.says(row.original)}</span>
        </span>
      ),
    },
    { accessorKey: 'score', header: 'Points', cell: ({ row }) => <span className="tabular-nums">{row.original.score}</span> },
    { id: 'state', header: 'Status', enableSorting: false, cell: ({ row }) => <StatusBadge status={row.original.enabled ? 'On' : 'Off'} tone={row.original.enabled ? 'success' : 'neutral'} /> },
    { id: 'actions', header: '', enableSorting: false, cell: ({ row }) => edit(() => setDialog({ kind: 'rule', value: row.original })) },
  ];
  const from = (amount: number, currency: string, zero: string) => (amount ? <Money amount={amount} currency={currency} /> : zero);
  const countries: ColumnDef<CountryRule>[] = [
    { accessorKey: 'country', header: 'Payers in', meta: { primary: true }, cell: ({ row }) => <span className="font-medium">{row.original.country}</span> },
    { accessorKey: 'travelFrom', header: 'Payer details from', cell: ({ row: { original: r } }) => from(r.travelFrom, r.currency, 'Always') },
    { accessorKey: 'largeFrom', header: 'Large from', cell: ({ row: { original: r } }) => from(r.largeFrom, r.currency, 'Not reported') },
    { accessorKey: 'secondFrom', header: 'Two people from', cell: ({ row: { original: r } }) => from(r.secondFrom, r.currency, 'Always') },
    { accessorKey: 'retentionDays', header: 'Data kept', meta: { hideOnMobile: true }, cell: ({ row }) => `${row.original.retentionDays.toLocaleString()} days` },
    { id: 'actions', header: '', enableSorting: false, cell: ({ row }) => edit(() => setDialog({ kind: 'country', value: row.original })) },
  ];
  const limits: ColumnDef<TierLimit>[] = [
    { id: 'who', header: 'Merchants in', accessorFn: (t) => t.country + t.tier + t.currency, meta: { primary: true }, cell: ({ row }) => <span className="font-medium">{`${row.original.country}, level ${row.original.tier}`}</span> },
    { accessorKey: 'perPayment', header: 'Per payment', cell: ({ row: { original: t } }) => <Money amount={t.perPayment} currency={t.currency} /> },
    { accessorKey: 'perMonth', header: 'Per month', cell: ({ row: { original: t } }) => <Money amount={t.perMonth} currency={t.currency} /> },
    { id: 'actions', header: '', enableSorting: false, cell: ({ row }) => edit(() => setDialog({ kind: 'limit', value: row.original })) },
  ];

  return (
    <>
      <PageHeader title="Rules and limits" description="What the law and your partners ask for, per country. Changes work from the next payment and are kept with who made them." />
      <ComplianceTabs current="rules" />
      <div className="grid gap-6">
        <Panel
          title="Limits of merchants"
          description="What a merchant may take in its own currency, by country and level of verification. Live payments of merchants without a limit are refused."
          actions={<Button onClick={() => setDialog({ kind: 'limit', value: null })}>Add a limit</Button>}
          flush
        >
          <DataTable {...table} columns={limits} data={p?.tiers} getRowId={(t) => `${t.country}${t.tier}${t.currency}`} empty={{ title: 'No limits yet', description: 'Live payments are refused until each country, level and currency you serve has one.' }} />
        </Panel>
        <Panel
          title="Countries of payers"
          description="When payers must say who they are, what is reported, and how long personal data is kept. Live payments from a country without a rule always need payer details and two people to release."
          actions={
            <Button variant="outline" onClick={() => setDialog({ kind: 'country', value: null })}>
              Add a country
            </Button>
          }
          flush
        >
          <DataTable {...table} columns={countries} data={p?.countries} getRowId={(r) => r.country} empty={{ title: 'No countries yet', description: 'Enter the amounts from the law of each country you collect in.' }} />
        </Panel>
        <Panel
          title="Unusual payments"
          description={p ? `The points of all rules a payment meets are added up. From ${p.alertScore} a case opens, from ${p.holdScore} the payment also waits.` : undefined}
          flush
        >
          <DataTable {...table} columns={rules} data={p?.rules} getRowId={(r) => r.kind} />
        </Panel>
      </div>
      {dialog?.kind === 'rule' && <RuleDialog rule={dialog.value} onClose={() => setDialog(null)} />}
      {dialog?.kind === 'country' && <CountryDialog rule={dialog.value} onClose={() => setDialog(null)} />}
      {dialog?.kind === 'limit' && <LimitDialog limit={dialog.value} onClose={() => setDialog(null)} />}
    </>
  );
}

const LABELS: Partial<Record<keyof MonitoringRule, string>> = { count: 'Number of payments', windowMinutes: 'Within (minutes)', withinPercent: 'Below the limit by up to (%)', roundTo: 'Whole amounts of' };

function RuleDialog({ rule, onClose }: { rule: MonitoringRule; onClose: () => void }) {
  const [save, { isLoading }] = useSaveMonitoringRuleMutation();
  const uses = RULES[rule.kind]?.uses ?? ALL;
  const [enabled, setEnabled] = useState(rule.enabled);
  const [f, setF] = useState<Record<string, string>>(() => Object.fromEntries([...uses, 'score'].map((k) => [k, String(rule[k as keyof MonitoringRule])])));
  const numbers = Object.fromEntries(Object.entries(f).map(([k, v]) => [k, wholeNumber(v)]));
  return (
    <FormDialog
      title={rule.name}
      description="More points make it weigh more. Rules see a payment's number, amount and countries, never its purpose."
      busy={isLoading}
      ready={Object.values(numbers).every((n) => n !== null)}
      save={() => save({ ...rule, ...(numbers as Record<string, number>), enabled }).unwrap()}
      saved="Rule saved."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        {uses.map((k) => (
          <Field key={k} id={`cr-${k}`} label={LABELS[k] ?? k} inputMode="numeric" value={f[k]} onChange={(e) => setF((x) => ({ ...x, [k]: e.target.value }))} />
        ))}
        <Field id="cr-score" label="Points (1 to 100)" inputMode="numeric" value={f.score} onChange={(e) => setF((x) => ({ ...x, score: e.target.value }))} />
        <label className="flex items-center gap-2 self-end pb-2 text-sm">
          <Switch checked={enabled} onCheckedChange={setEnabled} /> On
        </label>
      </div>
    </FormDialog>
  );
}

const amountText = (amount: number | undefined, currency: string) => (amount ? toMajorUnits(amount, currency) : '');
/** Empty = 0; null when it is not an amount. */
const amountOf = (text: string, currency: string) => (text.trim() === '' ? 0 : toMinorUnits(text, currency));

function CountryDialog({ rule, onClose }: { rule: CountryRule | null; onClose: () => void }) {
  const [save, { isLoading }] = useSaveCountryRuleMutation();
  const [f, setF] = useState({
    country: rule?.country ?? '',
    currency: rule?.currency ?? '',
    travel: amountText(rule?.travelFrom, rule?.currency ?? ''),
    large: amountText(rule?.largeFrom, rule?.currency ?? ''),
    second: amountText(rule?.secondFrom, rule?.currency ?? ''),
    days: String(rule?.retentionDays ?? 1825),
  });
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));
  const [travelFrom, largeFrom, secondFrom] = [f.travel, f.large, f.second].map((v) => amountOf(v, f.currency));
  const days = wholeNumber(f.days);
  return (
    <FormDialog
      title={rule ? `Payers in ${rule.country}` : 'Add a country'}
      description="Take the amounts from the law of the country, or from your licensee there."
      busy={isLoading}
      ready={isCountryCode(f.country) && !!f.currency && [travelFrom, largeFrom, secondFrom].every((v) => v !== null) && !!days}
      save={() => save({ country: f.country, currency: f.currency, travelFrom: travelFrom!, largeFrom: largeFrom!, secondFrom: secondFrom!, retentionDays: days! }).unwrap()}
      saved="Country saved."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="cc-country" label="Country" value={f.country} maxLength={2} disabled={rule !== null} onChange={(e) => set('country', e.target.value.toUpperCase())} placeholder="KE" />
        <div className="grid content-start gap-1.5">
          <Label htmlFor="cc-currency">Currency of the amounts</Label>
          <CurrencySelect id="cc-currency" value={f.currency} onChange={(v) => set('currency', v)} />
        </div>
        <Field id="cc-travel" label="Payer details needed from" inputMode="decimal" value={f.travel} onChange={(e) => set('travel', e.target.value)} hint="Empty: always." />
        <Field id="cc-large" label="Reported as large from" inputMode="decimal" value={f.large} onChange={(e) => set('large', e.target.value)} hint="Empty: not reported." />
        <Field id="cc-second" label="Two people release from" inputMode="decimal" value={f.second} onChange={(e) => set('second', e.target.value)} hint="Empty: always." />
        <Field id="cc-days" label="Personal data is kept (days)" inputMode="numeric" value={f.days} onChange={(e) => set('days', e.target.value)} hint="Deleted after this, at least a year." />
      </div>
    </FormDialog>
  );
}

const TIERS = [1, 2, 3].map((t) => ({ value: String(t), label: `Level ${t}` }));

function LimitDialog({ limit, onClose }: { limit: TierLimit | null; onClose: () => void }) {
  const [save, { isLoading }] = useSaveTierLimitMutation();
  const [f, setF] = useState({ country: limit?.country ?? '', tier: String(limit?.tier ?? 1), currency: limit?.currency ?? '', payment: amountText(limit?.perPayment, limit?.currency ?? ''), month: amountText(limit?.perMonth, limit?.currency ?? '') });
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));
  const [perPayment, perMonth] = [toMinorUnits(f.payment, f.currency), toMinorUnits(f.month, f.currency)];
  return (
    <FormDialog
      title={limit ? `${limit.country}, level ${limit.tier}` : 'Add a limit'}
      description="For payments credited to merchants in this country and currency. A higher level of verification usually allows more."
      busy={isLoading}
      ready={isCountryCode(f.country) && !!f.currency && !!perPayment && !!perMonth && perMonth >= perPayment}
      save={() => save({ country: f.country, tier: Number(f.tier), currency: f.currency, perPayment: perPayment!, perMonth: perMonth! }).unwrap()}
      saved="Limit saved."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="ct-country" label="Country of the merchant" value={f.country} maxLength={2} disabled={limit !== null} onChange={(e) => set('country', e.target.value.toUpperCase())} placeholder="ET" />
        <SelectField id="ct-tier" label="Level of verification" value={f.tier} disabled={limit !== null} onChange={(v) => set('tier', v)} items={TIERS} />
        <div className="grid content-start gap-1.5">
          <Label htmlFor="ct-currency">Currency</Label>
          <CurrencySelect id="ct-currency" value={f.currency} onChange={(v) => set('currency', v)} disabled={limit !== null} />
        </div>
        <Field id="ct-payment" label="Per payment" inputMode="decimal" value={f.payment} onChange={(e) => set('payment', e.target.value)} />
        <Field id="ct-month" label="Per month" inputMode="decimal" value={f.month} onChange={(e) => set('month', e.target.value)} hint="At least the amount per payment." />
      </div>
    </FormDialog>
  );
}

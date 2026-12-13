import type { ColumnDef } from '@tanstack/react-table';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { CurrencySelect } from '@/components/common/CurrencySelect';
import { DataTable, DateTime, Money, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { toMajorUnits, toMinorUnits } from '@/lib/format';
import type { Tone } from '@/lib/status';
import {
  useGetLiquidityPoolsQuery,
  useGetProvidersQuery,
  useGetSettlementInstructionsQuery,
  useRecordPoolBalanceMutation,
  useResolveInstructionMutation,
  useSaveLiquidityPoolMutation,
  useGetSettlementAccountsQuery,
  useSaveSettlementAccountMutation,
  type SettlementAccount,
  type LiquidityPool,
  type LiquidityWaiting,
  type SettlementInstruction,
} from '@/services/api/adminApi';

const POOL_STATE: Record<LiquidityPool['state'], { label: string; tone: Tone }> = {
  OK: { label: 'Enough', tone: 'success' },
  LOW: { label: 'Below minimum', tone: 'danger' },
  HIGH: { label: 'Above maximum', tone: 'warning' },
  STALE: { label: 'No recent balance: pays nothing', tone: 'danger' },
  OFF: { label: 'Off', tone: 'neutral' },
};

const ROUTE: Record<SettlementInstruction['route'], string> = { PAPSS: 'PAPSS', BANK: 'Correspondent bank', HOLD: 'No bank set up' };
const INSTRUCTION_TONE: Record<SettlementInstruction['status'], Tone> = { OPEN: 'warning', SENT: 'info', CONFIRMED: 'success', REJECTED: 'danger' };

/** What the bank's ISO 20022 codes mean to treasury. */
const BANK_STATUS: Record<string, string> = {
  ACTC: 'checked by the bank',
  ACCP: 'accepted by the bank',
  ACWC: 'accepted with a change',
  ACSP: 'being settled',
  ACSC: 'settled, cost not reported yet',
  PDNG: 'pending at the bank',
  RJCT: 'refused by a bank',
};

/** Money in each country to pay merchants out of, and the movements between countries that keep it there. */
export default function Liquidity() {
  const { environment, isTest } = useSession();
  const pools = useGetLiquidityPoolsQuery(environment);
  const instructions = useGetSettlementInstructionsQuery(environment);
  const [editing, setEditing] = useState<LiquidityPool | 'new' | null>(null);
  const [balanceOf, setBalanceOf] = useState<LiquidityPool | null>(null);
  const [resolving, setResolving] = useState<SettlementInstruction | null>(null);
  const accounts = useGetSettlementAccountsQuery(environment);
  const [accountEdit, setAccountEdit] = useState<SettlementAccount | 'new' | null>(null);

  const poolColumns = useMemo<ColumnDef<LiquidityPool>[]>(
    () => [
      {
        id: 'place',
        header: 'Pool',
        meta: { primary: true },
        accessorFn: (p) => `${p.country}${p.currency}${p.partner}`,
        cell: ({ row }) => (
          <span className="grid">
            <span className="font-medium">
              {row.original.country} · {row.original.currency}
            </span>
            <span className="font-mono text-xs text-muted-foreground">{row.original.partner}</span>
          </span>
        ),
      },
      {
        accessorKey: 'available',
        header: 'Available',
        cell: ({ row }) => {
          const p = row.original;
          return (
            <span className="grid">
              <Money amount={p.available} currency={p.currency} />
              {p.committed > 0 && (
                <span className="text-xs text-muted-foreground">
                  <Money amount={p.committed} currency={p.currency} /> promised to payments
                </span>
              )}
            </span>
          );
        },
      },
      {
        id: 'thresholds',
        header: 'Minimum · target',
        enableSorting: false,
        meta: { hideOnMobile: true },
        cell: ({ row }) => (
          <span className="text-sm">
            <Money amount={row.original.minBalance} currency={row.original.currency} /> · <Money amount={row.original.targetBalance} currency={row.original.currency} />
          </span>
        ),
      },
      {
        accessorKey: 'state',
        header: 'Status',
        cell: ({ row }) => {
          const p = row.original;
          return (
            <span className="grid justify-items-start gap-1">
              <StatusBadge status={POOL_STATE[p.state].label} tone={POOL_STATE[p.state].tone} />
              {p.state === 'LOW' && (
                <span className="text-xs text-muted-foreground">
                  Add <Money amount={p.targetBalance - p.available} currency={p.currency} /> to reach the target
                </span>
              )}
              <span className="text-xs text-muted-foreground">
                {p.balanceAt ? <DateTime value={p.balanceAt} /> : 'No balance yet'}
                {p.reportsBalance ? ', from the partner' : ', entered by hand'}
              </span>
            </span>
          );
        },
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <span className="flex flex-wrap gap-2">
            {!row.original.reportsBalance && (
              <Button variant="outline" size="sm" onClick={() => setBalanceOf(row.original)}>
                Enter balance
              </Button>
            )}
            <Button variant="outline" size="sm" onClick={() => setEditing(row.original)}>
              Edit
            </Button>
          </span>
        ),
      },
    ],
    [],
  );

  const instructionColumns = useMemo<ColumnDef<SettlementInstruction>[]>(
    () => [
      {
        id: 'move',
        header: 'Move',
        meta: { primary: true },
        accessorFn: (i) => i.from.amount,
        enableSorting: false,
        cell: ({ row }) => {
          const { from, to } = row.original;
          return (
            <span className="grid text-sm">
              <span>
                <Money amount={from.amount} currency={from.currency} /> out of {from.country}
              </span>
              <span>
                <Money amount={to.amount} currency={to.currency} /> into {to.country}
              </span>
            </span>
          );
        },
      },
      { accessorKey: 'payments', header: 'Payments', meta: { hideOnMobile: true } },
      { accessorKey: 'route', header: 'Through', enableSorting: false, cell: ({ row }) => ROUTE[row.original.route] },
      {
        accessorKey: 'status',
        header: 'Status',
        cell: ({ row }) => (
          <span className="grid justify-items-start gap-1">
            <StatusBadge status={row.original.status} tone={INSTRUCTION_TONE[row.original.status]} />
            {row.original.reference && <span className="text-xs text-muted-foreground">{row.original.reference}</span>}
            {row.original.sendProblem && row.original.status === 'OPEN' && (
              <span className="max-w-64 text-xs whitespace-normal text-destructive">Cannot be sent: {row.original.sendProblem}</span>
            )}
            {row.original.settleAt && row.original.status === 'OPEN' && (
              <span className="max-w-64 text-xs whitespace-normal text-muted-foreground">
                The bank is closed. Goes out <DateTime value={row.original.settleAt} />
              </span>
            )}
            {(row.original.bankStatus || row.original.bankReason) && row.original.status !== 'CONFIRMED' && (
              <span className="max-w-64 text-xs whitespace-normal text-muted-foreground">
                {row.original.bankStatus ? (BANK_STATUS[row.original.bankStatus] ?? row.original.bankStatus) : 'refused by the first bank'}
                {row.original.bankReason && `: ${row.original.bankReason}`}
              </span>
            )}
          </span>
        ),
      },
      { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} className="text-sm" /> },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) =>
          (row.original.status === 'OPEN' || row.original.status === 'SENT') && (
            <Button variant="outline" size="sm" onClick={() => setResolving(row.original)}>
              Record outcome
            </Button>
          ),
      },
    ],
    [],
  );

  const accountColumns = useMemo<ColumnDef<SettlementAccount>[]>(
    () => [
      {
        id: 'place',
        header: 'Account in',
        meta: { primary: true },
        accessorFn: (x) => x.country + x.currency,
        cell: ({ row }) => (
          <span className="font-medium">
            {row.original.country} · {row.original.currency}
          </span>
        ),
      },
      { accessorKey: 'name', header: 'Holder', meta: { hideOnMobile: true } },
      {
        id: 'number',
        header: 'Bank and account',
        enableSorting: false,
        cell: ({ row }) => (
          <span className="grid font-mono text-xs">
            <span>{row.original.bic}</span>
            <span>{row.original.account}</span>
          </span>
        ),
      },
      {
        id: 'hours',
        header: 'Open',
        enableSorting: false,
        cell: ({ row }) => <span className="text-sm">{row.original.cutOff ? `${row.original.opensAt} to ${row.original.cutOff}` : 'Always'}</span>,
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <Button variant="outline" size="sm" onClick={() => setAccountEdit(row.original)}>
            Edit
          </Button>
        ),
      },
    ],
    [],
  );

  return (
    <>
      <PageHeader
        title="Liquidity"
        description={`${isTest ? 'Test' : 'Live'} money. A cross-border payment is paid out once a pool in the merchant's country has the money for it.`}
      />

      {!!pools.data?.waiting.length && <WaitingNotice waiting={pools.data.waiting} />}

      <Panel
        title="Pools"
        description={
          isTest
            ? 'What each partner holds for you. Test payments to a country without a pool are paid out as if the money were there.'
            : 'What each partner holds for you. Payments to a country without a pool wait.'
        }
        actions={<Button onClick={() => setEditing('new')}>Add a pool</Button>}
        flush
      >
        <DataTable
          columns={poolColumns}
          data={pools.data?.pools}
          loading={pools.isLoading}
          error={pools.error}
          onRetry={pools.refetch}
          getRowId={(p) => p.id}
          empty={{ title: 'No pools yet', description: 'Add the payout partner of each country you pay merchants in.' }}
          className="rounded-none border-0"
        />
      </Panel>

      <Panel
        title="Settlement instructions"
        description="Payments in both directions between two countries are set off against each other. What is left has to be moved by a bank, once per cycle."
        className="mt-6"
        flush
      >
        <DataTable
          columns={instructionColumns}
          data={instructions.data}
          loading={instructions.isLoading}
          error={instructions.error}
          onRetry={instructions.refetch}
          getRowId={(i) => i.id}
          empty={{ title: 'Nothing to move', description: 'An instruction appears after a netting cycle with money left over.' }}
          className="rounded-none border-0"
        />
      </Panel>

      <Panel
        title="Bank accounts"
        description={
          isTest
            ? 'Your own accounts that instructions move money between. Test instructions go to a simulated bank and need none.'
            : 'Your own accounts that instructions move money between. Without one on each side an instruction waits for you.'
        }
        actions={
          <Button variant="outline" onClick={() => setAccountEdit('new')}>
            Add an account
          </Button>
        }
        className="mt-6"
        flush
      >
        <DataTable
          columns={accountColumns}
          data={accounts.data}
          loading={accounts.isLoading}
          error={accounts.error}
          onRetry={accounts.refetch}
          getRowId={(x) => x.country + x.currency}
          empty={{ title: 'No accounts yet', description: 'Add one for each country and currency you collect or pay out in.' }}
          className="rounded-none border-0"
        />
      </Panel>

      {accountEdit && <AccountDialog account={accountEdit === 'new' ? null : accountEdit} environment={environment} onClose={() => setAccountEdit(null)} />}
      {editing && <PoolDialog pool={editing === 'new' ? null : editing} environment={environment} onClose={() => setEditing(null)} />}
      {balanceOf && <BalanceDialog pool={balanceOf} onClose={() => setBalanceOf(null)} />}
      {resolving && <OutcomeDialog instruction={resolving} onClose={() => setResolving(null)} />}
    </>
  );
}

function WaitingNotice({ waiting }: { waiting: LiquidityWaiting[] }) {
  return (
    <div role="status" className="mb-6 rounded-lg border border-warning/40 bg-warning/10 p-4 text-sm">
      <p className="font-medium">Merchants are waiting for money</p>
      <ul className="mt-1 grid gap-0.5">
        {waiting.map((w) => (
          <li key={w.country + w.currency}>
            <Money amount={w.amount} currency={w.currency} /> in {w.country} for {w.payments} {w.payments === 1 ? 'payment' : 'payments'}, the oldest since <DateTime value={w.oldest} />
          </li>
        ))}
      </ul>
    </div>
  );
}

const parse = (v: string, currency: string) => (v.trim() === '' ? 0 : currency ? toMinorUnits(v, currency) : null);

function PoolDialog({ pool, environment, onClose }: { pool: LiquidityPool | null; environment: 'TEST' | 'LIVE'; onClose: () => void }) {
  const providers = useGetProvidersQuery();
  const [save, { isLoading }] = useSaveLiquidityPoolMutation();
  const major = (v: number | null | undefined) => (v && pool ? toMajorUnits(v, pool.currency) : '');
  const [f, setF] = useState({
    country: pool?.country ?? '',
    currency: pool?.currency ?? '',
    partner: pool?.partner ?? '',
    min: major(pool?.minBalance),
    target: major(pool?.targetBalance),
    max: major(pool?.maxBalance),
    enabled: pool?.enabled ?? true,
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));
  const [min, target, max] = [f.min, f.target, f.max].map((v) => parse(v, f.currency));
  const problem =
    !/^[A-Z]{2}$/.test(f.country) || !f.currency || !f.partner
      ? 'Country, currency and partner are required'
      : [min, target, max].some((v) => v === null || v < 0)
        ? `Amounts are in ${f.currency}, e.g. 50000`
        : target! < min! || (max! > 0 && max! < target!)
          ? 'Minimum, target and maximum must go up'
          : null;
  const partners = (providers.data ?? []).map((p) => ({ value: p.code, label: `${p.name} (${p.code})` }));

  const submit = async () => {
    if (problem) return;
    try {
      await save({ environment, country: f.country, currency: f.currency, partner: f.partner, minBalance: min!, targetBalance: target!, maxBalance: max!, enabled: f.enabled }).unwrap();
      toast.success(`Pool ${f.country} ${f.currency} saved.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };
  const amount = (id: string, label: string, key: 'min' | 'target' | 'max', placeholder: string) => (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} inputMode="decimal" value={f[key]} onChange={(e) => set(key, e.target.value)} placeholder={placeholder} />
    </div>
  );

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{pool ? `${pool.country} ${pool.currency} at ${pool.partner}` : 'Add a pool'}</DialogTitle>
          <DialogDescription>You are warned when less than the minimum is available. The target is what to fill it up to.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          {!pool && (
            <>
              <div className="grid gap-1.5">
                <Label htmlFor="lp-country">Country</Label>
                <Input id="lp-country" value={f.country} maxLength={2} onChange={(e) => set('country', e.target.value.toUpperCase())} placeholder="KE" />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="lp-currency">Currency</Label>
                <CurrencySelect id="lp-currency" value={f.currency} onChange={(v) => set('currency', v)} />
              </div>
              <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="lp-partner">Who holds the money</Label>
                <Select value={f.partner} onValueChange={(v) => set('partner', String(v))} items={partners}>
                  <SelectTrigger id="lp-partner" className="w-full">
                    <SelectValue placeholder="Payout partner" />
                  </SelectTrigger>
                  <SelectContent>
                    {partners.map((p) => (
                      <SelectItem key={p.value} value={p.value}>
                        {p.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </>
          )}
          {amount('lp-min', 'Minimum', 'min', 'None')}
          {amount('lp-target', 'Target', 'target', 'None')}
          {amount('lp-max', 'Maximum', 'max', 'No maximum')}
          <label className="flex items-center gap-2 self-end pb-2 text-sm">
            <Switch checked={f.enabled} onCheckedChange={(v) => set('enabled', v)} /> Pays merchants out
          </label>
        </div>
        {problem && <p className="text-sm text-muted-foreground">{problem}.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={problem !== null || isLoading}>
            {isLoading ? 'Saving…' : 'Save pool'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function AccountDialog({ account, environment, onClose }: { account: SettlementAccount | null; environment: 'TEST' | 'LIVE'; onClose: () => void }) {
  const [save, { isLoading }] = useSaveSettlementAccountMutation();
  const [f, setF] = useState({ country: account?.country ?? '', currency: account?.currency ?? '', name: account?.name ?? '', bic: account?.bic ?? '', account: account?.account ?? '', opensAt: account?.opensAt ?? '', cutOff: account?.cutOff ?? '' });
  const hours = f.opensAt && f.cutOff ? f.opensAt < f.cutOff : environment === 'TEST' && !f.opensAt && !f.cutOff;
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));
  const ready = /^[A-Z]{2}$/.test(f.country) && !!f.currency && !!f.name.trim() && /^[A-Z0-9]{8}([A-Z0-9]{3})?$/.test(f.bic) && !!f.account.trim() && hours;
  const submit = async () => {
    try {
      await save({ environment, country: f.country, currency: f.currency, name: f.name.trim(), bic: f.bic, account: f.account.trim(), opensAt: f.opensAt, cutOff: f.cutOff }).unwrap();
      toast.success(`Account in ${f.country} saved.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{account ? `Account in ${account.country} (${account.currency})` : 'Add a bank account'}</DialogTitle>
          <DialogDescription>Money is sent to and taken from this account. Check it against a letter from the bank: a wrong number sends money to somebody else.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="la-country">Country</Label>
            <Input id="la-country" value={f.country} maxLength={2} disabled={account !== null} onChange={(e) => set('country', e.target.value.toUpperCase())} placeholder="KE" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="la-currency">Currency</Label>
            <CurrencySelect id="la-currency" value={f.currency} onChange={(v) => set('currency', v)} disabled={account !== null} />
          </div>
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="la-name">Account holder</Label>
            <Input id="la-name" value={f.name} maxLength={140} onChange={(e) => set('name', e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="la-bic">BIC of the bank</Label>
            <Input id="la-bic" value={f.bic} maxLength={11} onChange={(e) => set('bic', e.target.value.toUpperCase())} placeholder="8 or 11 characters" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="la-account">IBAN or account number</Label>
            <Input id="la-account" value={f.account} maxLength={34} onChange={(e) => set('account', e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="la-opens">Bank opens</Label>
            <Input id="la-opens" type="time" value={f.opensAt} onChange={(e) => set('opensAt', e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="la-cutoff">Cut-off</Label>
            <Input id="la-cutoff" type="time" value={f.cutOff} onChange={(e) => set('cutOff', e.target.value)} />
          </div>
          <p className="text-xs text-muted-foreground sm:col-span-2">
            In the country's own time. An instruction after the cut-off waits for the next working day.
            {environment === 'TEST' && ' Leave both empty and the simulated bank never closes.'}
          </p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Saving…' : 'Save account'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function BalanceDialog({ pool, onClose }: { pool: LiquidityPool; onClose: () => void }) {
  const [record, { isLoading }] = useRecordPoolBalanceMutation();
  const [balance, setBalance] = useState('');
  const minor = toMinorUnits(balance, pool.currency);
  const ready = minor !== null && minor >= 0;
  const submit = async () => {
    if (!ready) return;
    try {
      await record({ id: pool.id, balance: minor }).unwrap();
      toast.success('Balance saved.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Balance at {pool.partner}</DialogTitle>
          <DialogDescription>What the partner holds for you right now, from its portal. Payments are paid out against it, so enter it only as you see it.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-1.5">
          <Label htmlFor="lb-balance">Balance ({pool.currency})</Label>
          <Input id="lb-balance" inputMode="decimal" value={balance} onChange={(e) => setBalance(e.target.value)} />
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Saving…' : 'Save balance'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function OutcomeDialog({ instruction: i, onClose }: { instruction: SettlementInstruction; onClose: () => void }) {
  const [resolve, { isLoading }] = useResolveInstructionMutation();
  const [sold, setSold] = useState(toMajorUnits(i.from.amount, i.from.currency));
  const [bought, setBought] = useState(toMajorUnits(i.to.amount, i.to.currency));
  const [reference, setReference] = useState('');
  const [soldMinor, boughtMinor] = [toMinorUnits(sold, i.from.currency), toMinorUnits(bought, i.to.currency)];
  const executed = reference.trim() !== '' && !!soldMinor && soldMinor > 0 && !!boughtMinor && boughtMinor > 0;

  const submit = async (outcome: 'CONFIRMED' | 'REJECTED') => {
    try {
      await resolve({ id: i.id, outcome, reference: reference.trim(), ...(outcome === 'CONFIRMED' ? { soldAmount: soldMinor!, boughtAmount: boughtMinor! } : {}) }).unwrap();
      toast.success(outcome === 'CONFIRMED' ? 'Confirmed and booked.' : 'Rejected. Its payments go into the next cycle.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>What did the bank do?</DialogTitle>
          <DialogDescription>
            Enter what was really executed. Confirming books the exchange in the ledger and cannot be undone.{' '}
            {i.status === 'SENT' ? 'The bank has this instruction, so only the bank can refuse it.' : 'Rejecting puts the payments into the next cycle.'}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="li-sold">
              Out of {i.from.country} ({i.from.currency})
            </Label>
            <Input id="li-sold" inputMode="decimal" value={sold} onChange={(e) => setSold(e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="li-bought">
              Into {i.to.country} ({i.to.currency})
            </Label>
            <Input id="li-bought" inputMode="decimal" value={bought} onChange={(e) => setBought(e.target.value)} />
          </div>
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="li-ref">{i.status === 'SENT' ? 'The bank’s reference' : 'The bank’s reference, or why it was rejected'}</Label>
            <Input id="li-ref" value={reference} maxLength={200} onChange={(e) => setReference(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => submit('REJECTED')} disabled={!reference.trim() || isLoading || i.status === 'SENT'}>
            Rejected
          </Button>
          <Button onClick={() => submit('CONFIRMED')} disabled={!executed || isLoading}>
            {isLoading ? 'Saving…' : 'Confirm'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

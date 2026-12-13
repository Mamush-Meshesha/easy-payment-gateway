import type { ColumnDef } from '@tanstack/react-table';
import { useMemo, useRef, useState } from 'react';
import toast from 'react-hot-toast';
import { CurrencySelect } from '@/components/common/CurrencySelect';
import { DataTable, Money, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useSession } from '@/hooks/useSession';
import { saidDone } from '@/lib/approvals';
import { describeError } from '@/lib/errors';
import { toMajorUnits, toMinorUnits } from '@/lib/format';
import type { Tone } from '@/lib/status';
import { useGetFxPositionsQuery, useRecordFxTradeMutation, useSetPositionLimitMutation, type FxPosition } from '@/services/api/adminApi';

const STATE: Record<FxPosition['state'], { label: string; tone: Tone }> = {
  OK: { label: 'Within limit', tone: 'success' },
  NEAR: { label: 'Near its limit', tone: 'warning' },
  OVER: { label: 'Paused', tone: 'danger' },
  NO_LIMIT: { label: 'No limit', tone: 'neutral' },
};

/** How exposed the platform is in each currency, how far it may go, and the bank trades that bring it back. */
export function CurrencyPositions() {
  const { environment, isTest } = useSession();
  const positions = useGetFxPositionsQuery(environment);
  const [limitFor, setLimitFor] = useState<FxPosition | 'new' | null>(null);
  const [trading, setTrading] = useState(false);

  const columns = useMemo<ColumnDef<FxPosition>[]>(
    () => [
      { accessorKey: 'currency', header: 'Currency', meta: { primary: true }, cell: ({ row }) => <span className="font-medium">{row.original.currency}</span> },
      {
        accessorKey: 'position',
        header: 'Open position',
        cell: ({ row }) => {
          const { position, currency } = row.original;
          if (position === 0) return <span className="text-muted-foreground">None</span>;
          return (
            <span className="grid">
              <Money amount={Math.abs(position)} currency={currency} />
              <span className="text-xs text-muted-foreground">{position > 0 ? 'collected, to be sold' : 'paid for, to be bought'}</span>
            </span>
          );
        },
      },
      {
        accessorKey: 'limit',
        header: 'Limit',
        cell: ({ row }) => (row.original.limit ? <Money amount={row.original.limit} currency={row.original.currency} /> : <span className="text-muted-foreground">None</span>),
      },
      {
        accessorKey: 'state',
        header: 'Status',
        enableSorting: false,
        cell: ({ row }) => {
          const refused = row.original.state === 'NO_LIMIT' && !isTest;
          return <StatusBadge status={refused ? 'No limit: refused' : STATE[row.original.state].label} tone={refused ? 'danger' : STATE[row.original.state].tone} />;
        },
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <Button variant="outline" size="sm" onClick={() => setLimitFor(row.original)}>
            Set limit
          </Button>
        ),
      },
    ],
    [isTest],
  );

  return (
    <>
      <Panel
        title="Currency positions"
        description={`${isTest ? 'Test' : 'Live'} money. Payments leave the platform with one currency too much and another too little. At the limit, conversions that add to it are paused; those that bring it back go on.${isTest ? '' : ' A currency without a limit is refused.'}`}
        actions={
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" onClick={() => setLimitFor('new')}>
              Add a limit
            </Button>
            <Button variant="outline" onClick={() => setTrading(true)}>
              Record a bank trade
            </Button>
          </div>
        }
        className="mt-6"
        flush
      >
        <DataTable
          columns={columns}
          data={positions.data}
          loading={positions.isLoading}
          error={positions.error}
          onRetry={positions.refetch}
          getRowId={(p) => p.currency}
          empty={{ title: 'No open positions', description: 'They appear with the first cross-border payment.' }}
          className="rounded-none border-0"
        />
      </Panel>
      {limitFor && <LimitDialog current={limitFor === 'new' ? null : limitFor} environment={environment} onClose={() => setLimitFor(null)} />}
      {trading && <TradeDialog environment={environment} positions={positions.data ?? []} onClose={() => setTrading(false)} />}
    </>
  );
}

function LimitDialog({ current, environment, onClose }: { current: FxPosition | null; environment: string; onClose: () => void }) {
  const [save, { isLoading }] = useSetPositionLimitMutation();
  const [currency, setCurrency] = useState(current?.currency ?? '');
  const [limit, setLimit] = useState(current?.limit ? toMajorUnits(current.limit, current.currency) : '');
  const minor = currency ? toMinorUnits(limit, currency) : null;
  const ready = minor !== null && minor > 0;

  const submit = async () => {
    if (!ready) return;
    try {
      saidDone(await save({ environment, currency, limit: minor }).unwrap(), `Limit for ${currency} saved.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{current ? `Limit for ${current.currency}` : 'Add a position limit'}</DialogTitle>
          <DialogDescription>The most the platform may hold too much, or be short, in this currency. {environment === 'TEST' ? 'It applies to new quotes at once.' : 'A second administrator has to approve it.'}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="p-currency">Currency</Label>
            <CurrencySelect id="p-currency" value={currency} onChange={setCurrency} disabled={current !== null} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="p-limit">Limit{currency && ` (${currency})`}</Label>
            <Input id="p-limit" inputMode="decimal" value={limit} onChange={(e) => setLimit(e.target.value)} placeholder="e.g. 500000" />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Saving…' : 'Save limit'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function TradeDialog({ environment, positions, onClose }: { environment: 'TEST' | 'LIVE'; positions: FxPosition[]; onClose: () => void }) {
  const [record, { isLoading }] = useRecordFxTradeMutation();
  // Start from what there is most reason to trade.
  const [f, setF] = useState(() => ({
    sold: positions.find((p) => p.position > 0)?.currency ?? '',
    soldAmount: '',
    bought: positions.find((p) => p.position < 0)?.currency ?? '',
    boughtAmount: '',
    reference: '',
  }));
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));
  // One id per distinct trade: sending the same one again cannot book it twice.
  const attempt = useRef<{ key: string; id: string } | null>(null);

  const sold = f.sold ? toMinorUnits(f.soldAmount, f.sold) : null;
  const bought = f.bought ? toMinorUnits(f.boughtAmount, f.bought) : null;
  const ready = sold !== null && sold > 0 && bought !== null && bought > 0 && f.sold !== f.bought && f.reference.trim() !== '';

  const submit = async () => {
    if (!ready) return;
    const trade = { environment, soldCurrency: f.sold, soldAmount: sold, boughtCurrency: f.bought, boughtAmount: bought, bankReference: f.reference.trim() };
    const key = JSON.stringify(trade);
    if (attempt.current?.key !== key) attempt.current = { key, id: crypto.randomUUID() };
    try {
      saidDone(await record({ id: attempt.current.id, ...trade }).unwrap(), 'Trade booked.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const side = (label: string, currency: 'sold' | 'bought', amount: 'soldAmount' | 'boughtAmount') => (
    <>
      <div className="grid gap-1.5">
        <Label htmlFor={`t-${currency}`}>{label}</Label>
        <CurrencySelect id={`t-${currency}`} value={f[currency]} onChange={(v) => set(currency, v)} />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`t-${amount}`}>Amount{f[currency] && ` (${f[currency]})`}</Label>
        <Input id={`t-${amount}`} inputMode="decimal" value={f[amount]} onChange={(e) => set(amount, e.target.value)} />
      </div>
    </>
  );

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Record a bank trade</DialogTitle>
          <DialogDescription>
            Book an exchange that was already made at the bank ({environment === 'TEST' ? 'test' : 'live'} money). It moves no money itself, and it cannot be undone here.{environment === 'LIVE' && ' A second administrator has to approve it.'}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          {side('Sold', 'sold', 'soldAmount')}
          {side('Bought', 'bought', 'boughtAmount')}
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="t-ref">The bank’s reference</Label>
            <Input id="t-ref" value={f.reference} maxLength={100} onChange={(e) => set('reference', e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Booking…' : 'Book trade'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

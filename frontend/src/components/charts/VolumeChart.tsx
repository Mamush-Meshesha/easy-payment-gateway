import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { formatMoney, formatNumber } from '@/lib/format';

export interface VolumePoint {
  date: string; // YYYY-MM-DD (UTC)
  amount: number; // minor units
  count: number;
}

const dayLabel = (iso: string) =>
  new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(new Date(`${iso}T00:00:00Z`));

/** Daily succeeded volume for one currency: one series, so one hue and no legend. */
export function VolumeChart({ data, currency }: { data: VolumePoint[]; currency: string }) {
  return (
    <div className="h-64 w-full" role="img" aria-label={`Daily volume in ${currency}`}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
          <defs>
            <linearGradient id="volume-fill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.18} />
              <stop offset="100%" stopColor="var(--primary)" stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis
            dataKey="date"
            tickFormatter={dayLabel}
            tickLine={false}
            axisLine={false}
            minTickGap={24}
            tick={{ fill: 'var(--muted-foreground)', fontSize: 12 }}
          />
          <YAxis
            tickFormatter={(v: number) => formatMoney(v, currency, { compact: true })}
            tickLine={false}
            axisLine={false}
            width={72}
            tick={{ fill: 'var(--muted-foreground)', fontSize: 12 }}
          />
          <Tooltip
            cursor={{ stroke: 'var(--muted-foreground)', strokeDasharray: '3 3' }}
            content={({ active, payload }) => {
              const p = active && payload?.[0]?.payload as VolumePoint | undefined;
              if (!p) return null;
              return (
                <div className="rounded-md border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
                  <p className="font-medium">{dayLabel(p.date)}</p>
                  <p className="mt-1 tabular-nums">{formatMoney(p.amount, currency)}</p>
                  <p className="text-muted-foreground">{formatNumber(p.count)} successful</p>
                </div>
              );
            }}
          />
          <Area type="monotone" dataKey="amount" stroke="var(--primary)" strokeWidth={2} fill="url(#volume-fill)" activeDot={{ r: 4, strokeWidth: 2, stroke: 'var(--card)' }} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

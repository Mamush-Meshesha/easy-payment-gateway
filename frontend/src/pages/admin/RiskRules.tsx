import type { ColumnDef } from '@tanstack/react-table';
import { Plus, Trash2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { ConfirmDialog, DataTable, DateTime, PageHeader, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { describeError } from '@/lib/errors';
import { SUPPORTED_CURRENCIES, toMinorUnits } from '@/lib/format';
import {
  AMOUNT_OPERATORS,
  RISK_ACTIONS,
  RULE_FIELDS,
  RULE_LIMITS,
  TEXT_OPERATORS,
  describeCondition,
  fieldKind,
  isListOperator,
  textValues,
  type RiskAction,
  type RuleCondition,
} from '@/lib/risk';
import {
  useCreateRiskRuleMutation,
  useGetRiskRulesQuery,
  useSetRiskRuleActiveMutation,
  type RiskRule,
} from '@/services/api/adminApi';

const actionLabel = (a: RiskAction) => RISK_ACTIONS.find((x) => x.value === a)?.label ?? a;

export default function RiskRules() {
  const { data, isLoading, error, refetch } = useGetRiskRulesQuery();
  const [creating, setCreating] = useState(false);
  const [toggling, setToggling] = useState<RiskRule | null>(null);
  const [setActive, { isLoading: saving }] = useSetRiskRuleActiveMutation();

  // Highest priority first: the order risk-service evaluates them in.
  const rules = useMemo(() => (data ? [...data].sort((a, b) => b.priority - a.priority) : undefined), [data]);

  const columns = useMemo<ColumnDef<RiskRule>[]>(
    () => [
      {
        accessorKey: 'name',
        header: 'Rule',
        cell: ({ row }) => (
          <div className="min-w-0">
            <div className="font-medium">{row.original.name}</div>
            <div className="text-xs text-muted-foreground">
              {describeCondition(row.original.condition)}
              {row.original.stopProcessing && ' · stops later rules'}
            </div>
          </div>
        ),
      },
      { accessorKey: 'action', header: 'Then', cell: ({ row }) => <StatusBadge status={row.original.action} /> },
      { accessorKey: 'priority', header: 'Priority', cell: ({ row }) => <span className="tabular-nums">{row.original.priority}</span>, meta: { hideOnMobile: true } },
      {
        accessorKey: 'updatedAt',
        header: 'Last changed',
        cell: ({ row }) => (
          <div className="text-xs">
            <DateTime value={row.original.updatedAt} />
            {row.original.updatedBy && <div className="text-muted-foreground">by {row.original.updatedBy}</div>}
          </div>
        ),
        meta: { hideOnMobile: true },
      },
      {
        id: 'active',
        header: 'Active',
        cell: ({ row }) => (
          <Switch
            checked={row.original.isActive}
            onCheckedChange={() => setToggling(row.original)}
            aria-label={`${row.original.isActive ? 'Turn off' : 'Turn on'} ${row.original.name}`}
          />
        ),
      },
    ],
    [],
  );

  const confirmToggle = async () => {
    if (!toggling) return;
    try {
      await setActive({ id: toggling.id, active: !toggling.isActive }).unwrap();
      toast.success(`“${toggling.name}” is ${toggling.isActive ? 'off' : 'on'}.`);
      setToggling(null);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <>
      <PageHeader
        title="Risk rules"
        description="Checked on every payment on the platform, highest priority first. Changes apply to new payments."
        actions={
          <Button onClick={() => setCreating(true)}>
            <Plus aria-hidden /> New rule
          </Button>
        }
      />
      <DataTable
        columns={columns}
        data={rules}
        loading={isLoading}
        error={error}
        onRetry={refetch}
        getRowId={(r) => r.id}
        empty={{ title: 'No risk rules', description: 'Without rules every payment is allowed, apart from the velocity limit.' }}
      />
      {creating && <RuleDialog onClose={() => setCreating(false)} />}
      {toggling && (
        <ConfirmDialog
          title={toggling.isActive ? 'Turn off this rule?' : 'Turn on this rule?'}
          description={
            <>
              “{toggling.name}” ({actionLabel(toggling.action)}) will {toggling.isActive ? 'stop applying' : 'apply'} to every merchant’s
              payments, test and live.
            </>
          }
          confirmLabel={toggling.isActive ? 'Turn off' : 'Turn on'}
          destructive={toggling.isActive}
          busy={saving}
          onConfirm={confirmToggle}
          onClose={() => setToggling(null)}
        />
      )}
    </>
  );
}

interface Row {
  key: number;
  field: string;
  operator: string;
  value: string;
  currency: string;
}

const newRow = (key: number): Row => ({ key, field: 'amount', operator: '>=', value: '', currency: SUPPORTED_CURRENCIES[0] ?? '' });

/** One row as a condition, or an error message. An amount is always tested together with its currency. */
function toCondition(r: Row): RuleCondition | string {
  if (fieldKind(r.field) === 'amount') {
    const minor = toMinorUnits(r.value, r.currency);
    if (minor === null || minor < 0) return `Amounts are in ${r.currency}, e.g. 10000`;
    return {
      operator: 'AND',
      conditions: [
        { field: 'currency', operator: '==', value: r.currency },
        { field: 'amount', operator: r.operator, value: minor },
      ],
    };
  }
  const values = textValues(r.field, r.value);
  if (values.length === 0) return 'Give a value for each condition';
  if (isListOperator(r.operator)) {
    if (values.length > RULE_LIMITS.listMax) return `At most ${RULE_LIMITS.listMax} values in a list`;
    return { field: r.field, operator: r.operator, value: values };
  }
  if (values.length > 1) return 'Use “is one of” to match several values';
  return { field: r.field, operator: r.operator, value: values[0] };
}

function RuleDialog({ onClose }: { onClose: () => void }) {
  const [create, { isLoading }] = useCreateRiskRuleMutation();
  const [name, setName] = useState('');
  const [action, setAction] = useState<RiskAction>('REVIEW');
  const [priority, setPriority] = useState('100');
  const [stop, setStop] = useState(false);
  const [match, setMatch] = useState<'AND' | 'OR'>('AND');
  const [rows, setRows] = useState<Row[]>([newRow(0)]);
  const [nextKey, setNextKey] = useState(1);

  const update = (key: number, patch: Partial<Row>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const setField = (key: number, field: string) =>
    update(key, { field, operator: fieldKind(field) === 'amount' ? AMOUNT_OPERATORS[0].value : TEXT_OPERATORS[0].value, value: '' });

  const built = rows.map(toCondition);
  const priorityValue = /^\d+$/.test(priority.trim()) ? Number(priority) : null;
  const problems = [
    name.trim().length < RULE_LIMITS.nameMin ? 'Name the rule' : null,
    priorityValue === null || priorityValue > RULE_LIMITS.priorityMax ? `Priority is a whole number from 0 to ${RULE_LIMITS.priorityMax}` : null,
    ...built.filter((b): b is string => typeof b === 'string'),
  ].filter(Boolean) as string[];

  const submit = async () => {
    const conditions = built as RuleCondition[];
    try {
      await create({
        name: name.trim(),
        action,
        priority: priorityValue ?? 0,
        stopProcessing: stop,
        condition: conditions.length === 1 ? conditions[0] : { operator: match, conditions },
      }).unwrap();
      toast.success('Rule created. It applies to new payments now.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const actionHelp = RISK_ACTIONS.find((a) => a.value === action)?.help;

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>New risk rule</DialogTitle>
          <DialogDescription>Applies to every merchant’s payments as soon as it is saved. Rules cannot be edited, only turned off.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-[1fr_10rem_7rem]">
          <div className="grid gap-1.5">
            <Label htmlFor="r-name">Name</Label>
            <Input id="r-name" value={name} maxLength={RULE_LIMITS.nameMax} onChange={(e) => setName(e.target.value)} placeholder="e.g. Large wallet payments" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="r-action">Then</Label>
            <Select value={action} onValueChange={(v) => setAction(v as RiskAction)} items={RISK_ACTIONS}>
              <SelectTrigger id="r-action">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {RISK_ACTIONS.map((a) => (
                  <SelectItem key={a.value} value={a.value}>
                    {a.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="r-priority">Priority</Label>
            <Input id="r-priority" inputMode="numeric" value={priority} onChange={(e) => setPriority(e.target.value)} />
          </div>
        </div>
        {actionHelp && <p className="-mt-2 text-xs text-muted-foreground">{actionHelp} Higher priority rules are checked first.</p>}

        <fieldset className="grid gap-3">
          <legend className="mb-2 flex items-center gap-2 text-sm font-medium">
            When
            {rows.length > 1 ? (
              <Select value={match} onValueChange={(v) => setMatch(v as 'AND' | 'OR')} items={MATCH_OPTIONS}>
                <SelectTrigger size="sm" className="w-auto" aria-label="How conditions combine">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {MATCH_OPTIONS.map((m) => (
                    <SelectItem key={m.value} value={m.value}>
                      {m.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : (
              'this is true'
            )}
          </legend>
          {rows.map((r, i) => (
            <ConditionRow
              key={r.key}
              row={r}
              index={i}
              onField={(f) => setField(r.key, f)}
              onChange={(p) => update(r.key, p)}
              onRemove={rows.length > 1 ? () => setRows((rs) => rs.filter((x) => x.key !== r.key)) : undefined}
            />
          ))}
          {rows.length < RULE_LIMITS.conditionsMax && (
            <Button
              variant="outline"
              size="sm"
              className="justify-self-start"
              onClick={() => {
                setRows((rs) => [...rs, newRow(nextKey)]);
                setNextKey((k) => k + 1);
              }}
            >
              <Plus aria-hidden /> Add condition
            </Button>
          )}
        </fieldset>

        <label className="flex items-center gap-2 text-sm">
          <Switch checked={stop} onCheckedChange={setStop} />
          Stop checking lower-priority rules when this one matches
        </label>

        {problems.length > 0 && <p className="text-sm text-muted-foreground">{problems[0]}.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={problems.length > 0 || isLoading}>
            {isLoading ? 'Creating…' : 'Create rule'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const MATCH_OPTIONS = [
  { value: 'AND', label: 'all of these are true' },
  { value: 'OR', label: 'any of these is true' },
];

const CURRENCY_ITEMS = SUPPORTED_CURRENCIES.map((c) => ({ value: c, label: c }));

function ConditionRow({
  row,
  index,
  onField,
  onChange,
  onRemove,
}: {
  row: Row;
  index: number;
  onField: (f: string) => void;
  onChange: (p: Partial<Row>) => void;
  onRemove?: () => void;
}) {
  const isAmount = fieldKind(row.field) === 'amount';
  const operators = isAmount ? AMOUNT_OPERATORS : TEXT_OPERATORS;
  const n = index + 1;
  return (
    <div className="grid gap-2 rounded-lg border p-2 sm:grid-cols-[9rem_9rem_1fr_auto] sm:items-center sm:border-0 sm:p-0">
      <Select value={row.field} onValueChange={(v) => onField(String(v))} items={RULE_FIELDS as unknown as { value: string; label: string }[]}>
        <SelectTrigger aria-label={`Condition ${n} field`}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {RULE_FIELDS.map((f) => (
            <SelectItem key={f.value} value={f.value}>
              {f.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select value={row.operator} onValueChange={(v) => onChange({ operator: String(v) })} items={operators}>
        <SelectTrigger aria-label={`Condition ${n} test`}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {operators.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <div className="flex gap-2">
        <Input
          aria-label={`Condition ${n} value`}
          inputMode={isAmount ? 'decimal' : undefined}
          value={row.value}
          onChange={(e) => onChange({ value: e.target.value })}
          placeholder={isAmount ? '10000' : isListOperator(row.operator) ? 'Values, separated by commas' : 'Value'}
        />
        {isAmount && (
          <Select value={row.currency} onValueChange={(v) => onChange({ currency: String(v) })} items={CURRENCY_ITEMS}>
            <SelectTrigger className="w-24" aria-label={`Condition ${n} currency`}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {CURRENCY_ITEMS.map((c) => (
                <SelectItem key={c.value} value={c.value}>
                  {c.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </div>
      {onRemove ? (
        <Button variant="ghost" size="icon" onClick={onRemove} aria-label={`Remove condition ${n}`}>
          <Trash2 aria-hidden />
        </Button>
      ) : (
        <span className="hidden w-8 sm:block" />
      )}
    </div>
  );
}

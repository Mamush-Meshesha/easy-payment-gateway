import { useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { describeError } from '@/lib/errors';
import { SUPPORTED_CURRENCIES } from '@/lib/format';
import { useGetKycOptionsQuery } from '@/services/api/kycApi';
import { useSetPayoutDestinationMutation, type PayoutDestination, type Provider } from '@/services/api/settlementApi';

/** Same rule merchant-service applies: the payee's mobile money number. */
const PHONE = /^\+?[0-9]{7,15}$/;
const normalise = (v: string) => v.replace(/[\s-]/g, '');
/** Shape only: merchant-service checks an IBAN's length and check digits. */
const ACCOUNT = /^[A-Za-z0-9]{5,34}$/;
const METHODS = [
  { value: 'MOBILE_MONEY', label: 'Mobile money' },
  { value: 'BANK', label: 'Bank account' },
];
export const BANK_NOT_PAID_YET = 'Live payouts to banks are not available in every country yet. If one cannot be sent, the money returns to your balance. Test payouts go to our sandbox.';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  merchantId: string;
  /** Mobile money providers that can pay out, from provider-service. */
  providers: Provider[];
  /** Set when editing; the currency is then fixed. */
  existing?: PayoutDestination;
}

/** Mobile money providers by the currency they handle. */
function providersByCurrency(providers: Provider[]) {
  const map = new Map<string, Provider[]>();
  for (const p of providers) {
    if (p.status !== 'ACTIVE' || !p.country) continue;
    for (const c of new Set(p.capabilities.map((x) => x.currency))) map.set(c, [...(map.get(c) ?? []), p]);
  }
  return map;
}

interface PickProps {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  items: { value: string; label: string }[];
  placeholder?: string;
  disabled?: boolean;
}

function Pick({ id, label, value, onChange, items, placeholder, disabled }: PickProps) {
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} onValueChange={(v) => onChange(String(v))} items={items} disabled={disabled}>
        <SelectTrigger id={id} className="w-full">
          <SelectValue placeholder={placeholder} />
        </SelectTrigger>
        <SelectContent>
          {items.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

export function PayoutDestinationDialog({ open, onOpenChange, merchantId, providers, existing }: Props) {
  const options = providersByCurrency(providers);
  const mobileCurrencies = [...options.keys()].sort();
  const countries = useGetKycOptionsQuery().data?.countries ?? [];
  const [method, setMethod] = useState(existing?.method ?? 'MOBILE_MONEY');
  const bank = method === 'BANK';
  const currencies = existing ? [existing.currency] : bank ? SUPPORTED_CURRENCIES : mobileCurrencies;
  const [currency, setCurrency] = useState(existing?.currency ?? mobileCurrencies[0] ?? '');
  const [providerCode, setProviderCode] = useState(existing?.method === 'MOBILE_MONEY' ? existing.providerCode : '');
  const [country, setCountry] = useState(existing?.country ?? '');
  // The stored number is masked, so editing always asks for the full number again.
  const [account, setAccount] = useState('');
  const [bankCode, setBankCode] = useState(existing?.bankCode ?? '');
  const [accountName, setAccountName] = useState(existing?.accountName ?? '');
  const [save, { isLoading }] = useSetPayoutDestinationMutation();

  const choices = options.get(currency) ?? [];
  const provider = choices.find((p) => p.code === providerCode);
  const accountOk = (bank ? ACCOUNT : PHONE).test(normalise(account));
  const complete = bank ? Boolean(country && accountName.trim()) : Boolean(provider?.country);
  const canSubmit = Boolean(currency && complete && accountOk && !isLoading);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    const common = { merchantId, currency, accountRef: normalise(account), accountName: accountName.trim() || undefined };
    try {
      if (bank) {
        await save({ ...common, method: 'BANK', country, bankCode: bankCode.trim() || undefined }).unwrap();
        toast.success(`${currency} bank account saved`);
      } else if (provider?.country) {
        await save({ ...common, method: 'MOBILE_MONEY', country: provider.country, providerCode: provider.code }).unwrap();
        toast.success(`${currency} payouts will go to ${provider.name}`);
      }
      onOpenChange(false);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const changeMethod = (next: string) => {
    setMethod(next);
    setAccount('');
    if (!existing && next !== 'BANK' && !options.has(currency)) setCurrency(mobileCurrencies[0] ?? '');
  };

  const problem = bank ? 'Enter the account number or IBAN: 5 to 34 letters and digits.' : 'Enter 7 to 15 digits, optionally starting with +.';

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-md">
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>{existing ? `Change ${existing.currency} payout destination` : 'Add payout destination'}</DialogTitle>
            <DialogDescription>{bank ? 'The bank account for payouts in this currency.' : 'Payouts in this currency are sent to this account from now on.'}</DialogDescription>
          </DialogHeader>

          <Pick id="dest-method" label="Pay out to" value={method} onChange={changeMethod} items={METHODS} />
          {bank && (
            <p role="alert" className="rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
              {BANK_NOT_PAID_YET}
              {existing?.method === 'MOBILE_MONEY' && ' Saving this replaces your mobile money account.'}
            </p>
          )}
          <Pick
            id="dest-currency"
            label="Currency"
            value={currency}
            onChange={(v) => {
              setCurrency(v);
              setProviderCode('');
            }}
            items={currencies.map((c) => ({ value: c, label: c }))}
            placeholder="Choose a currency"
            disabled={Boolean(existing)}
          />
          {bank ? (
            <Pick id="dest-country" label="Country of the bank" value={country} onChange={setCountry} items={countries.map((c) => ({ value: c.code, label: c.name }))} placeholder="Choose a country" />
          ) : (
            <Pick id="dest-provider" label="Mobile money provider" value={providerCode} onChange={setProviderCode} items={choices.map((p) => ({ value: p.code, label: p.name }))} placeholder="Choose a provider" />
          )}

          <div className="grid gap-2">
            <Label htmlFor="dest-account">{bank ? 'Account number or IBAN' : 'Phone number'}</Label>
            <Input
              id="dest-account"
              type={bank ? 'text' : 'tel'}
              autoComplete="off"
              value={account}
              onChange={(e) => setAccount(e.target.value)}
              placeholder={existing?.method === method ? `Enter the full number (now ${existing.accountRef})` : bank ? undefined : 'e.g. +251911234567'}
              aria-invalid={account !== '' && !accountOk}
            />
            {account !== '' && !accountOk && <p className="text-xs text-destructive">{problem}</p>}
          </div>

          {bank && (
            <div className="grid gap-2">
              <Label htmlFor="dest-bank">Bank code</Label>
              <Input id="dest-bank" value={bankCode} onChange={(e) => setBankCode(e.target.value)} maxLength={20} placeholder="SWIFT or national bank code" />
              <p className="text-xs text-muted-foreground">Not needed with an IBAN.</p>
            </div>
          )}

          <div className="grid gap-2">
            <Label htmlFor="dest-name">{bank ? 'Account holder' : 'Account holder (optional)'}</Label>
            <Input id="dest-name" value={accountName} onChange={(e) => setAccountName(e.target.value)} maxLength={140} />
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isLoading}>
              Cancel
            </Button>
            <Button type="submit" disabled={!canSubmit}>
              {isLoading ? 'Saving…' : 'Save destination'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

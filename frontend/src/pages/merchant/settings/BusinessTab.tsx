import { useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { CopyableText, DateTime, ErrorState, KeyValueList, PageLoader, Panel, StatusBadge } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { useGetMerchantProfileQuery, useUpdateDisplayNameMutation, type MerchantProfile } from '@/services/api/settingsApi';

/** Same bounds merchant-service applies. */
const MIN_NAME = 2;
const MAX_NAME = 100;

export default function BusinessTab() {
  const { user } = useSession();
  const merchantId = user?.merchantId ?? '';
  const { data, isLoading, error, refetch } = useGetMerchantProfileQuery(merchantId, { skip: !merchantId });

  if (isLoading) return <PageLoader />;
  if (error || !data) return <ErrorState error={error} onRetry={refetch} />;

  return (
    <div className="grid max-w-3xl gap-6">
      {/* Keyed so the form starts from the saved name whenever it changes. */}
      <DisplayNameForm key={data.displayName} merchant={data} />
      <Panel title="Legal details" description="From your registration and verification. To change them, contact support.">
        <KeyValueList
          items={[
            { label: 'Legal name', value: data.legalName },
            { label: 'Country', value: data.country },
            { label: 'Settlement currency', value: data.defaultCurrency },
            { label: 'Account status', value: <StatusBadge status={data.status} /> },
            { label: 'Merchant ID', value: <CopyableText value={data.id} /> },
            { label: 'Created', value: <DateTime value={data.createdAt} /> },
          ]}
        />
      </Panel>
    </div>
  );
}

function DisplayNameForm({ merchant }: { merchant: MerchantProfile }) {
  const [name, setName] = useState(merchant.displayName);
  const [save, { isLoading }] = useUpdateDisplayNameMutation();
  const trimmed = name.trim();
  const valid = trimmed.length >= MIN_NAME && trimmed.length <= MAX_NAME;
  const changed = trimmed !== merchant.displayName;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!valid || !changed) return;
    try {
      await save({ merchantId: merchant.id, displayName: trimmed }).unwrap();
      toast.success('Display name saved. Customers see it at checkout.');
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Panel title="Public name" description="Shown to customers on checkout pages, QR payments and receipts.">
      <form onSubmit={submit} className="flex flex-col gap-3 sm:flex-row sm:items-end">
        <div className="grid flex-1 gap-1.5">
          <Label htmlFor="display-name">Display name</Label>
          <Input
            id="display-name"
            value={name}
            maxLength={MAX_NAME}
            onChange={(e) => setName(e.target.value)}
            aria-invalid={!valid}
            aria-describedby="display-name-hint"
          />
          <p id="display-name-hint" className="text-xs text-muted-foreground">
            {valid ? `${trimmed.length}/${MAX_NAME} characters` : `Use ${MIN_NAME} to ${MAX_NAME} characters.`}
          </p>
        </div>
        <Button type="submit" disabled={!valid || !changed || isLoading} className="sm:mb-5">
          {isLoading ? 'Saving…' : 'Save'}
        </Button>
      </form>
    </Panel>
  );
}

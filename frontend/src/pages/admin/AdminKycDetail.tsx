import { AlertTriangle, ArrowLeft } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useParams } from 'react-router-dom';
import { DateTime, ErrorState, KeyValueList, PageHeader, PageLoader, Panel, StatusBadge } from '@/components/patterns';
import { KycTierSelect } from '@/components/common/KycTierSelect';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { describeError } from '@/lib/errors';
import { useApproveKycMutation, useGetKycReviewQuery, useRejectKycMutation, useSetKycTierMutation, type AdminKycProfile } from '@/services/api/adminApi';
import { useGetKycOptionsQuery } from '@/services/api/kycApi';
import { KycSummary } from '@/pages/merchant/kyc/KycSummary';

const MIN_REASON = 5;
const MAX_REASON = 500;

export default function AdminKycDetail() {
  const { id = '' } = useParams();
  const review = useGetKycReviewQuery(id);
  const options = useGetKycOptionsQuery();
  const [dialog, setDialog] = useState<'approve' | 'tier' | 'reject' | null>(null);

  if (review.isLoading || options.isLoading) return <PageLoader />;
  if (review.error || !review.data) return <ErrorState error={review.error} onRetry={review.refetch} />;
  if (options.error || !options.data) return <ErrorState error={options.error} onRetry={options.refetch} />;
  const p = review.data;
  const name = p.businessName || p.merchant.displayName || p.merchant.legalName;
  const decidable = p.status === 'UNDER_REVIEW';

  return (
    <>
      <Link to="/admin/kyc" className="mb-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="size-4" aria-hidden /> KYC review
      </Link>
      <PageHeader
        title={name}
        description={<StatusBadge status={p.status} />}
        actions={
          decidable && (
            <>
              <Button variant="outline" onClick={() => setDialog('reject')}>
                Reject
              </Button>
              <Button onClick={() => setDialog('approve')}>Approve</Button>
            </>
          )
        }
      />

      {p.missing.length > 0 && (
        <div role="alert" className="mb-6 flex gap-3 rounded-lg border border-warning/40 bg-warning/10 p-4 text-sm">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden />
          <div>
            <p className="font-medium">Incomplete for this country and business type</p>
            <p className="text-muted-foreground">Missing: {p.missing.join(', ')}.</p>
          </div>
        </div>
      )}

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        {/* First on small screens: the decision context comes before the details. */}
        <Panel title="Review" className="lg:sticky lg:top-20 lg:col-start-2 lg:row-start-1">
          <KeyValueList
            items={[
              {
                label: 'Merchant',
                value: (
                  <Link to={`/admin/merchants/${p.merchant.id}`} className="font-medium text-primary hover:underline">
                    {p.merchant.legalName}
                  </Link>
                ),
              },
              { label: 'Merchant status', value: <StatusBadge status={p.merchant.status} /> },
              { label: 'Submitted', value: p.submittedAt ? <DateTime value={p.submittedAt} /> : 'Not yet' },
              { label: 'Last decision', value: p.reviewedAt ? <DateTime value={p.reviewedAt} /> : '—' },
              ...(p.status === 'VERIFIED'
                ? [
                    {
                      label: 'Tier',
                      value: (
                        <span className="flex items-center gap-2">
                          {p.tier}
                          <Button size="sm" variant="outline" onClick={() => setDialog('tier')}>
                            Change
                          </Button>
                        </span>
                      ),
                    },
                  ]
                : []),
              ...(p.reviewedBy ? [{ label: 'Decided by', value: <span className="break-all">{p.reviewedBy}</span> }] : []),
              ...(p.status === 'REJECTED' && p.rejectionReason ? [{ label: 'Reason given', value: p.rejectionReason }] : []),
            ]}
          />
        </Panel>
        <div className="lg:col-start-1 lg:row-start-1">
          <KycSummary profile={p} options={options.data} documentPath={(docId) => `/admin/kyc/${encodeURIComponent(p.id)}/documents/${encodeURIComponent(docId)}`} />
        </div>
      </div>

      {(dialog === 'approve' || dialog === 'tier') && <TierDialog profile={p} name={name} approving={dialog === 'approve'} onClose={() => setDialog(null)} />}
      {dialog === 'reject' && <RejectDialog profile={p} name={name} onClose={() => setDialog(null)} />}
    </>
  );
}

/** Approves a submission at a tier, or moves a verified business to another tier. */
function TierDialog({ profile, name, approving, onClose }: { profile: AdminKycProfile; name: string; approving: boolean; onClose: () => void }) {
  const [tier, setTier] = useState<AdminKycProfile['tier']>(approving ? 1 : profile.tier);
  const [approve, approval] = useApproveKycMutation();
  const [change, changing] = useSetKycTierMutation();
  const busy = approval.isLoading || changing.isLoading;

  const submit = async () => {
    try {
      await (approving ? approve : change)({ id: profile.id, tier }).unwrap();
      toast.success(approving ? `${name} is verified. Live mode is now available.` : `${name} is now tier ${tier}.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{approving ? `Approve ${name}?` : `Change the tier of ${name}`}</DialogTitle>
          <DialogDescription>
            {approving
              ? "The business is verified and live mode becomes available. The merchant's account status does not change: a suspended merchant stays suspended."
              : 'It applies to the next payment.'}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-1.5">
          <Label htmlFor="kyc-tier">Tier</Label>
          <KycTierSelect id="kyc-tier" value={tier} onChange={setTier} />
          <p className="text-xs text-muted-foreground">How deeply you checked this business. Corridors can ask for a minimum tier.</p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={busy || (!approving && tier === profile.tier)}>
            {busy ? 'Saving…' : approving ? 'Approve' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function RejectDialog({ profile, name, onClose }: { profile: AdminKycProfile; name: string; onClose: () => void }) {
  const [reason, setReason] = useState('');
  const [flagged, setFlagged] = useState<string[]>([]);
  const [reject, { isLoading }] = useRejectKycMutation();
  const valid = reason.trim().length >= MIN_REASON;
  const label = (type: string) => profile.requiredDocuments.find((r) => r.type === type)?.label ?? type;

  const submit = async () => {
    try {
      await reject({ id: profile.id, reason: reason.trim(), documentIds: flagged }).unwrap();
      toast.success(`Sent back to ${name} with your reason.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Reject {name}?</DialogTitle>
          <DialogDescription>The merchant sees your reason and can correct the details and submit again.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-1.5">
          <Label htmlFor="kyc-reason">What needs fixing</Label>
          <Textarea id="kyc-reason" value={reason} maxLength={MAX_REASON} onChange={(e) => setReason(e.target.value)} rows={3} />
          <p className="text-xs text-muted-foreground">
            At least {MIN_REASON} characters. {reason.length}/{MAX_REASON}
          </p>
        </div>
        {profile.documents.length > 0 && (
          <fieldset className="grid gap-2">
            <legend className="mb-1 text-sm font-medium">Documents to replace (optional)</legend>
            {profile.documents.map((d) => (
              <label key={d.id} className="flex items-center gap-2 text-sm">
                <Checkbox
                  checked={flagged.includes(d.id)}
                  onCheckedChange={(on) => setFlagged((f) => (on ? [...f, d.id] : f.filter((x) => x !== d.id)))}
                />
                {label(d.documentType)}
              </label>
            ))}
          </fieldset>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button variant="destructive" onClick={submit} disabled={!valid || isLoading}>
            {isLoading ? 'Sending…' : 'Reject'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

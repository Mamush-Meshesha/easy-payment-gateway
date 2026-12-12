import { FileText } from 'lucide-react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { KeyValueList, Panel, StatusBadge } from '@/components/patterns';
import { describeError } from '@/lib/errors';
import { openKycDocument, type KycOptions, type KycProfile } from '@/services/api/kycApi';
import { FIELD_LABELS, STEPS, VOLUME_LABELS, formatBytes } from './kycFields';

/** Everything the merchant entered and uploaded, read-only. `documentPath` gives the API path that serves a document to this viewer. */
export function KycSummary({ profile, options, documentPath }: { profile: KycProfile; options: KycOptions; documentPath: (documentId: string) => string }) {
  const countryName = options.countries.find((c) => c.code === profile.country)?.name ?? profile.country;
  const typeLabel = options.businessTypes.find((t) => t.code === profile.businessType)?.label ?? profile.businessType;
  const display = (key: keyof typeof FIELD_LABELS): string | null => {
    const v = profile[key];
    if (key === 'country') return countryName;
    if (key === 'businessType') return typeLabel;
    if (key === 'expectedVolume') return v ? (VOLUME_LABELS[v] ?? v) : null;
    return v;
  };

  const open = async (documentId: string) => {
    try {
      await openKycDocument(documentPath(documentId));
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <div className="grid gap-6">
      {STEPS.filter((s) => s.fields.length > 0).map((s) => (
        <Panel key={s.id} title={s.title}>
          <KeyValueList items={s.fields.map((f) => ({ label: FIELD_LABELS[f], value: display(f) || '—' }))} />
        </Panel>
      ))}
      <Panel title="Documents" flush>
        {profile.documents.length === 0 ? (
          <p className="p-4 text-sm text-muted-foreground sm:px-5">No documents uploaded.</p>
        ) : (
          <ul className="divide-y">
            {profile.documents.map((d) => (
              <li key={d.id} className="flex flex-wrap items-center gap-3 px-4 py-3 sm:px-5">
                <FileText className="size-4 shrink-0 text-muted-foreground" aria-hidden />
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium">
                    {profile.requiredDocuments.find((r) => r.type === d.documentType)?.label ?? d.documentType}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">
                    {d.fileName} {formatBytes(d.sizeBytes) && `· ${formatBytes(d.sizeBytes)}`}
                  </p>
                  {d.rejectionReason && <p className="text-xs text-destructive">{d.rejectionReason}</p>}
                </div>
                <StatusBadge status={d.verificationStatus} />
                <Button variant="ghost" size="sm" onClick={() => open(d.id)}>
                  View
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Panel>
    </div>
  );
}

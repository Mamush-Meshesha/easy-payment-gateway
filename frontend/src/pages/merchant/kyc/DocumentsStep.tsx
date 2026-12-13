import { CheckCircle2, FileText, TriangleAlert, Upload } from 'lucide-react';
import { useRef, useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { describeError } from '@/lib/errors';
import {
  merchantDocumentPath,
  openKycDocument,
  useRemoveKycDocumentMutation,
  useUploadKycDocumentMutation,
  type KycOptions,
  type KycProfile,
  type RequiredDocument,
} from '@/services/api/kycApi';
import { formatBytes } from './kycFields';

interface Props {
  merchantId: string;
  profile: KycProfile;
  options: KycOptions;
}

export function DocumentsStep({ merchantId, profile, options }: Props) {
  if (!profile.country || !profile.businessType) {
    return <p className="text-sm text-muted-foreground">Save your country and business type first: they decide which documents we need.</p>;
  }
  return (
    <div className="grid gap-4">
      <p className="text-sm text-muted-foreground">
        PDF, PNG or JPEG, up to {formatBytes(options.maxDocumentBytes)} each. Files are encrypted when stored and only our verification
        team can open them.
      </p>
      {!options.uploadsEnabled && (
        <p role="alert" className="flex items-start gap-2 rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
          <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden />
          Uploads are not available right now. Your other details are saved; come back to add the documents.
        </p>
      )}
      <ul className="divide-y rounded-lg border">
        {profile.requiredDocuments.map((req) => (
          <DocumentRow
            key={req.type}
            merchantId={merchantId}
            requirement={req}
            uploaded={profile.documents.find((d) => d.documentType === req.type)}
            options={options}
          />
        ))}
      </ul>
    </div>
  );
}

function DocumentRow({
  merchantId,
  requirement,
  uploaded,
  options,
}: {
  merchantId: string;
  requirement: RequiredDocument;
  uploaded: KycProfile['documents'][number] | undefined;
  options: KycOptions;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [upload, { isLoading: uploading }] = useUploadKycDocumentMutation();
  const [remove, { isLoading: removing }] = useRemoveKycDocumentMutation();
  const [opening, setOpening] = useState(false);

  const pick = async (file: File | undefined) => {
    if (input.current) input.current.value = '';
    if (!file) return;
    if (!options.acceptedContentTypes.includes(file.type)) return toast.error('Upload a PDF, PNG or JPEG file.');
    if (file.size > options.maxDocumentBytes) return toast.error(`The file is larger than ${formatBytes(options.maxDocumentBytes)}.`);
    try {
      await upload({ merchantId, documentType: requirement.type, file }).unwrap();
      toast.success(`${requirement.label} uploaded.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const view = async () => {
    if (!uploaded) return;
    setOpening(true);
    try {
      await openKycDocument(merchantDocumentPath(merchantId, uploaded.id));
    } catch (err) {
      toast.error(describeError(err).message);
    } finally {
      setOpening(false);
    }
  };

  const rejected = uploaded?.verificationStatus === 'REJECTED';

  return (
    <li className="flex flex-wrap items-center gap-3 p-4">
      <span
        className={
          uploaded && !rejected
            ? 'flex size-9 shrink-0 items-center justify-center rounded-lg bg-success/10 text-success'
            : 'flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground'
        }
        aria-hidden
      >
        {uploaded && !rejected ? <CheckCircle2 className="size-4" /> : <FileText className="size-4" />}
      </span>
      <div className="min-w-0 flex-1 basis-48">
        <p className="text-sm font-medium">{requirement.label}</p>
        {uploaded ? (
          <p className="truncate text-xs text-muted-foreground">
            {uploaded.fileName} · {formatBytes(uploaded.sizeBytes)}
          </p>
        ) : (
          <p className="text-xs text-muted-foreground">{requirement.description}</p>
        )}
        {uploaded?.rejectionReason && <p className="text-xs text-destructive">{uploaded.rejectionReason}</p>}
      </div>
      <div className="flex gap-2">
        {uploaded && (
          <>
            <Button variant="ghost" size="sm" onClick={view} disabled={opening}>
              View
            </Button>
            <Button variant="ghost" size="sm" onClick={() => remove({ merchantId, documentId: uploaded.id }).unwrap().catch((err) => toast.error(describeError(err).message))} disabled={removing}>
              Remove
            </Button>
          </>
        )}
        <Button
          variant={uploaded ? 'outline' : 'default'}
          size="sm"
          disabled={uploading || !options.uploadsEnabled}
          onClick={() => input.current?.click()}
        >
          <Upload /> {uploading ? 'Uploading…' : uploaded ? 'Replace' : 'Upload'}
        </Button>
        <input
          ref={input}
          type="file"
          className="sr-only"
          tabIndex={-1}
          aria-label={`Upload ${requirement.label}`}
          accept={options.acceptedContentTypes.join(',')}
          onChange={(e) => pick(e.target.files?.[0])}
        />
      </div>
    </li>
  );
}

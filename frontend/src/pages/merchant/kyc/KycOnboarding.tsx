import { CheckCircle2, Clock, ShieldCheck, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { DateTime, ErrorState, PageHeader, PageLoader, Panel } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { cn } from '@/lib/utils';
import {
  useGetKycOptionsQuery,
  useGetKycQuery,
  useSaveKycMutation,
  merchantDocumentPath,
  useSubmitKycMutation,
  type KycFields,
  type KycOptions,
  type KycProfile,
} from '@/services/api/kycApi';
import { DocumentsStep } from './DocumentsStep';
import { KycSummary } from './KycSummary';
import { EMAIL, FIELD_LABELS, STEPS, VOLUME_LABELS, type FieldKey } from './kycFields';

export default function KycOnboarding() {
  const { user } = useSession();
  const merchantId = user?.merchantId ?? '';
  const profileQuery = useGetKycQuery(merchantId, { skip: !merchantId });
  const optionsQuery = useGetKycOptionsQuery();
  const profile = profileQuery.data;
  const options = optionsQuery.data;

  if (profileQuery.isLoading || optionsQuery.isLoading) return <PageLoader />;
  if (profileQuery.error || optionsQuery.error || !profile || !options) {
    return (
      <ErrorState
        error={profileQuery.error ?? optionsQuery.error}
        onRetry={() => {
          profileQuery.refetch();
          optionsQuery.refetch();
        }}
      />
    );
  }

  return (
    <>
      <PageHeader title="Business verification" description="We verify every business before it can take live payments. Test mode works in the meantime." />
      <StatusBanner profile={profile} />
      {profile.editable ? (
        // Keyed by profile: the form starts from what is saved, then keeps the merchant's edits.
        <KycStepper key={profile.id} merchantId={merchantId} profile={profile} options={options} />
      ) : (
        <div className="max-w-3xl">
          <KycSummary profile={profile} options={options} documentPath={(id) => merchantDocumentPath(merchantId, id)} />
        </div>
      )}
    </>
  );
}

function StatusBanner({ profile }: { profile: KycProfile }) {
  const tone = {
    VERIFIED: { icon: ShieldCheck, cls: 'border-success/40 bg-success/10', iconCls: 'text-success' },
    UNDER_REVIEW: { icon: Clock, cls: 'border-info/40 bg-info/10', iconCls: 'text-info' },
    REJECTED: { icon: TriangleAlert, cls: 'border-destructive/40 bg-destructive/10', iconCls: 'text-destructive' },
    PENDING: null,
  }[profile.status];
  if (!tone) return null;
  const Icon = tone.icon;
  return (
    <div role="status" className={cn('mb-6 flex max-w-3xl items-start gap-3 rounded-lg border p-4', tone.cls)}>
      <Icon className={cn('mt-0.5 size-5 shrink-0', tone.iconCls)} aria-hidden />
      <div className="text-sm">
        {profile.status === 'VERIFIED' && (
          <>
            <p className="font-medium">Your business is verified</p>
            <p className="text-muted-foreground">
              Live mode is available{profile.verifiedAt && <> since <DateTime value={profile.verifiedAt} /></>}. Switch off test mode to create live keys.
            </p>
          </>
        )}
        {profile.status === 'UNDER_REVIEW' && (
          <>
            <p className="font-medium">We are reviewing your details</p>
            <p className="text-muted-foreground">
              Submitted {profile.submittedAt ? <DateTime value={profile.submittedAt} /> : 'recently'}. We will let you know when it is done; you can keep using test mode.
            </p>
          </>
        )}
        {profile.status === 'REJECTED' && (
          <>
            <p className="font-medium">We could not verify your business</p>
            <p className="text-muted-foreground">{profile.rejectionReason || 'Please check your details and documents.'} Update them below and submit again.</p>
          </>
        )}
      </div>
    </div>
  );
}

type Values = Record<FieldKey, string>;

const toValues = (p: KycProfile): Values =>
  Object.fromEntries(STEPS.flatMap((s) => s.fields).map((f) => [f, p[f] ?? ''])) as Values;

/** The first step with a required field still empty, so a return visit picks up where it stopped. */
function firstIncomplete(values: Values, profile: KycProfile): number {
  const i = STEPS.findIndex((s) => s.required.some((f) => !values[f]));
  if (i !== -1) return i;
  const docsDone = profile.requiredDocuments.every((r) => profile.documents.some((d) => d.documentType === r.type));
  return STEPS.findIndex((s) => s.id === (docsDone ? 'review' : 'documents'));
}

function KycStepper({ merchantId, profile, options }: { merchantId: string; profile: KycProfile; options: KycOptions }) {
  const [values, setValues] = useState<Values>(() => toValues(profile));
  const [step, setStep] = useState(() => firstIncomplete(toValues(profile), profile));
  const [save, { isLoading: saving }] = useSaveKycMutation();
  const [submit, { isLoading: submitting }] = useSubmitKycMutation();
  const current = STEPS[step]!;

  const country = options.countries.find((c) => c.code === values.country);
  const set = (f: FieldKey, v: string) => setValues((prev) => ({ ...prev, [f]: v }));

  const problems = fieldProblems(current.fields, values, country?.taxId.pattern);
  const missingRequired = current.required.filter((f) => !values[f].trim());
  const canContinue = missingRequired.length === 0 && Object.keys(problems).length === 0;

  const saveStep = async () => {
    if (current.fields.length === 0) return true;
    const fields = Object.fromEntries(current.fields.map((f) => [f, values[f].trim() || null])) as Partial<KycFields>;
    try {
      await save({ merchantId, fields }).unwrap();
      return true;
    } catch (err) {
      toast.error(describeError(err).message);
      return false;
    }
  };

  const next = async () => {
    if (await saveStep()) setStep((s) => Math.min(s + 1, STEPS.length - 1));
  };

  const doSubmit = async () => {
    try {
      await submit(merchantId).unwrap();
      toast.success('Submitted. We will review your details shortly.');
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <div className="grid max-w-5xl grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-[14rem_minmax(0,1fr)]">
      <nav aria-label="Verification steps">
        <ol className="-mx-4 flex gap-1 overflow-x-auto px-4 lg:mx-0 lg:flex-col lg:px-0">
          {STEPS.map((s, i) => {
            const done = s.required.length > 0 && s.required.every((f) => profile[f]);
            return (
              <li key={s.id}>
                <button
                  type="button"
                  onClick={() => setStep(i)}
                  aria-current={i === step ? 'step' : undefined}
                  className={cn(
                    'flex w-full items-center gap-2 rounded-md px-3 py-2 text-left text-sm whitespace-nowrap transition-colors',
                    i === step ? 'bg-accent font-medium text-accent-foreground' : 'text-muted-foreground hover:bg-muted hover:text-foreground',
                  )}
                >
                  <span
                    className={cn(
                      'flex size-5 shrink-0 items-center justify-center rounded-full border text-xs',
                      i === step && 'border-primary',
                      done && 'border-success bg-success text-white',
                    )}
                    aria-hidden
                  >
                    {done ? <CheckCircle2 className="size-3.5" /> : i + 1}
                  </span>
                  {s.title}
                </button>
              </li>
            );
          })}
        </ol>
      </nav>

      <Panel title={current.title} description={`Step ${step + 1} of ${STEPS.length}`}>
        <div className="grid gap-5">
          {current.id === 'business' && <BusinessFields values={values} set={set} options={options} problems={problems} />}
          {current.id === 'contact' && <ContactFields values={values} set={set} options={options} problems={problems} />}
          {current.id === 'representative' && <RepresentativeFields values={values} set={set} problems={problems} />}
          {current.id === 'documents' && <DocumentsStep merchantId={merchantId} profile={profile} options={options} />}
          {current.id === 'review' && (
            <>
              {profile.missing.length > 0 ? (
                <div role="alert" className="rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
                  <p className="font-medium">Still needed before you can submit</p>
                  <ul className="mt-1 list-disc pl-5 text-muted-foreground">
                    {profile.missing.map((m) => (
                      <li key={m}>{m}</li>
                    ))}
                  </ul>
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">Check your details. Once submitted, they cannot be changed until the review is done.</p>
              )}
              <KycSummary profile={profile} options={options} documentPath={(id) => merchantDocumentPath(merchantId, id)} />
            </>
          )}

          <div className="flex flex-wrap justify-between gap-2 border-t pt-4">
            <Button variant="outline" onClick={() => setStep((s) => Math.max(s - 1, 0))} disabled={step === 0}>
              Back
            </Button>
            {current.id === 'review' ? (
              <Button onClick={doSubmit} disabled={submitting || profile.missing.length > 0}>
                {submitting ? 'Submitting…' : 'Submit for review'}
              </Button>
            ) : (
              <Button onClick={next} disabled={saving || !canContinue}>
                {saving ? 'Saving…' : current.fields.length ? 'Save and continue' : 'Continue'}
              </Button>
            )}
          </div>
        </div>
      </Panel>
    </div>
  );
}

/** Shape checks the server repeats; empty required fields only block "Continue". */
function fieldProblems(fields: FieldKey[], v: Values, taxPattern: string | undefined): Partial<Record<FieldKey, string>> {
  const p: Partial<Record<FieldKey, string>> = {};
  if (fields.includes('taxId') && v.taxId && taxPattern && !new RegExp(taxPattern).test(v.taxId.trim())) p.taxId = 'Wrong format';
  if (fields.includes('supportEmail') && v.supportEmail && !EMAIL.test(v.supportEmail.trim())) p.supportEmail = 'Not a valid email';
  if (fields.includes('websiteUrl') && v.websiteUrl && !/^https?:\/\/\S+\.\S+/.test(v.websiteUrl.trim())) p.websiteUrl = 'Start with https://';
  return p;
}

interface FieldsProps {
  values: Values;
  set: (f: FieldKey, v: string) => void;
  problems: Partial<Record<FieldKey, string>>;
}

function TextField({ field, values, set, problems, hint, type = 'text', optional }: FieldsProps & { field: FieldKey; hint?: string; type?: string; optional?: boolean }) {
  const id = `kyc-${field}`;
  const problem = problems[field];
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>
        {FIELD_LABELS[field]}
        {optional && <span className="font-normal text-muted-foreground"> (optional)</span>}
      </Label>
      <Input id={id} type={type} value={values[field]} onChange={(e) => set(field, e.target.value)} aria-invalid={Boolean(problem)} aria-describedby={`${id}-hint`} />
      {(problem || hint) && (
        <p id={`${id}-hint`} className={cn('text-xs', problem ? 'text-destructive' : 'text-muted-foreground')}>
          {problem ?? hint}
        </p>
      )}
    </div>
  );
}

function ChoiceField({
  field,
  values,
  set,
  choices,
  hint,
}: Omit<FieldsProps, 'problems'> & { field: FieldKey; choices: { value: string; label: string }[]; hint?: string }) {
  const id = `kyc-${field}`;
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{FIELD_LABELS[field]}</Label>
      <Select value={values[field] || null} onValueChange={(v) => v && set(field, v)}>
        <SelectTrigger id={id} className="w-full">
          <SelectValue placeholder="Choose…">{choices.find((c) => c.value === values[field])?.label}</SelectValue>
        </SelectTrigger>
        <SelectContent>
          {choices.map((c) => (
            <SelectItem key={c.value} value={c.value}>
              {c.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

function BusinessFields({ values, set, options, problems }: FieldsProps & { options: KycOptions }) {
  const country = options.countries.find((c) => c.code === values.country);
  const type = options.businessTypes.find((t) => t.code === values.businessType);
  return (
    <div className="grid gap-5 sm:grid-cols-2">
      <ChoiceField
        field="country"
        values={values}
        set={set}
        choices={options.countries.map((c) => ({ value: c.code, label: c.name }))}
        hint="Where the business is legally registered."
      />
      <ChoiceField
        field="businessType"
        values={values}
        set={set}
        choices={options.businessTypes.map((t) => ({ value: t.code, label: t.label }))}
        hint={type?.description}
      />
      <div className="sm:col-span-2">
        <TextField field="businessName" values={values} set={set} problems={problems} hint="Exactly as on your registration documents." />
      </div>
      <TextField field="registrationNo" values={values} set={set} problems={problems} />
      <TextField
        field="taxId"
        values={values}
        set={set}
        problems={problems}
        hint={country ? `${country.taxId.label}: ${country.taxId.hint}` : 'Choose a country first.'}
      />
    </div>
  );
}

function ContactFields({ values, set, options, problems }: FieldsProps & { options: KycOptions }) {
  return (
    <div className="grid gap-5 sm:grid-cols-2">
      <TextField field="supportEmail" type="email" values={values} set={set} problems={problems} hint="Where customers can reach you." />
      <TextField field="websiteUrl" type="url" values={values} set={set} problems={problems} optional />
      <div className="sm:col-span-2">
        <TextField field="addressLine1" values={values} set={set} problems={problems} />
      </div>
      <TextField field="city" values={values} set={set} problems={problems} />
      <TextField field="state" values={values} set={set} problems={problems} optional />
      <TextField field="postalCode" values={values} set={set} problems={problems} optional />
      <ChoiceField
        field="expectedVolume"
        values={values}
        set={set}
        choices={options.expectedVolumes.map((v) => ({ value: v, label: VOLUME_LABELS[v] ?? v }))}
        hint="Per month, in your settlement currency."
      />
    </div>
  );
}

function RepresentativeFields({ values, set, problems }: FieldsProps) {
  return (
    <div className="grid gap-5 sm:grid-cols-2">
      <p className="text-sm text-muted-foreground sm:col-span-2">The person who owns or controls the business and can sign for it. Their ID is one of the documents.</p>
      <TextField field="representativeName" values={values} set={set} problems={problems} />
      <TextField field="representativeDob" type="date" values={values} set={set} problems={problems} hint="They must be at least 18." />
    </div>
  );
}

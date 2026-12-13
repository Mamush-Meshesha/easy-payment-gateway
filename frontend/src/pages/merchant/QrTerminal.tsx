import { ExternalLink, Maximize2 } from 'lucide-react';
import { Link } from 'react-router-dom';
import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';
import { CopyableText, EmptyState, PageHeader, Panel } from '@/components/patterns';
import { buttonVariants } from '@/components/ui/button';
import { useSession } from '@/hooks/useSession';
import { merchantLabel } from '@/lib/session';

const QR_SIZE = 220;

const STEPS = [
  'The payer scans the code with their phone camera.',
  'They enter the amount and choose a wallet.',
  'They approve the payment in their wallet app.',
  'It shows under Payments as soon as it succeeds.',
];

/** The merchant's one permanent QR code: print it for the counter or show it full screen. */
export default function QrTerminal() {
  const { user, membership } = useSession();
  const merchantId = user?.merchantId?.trim() ?? '';

  if (!merchantId) {
    return (
      <>
        <PageHeader title="QR terminal" />
        <EmptyState title="Choose a merchant" description="Your store QR code belongs to a merchant. Pick one from the switcher at the top." />
      </>
    );
  }

  const payUrl = `${window.location.origin}/pay/${encodeURIComponent(merchantId)}`;
  const name = membership ? merchantLabel(membership) : 'your store';

  return (
    <>
      <PageHeader
        title="QR terminal"
        description="One permanent code for in-person payments. Payers scan it, enter the amount and pay from their wallet."
        actions={
          <Link to={`/qr/${encodeURIComponent(merchantId)}`} target="_blank" rel="noopener" className={buttonVariants()}>
            <Maximize2 aria-hidden /> Show full screen
          </Link>
        }
      />
      <div className="grid gap-6 lg:grid-cols-[auto_1fr]">
        <Panel title="Store QR code" description={`Opens the payment page for ${name}.`}>
          <div className="flex flex-col items-center gap-4">
            <QrCodeDisplay value={payUrl} size={QR_SIZE} downloadFileName={`easypay-qr-${merchantId.slice(0, 8)}`} showDownload />
            <CopyableText value={payUrl} className="max-w-full" />
          </div>
        </Panel>
        <div className="grid content-start gap-6">
          <Panel title="How payers use it">
            <ol className="grid gap-3 text-sm">
              {STEPS.map((s, i) => (
                <li key={s} className="flex gap-3">
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-semibold tabular-nums" aria-hidden>
                    {i + 1}
                  </span>
                  <span className="pt-0.5">{s}</span>
                </li>
              ))}
            </ol>
          </Panel>
          <Panel title="Good to know">
            <ul className="grid list-disc gap-2 pl-5 text-sm text-muted-foreground">
              <li>The code never changes, so a printed copy keeps working.</li>
              <li>Payers see your business name before they pay; check it matches your shop sign.</li>
              <li>
                Payers can also type the link into a browser, or use the{' '}
                <Link to="/scan" target="_blank" rel="noopener" className="inline-flex items-center gap-1 font-medium text-foreground underline-offset-4 hover:underline">
                  web scanner <ExternalLink className="size-3" aria-hidden />
                </Link>
                .
              </li>
            </ul>
          </Panel>
        </div>
      </div>
    </>
  );
}

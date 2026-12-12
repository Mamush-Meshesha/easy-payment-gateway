import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import type { CheckoutSession } from '@/lib/checkout';
import { formatMoney } from '@/lib/format';

/** A QR of this checkout, to finish paying on another phone. Loaded on demand from the checkout page. */
export default function PayOnAnotherPhone({ session, onClose }: { session: CheckoutSession; onClose: () => void }) {
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>Scan to pay on your phone</DialogTitle>
          <DialogDescription>
            {session.merchantName} · {formatMoney(session.amount, session.currency)}
          </DialogDescription>
        </DialogHeader>
        <div className="flex justify-center">
          <QrCodeDisplay value={`${window.location.origin}/checkout/${session.id}`} size={200} showDownload={false} compact />
        </div>
      </DialogContent>
    </Dialog>
  );
}

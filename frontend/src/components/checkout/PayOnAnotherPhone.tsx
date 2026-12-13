import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { useText } from '@/payer/i18n';

/** A QR of this checkout, to finish paying on another phone. Loaded on demand from the checkout page. */
export default function PayOnAnotherPhone({ path, title, onClose }: { path: string; title: string; onClose: () => void }) {
  const { t } = useText();
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{t('other.phone.title')}</DialogTitle>
          <DialogDescription>{title}</DialogDescription>
        </DialogHeader>
        <div className="flex justify-center">
          <QrCodeDisplay value={`${window.location.origin}${path}`} size={200} showDownload={false} compact />
        </div>
      </DialogContent>
    </Dialog>
  );
}

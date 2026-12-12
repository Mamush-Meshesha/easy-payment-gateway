import { Keyboard, Printer, QrCode, ScanLine } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function QrPayments() {
  return (
    <MarketingPage
      eyebrow='QR payments'
      title='One QR code for paying in person.'
      lead='Every merchant gets a permanent QR code. Customers scan it with their phone camera, type the amount and pay with their wallet.'
      features={[
        { icon: QrCode, title: 'Permanent code', body: 'Print it once; it does not change between payments.' },
        { icon: Keyboard, title: 'Customer types the amount', body: 'No terminal needed: the amount is entered on the customer’s phone.' },
        { icon: ScanLine, title: 'Scan in the browser', body: 'Customers can also scan from the EasyPay scan page, or upload a photo of the code.' },
        { icon: Printer, title: 'Print or share', body: 'Download the code as an image, print it, or copy its link.' },
      ]}
      cta={{ label: 'Show a QR code', to: '/qr' }}
    />
  );
}

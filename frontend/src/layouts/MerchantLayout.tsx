import { AppShell } from '@/components/shell/AppShell';
import { MERCHANT_NAV } from '@/components/shell/nav';

export default function MerchantLayout() {
  return <AppShell nav={MERCHANT_NAV} scope="merchant" />;
}

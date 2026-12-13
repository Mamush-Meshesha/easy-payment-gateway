import { AppShell } from '@/components/shell/AppShell';
import { ADMIN_NAV } from '@/components/shell/nav';

export default function AdminLayout() {
  return <AppShell nav={ADMIN_NAV} scope="admin" />;
}

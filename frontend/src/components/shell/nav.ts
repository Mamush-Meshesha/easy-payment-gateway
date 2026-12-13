import type { LucideIcon } from 'lucide-react';
import {
  Activity,
  AlertTriangle,
  ArrowLeftRight,
  Bell,
  BookOpen,
  Building2,
  CheckCheck,
  CreditCard,
  FileCheck,
  FileText,
  Flag,
  Gauge,
  Globe,
  Home,
  Key,
  Landmark,
  Percent,
  QrCode,
  Scale,
  Server,
  Settings,
  ShieldAlert,
  Smartphone,
  Target,
  Undo2,
  Webhook,
  UserSearch,
  Users,
} from 'lucide-react';
import type { Action } from '@/lib/permissions';

export interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  /** Hidden unless the active role can do this. */
  action?: Action;
  /** Match only the exact path (for index routes). */
  end?: boolean;
  /** Extra words for the command palette. */
  keywords?: string;
}

export interface NavSection {
  label?: string;
  items: NavItem[];
}

export const MERCHANT_NAV: NavSection[] = [
  { items: [{ to: '/dashboard', label: 'Home', icon: Home, end: true, action: 'payments.read', keywords: 'overview dashboard' }] },
  {
    label: 'Payments',
    items: [
      { to: '/dashboard/payments', label: 'Payments', icon: CreditCard, action: 'payments.read', keywords: 'charges' },
      { to: '/dashboard/transactions', label: 'Transactions', icon: Activity, action: 'payments.read' },
      { to: '/dashboard/cross-border', label: 'Cross-border', icon: Globe, action: 'payments.read', keywords: 'countries corridors quotes rates africa returns' },
      { to: '/dashboard/refunds', label: 'Refunds', icon: ArrowLeftRight, action: 'payments.read' },
      { to: '/dashboard/disputes', label: 'Disputes', icon: AlertTriangle, action: 'payments.read', keywords: 'chargebacks' },
      { to: '/dashboard/qr-terminal', label: 'QR terminal', icon: QrCode, action: 'payments.read', keywords: 'in person pos' },
    ],
  },
  {
    label: 'Balances',
    items: [
      { to: '/dashboard/settlements', label: 'Balances & payouts', icon: Landmark, action: 'balances.read', keywords: 'settlements payouts balance destination' },
      { to: '/dashboard/invoices', label: 'Invoices', icon: FileText, action: 'balances.read', keywords: 'bills fees tax vat month' },
    ],
  },
  {
    label: 'Risk',
    items: [
      { to: '/dashboard/risk', label: 'Risk decisions', icon: ShieldAlert, action: 'risk.read', keywords: 'fraud radar blocked review' },
    ],
  },
  {
    label: 'Developers',
    items: [
      { to: '/dashboard/developers', label: 'Overview', icon: BookOpen, action: 'developers.read', keywords: 'developers docs documentation api guides' },
      { to: '/dashboard/api-keys', label: 'API keys', icon: Key, action: 'apikeys.manage', keywords: 'secret token' },
      { to: '/dashboard/webhooks', label: 'Webhooks', icon: Webhook, action: 'webhooks.manage', keywords: 'endpoints events deliveries signing secret' },
    ],
  },
  {
    label: 'Account',
    items: [
      { to: '/dashboard/notifications', label: 'Notifications', icon: Bell, action: 'notifications.read', keywords: 'email sms' },
      { to: '/dashboard/kyc', label: 'Verification', icon: FileCheck, action: 'kyc.manage', keywords: 'kyc onboarding documents' },
      { to: '/dashboard/settings', label: 'Settings', icon: Settings, action: 'settings.manage', keywords: 'business profile preferences' },
    ],
  },
];

export const ADMIN_NAV: NavSection[] = [
  {
    items: [
      { to: '/admin', label: 'Overview', icon: Gauge, end: true },
      { to: '/admin/approvals', label: 'Approvals', icon: CheckCheck, keywords: 'second person four eyes trades limits rates' },
    ],
  },
  {
    label: 'Platform',
    items: [
      { to: '/admin/merchants', label: 'Merchants', icon: Building2 },
      { to: '/admin/kyc', label: 'KYC review', icon: FileCheck, keywords: 'verification' },
      { to: '/admin/providers', label: 'Providers', icon: Server, keywords: 'acquirers telebirr' },
      { to: '/admin/corridors', label: 'Corridors & FX', icon: Globe, keywords: 'cross-border exchange rates fx' },
      { to: '/admin/liquidity', label: 'Liquidity', icon: Landmark, keywords: 'pools float prefunding netting settlement instructions papss bank' },
      { to: '/admin/schemes', label: 'Schemes & rails', icon: Smartphone, keywords: 'wallets banks cards certification conformance partner methods limits' },
      { to: '/admin/countries', label: 'Countries', icon: Flag, keywords: 'africa registry regulator licence papss currency' },
      { to: '/admin/pricing', label: 'Pricing', icon: Percent, keywords: 'fees price list rates tiers mdr costs margin revenue share tax vat payable' },
      { to: '/admin/kpis', label: 'Corridor KPIs', icon: Target, keywords: 'baseline settlement time cost pilot' },
      { to: '/admin/compliance', label: 'Compliance', icon: UserSearch, keywords: 'sanctions pep screening cases aml travel rule limits report suspicious' },
      { to: '/admin/risk', label: 'Risk rules', icon: ShieldAlert, keywords: 'fraud radar block review' },
      { to: '/admin/reconciliation', label: 'Reconciliation', icon: Scale, keywords: 'statements breaks partners accounts proof mt940 camt csv upload' },
      { to: '/admin/team', label: 'Administrators', icon: Users, keywords: 'team invite super admin second person' },
      { to: '/admin/health', label: 'System health', icon: Activity, keywords: 'status uptime' },
    ],
  },
  {
    label: 'Activity',
    items: [
      { to: '/admin/payments', label: 'Payments', icon: CreditCard },
      { to: '/admin/transactions', label: 'Transactions', icon: Activity },
      { to: '/admin/refunds', label: 'Refunds', icon: ArrowLeftRight },
      { to: '/admin/returns', label: 'Returns', icon: Undo2, keywords: 'failed return payer owed cross-border' },
      { to: '/admin/disputes', label: 'Disputes', icon: AlertTriangle },
      { to: '/admin/settlements', label: 'Settlements', icon: Landmark },
    ],
  },
];

/** Sections with only the items the active role may use; empty sections are dropped. */
export function visibleNav(nav: NavSection[], can: (a: Action) => boolean): NavSection[] {
  return nav
    .map((s) => ({ ...s, items: s.items.filter((i) => !i.action || can(i.action)) }))
    .filter((s) => s.items.length > 0);
}

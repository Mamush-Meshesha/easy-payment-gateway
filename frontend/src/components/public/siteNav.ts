import {
  BookOpen,
  Building,
  Cloud,
  Code2,
  CreditCard,
  Database,
  Globe,
  Laptop,
  Mail,
  PieChart,
  PlaySquare,
  QrCode,
  Rocket,
  ScanLine,
  Shield,
  ShoppingBag,
  Terminal,
  Webhook,
  type LucideIcon,
} from 'lucide-react';

/** Where the Contact page points; empty hides Contact. */
export const SUPPORT_EMAIL: string = (import.meta.env.VITE_SUPPORT_EMAIL ?? '').trim();

export interface SiteLink {
  to: string;
  label: string;
  description: string;
  icon: LucideIcon;
}

export interface SiteSection {
  label: string;
  links: SiteLink[];
}

/**
 * The public site's navigation, shared by the header menus and the footer.
 * Descriptions say only what the product does today.
 */
export const SITE_NAV: SiteSection[] = [
  {
    label: 'Products',
    links: [
      { to: '/products/checkout', label: 'Online payments', description: 'Wallets across Africa, on a page we host or your own.', icon: CreditCard },
      { to: '/products/qr-payments', label: 'QR payments', description: 'A permanent QR code for paying in person.', icon: QrCode },
      { to: '/products/radar', label: 'Fraud Radar', description: 'Rules that review every payment before it runs.', icon: Shield },
      { to: '/products/ledger', label: 'Core ledger', description: 'Double-entry accounting behind every payment.', icon: Database },
      { to: '/products/settlements', label: 'Settlements', description: 'Pay out your balance to your bank account.', icon: PieChart },
    ],
  },
  {
    label: 'Solutions',
    links: [
      { to: '/solutions/ecommerce', label: 'Ecommerce', description: 'Wallet payments for online stores.', icon: ShoppingBag },
      { to: '/solutions/saas', label: 'SaaS', description: 'Collect payments from your own customers by API.', icon: Cloud },
      { to: '/solutions/startups', label: 'Startups', description: 'Start in the sandbox, go live after KYC.', icon: Rocket },
      { to: '/solutions/enterprise', label: 'Enterprise', description: 'Team roles, reports and signed webhooks.', icon: Building },
    ],
  },
  {
    label: 'Developers',
    links: [
      { to: '/docs', label: 'Documentation', description: 'Guides and concepts in one place.', icon: BookOpen },
      { to: '/docs/quickstart', label: 'Quickstart', description: 'Take your first test payment.', icon: PlaySquare },
      { to: '/docs/api', label: 'API reference', description: 'Every REST endpoint and error.', icon: Code2 },
      { to: '/docs/sdks', label: 'Node.js SDK', description: 'A typed client for the REST API.', icon: Terminal },
      { to: '/docs/sandbox', label: 'Sandbox', description: 'Test keys and test payments.', icon: Laptop },
      { to: '/docs/webhooks', label: 'Webhooks', description: 'Signed events when a payment changes.', icon: Webhook },
    ],
  },
  {
    label: 'Company',
    links: [
      { to: '/company/about', label: 'About', description: 'Who we are and what we are building.', icon: Globe },
      ...(SUPPORT_EMAIL ? [{ to: '/contact', label: 'Contact', description: 'Talk to our team.', icon: Mail }] : []),
    ],
  },
];

/** Payer tools, linked from the header and footer. */
export const PAYER_LINKS: SiteLink[] = [
  { to: '/scan', label: 'Scan to pay', description: 'Scan a merchant QR code with your camera.', icon: ScanLine },
  { to: '/qr', label: 'Show a payment QR', description: 'Display a merchant or payment QR code.', icon: QrCode },
];

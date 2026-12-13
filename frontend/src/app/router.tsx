import React from 'react';
import { Navigate, Outlet, createBrowserRouter } from 'react-router-dom';
import ProtectedRoute from '../components/layout/ProtectedRoute';
import { MERCHANT_ROLES, type Action } from '../lib/permissions';

const guard = (action: Action, el: React.ReactNode, isHome = false) => (
  <RequireAction action={action} isHome={isHome}>{el}</RequireAction>
);

const RootLayout: React.FC = () => <Outlet />;

// Lazy load pages for performance
const Login = React.lazy(() => import('../pages/auth/Login'));
const LandingPage = React.lazy(() => import('../pages/public/LandingPage'));
const PricingPage = React.lazy(() => import('../pages/public/PricingPage'));
const DashboardOverview = React.lazy(() => import('../pages/merchant/DashboardOverview'));
const QrTerminal = React.lazy(() => import('../pages/merchant/QrTerminal'));
const PaymentsList = React.lazy(() => import('../pages/merchant/PaymentsList'));
const PaymentDetails = React.lazy(() => import('../pages/merchant/PaymentDetails'));
const TransactionsList = React.lazy(() => import('../pages/merchant/TransactionsList'));
const RefundsList = React.lazy(() => import('../pages/merchant/RefundsList'));
const CrossBorder = React.lazy(() => import('../pages/merchant/CrossBorder'));
const Invoices = React.lazy(() => import('../pages/merchant/Invoices'));
const SettlementsList = React.lazy(() => import('../pages/merchant/SettlementsList'));
const ApiKeys = React.lazy(() => import('../pages/merchant/ApiKeys'));
const WebhooksList = React.lazy(() => import('../pages/merchant/WebhooksList'));
const NotificationsList = React.lazy(() => import('../pages/merchant/NotificationsList'));
const RiskDecisions = React.lazy(() => import('../pages/merchant/RiskDecisions'));
const KycOnboarding = React.lazy(() => import('../pages/merchant/kyc/KycOnboarding'));
const DisputesList = React.lazy(() => import('../pages/merchant/DisputesList'));
const DisputeDetails = React.lazy(() => import('../pages/merchant/DisputeDetails'));
const SettingsLayout = React.lazy(() => import('../pages/merchant/settings/SettingsLayout'));
// Dev-only pattern gallery; import.meta.env.DEV is false in production builds, so it is left out.
const PatternGallery = import.meta.env.DEV ? React.lazy(() => import('../pages/dev/PatternGallery')) : null;
const BusinessTab = React.lazy(() => import('../pages/merchant/settings/BusinessTab'));
const PaymentMethodsTab = React.lazy(() => import('../pages/merchant/settings/PaymentMethodsTab'));
const TeamTab = React.lazy(() => import('../pages/merchant/settings/TeamTab'));
const AcceptInvitation = React.lazy(() => import('../pages/auth/AcceptInvitation'));
const DeveloperDocs = React.lazy(() => import('../pages/merchant/DeveloperDocs'));
// Layouts load lazily too: payer pages (checkout, pay, QR) need neither the site header nor the app shell.
const PublicLayout = React.lazy(() => import('../layouts/PublicLayout'));
const MerchantLayout = React.lazy(() => import('../layouts/MerchantLayout'));
// Guards only merchant routes; it imports the whole merchant nav, so keep it out of the entry bundle.
const RequireAction = React.lazy(() => import('../components/layout/RequireAction').then((m) => ({ default: m.RequireAction })));
const AdminLayout = React.lazy(() => import('../layouts/AdminLayout'));
const AdminDashboard = React.lazy(() => import('../pages/admin/AdminDashboard'));
const MerchantsManagement = React.lazy(() => import('../pages/admin/MerchantsManagement'));
const MerchantDetailsAdmin = React.lazy(() => import('../pages/admin/MerchantDetailsAdmin'));
const ProvidersManagement = React.lazy(() => import('../pages/admin/ProvidersManagement'));
const ComplianceCases = React.lazy(() => import('../pages/admin/compliance/Cases'));
const ComplianceCase = React.lazy(() => import('../pages/admin/compliance/CaseDetail'));
const ScreeningLists = React.lazy(() => import('../pages/admin/compliance/Lists'));
const ComplianceRules = React.lazy(() => import('../pages/admin/compliance/Rules'));
const ComplianceReports = React.lazy(() => import('../pages/admin/compliance/Reports'));
const Administrators = React.lazy(() => import('../pages/admin/Administrators'));
const Approvals = React.lazy(() => import('../pages/admin/Approvals'));
const Returns = React.lazy(() => import('../pages/admin/Returns'));
const Schemes = React.lazy(() => import('../pages/admin/Schemes'));
const Liquidity = React.lazy(() => import('../pages/admin/Liquidity'));
const NetworkConfig = React.lazy(() => import('../pages/admin/NetworkConfig'));
const Countries = React.lazy(() => import('../pages/admin/Countries'));
const PriceList = React.lazy(() => import('../pages/admin/PriceList'));
const pricingSettings = () => import('../pages/admin/pricing/PricingSettings');
const PartnerCosts = React.lazy(() => pricingSettings().then((m) => ({ default: m.PartnerCosts })));
const RevenueShares = React.lazy(() => pricingSettings().then((m) => ({ default: m.RevenueShares })));
const FeeTaxes = React.lazy(() => pricingSettings().then((m) => ({ default: m.FeeTaxes })));
const Payables = React.lazy(() => import('../pages/admin/pricing/Payables'));
const CorridorKpis = React.lazy(() => import('../pages/admin/CorridorKpis'));
const RiskRules = React.lazy(() => import('../pages/admin/RiskRules'));
const ReconciliationBreaks = React.lazy(() => import('../pages/admin/reconciliation/Breaks'));
const ReconciliationBreak = React.lazy(() => import('../pages/admin/reconciliation/BreakDetail'));
const ReconciliationAccounts = React.lazy(() => import('../pages/admin/reconciliation/Accounts'));
const ReconciliationProof = React.lazy(() => import('../pages/admin/reconciliation/Proof'));
const SystemHealth = React.lazy(() => import('../pages/admin/SystemHealth'));
const AdminKycReview = React.lazy(() => import('../pages/admin/AdminKycReview'));
const AdminKycDetail = React.lazy(() => import('../pages/admin/AdminKycDetail'));

const OnlineCheckout = React.lazy(() => import('../pages/public/products/OnlineCheckout'));
const QrPayments = React.lazy(() => import('../pages/public/products/QrPayments'));
const FraudRadar = React.lazy(() => import('../pages/public/products/FraudRadar'));
const CoreLedger = React.lazy(() => import('../pages/public/products/CoreLedger'));
const Settlements = React.lazy(() => import('../pages/public/products/Settlements'));

const Enterprise = React.lazy(() => import('../pages/public/solutions/Enterprise'));
const Ecommerce = React.lazy(() => import('../pages/public/solutions/Ecommerce'));
const Saas = React.lazy(() => import('../pages/public/solutions/Saas'));
const Startups = React.lazy(() => import('../pages/public/solutions/Startups'));

const About = React.lazy(() => import('../pages/public/company/About'));

const ApiReference = React.lazy(() => import('../pages/public/docs/ApiReference'));
const Quickstart = React.lazy(() => import('../pages/public/docs/Quickstart'));
const Sdks = React.lazy(() => import('../pages/public/docs/Sdks'));
const Sandbox = React.lazy(() => import('../pages/public/docs/Sandbox'));
const Webhooks = React.lazy(() => import('../pages/public/docs/Webhooks'));
const DocsLanding = React.lazy(() => import('../pages/public/docs/DocsLanding'));

const Contact = React.lazy(() => import('../pages/public/Contact'));

const Mock3dsChallenge = React.lazy(() => import('../pages/public/Mock3dsChallenge'));

const Unauthorized = React.lazy(() => import('../pages/Unauthorized'));
const NotFound = React.lazy(() => import('../pages/system/NotFound'));

import { RouteErrorBoundary } from '../components/common/RouteErrorBoundary';
import { PayerPage } from './PayerPage';

export const router = createBrowserRouter([
  {
    element: <RootLayout />,
    errorElement: <RouteErrorBoundary />,
    children: [
      { path: '/unauthorized', element: <Unauthorized /> },
      // Standalone Clean Mobile-First Customer QR, Pay, Scanner & Checkout Pages (No Website Header/Footer)
      // Payer pages are their own entry (pay.html); a link to one inside the app loads it for real.
      ...['/checkout/*', '/pay/*', '/qr', '/qr/*', '/scan', '/qr-scan'].map((path) => ({ path, element: <PayerPage /> })),
      {
        path: '/',
        element: <PublicLayout />,
    errorElement: <RouteErrorBoundary />,
    children: [
      { index: true, element: <LandingPage /> },
      { path: 'pricing', element: <PricingPage /> },
      { path: 'mock-issuer/3ds2/challenge', element: <Mock3dsChallenge /> },
      
      { path: 'products/checkout', element: <OnlineCheckout /> },
      { path: 'products/qr-payments', element: <QrPayments /> },
      { path: 'products/radar', element: <FraudRadar /> },
      { path: 'products/ledger', element: <CoreLedger /> },
      { path: 'products/settlements', element: <Settlements /> },
      
      { path: 'solutions/enterprise', element: <Enterprise /> },
      { path: 'solutions/ecommerce', element: <Ecommerce /> },
      { path: 'solutions/saas', element: <Saas /> },
      { path: 'solutions/startups', element: <Startups /> },
      
      { path: 'company/about', element: <About /> },
      
      { path: 'docs', element: <DocsLanding /> },
      { path: 'docs/api', element: <ApiReference /> },
      { path: 'docs/quickstart', element: <Quickstart /> },
      { path: 'docs/sdks', element: <Sdks /> },
      { path: 'docs/sandbox', element: <Sandbox /> },
      { path: 'docs/webhooks', element: <Webhooks /> },
      
      { path: 'contact', element: <Contact /> },
    ],
  },
  { path: '/login', element: <Login />, errorElement: <RouteErrorBoundary /> },
  { path: '/invite/:token', element: <AcceptInvitation />, errorElement: <RouteErrorBoundary /> },
  
  // Super Admin Routes
  {
    path: '/admin',
    element: (
      <ProtectedRoute platformAdmin>
        <AdminLayout />
      </ProtectedRoute>
    ),
    errorElement: <RouteErrorBoundary />,
    children: [
      { index: true, element: <AdminDashboard /> },
      { path: 'merchants', element: <MerchantsManagement /> },
      { path: 'merchants/:id', element: <MerchantDetailsAdmin /> },
      { path: 'providers', element: <ProvidersManagement /> },
      { path: 'approvals', element: <Approvals /> },
      { path: 'returns', element: <Returns /> },
      { path: 'schemes', element: <Schemes /> },
      { path: 'corridors', element: <NetworkConfig /> },
      { path: 'team', element: <Administrators /> },
      { path: 'liquidity', element: <Liquidity /> },
      { path: 'compliance', element: <ComplianceCases /> },
      { path: 'compliance/cases/:id', element: <ComplianceCase /> },
      { path: 'compliance/lists', element: <ScreeningLists /> },
      { path: 'compliance/rules', element: <ComplianceRules /> },
      { path: 'compliance/reports', element: <ComplianceReports /> },
      { path: 'countries', element: <Countries /> },
      { path: 'pricing', element: <PriceList /> },
      { path: 'pricing/costs', element: <PartnerCosts /> },
      { path: 'pricing/shares', element: <RevenueShares /> },
      { path: 'pricing/taxes', element: <FeeTaxes /> },
      { path: 'pricing/owed', element: <Payables /> },
      { path: 'kpis', element: <CorridorKpis /> },
      { path: 'risk', element: <RiskRules /> },
      { path: 'reconciliation', element: <ReconciliationBreaks /> },
      { path: 'reconciliation/breaks/:id', element: <ReconciliationBreak /> },
      { path: 'reconciliation/accounts', element: <ReconciliationAccounts /> },
      { path: 'reconciliation/proof', element: <ReconciliationProof /> },
      { path: 'health', element: <SystemHealth /> },
      { path: 'kyc', element: <AdminKycReview /> },
      { path: 'kyc/:id', element: <AdminKycDetail /> },
      
      // Global Ledger reused views
      { path: 'payments', element: <PaymentsList /> },
      { path: 'transactions', element: <TransactionsList /> },
      { path: 'refunds', element: <RefundsList /> },
      { path: 'disputes', element: <DisputesList /> },
      { path: 'settlements', element: <SettlementsList /> },
    ],
  },

  // Merchant / Developer Routes
  {
    path: '/dashboard',
    element: (
      <ProtectedRoute allowedRoles={MERCHANT_ROLES}>
        <MerchantLayout />
      </ProtectedRoute>
    ),
    errorElement: <RouteErrorBoundary />,
    children: [
      { index: true, element: guard('payments.read', <DashboardOverview />, true) },
      { path: 'payments', element: guard('payments.read', <PaymentsList />) },
      { path: 'payments/:id', element: guard('payments.read', <PaymentDetails />) },
      { path: 'qr-terminal', element: guard('payments.read', <QrTerminal />) },
      { path: 'transactions', element: guard('payments.read', <TransactionsList />) },
      { path: 'refunds', element: guard('payments.read', <RefundsList />) },
      { path: 'settlements', element: guard('balances.read', <SettlementsList />) },
      { path: 'cross-border', element: guard('payments.read', <CrossBorder />) },
      { path: 'invoices', element: guard('balances.read', <Invoices />) },
      { path: 'api-keys', element: guard('apikeys.manage', <ApiKeys />) },
      { path: 'webhooks', element: guard('webhooks.manage', <WebhooksList />) },
      { path: 'webhooks/deliveries', element: <Navigate to="/dashboard/webhooks" replace /> },
      { path: 'developers', element: guard('developers.read', <DeveloperDocs />) },
      { path: 'notifications', element: guard('notifications.read', <NotificationsList />) },
      { path: 'risk', element: guard('risk.read', <RiskDecisions />) },
      { path: 'kyc', element: guard('kyc.manage', <KycOnboarding />) },
      { path: 'disputes', element: guard('payments.read', <DisputesList />) },
      { path: 'disputes/:id', element: guard('payments.read', <DisputeDetails />) },
      { 
        path: 'settings', 
        element: guard('settings.manage', <SettingsLayout />),
        children: [
          { index: true, element: <Navigate to="business" replace /> },
          { path: 'business', element: <BusinessTab /> },
          { path: 'general', element: <Navigate to="../business" replace /> },
          { path: 'payment-methods', element: <PaymentMethodsTab /> },
          { path: 'team', element: guard('team.manage', <TeamTab />) },
        ]
      },
    ],
  },
  ...(PatternGallery ? [{ path: 'dev/patterns', element: <PatternGallery /> }] : []),
  // Catch-all
  { path: '*', element: <NotFound /> },
    ],
  },
]);

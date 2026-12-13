import { C, DocSection, DocsPage } from '@/components/public/DocsPage';

const OUTCOMES = [
  ['0', 'declined.'],
  ['7', 'declined, not enough money.'],
  ['9', 'never answers. The payment fails when its time is up.'],
  ['6', 'pays after a minute.'],
  ['5', 'the answer is lost (UNKNOWN), but the payment goes through. Do not charge again.'],
  ['4', 'pays, but refuses a later refund.'],
];

export default function Sandbox() {
  return (
    <DocsPage title="Sandbox" lead="Test mode runs the whole payment flow without real money.">
      <DocSection title="Test keys and data">
        <p>
          Requests made with a <C>sk_test_</C> key create test payments. They never reach a real wallet and are kept apart from live data: switch the dashboard to
          test mode to see them.
        </p>
      </DocSection>
      <DocSection title="Outcomes">
        <p>
          Every wallet of every country is simulated. A payment inside your own country succeeds straight away. When the payer is abroad, the last digit of their
          phone number picks what happens; the number must be valid in that country.
        </p>
        <ul className="list-disc space-y-1 pl-5">
          {OUTCOMES.map(([digit, what]) => (
            <li key={digit}>
              <C>{digit}</C>: {what}
            </li>
          ))}
          <li>any other digit: pays.</li>
        </ul>
        <p>As with real wallets, the first answer for a payer abroad is <C>PENDING</C>. The result comes by webhook, within a few minutes.</p>
      </DocSection>
      <DocSection title="Going live">
        <p>
          After your business is verified, replace <C>sk_test_</C> with <C>sk_live_</C> and add a live webhook endpoint. Nothing else changes.
        </p>
      </DocSection>
    </DocsPage>
  );
}

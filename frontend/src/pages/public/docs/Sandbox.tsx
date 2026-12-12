import { C, DocSection, DocsPage } from '@/components/public/DocsPage';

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
        <p>Domestic test payments succeed straight away, so you can build the happy path first.</p>
        <p>
          Where your gateway has sandbox providers set up (for cross-border corridors), the last digit of the payer’s phone number picks the outcome:
        </p>
        <ul className="list-disc space-y-1 pl-5">
          <li>
            ends in <C>0</C>: declined (<C>FAILED</C>);
          </li>
          <li>
            ends in <C>9</C>: never completes (stays <C>PENDING</C>), to test timeouts;
          </li>
          <li>any other digit: succeeds.</li>
        </ul>
      </DocSection>
      <DocSection title="Going live">
        <p>
          After your business is verified, replace <C>sk_test_</C> with <C>sk_live_</C> and add a live webhook endpoint. Nothing else changes.
        </p>
      </DocSection>
    </DocsPage>
  );
}

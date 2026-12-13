import { PageHeader } from '@/components/patterns';
import TeamTab from '../merchant/settings/TeamTab';

export default function Administrators() {
  return (
    <>
      <PageHeader title="Administrators" description="Who can open this console." />
      <TeamTab platform />
    </>
  );
}

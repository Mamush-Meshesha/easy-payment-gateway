import toast from 'react-hot-toast';
import type { MaybeApproval } from '@/services/api/adminApi';

/** Says whether a change was made, or waits for a second administrator. */
export function saidDone(answer: MaybeApproval, done: string) {
  toast.success(answer?.approvalId ? 'Sent for approval. Another administrator has to approve it.' : done);
}

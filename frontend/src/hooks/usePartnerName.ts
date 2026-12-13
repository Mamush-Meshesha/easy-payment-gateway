import { useGetProvidersQuery } from '@/services/api/adminApi';

/** A partner's name by its code. A bank is known by its BIC, which stays as it is. */
export function usePartnerName() {
  const { data } = useGetProvidersQuery();
  return (code: string) => data?.find((p) => p.code === code)?.name ?? code;
}

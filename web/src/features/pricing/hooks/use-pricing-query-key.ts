import { useAuthStore } from '@/stores/auth-store'

// Preserve the query prefix for invalidation, but never reuse a customer's
// rates or performance data after their account or group changes.
export function usePricingQueryKey(key: readonly unknown[]) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const group = useAuthStore((state) => state.auth.user?.group)
  return userId == null ? key : [...key, userId, group]
}

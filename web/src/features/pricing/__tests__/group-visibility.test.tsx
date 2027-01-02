import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, renderHook, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { usePricingData } from '../hooks/use-pricing-data'

afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
})

it.each([
  [
    'the same member changes group',
    { id: 8, role: 1, username: 'member', group: 'default' },
  ],
  [
    'a different account signs in',
    { id: 9, role: 1, username: 'other', group: 'default' },
  ],
  ['the member signs out', null],
] as const)(
  'drops the previous private rate immediately when %s',
  async (_, nextUser) => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0 } },
    })
    client.setQueryData(['status'], {})
    const member = { id: 8, role: 1, username: 'member', group: 'private' }
    const setUser = useAuthStore.getState().auth.setUser
    setUser(member)
    const privateQuote = {
      success: true,
      data: [],
      vendors: [],
      group_ratio: { default: 1, private: 0.6 },
    }
    const publicQuote = { ...privateQuote, group_ratio: { default: 1 } }
    vi.spyOn(api, 'get')
      .mockResolvedValueOnce({ data: privateQuote })
      .mockResolvedValue({ data: publicQuote })
    const { result } = renderHook(() => usePricingData(), {
      wrapper: ({ children }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    })
    await waitFor(() => expect(result.current.groupRatio.private).toBe(0.6))
    act(() => setUser(nextUser))
    expect(result.current.groupRatio).not.toHaveProperty('private')
    await waitFor(() => expect(result.current.groupRatio.default).toBe(1))
  }
)

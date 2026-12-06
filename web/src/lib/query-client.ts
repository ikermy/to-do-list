import { QueryClient } from '@tanstack/svelte-query'

/**
 * A single application-wide QueryClient. Passed explicitly to createQuery /
 * createMutation so no provider component is required.
 */
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})

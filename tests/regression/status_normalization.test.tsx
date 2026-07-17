import { describe, it, expect, vi, beforeEach } from 'vitest'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'

// Regression guard for the 2026-07-13 portal↔backend bugs (memory: portal_backend_bugs):
//   (1) status-name mismatch — the chaincode emits PAYMENT_COMPLETE / PAYMENT_ORDERED /
//       VALIDATION_COMPLETE, but the portal types/badges use PAYMENT_COMPLETED /
//       PAYMENT_ORDER_ISSUED / ALL_VALIDATIONS_COMPLETE. Without normalization the
//       status badge fell through to a blank/unknown state.
//   (2) "white-screen" — the chaincode uses totalDeclaredHa / requestedSchemes /
//       submissionYear; the components call .toFixed()/.map() on the portal-named
//       fields (totalDeclaredHectares / schemes / subsidyYear). Unmapped → undefined →
//       runtime crash → white screen.
// Both are fixed by the mapApplication adapter, exercised here through the public
// useApplications hook (per the "don't export just to test" rule), the same
// mock-./client approach as eae_duplicate_year.test.tsx.

const getMock = vi.fn()
vi.mock('../../frontends/farmer-portal/src/api/client', () => ({
  apiClient: { get: (...args: unknown[]) => getMock(...args), post: vi.fn() },
  MOCK_MODE: false,
  createOrgClient: vi.fn(),
}))

const { useApplications } = await import('../../frontends/farmer-portal/src/api/farmer')

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return <QueryClientProvider client={qc}>{children}</QueryClientProvider>
}

describe('regression (portal↔backend, 2026-07-13): application adapter', () => {
  beforeEach(() => getMock.mockReset())

  it('normalizes chaincode status names to the portal enum', async () => {
    getMock.mockResolvedValueOnce({
      data: [
        { applicationId: 'A1', farmerId: '123456789', status: 'PAYMENT_COMPLETE' },
        { applicationId: 'A2', farmerId: '123456789', status: 'PAYMENT_ORDERED' },
        { applicationId: 'A3', farmerId: '123456789', status: 'VALIDATION_COMPLETE' },
      ],
    })
    const { result } = renderHook(() => useApplications('123456789'), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))

    const byId = Object.fromEntries((result.current.data ?? []).map((a) => [a.applicationId, a.status]))
    expect(byId.A1).toBe('PAYMENT_COMPLETED')
    expect(byId.A2).toBe('PAYMENT_ORDER_ISSUED')
    expect(byId.A3).toBe('ALL_VALIDATIONS_COMPLETE')
  })

  it('maps chaincode field names so components never hit undefined (white-screen guard)', async () => {
    getMock.mockResolvedValueOnce({
      data: [
        {
          applicationId: 'A1',
          farmerId: '123456789',
          submissionYear: 2026, // chaincode name (portal: subsidyYear)
          totalDeclaredHa: 12.5, // chaincode name (portal: totalDeclaredHectares)
          requestedSchemes: ['BISS', 'ECO'], // chaincode name (portal: schemes)
        },
      ],
    })
    const { result } = renderHook(() => useApplications('123456789'), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))

    const app = result.current.data![0]
    expect(app.subsidyYear).toBe(2026)
    expect(app.totalDeclaredHectares).toBe(12.5)
    expect(app.schemes).toEqual(['BISS', 'ECO'])
    // These would each throw in a component if left undefined:
    expect(() => app.totalDeclaredHectares.toFixed(2)).not.toThrow()
    expect(() => app.schemes.join(', ')).not.toThrow()
  })

  it('unwraps a rich-query {key,value} row and defaults missing fields', async () => {
    getMock.mockResolvedValueOnce({
      data: [{ key: 'APPLICATION::A1', value: { applicationId: 'A1', farmerId: '123456789' } }],
    })
    const { result } = renderHook(() => useApplications('123456789'), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))

    const app = result.current.data![0]
    expect(app.applicationId).toBe('A1')
    // Missing → safe defaults, never undefined.
    expect(app.totalDeclaredHectares).toBe(0)
    expect(app.schemes).toEqual([])
    expect(app.status).toBe('SUBMITTED')
  })
})

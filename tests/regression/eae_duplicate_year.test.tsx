import { describe, it, expect, vi, beforeEach } from 'vitest'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'

// Κλειδώνει το bugfix του commit d4aad59: όταν το backend/chaincode απορρίπτει
// μια ΕΑΕ επειδή ο αγρότης έχει ήδη ενεργή αίτηση για το ίδιο έτος, το portal
// πρέπει να δείξει ΦΙΛΙΚΟ ελληνικό μήνυμα αντί για το ωμό axios/chaincode error.
// Το ./client mockάρεται ΓΙΑ ΝΑ ΜΗΝ χρειάζεται ζωντανό backend — το ίδιο path
// (../../frontends/farmer-portal/src/api/client) που κάνει import το testαρισμένο
// farmer.ts, ώστε το mock να «πιάσει» το ΙΔΙΟ module resolution.
const postMock = vi.fn()
vi.mock('../../frontends/farmer-portal/src/api/client', () => ({
  apiClient: { post: (...args: unknown[]) => postMock(...args), get: vi.fn() },
  MOCK_MODE: false,
  createOrgClient: vi.fn(),
}))

const { useSubmitApplication } = await import('../../frontends/farmer-portal/src/api/farmer')
const { useAuthStore } = await import('../../frontends/farmer-portal/src/store/auth')

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  return <QueryClientProvider client={qc}>{children}</QueryClientProvider>
}

describe('regression (commit d4aad59): duplicate ΕΑΕ ίδιου έτους', () => {
  beforeEach(() => {
    postMock.mockReset()
    // submitSelfCustody() διαβάζει cert/afm από το store πριν καν φτάσει στο δίκτυο.
    useAuthStore.setState({ cert: 'FAKE-CERT-PEM', afm: '123456789' })
  })

  it('μετατρέπει το on-chain "already has an active" σε φιλικό ελληνικό μήνυμα', async () => {
    postMock.mockRejectedValueOnce({
      isAxiosError: true,
      response: {
        data: { error: 'farmer 123456789 already has an active application for year 2026' },
      },
      message: 'Request failed with status code 400',
    })

    const { result } = renderHook(() => useSubmitApplication(), { wrapper })

    result.current.mutate({
      farmerId: '123456789',
      subsidyYear: 2026,
      schemes: ['BISS'],
      parcels: [{ parcelId: 'P1', declaredHectares: 1.5, landType: 'ARABLE', municipality: 'Λάρισα' }],
    })

    await waitFor(() => expect(result.current.isError).toBe(true))

    expect(result.current.error?.message).toBe(
      'Έχετε ήδη ενεργή Ενιαία Αίτηση Ενίσχυσης για το έτος 2026. Μπορείτε να υποβάλετε νέα μόνο αφού ακυρωθεί η προηγούμενη.',
    )
    // Μόνο το πρώτο βήμα (prepare) χρειάστηκε — δεν προχώρησε σε endorse/submit.
    expect(postMock).toHaveBeenCalledTimes(1)
  })

  it('δείχνει το γενικό μήνυμα αποτυχίας για ΑΛΛΑ σφάλματα (δεν μπερδεύει το pattern)', async () => {
    postMock.mockRejectedValueOnce({
      isAxiosError: true,
      response: { data: { error: 'endorsement failed: peer unavailable' } },
      message: 'Request failed with status code 500',
    })

    const { result } = renderHook(() => useSubmitApplication(), { wrapper })

    result.current.mutate({
      farmerId: '123456789',
      subsidyYear: 2026,
      schemes: ['BISS'],
      parcels: [{ parcelId: 'P1', declaredHectares: 1.5, landType: 'ARABLE', municipality: 'Λάρισα' }],
    })

    await waitFor(() => expect(result.current.isError).toBe(true))

    expect(result.current.error?.message).toBe(
      'Η υποβολή δεν ολοκληρώθηκε. Δοκιμάστε ξανά σε λίγο ή επικοινωνήστε με την υποστήριξη.',
    )
  })
})

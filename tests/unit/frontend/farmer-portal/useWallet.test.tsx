import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { renderHook, waitFor, act } from '@testing-library/react'

// Ίδιο pattern με tests/regression/eae_duplicate_year.test.tsx: mockάρουμε το
// './client' module path που κάνει import το useWallet, ώστε να μη χρειάζεται
// ζωντανό backend.
const postMock = vi.fn()
vi.mock('../../../../frontends/farmer-portal/src/api/client', () => ({
  apiClient: { post: (...args: unknown[]) => postMock(...args), get: vi.fn() },
  MOCK_MODE: false,
  createOrgClient: vi.fn(),
}))

const buildCSRMock = vi.fn()
const storeCertMock = vi.fn()
let installed = true
vi.mock('../../../../frontends/farmer-portal/src/api/wallet', () => ({
  isWalletInstalled: () => installed,
  wallet: {
    buildCSR: (...args: unknown[]) => buildCSRMock(...args),
    storeCert: (...args: unknown[]) => storeCertMock(...args),
  },
}))

const { useWallet } = await import('../../../../frontends/farmer-portal/src/hooks/useWallet')
const { useAuthStore } = await import('../../../../frontends/farmer-portal/src/store/auth')

describe('useWallet', () => {
  beforeEach(() => {
    postMock.mockReset()
    buildCSRMock.mockReset()
    storeCertMock.mockReset()
    installed = true
    useAuthStore.setState({ cert: null, farmerId: null, afm: null, isEnrolled: false })
  })

  afterEach(() => {
    installed = true
  })

  it('rejects enrollment when the extension is not installed, with a Greek error', async () => {
    installed = false
    const { result } = renderHook(() => useWallet())

    await act(async () => {
      await expect(result.current.enroll('secret', '900000005')).rejects.toThrow()
    })

    expect(result.current.error).toMatch(/ΟΠΕΚΕΠΕ Wallet extension/)
    expect(buildCSRMock).not.toHaveBeenCalled()
  })

  it('humanizes a "password mismatch" backend error into a friendly Greek message', async () => {
    buildCSRMock.mockResolvedValue({ csrPEM: 'CSR' })
    postMock.mockRejectedValue({
      isAxiosError: true,
      response: { data: { error: 'Password mismatch: crypto/bcrypt: hashedPassword is not the hash' } },
      message: 'Request failed with status code 401',
    })

    const { result } = renderHook(() => useWallet())

    await act(async () => {
      await expect(result.current.enroll('wrong-secret', '900000005')).rejects.toBeTruthy()
    })

    expect(result.current.error).toBe(
      'Λανθασμένος κωδικός εγγραφής. Ελέγξτε το email έγκρισης και δοκιμάστε ξανά.',
    )
  })

  it('humanizes an undecoded-JSON backend error into a generic Greek message', async () => {
    buildCSRMock.mockResolvedValue({ csrPEM: 'CSR' })
    postMock.mockRejectedValue({
      isAxiosError: true,
      response: { data: { error: 'invalid CA response: json: cannot unmarshal object into Go struct' } },
      message: 'Request failed with status code 500',
    })

    const { result } = renderHook(() => useWallet())

    await act(async () => {
      await expect(result.current.enroll('secret', '900000005')).rejects.toBeTruthy()
    })

    expect(result.current.error).toBe(
      'Η Αρχή Πιστοποίησης δεν αποκρίθηκε σωστά. Δοκιμάστε ξανά σε λίγο.',
    )
  })

  it('on success, builds the CSR, stores the returned cert, and reflects the enrolled identity', async () => {
    buildCSRMock.mockResolvedValue({ csrPEM: 'CSR-PEM' })
    postMock.mockResolvedValue({ data: { cert: 'CERT-PEM', mspId: 'FarmersMSP' } })
    storeCertMock.mockResolvedValue({ success: true })

    const { result } = renderHook(() => useWallet())

    await act(async () => {
      await result.current.enroll('good-secret', '900000005')
    })

    expect(buildCSRMock).toHaveBeenCalledWith('900000005')
    expect(postMock).toHaveBeenCalledWith('/api/farmer/enroll', {
      afm: '900000005',
      secret: 'good-secret',
      csr: 'CSR-PEM',
    })
    expect(storeCertMock).toHaveBeenCalledWith('CERT-PEM', '900000005', 'FarmersMSP')
    await waitFor(() => expect(result.current.error).toBeNull())
    expect(useAuthStore.getState().cert).toBe('CERT-PEM')
    expect(useAuthStore.getState().farmerId).toBe('900000005')
  })

  it('clearError resets the error state', async () => {
    installed = false
    const { result } = renderHook(() => useWallet())

    await act(async () => {
      await expect(result.current.enroll('secret', '900000005')).rejects.toThrow()
    })
    expect(result.current.error).not.toBeNull()

    act(() => {
      result.current.clearError()
    })
    expect(result.current.error).toBeNull()
  })
})

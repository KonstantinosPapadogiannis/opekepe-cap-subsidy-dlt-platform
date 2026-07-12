import { useState, useEffect, useCallback } from 'react'
import axios from 'axios'
import { useAuthStore } from '../store/auth'
import { apiClient } from '../api/client'
import { wallet, isWalletInstalled } from '../api/wallet'

interface UseWalletReturn {
  isExtensionInstalled: boolean
  isEnrolled: boolean
  isLoading: boolean
  error: string | null
  enroll: (enrollmentSecret: string, afm: string) => Promise<void>
  clearError: () => void
}

function errMessage(err: unknown): string {
  if (axios.isAxiosError(err)) {
    return (err.response?.data as { error?: string })?.error ?? err.message
  }
  return err instanceof Error ? err.message : 'Σφάλμα εγγραφής'
}

/**
 * useWallet drives farmer enrollment against the self-custody ΟΠΕΚΕΠΕ Wallet
 * extension (FarmersMSP). The private key is generated and kept inside the
 * extension; we only relay a CSR to the enrollment proxy and store the issued
 * certificate back in the extension. There is no software-wallet fallback — real
 * self-custody requires the extension.
 */
export function useWallet(): UseWalletReturn {
  const { setCert, setFarmer, isEnrolled } = useAuthStore()
  const [isExtensionInstalled, setInstalled] = useState<boolean>(isWalletInstalled())
  const [isLoading, setIsLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setInstalled(isWalletInstalled())
    const onReady = () => setInstalled(true)
    window.addEventListener('opekepe-wallet-ready', onReady)
    return () => window.removeEventListener('opekepe-wallet-ready', onReady)
  }, [])

  const enroll = useCallback(
    async (enrollmentSecret: string, afm: string) => {
      setIsLoading(true)
      setError(null)
      try {
        if (!isWalletInstalled()) {
          throw new Error(
            'Απαιτείται το ΟΠΕΚΕΠΕ Wallet extension για ασφαλή εγγραφή (self-custody).',
          )
        }
        // 1) Generate the key + CSR inside the extension (private key never leaves it).
        const { csrPEM } = await wallet.buildCSR(afm)
        // 2) The enrollment proxy forwards the CSR to the FarmersMSP CA → X.509 cert.
        const { data } = await apiClient.post('/api/farmer/enroll', {
          afm,
          secret: enrollmentSecret,
          csr: csrPEM,
        })
        // 3) Store the issued cert in the extension keystore.
        await wallet.storeCert(data.cert, afm, data.mspId ?? 'FarmersMSP')
        // 4) Reflect the enrolled identity in the app.
        setCert(data.cert)
        setFarmer(afm, afm)
      } catch (err) {
        setError(errMessage(err))
        throw err
      } finally {
        setIsLoading(false)
      }
    },
    [setCert, setFarmer],
  )

  const clearError = useCallback(() => setError(null), [])

  return { isExtensionInstalled, isEnrolled, isLoading, error, enroll, clearError }
}

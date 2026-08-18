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

/**
 * Οι απαντήσεις σφάλματος του backend/CA (Go, JSON, bcrypt κ.λπ.) δεν πρέπει να
 * φτάνουν ως έχουν στον αγρότη — π.χ. "invalid CA response: json: cannot
 * unmarshal..." ή "Password mismatch: crypto/bcrypt: ...". Αντικαθίστανται με
 * σαφή, ενεργήσιμα μηνύματα στα ελληνικά· ό,τι δεν αναγνωρίζεται πέφτει σε ένα
 * γενικό, ήδη φιλικό fallback.
 */
function humanizeEnrollError(raw: string): string {
  const s = raw.toLowerCase()
  if (s.includes('password mismatch') || s.includes('authentication failure')) {
    return 'Λανθασμένος κωδικός εγγραφής. Ελέγξτε το email έγκρισης και δοκιμάστε ξανά.'
  }
  if (s.includes('unreachable') || s.includes('invalid ca response')) {
    return 'Η Αρχή Πιστοποίησης δεν αποκρίθηκε σωστά. Δοκιμάστε ξανά σε λίγο.'
  }
  if (s.includes('undecodable certificate')) {
    return 'Το πιστοποιητικό που εκδόθηκε δεν ήταν έγκυρο. Δοκιμάστε ξανά.'
  }
  if (/json:|go struct|cannot unmarshal/i.test(raw)) {
    return 'Παρουσιάστηκε απρόσμενο σφάλμα κατά την έκδοση του πιστοποιητικού. Δοκιμάστε ξανά.'
  }
  return raw
}

function errMessage(err: unknown): string {
  const raw = axios.isAxiosError(err)
    ? ((err.response?.data as { error?: string })?.error ?? err.message)
    : err instanceof Error
      ? err.message
      : 'Σφάλμα εγγραφής'
  return humanizeEnrollError(raw)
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
        // 5) Το Taxisnet token δεν χρειάζεται πια — και δεν πρέπει να μείνει.
        //
        // Υπήρχε για να καλύψει τον πολίτη ΟΣΟ δεν είχε πιστοποιητικό: ο connector
        // δέχεται και τα δύο ως απόδειξη ΑΦΜ (farmer_session.go::afmFor). Από αυτή
        // τη γραμμή και μετά υπάρχει το ισχυρότερο — κλειδί που κρατά μόνο ο
        // αγρότης — οπότε το ασθενέστερο, που έμενε ζωντανό στην καρτέλα για την
        // υπόλοιπη ώρα του, είναι σκέτη επιπλέον επιφάνεια χωρίς κανένα όφελος.
        useAuthStore.getState().clearTaxisnet()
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

import { useEffect, useState, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { Lock, KeyRound, Puzzle, ArrowUpRight, RefreshCw } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { wallet } from '../api/wallet'
import type { WalletStatus } from '../api/wallet'
import { useAuthStore } from '../store/auth'

/**
 * Login is a WAITING screen, not a PIN prompt. Locking/unlocking lives entirely in
 * the wallet extension now, so here we only guide the farmer to unlock in the popup
 * and advance automatically the moment the extension reports an unlocked session.
 */
export default function Login() {
  const navigate = useNavigate()
  const { isEnrolled, isUnlocked, setUnlocked, startSession } = useAuthStore()
  const [status, setStatus] = useState<WalletStatus | null>(null)
  const [checking, setChecking] = useState(false)

  const refresh = useCallback(async () => {
    setChecking(true)
    try {
      const s = await wallet.getStatus()
      setStatus(s)
      if (s.isEnrolled && s.isLocked === false) setUnlocked(true)
    } catch {
      setStatus(null)
    } finally {
      setChecking(false)
    }
  }, [setUnlocked])

  // Poll the extension while we wait for the farmer to unlock in the popup.
  useEffect(() => {
    refresh()
    const id = window.setInterval(refresh, 2000)
    return () => window.clearInterval(id)
  }, [refresh])

  // Wallet unlocked → open the portal session and enter the dashboard.
  useEffect(() => {
    if (isUnlocked) {
      startSession()
      navigate('/dashboard')
    }
  }, [isUnlocked, startSession, navigate])

  if (!isEnrolled && status && !status.isEnrolled) {
    return (
      <OrgLayout orgId="farmer" pageTitle="Είσοδος">
        <div className="max-w-md mx-auto">
          <Card>
            <div className="text-center py-6 space-y-4">
              <div className="w-14 h-14 mx-auto rounded-full bg-gray-100 flex items-center justify-center">
                <Puzzle size={26} className="text-gray-400" />
              </div>
              <h2 className="text-xl font-bold text-gray-900">Δεν βρέθηκε πορτοφόλι</h2>
              <p className="text-sm text-gray-500">Δεν υπάρχει ψηφιακό πιστοποιητικό σε αυτόν τον browser. Ξεκινήστε από την εγγραφή.</p>
              <Button orgColor="#33691E" fullWidth onClick={() => navigate('/register')}>Εγγραφή αγρότη</Button>
            </div>
          </Card>
        </div>
      </OrgLayout>
    )
  }

  const needsPin = status?.isEnrolled && status?.hasPin === false

  return (
    <OrgLayout orgId="farmer" pageTitle="Είσοδος">
      <div className="max-w-md mx-auto space-y-4">
        <Card>
          <div className="space-y-5 py-2">
            <div className="flex items-center gap-3">
              <div className="w-12 h-12 rounded-xl bg-green-50 flex items-center justify-center shrink-0">
                {needsPin ? <KeyRound size={24} className="text-green-700" /> : <Lock size={24} className="text-green-700" />}
              </div>
              <div>
                <h2 className="text-lg font-bold text-gray-900">
                  {needsPin ? 'Ολοκληρώστε στην επέκταση' : 'Το πορτοφόλι είναι κλειδωμένο'}
                </h2>
                <p className="text-sm text-gray-500">
                  {needsPin
                    ? 'Ορίστε PIN μέσα στο ΟΠΕΚΕΠΕ Wallet για να ενεργοποιηθεί.'
                    : 'Ξεκλειδώστε το μέσα από το ΟΠΕΚΕΠΕ Wallet.'}
                </p>
              </div>
            </div>

            <div className="bg-gray-50 border border-gray-200 rounded-xl p-4">
              <div className="flex items-start gap-3">
                <div className="flex items-center gap-1 text-green-700 shrink-0">
                  <Puzzle size={18} />
                  <ArrowUpRight size={14} />
                </div>
                <ol className="text-sm text-gray-600 space-y-1.5 list-decimal list-inside">
                  <li>Πατήστε το εικονίδιο <strong>ΟΠΕΚΕΠΕ Wallet</strong> στη γραμμή επεκτάσεων (πάνω δεξιά).</li>
                  <li>{needsPin ? 'Ορίστε το PIN ασφαλείας σας.' : 'Εισάγετε το PIN σας και πατήστε «Ξεκλείδωμα».'}</li>
                  <li>Επιστρέψτε εδώ — θα συνδεθείτε αυτόματα.</li>
                </ol>
              </div>
            </div>

            <div className="flex items-center justify-center gap-2 text-sm text-gray-400">
              <RefreshCw size={14} className={checking ? 'animate-spin' : ''} />
              Αναμονή για ξεκλείδωμα…
            </div>

            <Button variant="secondary" fullWidth onClick={refresh} loading={checking} icon={<RefreshCw size={15} />}>
              Έλεγχος τώρα
            </Button>
          </div>
        </Card>

        {!status && (
          <Alert variant="warning" title="Η επέκταση δεν αποκρίνεται">
            Ανοίξτε το εικονίδιο του ΟΠΕΚΕΠΕ Wallet για να «ξυπνήσει» και δοκιμάστε «Έλεγχος τώρα».
          </Alert>
        )}
      </div>
    </OrgLayout>
  )
}

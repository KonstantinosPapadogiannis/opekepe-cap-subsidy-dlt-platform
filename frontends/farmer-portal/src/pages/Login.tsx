import { useEffect, useState, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { Lock, KeyRound, Puzzle, RefreshCw } from 'lucide-react'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { wallet } from '../api/wallet'
import type { WalletStatus } from '../api/wallet'
import { useAuthStore } from '../store/auth'

/**
 * Οθόνη αναμονής: το κλείδωμα/ξεκλείδωμα γίνεται μόνο στην επέκταση ΟΠΕΚΕΠΕ
 * Wallet — εδώ καθοδηγούμε και προχωράμε αυτόματα μόλις ξεκλειδώσει.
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

  useEffect(() => {
    // setTimeout(…, 0) defers the immediate check to a callback (same mechanism
    // as the interval ticks below) instead of calling refresh synchronously in
    // the effect body, which would trigger cascading renders before paint.
    const initial = window.setTimeout(refresh, 0)
    const id = window.setInterval(refresh, 1200)
    return () => {
      window.clearTimeout(initial)
      window.clearInterval(id)
    }
  }, [refresh])

  useEffect(() => {
    if (isUnlocked) {
      startSession()
      navigate('/dashboard')
    }
  }, [isUnlocked, startSession, navigate])

  if (!isEnrolled && status && !status.isEnrolled) {
    return (
      <AuthLayout pageTitle="Είσοδος">
        <div className="mx-auto max-w-lg">
          <Card>
            <span className="grid h-12 w-12 place-items-center rounded-xl border border-white/10 bg-white/5 text-ink-muted">
              <Puzzle size={22} />
            </span>
            <h1 className="mt-4 text-xl font-bold text-ink">Δεν βρέθηκε ψηφιακό πιστοποιητικό</h1>
            <p className="mt-2 text-sm text-ink-muted">
              Σε αυτό το πρόγραμμα περιήγησης δεν υπάρχει πιστοποιητικό αγρότη. Αν είστε νέος χρήστης,
              ολοκληρώστε την εγγραφή σας μέσω Taxisnet. Αν είχατε ήδη λογαριασμό και χάσατε τη
              συσκευή ή το πιστοποιητικό σας, ανακτήστε την πρόσβασή σας.
            </p>
            <div className="mt-5 flex flex-wrap gap-3">
              <Button onClick={() => navigate('/register')}>Εγγραφή νέου χρήστη</Button>
              <Button variant="secondary" onClick={() => navigate('/recover')}>
                Ανάκτηση πρόσβασης
              </Button>
            </div>
          </Card>
        </div>
      </AuthLayout>
    )
  }

  const needsSetup = status?.isEnrolled && status?.needsSetup === true

  return (
    <AuthLayout pageTitle="Είσοδος">
      <div className="mx-auto max-w-lg space-y-6">
        <Card>
          <div className="flex items-center gap-3">
            <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-brand/25 bg-brand/10 text-brand">
              {needsSetup ? <KeyRound size={22} /> : <Lock size={22} />}
            </span>
            <div>
              <h1 className="m-0 text-lg font-bold text-ink">
                {needsSetup ? 'Ολοκληρώστε την ενεργοποίηση' : 'Ξεκλειδώστε το πορτοφόλι σας'}
              </h1>
              <p className="m-0 mt-0.5 text-sm text-ink-muted">
                {needsSetup
                  ? 'Ορίστε κωδικό πρόσβασης μέσα στην επέκταση ΟΠΕΚΕΠΕ Wallet.'
                  : 'Το ξεκλείδωμα γίνεται μέσα από την επέκταση ΟΠΕΚΕΠΕ Wallet.'}
              </p>
            </div>
          </div>

          <ol className="mt-5 space-y-3 rounded-xl border border-[var(--border)] bg-white/[0.02] p-4 text-sm text-ink-muted">
            <li className="flex gap-3">
              <span className="font-mono font-bold text-brand">1</span>
              Πατήστε το εικονίδιο <strong className="text-ink">ΟΠΕΚΕΠΕ Wallet</strong> (πάνω δεξιά).
            </li>
            <li className="flex gap-3">
              <span className="font-mono font-bold text-brand">2</span>
              {needsSetup ? 'Ορίστε τον κωδικό πρόσβασής σας.' : 'Πληκτρολογήστε τον κωδικό πρόσβασης και ξεκλειδώστε.'}
            </li>
            <li className="flex gap-3">
              <span className="font-mono font-bold text-brand">3</span>
              Επιστρέψτε εδώ — η είσοδος ολοκληρώνεται αυτόματα.
            </li>
          </ol>

          <div className="mt-5 flex flex-wrap items-center gap-4">
            <Button variant="secondary" onClick={refresh} loading={checking} icon={<RefreshCw size={15} />}>
              Έλεγχος τώρα
            </Button>
            <span className="flex items-center gap-2 text-sm text-ink-muted" role="status">
              <span className="h-2 w-2 animate-pulse rounded-full bg-brand" aria-hidden="true" />
              Αναμονή για ξεκλείδωμα…
            </span>
          </div>
        </Card>

        {!status && (
          <Alert variant="warning" title="Η επέκταση δεν αποκρίνεται">
            Ανοίξτε το εικονίδιο του ΟΠΕΚΕΠΕ Wallet και επιλέξτε «Έλεγχος τώρα».
          </Alert>
        )}
      </div>
    </AuthLayout>
  )
}

import { useState, useEffect, useCallback } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { clsx } from 'clsx'
import { Check, ShieldCheck } from 'lucide-react'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { useWallet } from '../hooks/useWallet'
import { wallet } from '../api/wallet'
import { useAuthStore } from '../store/auth'

type Step = 1 | 2 | 3 | 4

const STEPS: { id: Step; label: string }[] = [
  { id: 1, label: 'Επέκταση' },
  { id: 2, label: 'Κωδικός' },
  { id: 3, label: 'Έκδοση' },
  { id: 4, label: 'Ενεργοποίηση' },
]

function StepIndicator({ current }: { current: Step }) {
  return (
    <ol className="flex flex-wrap items-center gap-x-4 gap-y-2">
      {STEPS.map((s) => {
        const active = current === s.id
        const done = current > s.id
        return (
          <li key={s.id} className="flex items-center gap-2">
            <span
              className={clsx(
                'grid h-7 w-7 place-items-center rounded-full border text-xs font-bold',
                done && 'border-brand/40 bg-brand/15 text-brand',
                active && 'border-brand bg-brand text-[#04150E]',
                !done && !active && 'border-white/10 text-ink-faint',
              )}
            >
              {done ? <Check size={14} strokeWidth={3} /> : s.id}
            </span>
            <span className={clsx('hidden text-sm sm:inline', active ? 'font-semibold text-ink' : 'text-ink-muted')}>
              {s.label}
            </span>
          </li>
        )
      })}
    </ol>
  )
}

export default function Enrollment() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { enroll, isLoading, error, clearError, isExtensionInstalled } = useWallet()
  const { setUnlocked, startSession } = useAuthStore()
  const [step, setStep] = useState<Step>(1)
  const [enrollmentSecret, setEnrollmentSecret] = useState('')
  const [afm, setAfm] = useState(() => searchParams.get('afm') ?? '')
  const [secretError, setSecretError] = useState('')
  const [enrolledAfm, setEnrolledAfm] = useState('')
  const [passwordSet, setPasswordSet] = useState(false)

  const handleEnroll = async () => {
    if (!enrollmentSecret.trim()) return setSecretError('Συμπληρώστε τον κωδικό εγγραφής')
    if (!afm.trim()) return setSecretError('Συμπληρώστε τον ΑΦΜ σας')
    setSecretError('')
    setStep(3)
    clearError()
    try {
      // Trimmed on the way out, not just in the guard above: ο κωδικός έρχεται με
      // αντιγραφή από ένα plain-text email, όπου ένα κενό μπρος ή ένα newline πίσω
      // είναι ο κανόνας. Αυτούσιο, το κενό μπαίνει στο HTTP Basic auth και η CA
      // απαντά «Authentication failure» — δηλαδή «λάθος κωδικός» σε έναν αγρότη που
      // κοιτάζει τον σωστό. Το backend το κόβει επίσης (farmer_gateway.go::enroll)·
      // εδώ είναι για να μη φύγει καν από τον browser.
      await enroll(enrollmentSecret.trim(), afm.trim())
      setEnrolledAfm(afm)
      setStep(4)
    } catch {
      setStep(2)
    }
  }

  const pollActivation = useCallback(async () => {
    try {
      const s = await wallet.getStatus()
      if (!s.needsSetup) setPasswordSet(true)
      if (s.isEnrolled && !s.needsSetup && s.isLocked === false) {
        setUnlocked(true)
        startSession()
        navigate('/dashboard')
      }
    } catch {
      /* η επέκταση «κοιμάται» */
    }
  }, [navigate, setUnlocked, startSession])

  useEffect(() => {
    if (step !== 4) return
    // setTimeout(…, 0) defers the immediate check to a callback (same mechanism
    // as the interval ticks below) instead of calling pollActivation synchronously
    // in the effect body, which would trigger cascading renders before paint.
    const initial = window.setTimeout(pollActivation, 0)
    const id = window.setInterval(pollActivation, 1200)
    return () => {
      window.clearTimeout(initial)
      window.clearInterval(id)
    }
  }, [step, pollActivation])

  return (
    <AuthLayout pageTitle="Έκδοση ψηφιακού πιστοποιητικού">
      <div className="mx-auto max-w-lg space-y-4">
        <div>
          <p className="m-0 text-sm text-ink-muted">Εγγραφή στην Πύλη Αγρότη</p>
          <h1 className="m-0 mt-0.5 text-xl font-bold text-ink">Έκδοση ψηφιακού πιστοποιητικού</h1>
        </div>
        <StepIndicator current={step} />

        {step === 1 && (
          <Card padding="sm">
            <h2 className="m-0 text-lg font-bold text-ink">Βήμα 1 — Επέκταση ΟΠΕΚΕΠΕ Wallet</h2>
            <p className="mt-2 text-sm text-ink-muted">
              Το ιδιωτικό σας κλειδί δημιουργείται και φυλάσσεται αποκλειστικά μέσα στην επέκταση —
              δεν αποθηκεύεται ποτέ στην πλατφόρμα ή σε διακομιστή.
            </p>
            <div className="mt-4">
              {isExtensionInstalled ? (
                <Alert variant="success" title="Η επέκταση εντοπίστηκε">
                  Το ΟΠΕΚΕΠΕ Wallet είναι εγκατεστημένο σε αυτό το πρόγραμμα περιήγησης.
                </Alert>
              ) : (
                <Alert variant="warning" title="Απαιτείται η επέκταση">
                  Εγκαταστήστε το ΟΠΕΚΕΠΕ Wallet πριν συνεχίσετε.
                </Alert>
              )}
            </div>
            <Button className="mt-4" onClick={() => setStep(2)} disabled={!isExtensionInstalled}>
              Συνέχεια
            </Button>
          </Card>
        )}

        {step === 2 && (
          <Card padding="sm">
            <h2 className="m-0 text-lg font-bold text-ink">Βήμα 2 — Κωδικός εγγραφής</h2>
            <p className="mt-2 text-sm text-ink-muted">
              Συμπληρώστε τον ΑΦΜ σας και τον κωδικό μίας χρήσης από το email έγκρισης.
            </p>
            {error && (
              <div className="mt-4">
                <Alert variant="error" title="Η έκδοση απέτυχε" onClose={clearError}>
                  {error}
                </Alert>
              </div>
            )}
            <div className="mt-4 space-y-4">
              <Input label="ΑΦΜ" placeholder="800123456" value={afm} onChange={(e) => setAfm(e.target.value)} />
              <Input
                label="Κωδικός εγγραφής (μίας χρήσης)"
                type="password"
                placeholder="tmp-0123456789abcdef"
                value={enrollmentSecret}
                onChange={(e) => setEnrollmentSecret(e.target.value)}
                error={secretError}
              />
            </div>
            <div className="mt-4 flex gap-3">
              <Button variant="secondary" onClick={() => setStep(1)}>
                Πίσω
              </Button>
              <Button onClick={handleEnroll} loading={isLoading}>
                Έκδοση πιστοποιητικού
              </Button>
            </div>
          </Card>
        )}

        {step === 3 && (
          <Card padding="sm">
            <div className="flex flex-col items-center gap-4 py-6 text-center">
              <span className="h-12 w-12 animate-spin rounded-full border-4 border-white/10 border-t-brand" aria-hidden="true" />
              <h2 className="m-0 text-lg font-bold text-ink">Γίνεται έκδοση του πιστοποιητικού σας</h2>
              <p className="m-0 text-sm text-ink-muted" role="status">
                Δημιουργία κλειδιού και υπογραφή από την Αρχή Πιστοποίησης…
              </p>
            </div>
          </Card>
        )}

        {step === 4 && (
          <Card padding="sm">
            <div className="flex items-center gap-3">
              <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl border border-brand/30 bg-brand/10 text-brand shadow-[0_0_30px_-8px_rgba(16,185,129,0.7)]">
                <ShieldCheck size={20} />
              </span>
              <div>
                <h2 className="m-0 text-lg font-bold text-ink">Βήμα 4 — Ενεργοποίηση με κωδικό πρόσβασης</h2>
                <p className="m-0 mt-0.5 text-sm text-ink-muted">
                  Πιστοποιητικό για ΑΦΜ <span className="font-mono text-ink">{enrolledAfm}</span>
                </p>
              </div>
            </div>
            <ol className="mt-4 space-y-2.5 rounded-xl border border-[var(--border)] bg-white/[0.02] p-4 text-sm text-ink-muted">
              <li className="flex gap-3">
                <span className="font-mono font-bold text-brand">1</span> Πατήστε το εικονίδιο{' '}
                <strong className="text-ink">ΟΠΕΚΕΠΕ Wallet</strong>.
              </li>
              <li className="flex gap-3">
                <span className="font-mono font-bold text-brand">2</span> Ορίστε έναν κωδικό πρόσβασης.
              </li>
              <li className="flex gap-3">
                <span className="font-mono font-bold text-brand">3</span> Επιστρέψτε — θα μεταφερθείτε
                αυτόματα στην επισκόπηση.
              </li>
            </ol>
            <p className="mt-4 flex items-center gap-2 text-sm text-ink-muted" role="status">
              <span className="h-4 w-4 animate-spin rounded-full border-2 border-white/10 border-t-brand" aria-hidden="true" />
              {passwordSet ? 'Ο κωδικός ορίστηκε — ολοκλήρωση…' : 'Αναμονή για ορισμό κωδικού στην επέκταση…'}
            </p>
          </Card>
        )}
      </div>
    </AuthLayout>
  )
}

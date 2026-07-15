import { useState, useEffect, useCallback } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { CheckCircle2, Key, Wifi, ShieldCheck, Download, ChevronRight, KeyRound, Puzzle, ArrowUpRight } from 'lucide-react'
import { clsx } from 'clsx'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { useWallet } from '../hooks/useWallet'
import { wallet } from '../api/wallet'
import { useAuthStore } from '../store/auth'

type Step = 1 | 2 | 3 | 4

const STEPS = [
  { id: 1 as Step, label: 'Wallet Extension', icon: Download },
  { id: 2 as Step, label: 'Κωδικός Εγγραφής', icon: Key },
  { id: 3 as Step, label: 'Δημιουργία Κλειδιού', icon: ShieldCheck },
  { id: 4 as Step, label: 'Ενεργοποίηση', icon: KeyRound },
]

export default function Enrollment() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { enroll, isLoading, error, clearError, isExtensionInstalled } = useWallet()
  const { setUnlocked, startSession } = useAuthStore()
  const [step, setStep] = useState<Step>(1)
  const [enrollmentSecret, setEnrollmentSecret] = useState('')
  const [afm, setAfm] = useState('')
  const [secretError, setSecretError] = useState('')
  const [enrolledAfm, setEnrolledAfm] = useState('')
  const [pinSet, setPinSet] = useState(false)

  useEffect(() => {
    const fromUrl = searchParams.get('afm')
    if (fromUrl) setAfm(fromUrl)
  }, [searchParams])

  const handleEnroll = async () => {
    if (!enrollmentSecret.trim()) {
      setSecretError('Εισάγετε τον κωδικό εγγραφής σας')
      return
    }
    if (!afm.trim()) {
      setSecretError('Εισάγετε τον ΑΦΜ σας')
      return
    }
    setSecretError('')
    setStep(3)
    clearError()

    try {
      await enroll(enrollmentSecret, afm)
      setEnrolledAfm(afm)
      setStep(4)
    } catch {
      setStep(2)
    }
  }

  // Step 4: the certificate is issued, but the PIN is now set INSIDE the extension
  // popup (self-custody). Poll the wallet and advance the moment a PIN exists and
  // the session is unlocked — the page never handles the PIN itself.
  const pollActivation = useCallback(async () => {
    try {
      const s = await wallet.getStatus()
      if (s.hasPin) setPinSet(true)
      if (s.isEnrolled && s.hasPin && s.isLocked === false) {
        setUnlocked(true)
        startSession()
        navigate('/dashboard')
      }
    } catch {
      // extension asleep — try again on the next tick
    }
  }, [navigate, setUnlocked, startSession])

  useEffect(() => {
    if (step !== 4) return
    pollActivation()
    const id = window.setInterval(pollActivation, 2000)
    return () => window.clearInterval(id)
  }, [step, pollActivation])

  return (
    <OrgLayout orgId="farmer" pageTitle="Εγγραφή Ψηφιακού Πιστοποιητικού">
      <div className="max-w-2xl mx-auto space-y-6">
        <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4">
          <div className="flex items-center justify-between">
            {STEPS.map((s, i) => {
              const Icon = s.icon
              const isActive = step === s.id
              const isDone = step > s.id
              return (
                <div key={s.id} className="flex items-center flex-1">
                  <div className="flex flex-col items-center gap-1">
                    <div
                      className={clsx(
                        'w-9 h-9 rounded-full flex items-center justify-center transition-all',
                        isDone
                          ? 'bg-green-600 text-white'
                          : isActive
                          ? 'bg-green-700 text-white ring-4 ring-green-100'
                          : 'bg-gray-100 text-gray-400',
                      )}
                    >
                      {isDone ? <CheckCircle2 size={18} /> : <Icon size={16} />}
                    </div>
                    <span
                      className={clsx(
                        'text-xs font-medium text-center leading-tight hidden sm:block',
                        isActive ? 'text-green-700' : isDone ? 'text-green-600' : 'text-gray-400',
                      )}
                    >
                      {s.label}
                    </span>
                  </div>
                  {i < STEPS.length - 1 && (
                    <div
                      className={clsx(
                        'flex-1 h-0.5 mx-2 transition-all',
                        step > s.id ? 'bg-green-400' : 'bg-gray-200',
                      )}
                    />
                  )}
                </div>
              )
            })}
          </div>
        </div>

        {step === 1 && (
          <Card>
            <div className="space-y-5">
              <div>
                <h2 className="text-xl font-bold text-gray-900 mb-1">
                  Βήμα 1: Εγκατάσταση ΟΠΕΚΕΠΕ Wallet
                </h2>
                <p className="text-sm text-gray-500">
                  Για ασφαλή self-custody εγγραφή απαιτείται η επέκταση ΟΠΕΚΕΠΕ Wallet για Chrome.
                </p>
              </div>

              {isExtensionInstalled ? (
                <Alert variant="success" title="Η επέκταση είναι ήδη εγκατεστημένη">
                  Το ΟΠΕΚΕΠΕ Wallet έχει εντοπιστεί στο πρόγραμμα περιήγησής σας.
                </Alert>
              ) : (
                <Alert variant="warning" title="Απαιτείται επέκταση">
                  Εγκαταστήστε το ΟΠΕΚΕΠΕ Wallet extension πριν συνεχίσετε — το ιδιωτικό κλειδί
                  αποθηκεύεται μόνο εκεί.
                </Alert>
              )}

              <Button onClick={() => setStep(2)} orgColor="#33691E" icon={<ChevronRight size={16} />} disabled={!isExtensionInstalled}>
                Συνέχεια
              </Button>
            </div>
          </Card>
        )}

        {step === 2 && (
          <Card>
            <div className="space-y-5">
              <div>
                <h2 className="text-xl font-bold text-gray-900 mb-1">
                  Βήμα 2: Κωδικός Εγγραφής
                </h2>
                <p className="text-sm text-gray-500">
                  Εισάγετε τον ΑΦΜ και τον μοναδικό κωδικό από το email έγκρισης ΟΠΕΚΕΠΕ.
                </p>
              </div>

              {error && (
                <Alert variant="error" onClose={clearError}>
                  {error}
                </Alert>
              )}

              <div className="space-y-4">
                <Input
                  label="ΑΦΜ"
                  placeholder="π.χ. 800123456"
                  value={afm}
                  onChange={(e) => setAfm(e.target.value)}
                  required
                  helper="Προ-συμπληρώνεται από το link του email"
                />
                <Input
                  label="Κωδικός Εγγραφής (μία χρήση)"
                  type="password"
                  placeholder="tmp-xxxxxxxx"
                  value={enrollmentSecret}
                  onChange={(e) => setEnrollmentSecret(e.target.value)}
                  error={secretError}
                  required
                  helper="Ο μυστικός κωδικός από το email ΟΠΕΚΕΠΕ (plaintext)"
                />
              </div>

              <div className="bg-green-50 rounded-xl p-4 border border-green-100">
                <div className="flex items-start gap-2">
                  <Wifi size={16} className="text-green-600 shrink-0 mt-0.5" />
                  <p className="text-sm text-green-800">
                    Το ιδιωτικό κλειδί δημιουργείται στην επέκταση και δεν εξάγεται ποτέ.
                  </p>
                </div>
              </div>

              <div className="flex gap-3">
                <Button variant="secondary" onClick={() => setStep(1)}>
                  Πίσω
                </Button>
                <Button onClick={handleEnroll} orgColor="#33691E" loading={isLoading}>
                  Δημιουργία Πιστοποιητικού
                </Button>
              </div>
            </div>
          </Card>
        )}

        {step === 3 && (
          <Card>
            <div className="space-y-5 text-center py-4">
              <div className="w-16 h-16 mx-auto rounded-full bg-green-50 flex items-center justify-center">
                <div className="w-10 h-10 border-3 border-green-600 border-t-transparent rounded-full animate-spin" />
              </div>
              <h2 className="text-xl font-bold text-gray-900">Δημιουργία Ψηφιακής Ταυτότητας</h2>
              <p className="text-sm text-gray-500">Παρακαλώ περιμένετε...</p>
            </div>
          </Card>
        )}

        {step === 4 && (
          <Card>
            <div className="space-y-5">
              <div className="text-center">
                <div className="w-16 h-16 mx-auto rounded-full bg-green-100 flex items-center justify-center mb-3">
                  <CheckCircle2 size={36} className="text-green-600" />
                </div>
                <h2 className="text-xl font-bold text-gray-900">Το πιστοποιητικό εκδόθηκε</h2>
                <p className="text-sm text-gray-500 mt-1">ΑΦΜ: <span className="font-mono font-medium">{enrolledAfm}</span></p>
              </div>

              <Alert variant="info" title="Τελευταίο βήμα: ορίστε PIN στην επέκταση">
                Για την ασφάλειά σας, το PIN ορίζεται μέσα στο ΟΠΕΚΕΠΕ Wallet — όχι σε αυτή τη σελίδα.
              </Alert>

              <div className="bg-gray-50 border border-gray-200 rounded-xl p-4">
                <div className="flex items-start gap-3">
                  <div className="flex items-center gap-1 text-green-700 shrink-0">
                    <Puzzle size={18} />
                    <ArrowUpRight size={14} />
                  </div>
                  <ol className="text-sm text-gray-600 space-y-1.5 list-decimal list-inside">
                    <li>Πατήστε το εικονίδιο <strong>ΟΠΕΚΕΠΕ Wallet</strong> στη γραμμή επεκτάσεων (πάνω δεξιά).</li>
                    <li>Ορίστε ένα PIN ασφαλείας και επιβεβαιώστε το.</li>
                    <li>Επιστρέψτε εδώ — θα μεταφερθείτε αυτόματα στον πίνακά σας.</li>
                  </ol>
                </div>
              </div>

              <div className="flex items-center justify-center gap-2 text-sm text-gray-400">
                <div className="w-4 h-4 border-2 border-green-500 border-t-transparent rounded-full animate-spin" />
                {pinSet ? 'PIN ορίστηκε — ολοκλήρωση…' : 'Αναμονή για ορισμό PIN στην επέκταση…'}
              </div>
            </div>
          </Card>
        )}
      </div>
    </OrgLayout>
  )
}

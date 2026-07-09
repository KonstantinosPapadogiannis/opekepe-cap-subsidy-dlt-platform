import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { CheckCircle2, Key, Wifi, ShieldCheck, Download, ChevronRight } from 'lucide-react'
import { clsx } from 'clsx'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Input'
import { Alert } from '../../components/ui/Alert'
import { useWallet } from '../../hooks/useWallet'

type Step = 1 | 2 | 3 | 4

const STEPS = [
  { id: 1 as Step, label: 'Wallet Extension', icon: Download },
  { id: 2 as Step, label: 'Κωδικός Εγγραφής', icon: Key },
  { id: 3 as Step, label: 'Δημιουργία Κλειδιού', icon: ShieldCheck },
  { id: 4 as Step, label: 'Πιστοποιητικό', icon: CheckCircle2 },
]

export default function Enrollment() {
  const navigate = useNavigate()
  const { enroll, isLoading, error, clearError, isExtensionInstalled } = useWallet()
  const [step, setStep] = useState<Step>(1)
  const [enrollmentSecret, setEnrollmentSecret] = useState('')
  const [farmerId, setFarmerId] = useState('')
  const [secretError, setSecretError] = useState('')
  const [enrolledFarmerId, setEnrolledFarmerId] = useState('')

  const handleEnroll = async () => {
    if (!enrollmentSecret.trim()) {
      setSecretError('Εισάγετε τον κωδικό εγγραφής σας')
      return
    }
    if (!farmerId.trim()) {
      setSecretError('Εισάγετε τον κωδικό αγρότη σας')
      return
    }
    setSecretError('')
    setStep(3)
    clearError()

    try {
      await enroll(enrollmentSecret, farmerId)
      setEnrolledFarmerId(farmerId)
      setStep(4)
    } catch {
      setStep(2)
    }
  }

  return (
    <OrgLayout orgId="farmer" pageTitle="Εγγραφή Ψηφιακού Πιστοποιητικού">
      <div className="max-w-2xl mx-auto space-y-6">
        {/* Step indicator */}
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

        {/* Step content */}
        {step === 1 && (
          <Card>
            <div className="space-y-5">
              <div>
                <h2 className="text-xl font-bold text-gray-900 mb-1">
                  Βήμα 1: Εγκατάσταση ΟΠΕΚΕΠΕ Wallet
                </h2>
                <p className="text-sm text-gray-500">
                  Για να χρησιμοποιήσετε την πλατφόρμα χρειάζεστε την επέκταση ασφαλείας
                  ΟΠΕΚΕΠΕ Wallet για το πρόγραμμα περιήγησης Chrome.
                </p>
              </div>

              {isExtensionInstalled ? (
                <Alert variant="success" title="Η επέκταση είναι ήδη εγκατεστημένη">
                  Το ΟΠΕΚΕΠΕ Wallet έχει εντοπιστεί στο πρόγραμμα περιήγησής σας.
                </Alert>
              ) : (
                <div className="space-y-3">
                  <Alert variant="info">
                    <p className="text-sm">
                      Αν δεν εγκαταστήσετε την επέκταση, η πλατφόρμα θα λειτουργήσει σε{' '}
                      <strong>λειτουργία demo</strong> με software wallet στον browser.
                    </p>
                  </Alert>

                  <div className="bg-gray-50 rounded-xl p-4 space-y-3">
                    <p className="text-sm font-semibold text-gray-700">Οδηγίες εγκατάστασης:</p>
                    <ol className="text-sm text-gray-600 space-y-2 list-decimal list-inside">
                      <li>Ανοίξτε το Chrome Web Store</li>
                      <li>Αναζητήστε «ΟΠΕΚΕΠΕ Wallet»</li>
                      <li>Κάντε κλικ στο «Προσθήκη στο Chrome»</li>
                      <li>Επιβεβαιώστε τα δικαιώματα</li>
                    </ol>
                    <a
                      href="https://chrome.google.com/webstore"
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-2 text-sm font-medium text-blue-600 hover:text-blue-800"
                    >
                      <Download size={14} />
                      Μεταβείτε στο Chrome Web Store
                    </a>
                  </div>
                </div>
              )}

              <div className="flex gap-3 pt-2">
                <Button onClick={() => setStep(2)} orgColor="#33691E" icon={<ChevronRight size={16} />}>
                  {isExtensionInstalled ? 'Συνέχεια' : 'Συνέχεια σε Demo Mode'}
                </Button>
              </div>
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
                  Εισάγετε τον κωδικό εγγραφής που λάβατε από το ΟΠΕΚΕΠΕ και τον κωδικό αγρότη σας.
                </p>
              </div>

              {error && (
                <Alert variant="error" onClose={clearError}>
                  {error}
                </Alert>
              )}

              <div className="space-y-4">
                <Input
                  label="Κωδικός Αγρότη (Farmer ID)"
                  placeholder="π.χ. FARMER-001"
                  value={farmerId}
                  onChange={(e) => setFarmerId(e.target.value)}
                  required
                  helper="Ο κωδικός που σας έχει αποδώσει το ΟΠΕΚΕΠΕ"
                />
                <Input
                  label="Κωδικός Εγγραφής"
                  type="password"
                  placeholder="Εισάγετε τον κωδικό εγγραφής"
                  value={enrollmentSecret}
                  onChange={(e) => setEnrollmentSecret(e.target.value)}
                  error={secretError}
                  required
                  helper="Ο μυστικός κωδικός από το email ΟΠΕΚΕΠΕ"
                />
              </div>

              <div className="bg-green-50 rounded-xl p-4 border border-green-100">
                <div className="flex items-start gap-2">
                  <Wifi size={16} className="text-green-600 shrink-0 mt-0.5" />
                  <div className="text-sm text-green-800">
                    <p className="font-semibold mb-0.5">
                      {isExtensionInstalled ? 'Ασφαλής Εγγραφή μέσω Extension' : 'Demo Mode — Software Wallet'}
                    </p>
                    <p>
                      {isExtensionInstalled
                        ? 'Το ιδιωτικό κλειδί θα αποθηκευτεί με ασφάλεια στην επέκταση και δεν εξάγεται ποτέ.'
                        : 'Σε Demo Mode το κλειδί αποθηκεύεται κρυπτογραφημένα στον browser. Χρησιμοποιείται μόνο για ακαδημαϊκούς σκοπούς.'}
                    </p>
                  </div>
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
              <div>
                <h2 className="text-xl font-bold text-gray-900">Δημιουργία Ψηφιακής Ταυτότητας</h2>
                <p className="text-sm text-gray-500 mt-1">Παρακαλώ περιμένετε...</p>
              </div>
              <div className="space-y-3 text-left max-w-sm mx-auto">
                {[
                  'Δημιουργία ζεύγους κλειδιών ECDSA P-256...',
                  'Υποβολή CSR στο ΟΠΕΚΕΠΕ CA...',
                  'Έκδοση X.509 Πιστοποιητικού...',
                  'Εγγραφή στο Hyperledger Fabric MSP...',
                ].map((msg, i) => (
                  <div key={i} className="flex items-center gap-3">
                    <div
                      className="w-4 h-4 rounded-full border-2 border-green-600 border-t-transparent animate-spin"
                      style={{ animationDelay: `${i * 0.2}s` }}
                    />
                    <span className="text-sm text-gray-600">{msg}</span>
                  </div>
                ))}
              </div>
            </div>
          </Card>
        )}

        {step === 4 && (
          <Card>
            <div className="space-y-5 text-center py-4">
              <div className="w-16 h-16 mx-auto rounded-full bg-green-100 flex items-center justify-center">
                <CheckCircle2 size={36} className="text-green-600" />
              </div>
              <div>
                <h2 className="text-xl font-bold text-gray-900">Εγγραφή Ολοκληρώθηκε!</h2>
                <p className="text-sm text-gray-500 mt-1">
                  Ο λογαριασμός σας είναι έτοιμος για χρήση.
                </p>
              </div>

              <div className="bg-gray-50 rounded-xl p-4 text-left border border-gray-200 space-y-3">
                <p className="text-sm font-semibold text-gray-700">Στοιχεία Πιστοποιητικού</p>
                <div className="space-y-2 text-sm text-gray-600">
                  <div className="flex justify-between">
                    <span className="text-gray-500">Farmer ID:</span>
                    <span className="font-mono font-medium">{enrolledFarmerId}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-gray-500">MSP:</span>
                    <span className="font-mono">opekepeMSP</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-gray-500">Αλγόριθμος:</span>
                    <span className="font-mono">ECDSA P-256</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-gray-500">Λήξη:</span>
                    <span className="font-mono">
                      {new Intl.DateTimeFormat('el-GR').format(new Date(Date.now() + 365 * 24 * 3600 * 1000))}
                    </span>
                  </div>
                </div>
              </div>

              <Button onClick={() => navigate('/farmer')} orgColor="#33691E" fullWidth>
                Μεταβείτε στον Πίνακά μου
              </Button>
            </div>
          </Card>
        )}
      </div>
    </OrgLayout>
  )
}

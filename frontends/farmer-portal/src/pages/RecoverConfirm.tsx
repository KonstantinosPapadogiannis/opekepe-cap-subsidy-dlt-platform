import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import axios from 'axios'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import { submitRecovery } from '../api/recovery'

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] items-center gap-4 border-b border-[var(--border)] py-2.5 last:border-b-0">
      <dt className="text-sm text-ink-muted">{label}</dt>
      <dd className="m-0 font-mono text-sm text-ink">{value}</dd>
    </div>
  )
}

// Business-rule rejections (404 άγνωστο ΑΦΜ, 409 δεν έχει ολοκληρώσει ποτέ εγγραφή)
// φέρνουν ήδη καθαρό, ελληνικό μήνυμα από το backend (recovery.go) και δείχνονται
// ως έχουν· οτιδήποτε άλλο (500 από CA/chaincode) κρύβει το ακατέργαστο Go σφάλμα
// πίσω από ένα γενικό, φιλικό μήνυμα.
function errMessage(err: unknown): string {
  if (axios.isAxiosError(err)) {
    const status = err.response?.status
    const msg = (err.response?.data as { error?: string } | undefined)?.error
    if (status === 404 || status === 409) return msg ?? 'Αποτυχία υποβολής αιτήματος ανάκτησης'
    return 'Παρουσιάστηκε απρόσμενο σφάλμα κατά την ανάκτηση πρόσβασης. Δοκιμάστε ξανά σε λίγο.'
  }
  return err instanceof Error ? err.message : 'Αποτυχία υποβολής αιτήματος ανάκτησης'
}

export default function RecoverConfirm() {
  const navigate = useNavigate()
  const { taxisnetToken, taxisnetAfm, taxisnetName } = useAuthStore()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  if (!taxisnetToken || !taxisnetAfm) {
    return (
      <AuthLayout pageTitle="Ανάκτηση πρόσβασης">
        <div className="mx-auto max-w-lg space-y-6">
          <Alert variant="warning" title="Απαιτείται ταυτοποίηση Taxisnet">
            Για την ανάκτηση πρόσβασης απαιτείται πρώτα ταυτοποίηση με τους κωδικούς σας Taxisnet.
          </Alert>
          <Button onClick={() => navigate('/recover')}>Σύνδεση με Taxisnet</Button>
        </div>
      </AuthLayout>
    )
  }

  const handleSubmit = async () => {
    setLoading(true)
    setError('')
    try {
      await submitRecovery(taxisnetToken)
      navigate('/recover/approved')
    } catch (e) {
      setError(errMessage(e))
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthLayout pageTitle="Ανάκτηση πρόσβασης">
      <div className="mx-auto max-w-lg space-y-4">
        <div>
          <p className="m-0 text-sm text-ink-muted">Πύλη Αγρότη</p>
          <h1 className="m-0 mt-0.5 text-xl font-bold text-ink">Αίτημα ανάκτησης πρόσβασης</h1>
        </div>

        {error && (
          <Alert variant="error" title="Υπάρχει πρόβλημα">
            {error}
          </Alert>
        )}

        <Card padding="sm" header={<CardHeader title="Στοιχεία ταυτοποίησης" subtitle="Από την ΑΑΔΕ — δεν τροποποιούνται" />}>
          <dl className="m-0">
            <Row label="ΑΦΜ" value={taxisnetAfm} />
            <Row label="Ονοματεπώνυμο" value={<span className="font-sans">{taxisnetName || '—'}</span>} />
          </dl>
        </Card>

        <Alert variant="warning" title="Τι θα συμβεί">
          Το προηγούμενο ψηφιακό σας πιστοποιητικό θα απενεργοποιηθεί άμεσα και δεν θα μπορεί πλέον
          να χρησιμοποιηθεί για υποβολές. Θα λάβετε email με νέο κωδικό μίας χρήσης για να εκδώσετε
          νέο πιστοποιητικό. Το ιστορικό, τα δικαιώματα και οι αιτήσεις σας (ΕΑΕ) παραμένουν
          αμετάβλητα — είναι συνδεδεμένα με το ΑΦΜ σας, όχι με τη συσκευή ή το πιστοποιητικό.
        </Alert>

        <Button size="lg" fullWidth loading={loading} onClick={handleSubmit}>
          Υποβολή αιτήματος ανάκτησης
        </Button>
      </div>
    </AuthLayout>
  )
}

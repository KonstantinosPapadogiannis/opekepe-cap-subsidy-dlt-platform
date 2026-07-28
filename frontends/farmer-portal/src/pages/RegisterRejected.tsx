import { useEffect, useState } from 'react'
import { XCircle } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import { getRegistrationStatus } from '../api/registration'
import { rejectionMessage } from '../lib/rejection'

export default function RegisterRejected() {
  const navigate = useNavigate()
  const { taxisnetToken, taxisnetAfm } = useAuthStore()
  const [reason, setReason] = useState('')

  // Η αιτιολογία ξαναδιαβάζεται εδώ αντί να μεταφερθεί από τη σελίδα αναμονής: έτσι η
  // οθόνη παραμένει σωστή και μετά από ανανέωση της σελίδας ή απευθείας επίσκεψη στο
  // URL. Μία μόνο ανάγνωση — η απόρριψη είναι τελική κατάσταση, δεν χρειάζεται polling.
  useEffect(() => {
    if (!taxisnetToken || !taxisnetAfm) return
    let active = true
    getRegistrationStatus(taxisnetToken, taxisnetAfm)
      .then((rec) => {
        if (active && rec.rejectionReason) setReason(rec.rejectionReason)
      })
      .catch(() => {
        /* παροδικό σφάλμα — η οθόνη δείχνει το γενικό μήνυμα απόρριψης */
      })
    return () => {
      active = false
    }
  }, [taxisnetToken, taxisnetAfm])

  return (
    <AuthLayout pageTitle="Η αίτηση απορρίφθηκε">
      <div className="mx-auto w-full max-w-lg space-y-10">
        <div className="space-y-4 text-center">
          <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full border border-rose/25 bg-rose/10 text-rose">
            <XCircle size={28} strokeWidth={2.2} />
          </span>
          <h1 className="text-2xl font-bold text-ink">Η αίτησή σας δεν εγκρίθηκε</h1>
        </div>
        <Alert variant="error" title="Αιτιολογία απόρριψης">
          {rejectionMessage(reason, reason)}
        </Alert>
        <Card>
          <p className="text-sm text-ink-muted">
            Εφόσον διορθώσετε τα στοιχεία ή τα δικαιολογητικά σας, μπορείτε να υποβάλετε{' '}
            <strong>νέα αίτηση εγγραφής</strong>. Για διευκρινίσεις απευθυνθείτε στην αρμόδια
            υπηρεσία του ΟΠΕΚΕΠΕ.
          </p>
          <p className="mt-2 text-xs text-ink-faint">
            Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
          </p>
        </Card>
        <div className="flex flex-wrap justify-center gap-3">
          <Button onClick={() => navigate('/register/application')}>Νέα αίτηση εγγραφής</Button>
          <Button variant="secondary" onClick={() => navigate('/')}>
            Επιστροφή στην αρχική
          </Button>
        </div>
      </div>
    </AuthLayout>
  )
}

import { CheckCircle2 } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'

export default function RecoverApproved() {
  const navigate = useNavigate()
  const taxisnetAfm = useAuthStore((s) => s.taxisnetAfm)
  return (
    <AuthLayout pageTitle="Το αίτημα εγκρίθηκε">
      <div className="mx-auto w-full max-w-lg space-y-10">
        <div className="space-y-4 text-center">
          <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full border border-brand/25 bg-brand/10 text-brand">
            <CheckCircle2 size={28} strokeWidth={2.2} />
          </span>
          <h1 className="text-2xl font-bold text-ink">Το αίτημα ανάκτησης εγκρίθηκε</h1>
        </div>
        <Alert variant="success" title="Σας έχει αποσταλεί νέος κωδικός">
          Ελέγξτε το ηλεκτρονικό σας ταχυδρομείο: θα βρείτε νέο προσωπικό κωδικό (μίας χρήσης) για
          την έκδοση του νέου ψηφιακού σας πιστοποιητικού. Το προηγούμενο πιστοποιητικό είναι πλέον
          ανενεργό.
        </Alert>
        <div className="space-y-4 text-center">
          <p className="text-xs text-ink-faint">
            Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
          </p>
          <Button onClick={() => navigate(taxisnetAfm ? `/enroll?afm=${taxisnetAfm}` : '/enroll')}>
            Συνέχεια στην έκδοση πιστοποιητικού
          </Button>
        </div>
      </div>
    </AuthLayout>
  )
}

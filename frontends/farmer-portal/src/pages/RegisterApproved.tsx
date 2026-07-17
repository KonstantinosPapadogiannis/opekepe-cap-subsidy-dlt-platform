import { CheckCircle2 } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'

export default function RegisterApproved() {
  const navigate = useNavigate()
  return (
    <OrgLayout orgId="farmer" pageTitle="Η αίτηση εγκρίθηκε">
      <div className="flex min-h-[60vh] items-center justify-center">
        <div className="mx-auto w-full max-w-lg space-y-10">
          <div className="space-y-4 text-center">
            <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full border border-brand/25 bg-brand/10 text-brand">
              <CheckCircle2 size={28} strokeWidth={2.2} />
            </span>
            <h1 className="text-2xl font-bold text-ink">Η αίτησή σας εγκρίθηκε</h1>
          </div>
          <Alert variant="success" title="Σας έχει αποσταλεί κωδικός εγγραφής">
            Ελέγξτε το ηλεκτρονικό σας ταχυδρομείο: θα βρείτε τον προσωπικό κωδικό εγγραφής (μίας
            χρήσης) για την έκδοση του ψηφιακού σας πιστοποιητικού.
          </Alert>
          <div className="space-y-4 text-center">
            <p className="text-xs text-ink-faint">
              Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
            </p>
            <Button onClick={() => navigate('/enroll')}>Συνέχεια στην έκδοση πιστοποιητικού</Button>
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

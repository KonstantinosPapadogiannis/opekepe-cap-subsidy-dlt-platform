import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'

export default function RegisterApproved() {
  const navigate = useNavigate()
  return (
    <OrgLayout orgId="farmer" pageTitle="Η αίτηση εγκρίθηκε">
      <div className="mx-auto max-w-lg space-y-5">
        <h1 className="m-0 text-2xl font-bold text-ink">Η αίτησή σας εγκρίθηκε</h1>
        <Alert variant="success" title="Σας έχει αποσταλεί κωδικός εγγραφής">
          Ελέγξτε το ηλεκτρονικό σας ταχυδρομείο: θα βρείτε τον προσωπικό κωδικό εγγραφής (μίας
          χρήσης) για την έκδοση του ψηφιακού σας πιστοποιητικού.
        </Alert>
        <p className="m-0 text-xs text-ink-faint">
          Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
        </p>
        <Button onClick={() => navigate('/enroll')}>Συνέχεια στην έκδοση πιστοποιητικού</Button>
      </div>
    </OrgLayout>
  )
}

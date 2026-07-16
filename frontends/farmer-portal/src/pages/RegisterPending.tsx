import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'

export default function RegisterPending() {
  const navigate = useNavigate()
  return (
    <OrgLayout orgId="farmer" pageTitle="Η αίτηση εξετάζεται">
      <div className="mx-auto max-w-lg space-y-5">
        <h1 className="m-0 text-2xl font-bold text-ink">Η αίτησή σας εξετάζεται</h1>
        <Alert variant="info" title="Απαιτείται διοικητικός έλεγχος">
          Η φορολογική σας εικόνα απαιτεί έλεγχο από υπάλληλο του ΟΠΕΚΕΠΕ. Μόλις εγκριθεί, θα λάβετε
          email με τον προσωπικό κωδικό εγγραφής σας.
        </Alert>
        <Card>
          <p className="m-0 text-sm text-ink-muted">
            Δεν απαιτείται καμία ενέργεια από εσάς. Ο συνήθης χρόνος εξέτασης είναι έως 2 εργάσιμες
            ημέρες.
          </p>
          <p className="m-0 mt-2 text-xs text-ink-faint">
            Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
          </p>
        </Card>
        <Button variant="secondary" onClick={() => navigate('/')}>
          Επιστροφή στην αρχική
        </Button>
      </div>
    </OrgLayout>
  )
}

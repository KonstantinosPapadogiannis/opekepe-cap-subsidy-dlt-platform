import { Clock } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'

export default function RegisterPending() {
  const navigate = useNavigate()
  return (
    <OrgLayout orgId="farmer" pageTitle="Η αίτηση εξετάζεται">
      <div className="flex min-h-[60vh] items-center justify-center">
        <div className="mx-auto w-full max-w-lg space-y-10">
          <div className="space-y-4 text-center">
            <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full border border-amber/25 bg-amber/10 text-amber">
              <Clock size={28} strokeWidth={2.2} />
            </span>
            <h1 className="text-2xl font-bold text-ink">Η αίτησή σας εξετάζεται</h1>
          </div>
          <Alert variant="info" title="Απαιτείται διοικητικός έλεγχος">
            Η φορολογική σας εικόνα απαιτεί έλεγχο από υπάλληλο του ΟΠΕΚΕΠΕ. Μόλις εγκριθεί, θα λάβετε
            email με τον προσωπικό κωδικό εγγραφής σας.
          </Alert>
          <Card>
            <p className="text-sm text-ink-muted">
              Δεν απαιτείται καμία ενέργεια από εσάς. Ο συνήθης χρόνος εξέτασης είναι έως 2 εργάσιμες
              ημέρες.
            </p>
            <p className="mt-2 text-xs text-ink-faint">
              Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
            </p>
          </Card>
          <div className="text-center">
            <Button variant="secondary" onClick={() => navigate('/')}>
              Επιστροφή στην αρχική
            </Button>
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

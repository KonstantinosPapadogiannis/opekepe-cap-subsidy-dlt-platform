import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'

export default function RegisterPending() {
  const navigate = useNavigate()
  return (
    <OrgLayout orgId="farmer" pageTitle="Αίτηση σε εξέλιξη">
      <div className="max-w-xl mx-auto">
        <Card>
          <Alert variant="info" title="Η αίτησή σας εξετάζεται">
            Η φορολογική σας κατάσταση απαιτεί χειροκίνητη έγκριση από τον ΟΠΕΚΕΠΕ.
            Θα λάβετε email με τον κωδικό εγγραφής μόλις εγκριθεί η αίτησή σας.
          </Alert>
          <p className="text-sm text-gray-500 mt-4">
            Μπορείτε να παρακολουθήσετε το Mailpit (http://localhost:8025) κατά το demo.
          </p>
          <Button className="mt-4" orgColor="#33691E" onClick={() => navigate('/')}>
            Επιστροφή στην αρχική
          </Button>
        </Card>
      </div>
    </OrgLayout>
  )
}

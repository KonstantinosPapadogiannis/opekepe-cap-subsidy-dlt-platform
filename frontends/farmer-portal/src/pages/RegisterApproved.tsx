import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'

export default function RegisterApproved() {
  const navigate = useNavigate()
  return (
    <OrgLayout orgId="farmer" pageTitle="Αίτηση εγκρίθηκε">
      <div className="max-w-xl mx-auto">
        <Card>
          <Alert variant="success" title="Η αίτησή σας εγκρίθηκε">
            Ελέγξτε το email σας (ή το Mailpit στο http://localhost:8025) για τον
            one-time κωδικό εγγραφής. Στη συνέχεια συνεχίστε στην πύλη για να
            δημιουργήσετε το ψηφιακό σας πιστοποιητικό.
          </Alert>
          <Button className="mt-4 w-full" orgColor="#33691E" onClick={() => navigate('/enroll')}>
            Συνέχεια στην εγγραφή πιστοποιητικού
          </Button>
        </Card>
      </div>
    </OrgLayout>
  )
}

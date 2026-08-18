import { useEffect } from 'react'
import { Clock } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import { getRegistrationStatus } from '../api/registration'

export default function RegisterPending() {
  const navigate = useNavigate()
  const { taxisnetToken, taxisnetAfm } = useAuthStore()

  // Live-poll the registration status: the moment a staff member approves, the
  // farmer is redirected automatically to the approved screen — no manual refresh,
  // no dead-end. Polls immediately, then every 3s, and cleans up on unmount.
  useEffect(() => {
    if (!taxisnetToken || !taxisnetAfm) return
    let active = true
    const poll = async () => {
      try {
        const rec = await getRegistrationStatus(taxisnetToken, taxisnetAfm)
        if (!active) return
        if (rec.status === 'approved' || rec.status === 'enrolled') {
          navigate('/register/approved', { replace: true })
        } else if (rec.status === 'rejected') {
          // Χωρίς αυτό ο αγρότης έμενε για πάντα στο «εξετάζεται»: η απόρριψη
          // καταγραφόταν αλλά καμία οθόνη δεν την εμφάνιζε ποτέ.
          navigate('/register/rejected', { replace: true })
        }
      } catch {
        /* transient error (token refresh, network) — keep polling */
      }
    }
    poll()
    const id = setInterval(poll, 3000)
    return () => {
      active = false
      clearInterval(id)
    }
  }, [taxisnetToken, taxisnetAfm, navigate])

  const live = Boolean(taxisnetToken && taxisnetAfm)

  return (
    <AuthLayout pageTitle="Η αίτηση εξετάζεται">
      <div className="mx-auto w-full max-w-lg space-y-10">
        <div className="space-y-4 text-center">
          <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full border border-amber/25 bg-amber/10 text-amber">
            <Clock size={28} strokeWidth={2.2} />
          </span>
          <h1 className="text-2xl font-bold text-ink">Η αίτησή σας εξετάζεται</h1>
        </div>
        <Alert variant="info" title="Απαιτείται διοικητικός έλεγχος">
          Η αίτησή σας απαιτεί έλεγχο από υπάλληλο του ΟΠΕΚΕΠΕ (φορολογικός έλεγχος ή έλεγχος πτυχίου
          νέου γεωργού). Μόλις εγκριθεί, θα λάβετε email με τον προσωπικό κωδικό εγγραφής σας.
        </Alert>
        <Card>
          <p className="text-sm text-ink-muted">
            Δεν απαιτείται καμία ενέργεια από εσάς — η σελίδα ενημερώνεται <strong>αυτόματα</strong>{' '}
            μόλις εγκριθεί η αίτησή σας.
          </p>
          {live ? (
            <p className="mt-3 flex items-center gap-2 text-xs font-medium text-brand">
              <span className="relative flex h-2 w-2">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-brand/60" />
                <span className="relative inline-flex h-2 w-2 rounded-full bg-brand" />
              </span>
              Έλεγχος κατάστασης σε πραγματικό χρόνο…
            </p>
          ) : (
            // Η ταυτοποίηση Taxisnet έληξε (ζει μία ώρα και δεν ανανεώνεται).
            // Χωρίς αυτό το μήνυμα η σελίδα εξακολουθούσε να υπόσχεται αυτόματη
            // ενημέρωση ενώ το polling είχε ήδη σταματήσει — ο αγρότης περίμενε
            // μια οθόνη που δεν επρόκειτο ποτέ να αλλάξει.
            <p className="mt-3 text-xs font-medium text-amber">
              Η ταυτοποίησή σας έληξε, οπότε η σελίδα δεν ενημερώνεται πλέον αυτόματα. Η αίτησή σας
              συνεχίζει κανονικά — θα λάβετε email μόλις εγκριθεί.
            </p>
          )}
          <p className="mt-2 text-xs text-ink-faint">
            Περιβάλλον επίδειξης: τα μηνύματα αποστέλλονται στο Mailpit (http://localhost:8025).
          </p>
        </Card>
        <div className="flex flex-col items-center gap-2">
          {!live && (
            <Button onClick={() => navigate('/register')}>Νέα ταυτοποίηση για έλεγχο κατάστασης</Button>
          )}
          <Button variant="secondary" onClick={() => navigate('/')}>
            Επιστροφή στην αρχική
          </Button>
        </div>
      </div>
    </AuthLayout>
  )
}

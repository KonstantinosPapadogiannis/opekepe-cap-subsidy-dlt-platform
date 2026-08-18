import { useLocation, useNavigate } from 'react-router-dom'
import { ShieldCheck, KeyRound, Clock, RotateCcw, LogIn } from 'lucide-react'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import type { RegistrationEligibility } from '../api/registration'

/**
 * Η οθόνη που βλέπει όποιος ΔΕΝ δικαιούται να (ξανα)εγγραφεί.
 *
 * ── ΓΙΑΤΙ ΥΠΑΡΧΕΙ ────────────────────────────────────────────────────────────
 *
 * Ένας αγρότης με ολοκληρωμένη εγγραφή και ενεργό wallet μπορούσε να ξεκινήσει
 * ολόκληρη τη διαδικασία από την αρχή: Taxisnet, φόρμα, ακόμη και μεταφόρτωση
 * πτυχίου — και να εκδώσει ΔΕΥΤΕΡΗ ψηφιακή ταυτότητα. Η άρνηση υπάρχει πλέον στον
 * server (backends/opekepe/onboarding_guard.go) και είναι εκείνη που μετράει· αυτή
 * η σελίδα είναι το να το πει κανείς σαν υπηρεσία και όχι σαν σφάλμα.
 *
 * Το ΚΕΙΜΕΝΟ δεν γράφεται εδώ: έρχεται από τον server, ώστε ο λόγος της άρνησης να
 * είναι κατά λέξη ο ίδιος είτε τον δει κανείς πριν τη φόρμα είτε ως απάντηση στην
 * υποβολή. Εδώ αποφασίζεται μόνο ΤΙ ΚΟΥΜΠΙ έχει νόημα για κάθε περίπτωση — και
 * αυτό είναι το μισό της χρησιμότητας: «είστε ήδη εγγεγραμμένος» χωρίς διέξοδο
 * είναι αδιέξοδο, όχι απάντηση.
 */

const FALLBACK: RegistrationEligibility = {
  allowed: false,
  code: 'ALREADY_ENROLLED',
  title: 'Δεν είναι δυνατή νέα εγγραφή',
  message:
    'Για το ΑΦΜ σας υπάρχει ήδη εγγραφή στην Πύλη Αγρότη. Κάθε ΑΦΜ αντιστοιχεί σε μία και μόνη ' +
    'ψηφιακή ταυτότητα, οπότε δεύτερη εγγραφή δεν επιτρέπεται.',
  action: 'Συνδεθείτε με το ΟΠΕΚΕΠΕ Wallet ή, αν το χάσατε, χρησιμοποιήστε την «Ανάκτηση πρόσβασης».',
}

export default function RegisterBlocked() {
  const navigate = useNavigate()
  const state = (useLocation().state ?? {}) as { eligibility?: RegistrationEligibility }
  const e = state.eligibility ?? FALLBACK

  // Ένα εικονίδιο ανά λόγο — ο αγρότης καταλαβαίνει «εκκρεμεί» από «ολοκληρώθηκε»
  // πριν καν διαβάσει.
  const Icon =
    e.code === 'PENDING_REVIEW' ? Clock : e.code === 'AWAITING_ENROLMENT' ? KeyRound : ShieldCheck

  return (
    <AuthLayout pageTitle={e.title}>
      <div className="mx-auto w-full max-w-lg space-y-6">
        <div className="space-y-4 text-center">
          <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full border border-brand/25 bg-brand/10 text-brand">
            <Icon size={28} strokeWidth={2.2} />
          </span>
          <h1 className="m-0 text-2xl font-bold text-ink">{e.title}</h1>
        </div>

        <Card padding="sm">
          <p className="m-0 text-sm leading-relaxed text-ink-muted">{e.message}</p>
        </Card>

        {e.action && (
          <Alert variant="info" title="Τι μπορείτε να κάνετε">
            {e.action}
          </Alert>
        )}

        <div className="flex flex-col gap-2">
          {/* Εγκεκριμένος αλλά χωρίς πιστοποιητικό: η μόνη οθόνη που του λείπει. */}
          {e.code === 'AWAITING_ENROLMENT' && (
            <Button size="lg" fullWidth onClick={() => navigate('/enroll')}>
              <KeyRound size={16} /> Έκδοση πιστοποιητικού με τον κωδικό του email
            </Button>
          )}

          {/* Ήδη εγγεγραμμένος: είσοδος με το wallet, ή ανάκτηση αν το έχασε. Η
              ανάκτηση ΔΕΝ εκδίδει δεύτερη ταυτότητα — αντικαθιστά την υπάρχουσα
              αφού πρώτα την απενεργοποιήσει on-chain (backends/opekepe/recovery.go). */}
          {e.code === 'ALREADY_ENROLLED' && (
            <>
              <Button size="lg" fullWidth onClick={() => navigate('/login')}>
                <LogIn size={16} /> Είσοδος με το ΟΠΕΚΕΠΕ Wallet
              </Button>
              <Button variant="secondary" fullWidth onClick={() => navigate('/recover')}>
                <RotateCcw size={16} /> Έχασα την πρόσβαση στο wallet μου
              </Button>
            </>
          )}

          {e.code === 'PENDING_REVIEW' && (
            <Button size="lg" fullWidth onClick={() => navigate('/register/pending')}>
              Παρακολούθηση της αίτησής μου
            </Button>
          )}

          {/* Βλάβη μητρώου: δεν είναι άρνηση, είναι «ξαναδοκιμάστε». Δεν στέλνουμε
              πουθενά αλλού — η εγγραφή είναι πράγματι διαθέσιμη, απλώς όχι τώρα. */}
          {e.code === 'REGISTRY_UNAVAILABLE' && (
            <Button size="lg" fullWidth onClick={() => navigate('/register')}>
              Δοκιμάστε ξανά
            </Button>
          )}

          <Button variant="ghost" fullWidth onClick={() => navigate('/')}>
            Επιστροφή στην αρχική
          </Button>
        </div>
      </div>
    </AuthLayout>
  )
}

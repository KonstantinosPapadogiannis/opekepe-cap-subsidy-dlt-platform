import { useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { startTaxisnetLogin } from '../api/oauth'
import { useAuthStore } from '../store/auth'
import { AuthLayout } from '../components/layout/AuthLayout'
import { BrandMark } from '../components/web3/Brand'
import type { RegistrationEligibility } from '../api/registration'

/**
 * Μεταβατική σελίδα ανακατεύθυνσης προς την αυθεντικοποίηση Taxisnet.
 *
 * ── ΤΟ ΠΡΩΤΟ ΑΠΟ ΤΡΙΑ ΦΡΑΓΜΑΤΑ ──────────────────────────────────────────────
 *
 * Αν αυτό το browser κρατά ΗΔΗ ταυτότητα αγρότη, η εγγραφή σταματά ΕΔΩ — πριν
 * καν σταλεί ο πολίτης στην ΑΑΔΕ. Δεν είναι μέτρο ασφαλείας (ο έλεγχος που
 * μετράει ζει στον server, βλ. onboarding_guard.go)· είναι το να μη στέλνει
 * κανείς έναν ήδη εγγεγραμμένο αγρότη σε μια διαδρομή τεσσάρων οθονών που
 * τελειώνει σε άρνηση. Το wallet είναι η μόνη πηγή που ξέρουμε ΠΡΙΝ το login.
 *
 * Τα άλλα δύο φράγματα: ο έλεγχος επιλεξιμότητας στο RegisterApplication (μετά
 * το Taxisnet, όταν πια ξέρουμε το ΑΦΜ) και ο ίδιος έλεγχος μέσα στο
 * submitRequest του server, που δεν παρακάμπτεται από κανέναν client.
 */

const ALREADY_HAS_WALLET: RegistrationEligibility = {
  allowed: false,
  code: 'ALREADY_ENROLLED',
  title: 'Αυτή η συσκευή έχει ήδη ψηφιακή ταυτότητα αγρότη',
  message:
    'Στο ΟΠΕΚΕΠΕ Wallet αυτού του browser υπάρχει ήδη ενεργή ψηφιακή ταυτότητα. Κάθε αγρότης ' +
    'έχει μία και μόνη ταυτότητα, οπότε δεν είναι δυνατή νέα εγγραφή όσο αυτή υπάρχει.',
  action:
    'Για είσοδο, ξεκλειδώστε το wallet από την επέκταση και συνδεθείτε από την αρχική σελίδα — ' +
    'από εκεί γίνεται και η ανάκτηση πρόσβασης, αν χάσατε τη συσκευή σας. Αν θέλετε να εγγραφεί ' +
    'ΑΛΛΟΣ αγρότης σε αυτόν τον υπολογιστή, διαγράψτε πρώτα την υπάρχουσα ταυτότητα από την ' +
    'επέκταση («Διαγραφή ταυτότητας»).',
}

export default function Register() {
  const navigate = useNavigate()
  const { isEnrolled, walletChecked } = useAuthStore()

  useEffect(() => {
    // Περιμένουμε την πρώτη ΖΩΝΤΑΝΗ ανάγνωση της επέκτασης πριν αποφασίσουμε: το
    // isEnrolled είναι persisted, οπότε αμέσως μετά από refresh μπορεί να είναι
    // stale προς τις δύο κατευθύνσεις (σβησμένο wallet που δείχνει εγγεγραμμένο,
    // ή το αντίστροφο). Μια λάθος απόφαση εδώ είτε κλειδώνει έξω νέο αγρότη είτε
    // στέλνει τον ήδη εγγεγραμμένο στη διαδρομή που θέλουμε να αποφύγει.
    if (!walletChecked) return
    if (isEnrolled) {
      navigate('/register/blocked', { replace: true, state: { eligibility: ALREADY_HAS_WALLET } })
      return
    }
    startTaxisnetLogin().catch(console.error)
  }, [walletChecked, isEnrolled, navigate])

  return (
    <AuthLayout pageTitle="Ανακατεύθυνση">
      <div className="flex flex-col items-center gap-4 text-center">
        <BrandMark size={52} className="animate-float-slow" />
        <p className="m-0 text-lg font-bold text-ink">Ανακατεύθυνση στην αυθεντικοποίηση</p>
        <p className="m-0 flex items-center gap-2 text-sm text-ink-muted" role="status">
          <span className="h-4 w-4 animate-spin rounded-full border-2 border-white/10 border-t-brand" aria-hidden="true" />
          Μεταφέρεστε στο TaxisNet (ΑΑΔΕ)…
        </p>
      </div>
    </AuthLayout>
  )
}

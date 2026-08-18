import { Routes, Route, Navigate } from 'react-router-dom'
import type { ReactElement } from 'react'
import { useEffect } from 'react'
import { useAuthStore } from './store/auth'
import { wallet } from './api/wallet'
import Landing from './pages/Landing'
import Dashboard from './pages/Dashboard'
import Applications from './pages/Applications'
import Entitlements from './pages/Entitlements'
import EntitlementRequest from './pages/EntitlementRequest'
import Enrollment from './pages/Enrollment'
import ApplicationStatus from './pages/ApplicationStatus'
import SubsidyForm from './pages/SubsidyForm'
import Register from './pages/Register'
import RegisterCallback from './pages/RegisterCallback'
import RegisterApplication from './pages/RegisterApplication'
import RegisterPending from './pages/RegisterPending'
import RegisterApproved from './pages/RegisterApproved'
import RegisterRejected from './pages/RegisterRejected'
import RegisterBlocked from './pages/RegisterBlocked'
import RecoverAccount from './pages/RecoverAccount'
import RecoverConfirm from './pages/RecoverConfirm'
import RecoverApproved from './pages/RecoverApproved'
import Login from './pages/Login'
import GuideEAE from './pages/GuideEAE'
import Faq from './pages/Faq'
import EntitlementsGuide from './pages/EntitlementsGuide'
import Circulars from './pages/Circulars'
import SystemStatus from './pages/SystemStatus'
import TermsOfUse from './pages/TermsOfUse'
import PrivacyPolicy from './pages/PrivacyPolicy'
import AccessibilityStatement from './pages/AccessibilityStatement'
import CookiePolicy from './pages/CookiePolicy'

/**
 * Gate for the authenticated farmer area. Three independent conditions, each with
 * its own destination so the redirect always tells the farmer what to do next:
 *   • no keys in wallet       → /         (public landing — it shows «Εγγραφή»;
 *                                          e.g. the farmer deleted their wallet
 *                                          identity, so send them home, not to a
 *                                          dead-end /enroll that needs an email secret)
 *   • not signed into portal  → /         (public landing — they logged out)
 *   • wallet locked           → /login    (unlock in the extension, then resume)
 */
function RequireSession({ children }: { children: ReactElement }) {
  const { isEnrolled, isUnlocked, walletChecked, sessionActive } = useAuthStore()
  if (!isEnrolled) return <Navigate to="/" replace />
  if (!sessionActive) return <Navigate to="/" replace />
  // Wait for the first live read of the extension before deciding, so an unlocked
  // wallet doesn't flash the /login screen on every page refresh.
  if (!walletChecked) {
    return (
      <div className="flex h-screen items-center justify-center bg-bg">
        <div className="h-8 w-8 animate-spin rounded-full border-2 border-white/10 border-t-brand" />
      </div>
    )
  }
  if (!isUnlocked) return <Navigate to="/login" replace />
  return children
}

/**
 * WalletSync keeps the app's lock state a live MIRROR of the extension. The wallet
 * owns lock/unlock; the page only reflects it. We poll the extension (and re-check
 * on focus/visibility, so a lock/unlock done in the popup shows up immediately when
 * the user returns) and push the result into the auth store — never the reverse.
 */
function WalletSync() {
  useEffect(() => {
    let stopped = false
    let inFlight = false

    const sync = async () => {
      if (inFlight) return
      inFlight = true
      try {
        const s = await wallet.getStatus()
        if (stopped) return
        const st = useAuthStore.getState()
        if (s.isEnrolled && s.farmerId) {
          const afm = s.farmerId.replace(/^farmer_/, '')
          // ΑΛΛΑΞΕ Η ΤΑΥΤΟΤΗΤΑ ΤΟΥ WALLET ⇒ ΟΛΑ ΤΑ ΠΑΛΙΑ ΔΙΑΠΙΣΤΕΥΤΗΡΙΑ ΠΕΘΑΙΝΟΥΝ.
          //
          // Ο έλεγχος ήταν `if (!st.isEnrolled)`, δηλαδή το store υιοθετούσε ΑΦΜ μόνο
          // όσο ήταν άδειο. Μόλις κάποιο ΑΦΜ γραφόταν, μια αλλαγή ταυτότητας στην
          // επέκταση — δεύτερος αγρότης στο ίδιο browser, εισαγωγή αντιγράφου, νέα
          // εγγραφή μετά από διαγραφή — περνούσε ΑΠΑΡΑΤΗΡΗΤΗ: η σελίδα συνέχιζε να
          // δείχνει το προηγούμενο ΑΦΜ και, χειρότερα, το αποθηκευμένο farmer session
          // token του ΠΡΟΗΓΟΥΜΕΝΟΥ αγρότη έμενε έγκυρο έως 30 λεπτά. Το backend
          // εμπιστεύεται το token, όχι την οθόνη — άρα διάβαζε τον φάκελο του πρώτου.
          //
          // Το logout καθαρίζει ΚΑΙ το session token (store/auth.ts) και το cert.
          if (st.isEnrolled && st.afm && st.afm !== afm) {
            st.logout()
            useAuthStore.getState().setFarmer(afm, afm)
            useAuthStore.getState().setWalletChecked(true)
            return
          }
          if (!st.isEnrolled) st.setFarmer(afm, afm)
          // The certificate lives in the wallet keystore; the store only caches it
          // (persisted). After a device transfer / wallet import / cleared browser
          // storage the wallet still holds the identity but the store has no cert,
          // so self-custody signing would fail with «Δεν είστε εγγεγραμμένος» even
          // though the wallet is enrolled and unlocked. Pull the cert back from the
          // wallet (it is public — no unlock needed) so signing works without a
          // re-enrollment.
          if (!st.cert) {
            try {
              const c = await wallet.getCert()
              if (stopped) return
              if (c?.cert) useAuthStore.getState().setCert(c.cert)
            } catch {
              /* cert not retrievable yet (extension asleep) — retry next tick */
            }
          }
          const unlocked = s.isLocked === false
          if (useAuthStore.getState().isUnlocked !== unlocked)
            useAuthStore.getState().setUnlocked(unlocked)
        } else if (s.isEnrolled === false) {
          // Η επέκταση αναφέρει ΟΡΙΣΤΙΚΑ ότι δεν υπάρχει ταυτότητα (π.χ. ο χρήστης
          // αφαίρεσε/επανεγκατέστησε το wallet). Καθαρίζουμε το stale session ώστε
          // η πύλη να μην κολλήσει σε οθόνη «ξεκλείδωμα» για wallet που δεν υπάρχει —
          // ο RequireSession θα οδηγήσει στην επανεγγραφή.
          if (st.isEnrolled || st.sessionActive || st.isUnlocked) st.logout()
        } else if (st.isUnlocked) {
          st.setUnlocked(false)
        }
      } catch {
        // extension asleep / not installed — leave state as-is
      } finally {
        inFlight = false
        if (!stopped && !useAuthStore.getState().walletChecked) {
          useAuthStore.getState().setWalletChecked(true)
        }
      }
    }

    sync()
    // Polling ως εφεδρεία· ο κύριος συγχρονισμός γίνεται ΑΜΕΣΑ μέσω του push
    // event που στέλνει η επέκταση όταν αλλάζει το κλείδωμα (βλ. παρακάτω).
    const id = window.setInterval(sync, 1500)
    const onFocus = () => sync()
    // Push από την επέκταση (content script) → ακαριαίος συγχρονισμός lock/unlock.
    const onWalletEvent = (e: MessageEvent) => {
      if (e.source !== window) return
      if ((e.data as { type?: string })?.type === 'OPEKEPE_WALLET_EVENT') sync()
    }
    window.addEventListener('focus', onFocus)
    window.addEventListener('message', onWalletEvent)
    document.addEventListener('visibilitychange', onFocus)
    return () => {
      stopped = true
      window.clearInterval(id)
      window.removeEventListener('focus', onFocus)
      window.removeEventListener('message', onWalletEvent)
      document.removeEventListener('visibilitychange', onFocus)
    }
  }, [])
  return null
}

/**
 * TaxisnetExpiry αποσύρει το Taxisnet token τη στιγμή που λήγει.
 *
 * Το token της ΑΑΔΕ ζει μία ώρα και ΔΕΝ ανανεώνεται — δεν υπάρχει refresh token
 * στη ροή. Όσο κανείς δεν το αποσύρει, η πύλη συνεχίζει να το στέλνει: κάθε
 * ανάγνωση γυρίζει 401 και ο interceptor σβήνει διαπιστευτήρια σε κάθε αποτυχία.
 * Ο νέος γεωργός που περιμένει έλεγχο πτυχίου κάθεται σε αυτή ακριβώς την οθόνη
 * για ώρες, οπότε δεν είναι ακραία περίπτωση — είναι η κανονική.
 *
 * Το να το σβήσουμε ΡΗΤΑ κάνει τη λήξη ορατή αντί για σιωπηλή: οι σελίδες έχουν
 * ήδη διαδρομή για «δεν υπάρχει token» και δείχνουν «απαιτείται ταυτοποίηση»,
 * που είναι η αλήθεια, με κουμπί που τη διορθώνει.
 */
function TaxisnetExpiry() {
  const expiresAt = useAuthStore((s) => s.taxisnetExpiresAt)
  useEffect(() => {
    if (!expiresAt) return
    const clear = () => useAuthStore.getState().clearTaxisnet()
    const left = expiresAt - Date.now()
    if (left <= 0) {
      clear()
      return
    }
    // setTimeout δεν πυροδοτεί αξιόπιστα μετά από sleep/κλειδωμένη οθόνη, οπότε
    // ελέγχουμε και περιοδικά — αλλιώς ο υπολογιστής που ξύπνησε συνεχίζει με
    // ληγμένο token μέχρι το επόμενο refresh.
    const t = window.setTimeout(clear, left)
    const id = window.setInterval(() => {
      if (Date.now() >= expiresAt) clear()
    }, 30_000)
    return () => {
      window.clearTimeout(t)
      window.clearInterval(id)
    }
  }, [expiresAt])
  return null
}

export default function App() {
  return (
    <>
      <WalletSync />
      <TaxisnetExpiry />
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/register" element={<Register />} />
        <Route path="/register/callback" element={<RegisterCallback />} />
        <Route path="/register/application" element={<RegisterApplication />} />
        <Route path="/register/pending" element={<RegisterPending />} />
        <Route path="/register/approved" element={<RegisterApproved />} />
        <Route path="/register/rejected" element={<RegisterRejected />} />
        <Route path="/register/blocked" element={<RegisterBlocked />} />
        <Route path="/recover" element={<RecoverAccount />} />
        <Route path="/recover/confirm" element={<RecoverConfirm />} />
        <Route path="/recover/approved" element={<RecoverApproved />} />
        <Route path="/login" element={<Login />} />
        <Route path="/enroll" element={<Enrollment />} />
        <Route path="/help/guide" element={<GuideEAE />} />
        <Route path="/help/faq" element={<Faq />} />
        <Route path="/help/entitlements" element={<EntitlementsGuide />} />
        <Route path="/help/circulars" element={<Circulars />} />
        <Route path="/help/status" element={<SystemStatus />} />
        <Route path="/legal/terms" element={<TermsOfUse />} />
        <Route path="/legal/privacy" element={<PrivacyPolicy />} />
        <Route path="/legal/accessibility" element={<AccessibilityStatement />} />
        <Route path="/legal/cookies" element={<CookiePolicy />} />
        <Route path="/dashboard" element={<RequireSession><Dashboard /></RequireSession>} />
        <Route path="/applications" element={<RequireSession><Applications /></RequireSession>} />
        <Route path="/applications/:id" element={<RequireSession><ApplicationStatus /></RequireSession>} />
        <Route path="/entitlements" element={<RequireSession><Entitlements /></RequireSession>} />
        <Route path="/entitlements/request" element={<RequireSession><EntitlementRequest /></RequireSession>} />
        <Route path="/apply" element={<RequireSession><SubsidyForm /></RequireSession>} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </>
  )
}

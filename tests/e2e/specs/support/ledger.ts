import type { APIRequestContext } from '@playwright/test'

// ═══════════════════════════════════════════════════════════════════════════════
// ledger.ts — ΑΝΑΓΝΩΣΗ ΚΑΤΑΣΤΑΣΗΣ ΑΓΡΟΤΗ ΑΠΕΥΘΕΙΑΣ ΑΠΟ ΤΟ ΚΑΘΟΛΙΚΟ
//
// ΓΙΑΤΙ ΥΠΑΡΧΕΙ ΑΥΤΟ ΤΟ ΑΡΧΕΙΟ
// ────────────────────────────
// Τα specs διάβαζαν την κατάσταση του αγρότη από το `/api/farmer/*?afm=…` — 29
// σημεία σε 9 αρχεία, όλα ανώνυμα. Εκείνα τα endpoints απαιτούν πλέον **farmer
// session**: ο αγρότης αποδεικνύει ποιος είναι υπογράφοντας ένα nonce με το
// πορτοφόλι του (SIGN_SESSION). Ανώνυμο αίτημα παίρνει **401**.
//
// Αυτό είναι σωστό — ο φάκελος ενός αγρότη δεν διαβάζεται με μόνο το ΑΦΜ του,
// αλλιώς οποιοσδήποτε απαριθμεί δικαιούχους. Τα specs όμως εξακολουθούσαν να
// ρωτούν ανώνυμα, οπότε κάθε βρόχος δημοσκόπησης εξαντλούσε το χρονικό του όριο
// και ανέφερε «τα δικαιώματα δεν εκδόθηκαν» / «δεν αξιολογήθηκε επιλεξιμότητα» —
// ενώ όλα είχαν γίνει κανονικά. Δηλαδή μια **σκλήρυνση ασφαλείας** εμφανιζόταν ως
// αποτυχία της επιχειρησιακής λογικής: ο χειρότερος τύπος ψευδώς θετικού, γιατί
// στέλνει τον αναγνώστη να ψάξει τον υπολογισμό των ποσών.
//
// ΓΙΑΤΙ ΤΟ ΚΑΘΟΛΙΚΟ ΚΑΙ ΟΧΙ ΜΙΑ ΨΕΥΤΙΚΗ ΣΥΝΕΔΡΙΑ
// Ο έλεγχος αφορά **τι γράφτηκε στην αλυσίδα**. Το CouchDB είναι η αυθεντική πηγή
// γι' αυτό, χωρίς να χρειάζεται συνεδρία — και δεν παρακάμπτει καμία εγγύηση, γιατί
// η ίδια η όψη του αγρότη μέσα από την πύλη ελέγχεται ξεχωριστά, στον browser, με
// πραγματικό session (βλ. entitlement-request.spec.ts).
//
// ΤΟ ΟΡΙΟ: αυτές οι συναρτήσεις ΔΕΝ αποδεικνύουν ότι η πύλη εμφανίζει σωστά τα
// δεδομένα. Αποδεικνύουν ότι το καθολικό τα περιέχει. Οι δύο έλεγχοι είναι
// συμπληρωματικοί και κανένας δεν αντικαθιστά τον άλλον.
// ═══════════════════════════════════════════════════════════════════════════════

const COUCH = 'http://localhost:5984'
const ENT_DB = `${COUCH}/subsidychannel_entitlement-chaincode`
const SUB_DB = `${COUCH}/subsidychannel_subsidy-chaincode`

const auth = () => ({
  Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}`,
})

/** Ένα έγγραφο με σύνθετο κλειδί. `null` όταν δεν υπάρχει — ποτέ throw. */
async function doc(
  request: APIRequestContext,
  db: string,
  key: string,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
): Promise<any | null> {
  const res = await request.get(`${db}/${encodeURIComponent(key)}`, { headers: auth() })
  if (!res.ok()) return null
  const body = await res.json()
  return body?.error ? null : body
}

/**
 * ENT_REQ::{αφμ}::{περίοδος} — η αίτηση δικαιωμάτων με την κατάστασή της.
 *
 * ΠΡΟΣΟΧΗ ΣΤΟ ΚΛΕΙΔΙ: διπλή άνω-κάτω τελεία ΚΑΙ στα δύο σημεία. Η κατανομή
 * (`ENT_ALLOC`) χρησιμοποιεί άλλη σύμβαση — `{αφμ}_{περίοδος}` με κάτω παύλα —
 * γιατί κλειδώνεται στο requestId. Δύο διαφορετικές συμβάσεις στην ίδια αλυσίδα:
 * γι' αυτό υπάρχουν αυτές οι συναρτήσεις αντί για κατασκευή κλειδιού επί τόπου.
 */
export const entitlementRequest = (request: APIRequestContext, afm: string, kapPeriod: string) =>
  doc(request, ENT_DB, `ENT_REQ::${afm}::${kapPeriod}`)

/**
 * FARMER::{αφμ} — το μητρώο γεωργού. Ζει στα ΚΟΙΝΑ μοντέλα, οπότε γράφεται από την
 * αλυσίδα δικαιωμάτων: γι' αυτό διαβάζεται από το entitlement DB και όχι από το
 * subsidy, παρότι «ο γεωργός» δεν ανήκει εννοιολογικά σε καμία από τις δύο.
 */
export const farmerRecord = (request: APIRequestContext, afm: string) =>
  doc(request, ENT_DB, `FARMER::${afm}`)

/** ENT_SUMMARY::{αφμ}::{περίοδος} — `activeCount` / `totalCount` δικαιωμάτων. */
export const entitlementSummary = (request: APIRequestContext, afm: string, kapPeriod: string) =>
  doc(request, ENT_DB, `ENT_SUMMARY::${afm}::${kapPeriod}`)

/** ENT_ALLOC::{αφμ}_{περίοδος} — η εγγραφή κατανομής με ποινές/αποκλεισμό. */
export const entitlementAllocation = (request: APIRequestContext, afm: string, kapPeriod: string) =>
  doc(request, ENT_DB, `ENT_ALLOC::${afm}_${kapPeriod}`)

/**
 * Η ΕΑΕ του έτους. Εντοπίζεται με ερώτημα και όχι με κλειδί: το
 * `APPLICATION::{id}` χρησιμοποιεί σύνοψη που δεν προβλέπεται από τον ΑΦΜ, και το
 * `ACTIVE_APP::{αφμ}::{έτος}` αποθηκεύεται ως δυαδικό συνημμένο.
 */
export async function subsidyApplication(
  request: APIRequestContext,
  afm: string,
  year: number,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
): Promise<any | null> {
  const res = await request.post(`${SUB_DB}/_find`, {
    headers: { ...auth(), 'Content-Type': 'application/json' },
    data: {
      selector: { docType: 'subsidy_application', farmerId: afm, submissionYear: year },
      limit: 1,
    },
  })
  if (!res.ok()) return null
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  return (((await res.json()) as any)?.docs ?? [])[0] ?? null
}

/** Καταστάσεις από τις οποίες μια αίτηση δικαιωμάτων δεν προχωρά άλλο. */
export const TERMINAL_ENT_STATUSES = ['REJECTED', 'COMPLETED', 'ALLOCATED'] as const

/**
 * Περιμένει η αίτηση δικαιωμάτων να φτάσει σε τελική κατάσταση.
 * Επιστρέφει την εγγραφή, ή `null` στη λήξη του χρόνου — ο καλών κρίνει.
 */
export async function waitEntitlementTerminal(
  request: APIRequestContext,
  afm: string,
  kapPeriod: string,
  timeoutMs = 90_000,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
): Promise<any | null> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const req = await entitlementRequest(request, afm, kapPeriod)
    if (req?.status && (TERMINAL_ENT_STATUSES as readonly string[]).includes(req.status)) return req
    await new Promise((r) => setTimeout(r, 1500))
  }
  return null
}

/** Περιμένει να εκδοθούν δικαιώματα (activeCount > 0). */
export async function waitEntitlementsIssued(
  request: APIRequestContext,
  afm: string,
  kapPeriod: string,
  timeoutMs = 90_000,
): Promise<number> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const s = await entitlementSummary(request, afm, kapPeriod)
    if (s?.activeCount > 0) return s.activeCount as number
    await new Promise((r) => setTimeout(r, 1500))
  }
  return 0
}

/** Περιμένει να αξιολογηθεί επιλεξιμότητα (eligibleAmount > 0). */
export async function waitEligibilityAssessed(
  request: APIRequestContext,
  afm: string,
  year: number,
  timeoutMs = 90_000,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
): Promise<any | null> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const app = await subsidyApplication(request, afm, year)
    if (app?.eligibleAmount > 0) return app
    await new Promise((r) => setTimeout(r, 1500))
  }
  return null
}

import { test, expect } from '@playwright/test'
import { scenarioCitizen } from '../support/citizens'
import {
  installWalletMock,
  registerApproveAndEnroll,
  resetRegistration,
  taxisnetLogin,
} from '../support/selfCustody'

// ΤΟ ΠΕΡΙΣΤΑΤΙΚΟ, ΩΣ TEST.
//
// Ένας αγρότης ολοκλήρωσε τα πάντα — αίτηση, έγκριση, έκδοση πιστοποιητικού, είσοδο
// στο dashboard — και μετά ξαναπήγε από την αρχή στο Taxisnet και ΞΑΝΑΕΒΓΑΛΕ
// ταυτότητα. Η βάση κρατούσε (το μερικό μοναδικό ευρετήριο εμπόδισε δεύτερη γραμμή)·
// αυτό που δεν κρατούσε τίποτα ήταν η ΕΚΔΟΣΗ: το /api/farmer/enroll ήταν σκέτος
// αναμεταδότης προς την Αρχή Πιστοποίησης, και το Fabric CA τρέχει με
// maxenrollments: -1, δηλαδή ο «κωδικός μίας χρήσης» του email εκδίδει καινούριο
// πιστοποιητικό όσες φορές του ζητηθεί, για πάντα.
//
// Το spec οδηγεί την ΠΡΑΓΜΑΤΙΚΗ ροή (Taxisnet OAuth, Mailpit, αληθινό ζεύγος
// κλειδιών P-256 στη σελίδα) μέχρι το dashboard, και μετά επιχειρεί ακριβώς αυτό
// που πέτυχε τότε — από την πύλη ΚΑΙ παρακάμπτοντάς την με απευθείας HTTP, γιατί
// ένας φύλακας που ζει μόνο στο frontend δεν είναι φύλακας.
//
// Ο κανόνας που φυλάει: ένα ΑΦΜ ⇒ μία εγγραφή ⇒ ένα πιστοποιητικό. Η μόνη νόμιμη
// επανέκδοση είναι η ανάκτηση χαμένου wallet (recovery.go), που απαιτεί ταυτοποίηση
// Taxisnet και απενεργοποιεί πρώτα το παλιό κλειδί on-chain.

const OPEKEPE_API = 'http://localhost:8090'

// index 2: «φρέσκος» πολίτης που δεν τον έχει ήδη εγγράψει άλλο σενάριο. Το spec
// μεταλλάσσει μόνιμη κατάσταση (γραμμή μητρώου + ταυτότητα CA + on-chain farmer),
// οπότε καθαρίζει τη γραμμή του πριν ξεκινήσει, όπως κάνει και το onboarding spec.
const CITIZEN = scenarioCitizen('NORMAL_SMALL', 2)

test.describe('farmer-portal — ένα ΑΦΜ, μία ταυτότητα (:8181, live)', () => {
  test('ο ήδη εγγεγραμμένος αγρότης δεν μπορεί να ξαναγραφτεί ούτε να ξαναεκδώσει πιστοποιητικό', async ({
    page,
    request,
  }) => {
    await installWalletMock(page)
    await registerApproveAndEnroll(page, request, CITIZEN)
    await expect(page).toHaveURL(/\/dashboard/)

    // ── ① Η ΠΥΛΗ: ξανά από την αρχή, όπως το έκανε ο χρήστης ──────────────────
    //
    // Το wallet κρατά πλέον ταυτότητα, οπότε το /register σταματά ΠΡΙΝ καν σταλεί ο
    // πολίτης στην ΑΑΔΕ — δεν έχει νόημα να διασχίσει τέσσερις οθόνες για να
    // απορριφθεί στο τέλος.
    await page.goto('/register')
    await expect(page).toHaveURL(/\/register\/blocked/, { timeout: 15_000 })
    await expect(page.getByText(/ήδη/i).first()).toBeVisible()
    // Η άρνηση δίνει διέξοδο — αλλά ΜΟΝΟ μία, προς την αρχική. Η είσοδος με το wallet
    // και η ανάκτηση πρόσβασης ζουν ήδη εκεί και δούλευαν πριν από αυτή την οθόνη·
    // αντίγραφά τους εδώ θα ήταν ένα δεύτερο μέρος να μείνει συγχρονισμένο.
    await expect(page.getByRole('button', { name: 'Επιστροφή στην αρχική' })).toBeVisible()
    await expect(page.getByRole('button', { name: /Είσοδος με το ΟΠΕΚΕΠΕ Wallet/ })).toHaveCount(0)
    await expect(page.getByRole('button', { name: /Έχασα την πρόσβαση/ })).toHaveCount(0)
  })

  test('η άρνηση επιβάλλεται στον server, όχι μόνο στην πύλη', async ({ page, request }) => {
    await installWalletMock(page)
    await registerApproveAndEnroll(page, request, CITIZEN)

    // Το Taxisnet token του πολίτη, από την ΠΡΑΓΜΑΤΙΚΗ ανταλλαγή — ό,τι ακριβώς θα
    // κρατούσε κάποιος που παρακάμπτει τη σελίδα και μιλά κατευθείαν στο API.
    //
    // Η ροή enroll καθαρίζει πια το Taxisnet token μόλις εκδοθεί το πιστοποιητικό
    // (hooks/useWallet.ts), οπότε ξαναπερνάμε από τη σύνδεση για να το πάρουμε.
    const tokenResp = page.waitForResponse(
      (r) => r.url().includes('/oauth/token') && r.request().method() === 'POST',
      { timeout: 20_000 },
    )
    // Το wallet κρατά ταυτότητα ⇒ το /register κόβει πριν το redirect. Πάμε στη
    // σύνδεση μέσω της διαδρομής ανάκτησης, που είναι ο ΝΟΜΙΜΟΣ λόγος να ξαναδεί
    // κανείς Taxisnet ενώ έχει ήδη εγγραφεί. Σταματάμε στο /recover/confirm χωρίς
    // να υποβάλουμε: μια πραγματική ανάκτηση θα απενεργοποιούσε το κλειδί on-chain.
    await page.goto('/recover')
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(CITIZEN.afm)
    await page.locator('input[name="password"]').fill(CITIZEN.password)
    await page.locator('button[type="submit"], input[type="submit"]').first().click()
    const token = ((await (await tokenResp).json()) as { access_token?: string }).access_token ?? ''
    expect(token, 'χρειάζεται πραγματικό Taxisnet token για να ελεγχθεί ο server').toBeTruthy()

    // ── ② Ο ΕΛΕΓΧΟΣ ΕΠΙΛΕΞΙΜΟΤΗΤΑΣ ────────────────────────────────────────────
    const elig = await request.get(`${OPEKEPE_API}/api/farmer/registration-eligibility`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(elig.status()).toBe(200)
    const decision = await elig.json()
    expect(decision.allowed).toBe(false)
    expect(decision.code).toBe('ALREADY_ENROLLED')
    expect(decision.message).toContain(CITIZEN.afm)

    // ── ③ Η ΥΠΟΒΟΛΗ, ΠΑΡΑΚΑΜΠΤΟΝΤΑΣ ΤΗΝ ΠΥΛΗ ─────────────────────────────────
    const submit = await request.post(`${OPEKEPE_API}/api/farmer/registration-request`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { afm: CITIZEN.afm, fullName: CITIZEN.name, category: 'PROFESSIONAL', birthYear: 1985 },
    })
    expect(submit.status()).toBe(409)
    expect((await submit.json()).code).toBe('ALREADY_ENROLLED')

    // ── ④ ΤΟ ΠΤΥΧΙΟ ΔΕΝ ΚΑΡΦΙΤΣΩΝΕΤΑΙ ΠΟΤΕ ΓΙΑ ΜΗ ΔΙΚΑΙΟΥΧΟ ──────────────────
    //
    // Το pin είναι ΜΟΝΙΜΟ και σε δύο κόμβους IPFS· δεν ξεκαρφιτσώνεται επειδή η
    // αίτηση απορρίφθηκε μετά. Ο φύλακας τρέχει και εδώ, πριν από κάθε γραφή.
    const upload = await request.post(`${OPEKEPE_API}/api/farmer/registration-diploma`, {
      headers: { Authorization: `Bearer ${token}` },
      multipart: {
        file: { name: 'x.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 test') },
      },
    })
    expect(upload.status()).toBe(409)
  })

  test('ο κωδικός εγγραφής του email είναι όντως μιας χρήσης', async ({ page, request }) => {
    await installWalletMock(page)
    await registerApproveAndEnroll(page, request, CITIZEN)

    // Ο κωδικός που εξαργυρώθηκε μόλις. Το Fabric CA θα τον δεχόταν ξανά ευχαρίστως
    // (maxenrollments: -1) — αυτό που τον κάνει μιας χρήσης είναι ότι η αίτηση πέρασε
    // σε `enrolled` και ο φύλακας δεν αφήνει το αίτημα να φτάσει καν στο CA.
    const res = await request.post(`${OPEKEPE_API}/api/farmer/enroll`, {
      data: {
        afm: CITIZEN.afm,
        secret: 'irrelevant-the-window-is-shut',
        csr: '-----BEGIN CERTIFICATE REQUEST-----\nMOCK\n-----END CERTIFICATE REQUEST-----',
      },
    })
    expect(res.status()).toBe(409)
    expect((await res.json()).error).toMatch(/δεν εκδίδεται δεύτερο/)
  })

  test('ο καινούριος πολίτης δεν μπλοκάρεται από τίποτα', async ({ page }) => {
    // Ο κανόνας πρέπει να απαγορεύει ΜΟΝΟ όσα πρέπει. Ένα φράγμα διπλοεγγραφής που
    // κλειδώνει έξω και τον πρωτοεγγραφόμενο έχει αντικαταστήσει ένα σφάλμα με ένα
    // χειρότερο, και θα φαινόταν εξίσου «διορθωμένο» στα υπόλοιπα tests.
    resetRegistration(CITIZEN.afm)
    await taxisnetLogin(page, CITIZEN.afm, CITIZEN.password)
    await expect(page).toHaveURL(/\/register\/application/)
    await expect(page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' })).toBeVisible({
      timeout: 15_000,
    })
  })
})

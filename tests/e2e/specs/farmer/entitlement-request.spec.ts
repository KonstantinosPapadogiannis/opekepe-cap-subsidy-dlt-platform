import { test, expect } from '@playwright/test'
import {
  installWalletMock,
  registerApproveAndEnroll,
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
  type Citizen,
} from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels } from '../support/citizens'

// E2E for the FULL self-custody «Αίτηση χορήγησης δικαιωμάτων» UI flow (:8181, live
// real-backend mode) — closes the coverage gap noted in eae_scenarios_e2e_verification
// (chaincode/backend already proven correct; this exercises the literal UI + real
// offline-signing dance on top of it). Uses a fresh, never-before-used-in-tests AFM
// with real regional-registry parcels (see feedback_e2e_needs_real_registry_parcelids)
// declared EXACTLY matching the official ΛΠΙΣ hectares — a deliberate zero-penalty
// scenario, since the penalty/exclusion tiers are already covered at chaincode level.
//
// NOTE: this file and subsidy-application.spec.ts both open/close the SAME singleton
// entitlement campaign (KAP_PERIOD is hardcoded '2023-2027' in the frontend, not
// per-test). Run them as two separate `npx playwright test <file>` invocations, never
// together in one run (fullyParallel:true would let them race on the shared campaign).

// Seed-robust: a fresh compliant PROFESSIONAL (NORMAL_MEDIUM) resolved by use-case, with
// their OWN real ΛΠΙΣ parcels — declared EXACTLY at the official hectares, a deliberate
// zero-penalty scenario (the penalty/exclusion tiers are covered at chaincode level and
// by subsidy-application). No hard-coded ΑΦΜ/parcelIds that drift on every reseed.
//
// Index 1, όχι 0: ο πολίτης του index 0 υπέβαλε χειροκίνητα αίτηση δικαιωμάτων στο dev
// ledger, και μια υποβληθείσα αίτηση δεν διαγράφεται. Με αίτηση ήδη καταχωρημένη η σελίδα
// περνά σε λειτουργία επεξεργασίας (`isEditing`) και το κουμπί γράφει «Υπογραφή και
// αποθήκευση αλλαγών» — οπότε η ΠΡΩΤΗ υποβολή, που είναι ακριβώς αυτό που ελέγχει το spec,
// δεν μπορεί πια να εκτελεστεί με εκείνον τον πολίτη. Τα indices 2 και 6 τα χρησιμοποιούν
// ήδη τα subsidy-application και scenario-entitlements αντίστοιχα.
const sc = scenarioCitizen('NORMAL_MEDIUM', 1)
const FARMER: Citizen = { afm: sc.afm, password: sc.password, name: sc.name, birthYear: sc.birthYear }
const KAP_PERIOD = '2023-2027'

const PARCELS = entitlementParcels(FARMER.afm)
// Ground truth for the allocation assertion: 1 δικαίωμα ανά επιλέξιμο εκτάριο (floor),
// zero penalty since declared == official, no young bonus (PROFESSIONAL).
const OFFICIAL_HA = Math.round(PARCELS.reduce((s, p) => s + parseFloat(p.hectares), 0) * 100) / 100
const EXPECTED_COUNT = Math.floor(OFFICIAL_HA)

test.describe.serial('farmer-portal — entitlement request (self-custody, :8181, live)', () => {
  test.setTimeout(150_000)

  test.beforeAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
  })

  test.afterAll(async ({ request }) => {
    // Leave the dev environment usable: reopen with a normal ~21-day window.
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
  })

  test('register, enroll, and submit a real self-custody αίτηση δικαιωμάτων', async ({ page, request }) => {
    await installWalletMock(page)
    await registerApproveAndEnroll(page, request, FARMER)

    // Idempotent: a prior run of this spec may have already gotten this AFM's
    // entitlements issued on-chain (Fabric state can't be reset the way the off-chain
    // registration_requests row can) — if so, EntitlementRequest.tsx's dashboard CTA
    // is gone and "Ξεκινήστε την αίτηση" never appears. Detect it and skip straight to
    // the next test's verification instead of hanging on a button that won't render.
    const preCheck = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${FARMER.afm}`)
    const alreadyIssued = preCheck.ok() && (await preCheck.json())?.totalCount > 0
    if (alreadyIssued) return

    // Dashboard → «Ξεκινήστε την αίτηση» → /entitlements/request. Client-side nav
    // only (never page.goto here) — preserves the wallet mock's in-memory keypair.
    await page.getByRole('button', { name: 'Ξεκινήστε την αίτηση' }).click()
    await page.waitForURL('**/entitlements/request')

    // Regression guard: ο κωδικός τεμαχίου γράφεται ΜΕ κενά γύρω του επίτηδες. Έτσι
    // φτάνει όταν ο αγρότης τον επικολλά, και αν το πεδίο πάψει να τον καθαρίζει, το
    // αναγνωριστικό δεν θα βρεθεί στο ΛΠΙΣ, τα επιλέξιμα εκτάρια θα βγουν μηδέν και
    // ο έλεγχος κατανομής παρακάτω θα πέσει αντί να περάσει σιωπηλά με μηδενικό ποσό.
    for (let i = 0; i < PARCELS.length; i++) {
      if (i > 0) await page.getByRole('button', { name: 'Προσθήκη' }).click()
      await page.locator(`#p-${i}-id`).fill(`  ${PARCELS[i].parcelId} `)
      await page.locator(`#p-${i}-ha`).fill(PARCELS[i].hectares)
      await page.locator(`#p-${i}-use`).selectOption(PARCELS[i].landUseCode)
    }

    await page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' }).click()
    await page.getByRole('button', { name: 'Υπογραφή και υποβολή' }).click()

    // Success screen: the wallet signed the proposal + transaction for real, and
    // the backend only relayed endorse/submit — the committed creator is the farmer.
    await expect(page.getByRole('heading', { name: 'Η αίτηση δικαιωμάτων υποβλήθηκε' })).toBeVisible({
      timeout: 20_000,
    })
    await expect(page.getByText('Η αίτησή σας καταγράφηκε οριστικά στο μητρώο')).toBeVisible()
  })

  test('force-close the campaign and verify the on-chain allocation matches hand-calculation', async ({
    request,
  }) => {
    const token = await mintOpekepeToken(request)
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)

    // Issuance is asynchronous (AADE → Regional → OPEKEPE-LPIS → Ministry cascade) — poll.
    //
    // ΓΙΑΤΙ ΔΕΝ ΔΗΜΟΣΚΟΠΕΙΤΑΙ ΠΙΑ ΤΟ /api/farmer/entitlements
    //
    // Εκείνο το endpoint δεχόταν `?afm=` χωρίς ταυτοποίηση. Πλέον απαιτεί farmer
    // session — δηλαδή υπογραφή nonce από το πορτοφόλι (SIGN_SESSION) — και
    // επιστρέφει **401** σε ανώνυμο αίτημα. Αυτό είναι το ΣΩΣΤΟ: ο φάκελος ενός
    // αγρότη δεν διαβάζεται με μόνο το ΑΦΜ του.
    //
    // Το test όμως εξακολουθούσε να ρωτά ανώνυμα, έπαιρνε 401 σε κάθε επανάληψη,
    // εξαντλούσε τα 90 s και ανέφερε «τα δικαιώματα δεν εκδόθηκαν» — ενώ είχαν
    // εκδοθεί κανονικά. Δηλαδή μια **σφιχτότερη εξουσιοδότηση** εμφανιζόταν ως
    // αποτυχία της επιχειρησιακής ροής, που είναι ο χειρότερος τύπος ψευδώς
    // θετικού: στέλνει τον αναγνώστη να ψάξει τον υπολογισμό.
    //
    // Δημοσκοπείται λοιπόν η ΑΥΘΕΝΤΙΚΗ εγγραφή — η ίδια που ελέγχουν και οι
    // ισχυρισμοί παρακάτω. Η όψη του αγρότη μέσα από την πύλη καλύπτεται ήδη από
    // το πρώτο test αυτού του αρχείου, που αποδίδει τη σελίδα με πραγματικό
    // session.
    const allocUrl = `http://localhost:5984/subsidychannel_entitlement-chaincode/ENT_ALLOC::${FARMER.afm}_${KAP_PERIOD}`
    const couch = { headers: { Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}` } }

    const deadline = Date.now() + 90_000
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let alloc: any = null
    while (Date.now() < deadline) {
      const res = await request.get(allocUrl, couch)
      if (res.ok()) {
        const body = await res.json()
        if (body?.allocatedCount > 0) {
          alloc = body
          break
        }
      }
      await new Promise((r) => setTimeout(r, 1500))
    }

    expect(alloc, 'entitlements should be issued after the campaign closes').toBeTruthy()
    expect(alloc.allocatedCount).toBe(EXPECTED_COUNT)
    // Declared == official hectares → zero-penalty path: baseCount == allocatedCount,
    // computed off the declared/official hectares (both equal), no young bonus.
    expect(alloc.declaredHa).toBe(OFFICIAL_HA)
    expect(alloc.officialHa).toBe(OFFICIAL_HA)
    expect(alloc.hectareDiffPct).toBe(0)
    expect(alloc.penaltyFraction).toBe(0)
    expect(alloc.excluded).toBe(false)
    expect(alloc.baseCount).toBe(EXPECTED_COUNT)
  })
})

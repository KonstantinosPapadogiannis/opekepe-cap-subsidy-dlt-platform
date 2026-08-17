import { test, expect } from '@playwright/test'
import {
  installWalletMock,
  registerApproveAndEnroll,
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
  openSubsidyCampaign,
  forceCloseSubsidyCampaign,
  type Citizen,
} from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, subsidyParcels, fillSubsidyParcel } from '../support/citizens'

// E2E for the FULL self-custody Ενιαία Αίτηση Ενίσχυσης (ΕΑΕ / subsidy) UI flow
// (:8181, live real-backend mode). Subsidy eligibility requires ACTIVE entitlements
// first (SubsidyForm.tsx: eligibility_contract gates on ActiveCount==0 → exclusion),
// so this test does its own full register→enroll→entitlement-request→issuance setup
// for an independent AFM before exercising the actual subsidy-form UI. Runs as a
// SINGLE test (not split across test() blocks) because the mock wallet's ECDSA
// keypair lives in page-JS memory and must survive from enrollment through to the
// subsidy submission — splitting across tests would hand each a fresh page/context
// and lose it.
//
// NOTE: this file and entitlement-request.spec.ts both open/close the SAME singleton
// entitlement campaign (KAP_PERIOD is hardcoded '2023-2027' in the frontend, not
// per-test). Run them as two separate `npx playwright test <file>` invocations, never
// together in one run (fullyParallel:true would let them race on the shared campaign).

// Seed-robust: a fresh compliant PROFESSIONAL (NORMAL_MEDIUM index 2, distinct from the
// entitlement-request spec's citizen) with his OWN real ΛΠΙΣ parcels, declared at the
// validated hectares → zero-diff/zero-penalty. No hard-coded ΑΦΜ/parcelIds.
// Παραμετρικός δείκτης (ίδιος λόγος με το subsidy-application-amend.spec.ts): μόλις ένας
// πολίτης περάσει τη ροή, κάθε επόμενο τρέξιμο πέφτει στον κλάδο «υπάρχει ήδη» και δεν
// εκτελεί ΤΙΠΟΤΑ. Με OPEKEPE_SUBSIDY_CITIZEN_INDEX=<n> το spec ξαναπαίζει ολόκληρο.
const sc = scenarioCitizen('NORMAL_MEDIUM', Number(process.env.OPEKEPE_SUBSIDY_CITIZEN_INDEX ?? 2))
const FARMER: Citizen = { afm: sc.afm, password: sc.password, name: sc.name, birthYear: sc.birthYear }
const KAP_PERIOD = '2023-2027'
const SUBSIDY_YEAR = new Date().getFullYear()

const ENTITLEMENT_PARCELS = entitlementParcels(FARMER.afm)
const SUBSIDY_PARCELS = subsidyParcels(FARMER.afm)
const DECLARED_HA = Math.round(SUBSIDY_PARCELS.reduce((s, p) => s + parseFloat(p.hectares), 0) * 100) / 100

test.describe.serial('farmer-portal — subsidy application (self-custody, :8181, live)', () => {
  test.setTimeout(240_000)

  test.beforeAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    // Leave the dev environment usable: reopen both windows with a normal ~21-day span.
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
    await openSubsidyCampaign(request, token, SUBSIDY_YEAR, 21)
  })

  test('register, enroll, get entitlements issued, then submit a real self-custody ΕΑΕ', async ({
    page,
    request,
  }) => {
    await installWalletMock(page)
    await registerApproveAndEnroll(page, request, FARMER)

    const token = await mintOpekepeToken(request)

    // ── Setup: αίτηση δικαιωμάτων (subsidy eligibility needs ActiveCount > 0) ──
    // Idempotent: a prior partial run of this same spec may have already gotten this
    // AFM's entitlements issued on-chain (Fabric state can't be reset the way the
    // off-chain registration_requests row can) — if so, EntitlementRequest.tsx shows
    // the "Έχετε ήδη δικαιώματα ενίσχυσης" gate instead of the form, so skip straight
    // to opening the subsidy campaign.
    const preCheck = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${FARMER.afm}`)
    const alreadyIssued = preCheck.ok() && (await preCheck.json())?.totalCount > 0

    if (!alreadyIssued) {
      await page.getByRole('button', { name: 'Ξεκινήστε την αίτηση' }).click()
      await page.waitForURL('**/entitlements/request')

      for (let i = 0; i < ENTITLEMENT_PARCELS.length; i++) {
        if (i > 0) await page.getByRole('button', { name: 'Προσθήκη' }).click()
        await page.locator(`#p-${i}-id`).fill(ENTITLEMENT_PARCELS[i].parcelId)
        await page.locator(`#p-${i}-ha`).fill(ENTITLEMENT_PARCELS[i].hectares)
        await page.locator(`#p-${i}-use`).selectOption(ENTITLEMENT_PARCELS[i].landUseCode)
      }
      await page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' }).click()
      await page.getByRole('button', { name: 'Υπογραφή και υποβολή' }).click()
      await expect(page.getByRole('heading', { name: 'Η αίτηση δικαιωμάτων υποβλήθηκε' })).toBeVisible({
        timeout: 20_000,
      })

      // Force-close the entitlement window and wait for the async issuance cascade
      // (AADE → Regional → OPEKEPE-LPIS → Ministry) to actually allocate entitlements.
      await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)

      // Δημοσκοπείται η ΑΥΘΕΝΤΙΚΗ εγγραφή κατανομής, όχι το /api/farmer/entitlements:
      // εκείνο απαιτεί πλέον farmer session (υπογραφή nonce από το πορτοφόλι) και
      // επιστρέφει 401 σε ανώνυμο αίτημα — σωστά, γιατί ο φάκελος ενός αγρότη δεν
      // διαβάζεται με μόνο το ΑΦΜ. Όσο το test ρωτούσε ανώνυμα, εξαντλούσε τα 90 s
      // και κατηγορούσε την έκδοση δικαιωμάτων για ένα κενό του ίδιου του test.
      const issuanceDeadline = Date.now() + 90_000
      let issued = false
      while (Date.now() < issuanceDeadline) {
        const res = await request.get(
          `http://localhost:5984/subsidychannel_entitlement-chaincode/ENT_ALLOC::${FARMER.afm}_${KAP_PERIOD}`,
          { headers: { Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}` } },
        )
        if (res.ok()) {
          const body = await res.json()
          if (body?.allocatedCount > 0) {
            issued = true
            break
          }
        }
        await new Promise((r) => setTimeout(r, 1500))
      }
      expect(issued, 'entitlements should be issued before the ΕΑΕ can be submitted').toBe(true)
    }

    // Open the ΕΑΕ submission window for the current year.
    await openSubsidyCampaign(request, token, SUBSIDY_YEAR, 1)

    // Idempotent for the same reason as the entitlement-request skip above: a prior
    // partial run may have already submitted a real ΕΑΕ for this AFM/year with these
    // same parcels — the backend correctly refuses to let a parcel be declared twice
    // in one year ("Ένα ή περισσότερα αγροτεμάχια έχουν ήδη δηλωθεί σε άλλη αίτηση ΕΑΕ
    // φέτος"), so resubmitting isn't meaningful. Detect it and just verify the existing
    // application instead of re-driving the form.
    // The endpoint returns rich-query {key,value} envelopes, not bare documents.
    const unwrap = (v: any) => (v && typeof v === 'object' && 'value' in v ? v.value : v)
    const appsPreCheck = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${FARMER.afm}`)
    const existingApps = appsPreCheck.ok() ? ((await appsPreCheck.json()) as any[]).map(unwrap) : []
    const alreadySubmitted =
      Array.isArray(existingApps) &&
      existingApps.some((a: any) => (a?.subsidyYear ?? a?.submissionYear) === SUBSIDY_YEAR)

    if (!alreadySubmitted) {
      // ── Actual test: the ΕΑΕ UI flow ──
      // Client-side nav only (sidebar → button), never page.goto — preserves the wallet
      // mock's in-memory keypair used to build/store the entitlement-request cert above.
      await page.getByRole('link', { name: 'Οι αιτήσεις μου' }).click()
      await page.waitForURL('**/applications')
      await page.getByRole('button', { name: 'Νέα αίτηση Ενιαίας Ενίσχυσης' }).click()
      await page.waitForURL('**/apply', { timeout: 20_000 })

      // The entitlements query was cached (null) from the earlier /dashboard mount;
      // its 30s staleTime will have long since expired given the setup above, so the
      // mount here triggers a background refetch that resolves to the real data — wait
      // for the actual form (not the "need entitlements first" gate) with a generous
      // timeout to absorb that refetch + re-render.
      // Regression guard: κωδικός τεμαχίου και δήμος γράφονται ΜΕ κενά γύρω τους, όπως
      // φτάνουν από επικόλληση. Αν πάψουν να καθαρίζονται, το τεμάχιο δεν ταιριάζει με
      // το ΛΠΙΣ και η αίτηση καταλήγει σε μηδενικό ποσό — που ο έλεγχος ποσού παρακάτω
      // πιάνει, αντί να περάσει απαρατήρητο μέχρι το portal της τράπεζας.
      for (let i = 0; i < SUBSIDY_PARCELS.length; i++) {
        if (i > 0) await page.getByRole('button', { name: 'Προσθήκη' }).click()
        await fillSubsidyParcel(page, i, SUBSIDY_PARCELS[i])
      }

      // Scheme selection left at its auto-default (BISS, set by SubsidyForm's own
      // effect once the active policy loads) — no checkbox interaction needed.
      await page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' }).click()
      await page.getByRole('button', { name: 'Υποβολή αίτησης' }).click()

      await expect(page.getByRole('main').getByRole('heading', { name: 'Η αίτηση υποβλήθηκε' })).toBeVisible({
        timeout: 20_000,
      })
      await expect(page.getByText('Αριθμός αίτησης:')).toBeVisible()
      await expect(page.getByText('Η αίτησή σας καταγράφηκε οριστικά στο μητρώο')).toBeVisible()
    }

    // Close the ΕΑΕ submission window: verification/eligibility/payment only start once
    // OPEKEPE closes the year (deadline-gated exactly like the entitlement flow above) —
    // never on submit, so farmers can freely amend their ΕΑΕ while the window is open.
    await forceCloseSubsidyCampaign(request, token, SUBSIDY_YEAR)

    // Eligibility assessment is asynchronous (AADE tax + Regional land validations →
    // OPEKEPE LPIS → collect → assess eligibility, all event-driven off SUB_CAMPAIGN_CLOSED
    // now that the window is shut) — poll.
    // Διαβάζεται η ΕΓΓΡΑΦΗ ΤΟΥ ΚΑΘΟΛΙΚΟΥ, όχι το /api/farmer/my-applications:
    // εκείνο απαιτεί πλέον farmer session και επιστρέφει 401 σε ανώνυμο αίτημα.
    // Το ίδιο μοτίβο είχε σπάσει και τη δημοσκόπηση έκδοσης δικαιωμάτων παραπάνω.
    //
    // Η αίτηση εντοπίζεται με ερώτημα, όχι με κατασκευασμένο κλειδί: το
    // APPLICATION::{id} χρησιμοποιεί σύνοψη που δεν προβλέπεται από τον ΑΦΜ, και το
    // ACTIVE_APP::{αφμ}::{έτος} αποθηκεύεται ως δυαδικό συνημμένο.
    const eligibilityDeadline = Date.now() + 90_000
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let app: any = null
    while (Date.now() < eligibilityDeadline) {
      const res = await request.post(
        'http://localhost:5984/subsidychannel_subsidy-chaincode/_find',
        {
          headers: {
            Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}`,
            'Content-Type': 'application/json',
          },
          data: {
            selector: {
              docType: 'subsidy_application',
              farmerId: FARMER.afm,
              submissionYear: SUBSIDY_YEAR,
            },
            limit: 1,
          },
        },
      )
      if (res.ok()) {
        const found = (((await res.json()) as any)?.docs ?? [])[0]
        if (found?.eligibleAmount > 0) {
          app = found
          break
        }
      }
      await new Promise((r) => setTimeout(r, 1500))
    }

    // Independent verification: the application is really on-chain with the expected
    // real data, regardless of which branch above ran (matches the verification rigor
    // used in entitlement-request.spec.ts).
    expect(app, 'eligibility should be assessed after the ΕΑΕ campaign closes').toBeTruthy()
    expect(app.afm ?? app.farmerId).toBe(FARMER.afm)
    expect(Math.round((app.totalDeclaredHectares ?? app.totalDeclaredHa) * 100) / 100).toBe(DECLARED_HA)
    // Zero-penalty scenario (declared == validated ΛΠΙΣ): a positive eligible amount was
    // assessed off the active policy (exact € depends on scheme rates — asserted > 0
    // rather than a brittle constant).
    expect(app.eligibleAmount).toBeGreaterThan(0)
  })
})

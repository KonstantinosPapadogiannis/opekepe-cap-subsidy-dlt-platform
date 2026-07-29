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

// Regression test for the "split ΕΑΕ to dodge the penalty tier" loophole: a farmer
// with 2 real parcels used to be able to submit ONE application per forgotten parcel
// (two independent applications/verification pipelines/payment orders for the same
// farmer/year), discovered manually on PENALTY_CLEAN AFM 900000700. The fix adds a
// farmer+year uniqueness gate on-chain (ACTIVE_APP marker) plus a real amend/update
// UI path in SubsidyForm.tsx, mirroring EntitlementRequest.tsx's isEditing pattern.
//
// This spec proves the invariant that actually matters and is UNCONDITIONAL: submit
// with only ONE of the two real parcels (the "forgot a parcel" scenario), then go back
// to "Νέα αίτηση" a second time — the farmer must NEVER land on a second, independent
// application. Exactly one application must exist for this farmer/year, always.
//
// The ΕΑΕ pipeline is now deadline-gated exactly like the entitlement pipeline (see
// requireClosedSubsidyCampaign / onSubsidyCampaignClosed in orchestrator.go): the
// orchestrator no longer calls ValidateCompleteness on submit — it only sweeps SUBMITTED
// applications once OPEKEPE closes the year. So while this test never force-closes the
// window, the application deterministically STAYS SUBMITTED, and SubsidyForm.tsx's
// isEditing branch is guaranteed to greet the farmer on the second visit — no more race
// against the orchestrator. The window is closed only at the very end (after the amend),
// purely so the final eligibleAmount assertion has something to poll for.
//
// Same singleton-campaign caveat as subsidy-application.spec.ts (shared KAP_PERIOD /
// SUBSIDY_YEAR window): run as its own `npx playwright test` invocation, not combined
// with subsidy-application.spec.ts or entitlement-request.spec.ts in one parallel run.

// PENALTY_CLEAN index 3 (AFM 900000736): same scenario shape as the manually-tested
// 900000700 (2 real ΛΠΙΣ parcels, <3% diff, zero penalty), but a DIFFERENT, still-fresh
// citizen — index 0 was exercised by hand, index 1 by an earlier draft of this very
// spec (now permanently past the "already submitted" branch below), and index 2 is
// reserved untouched for the user's own follow-up manual test.
//
// Ο δείκτης είναι παραμετρικός: μόλις ένας πολίτης περάσει τη ροή, το ledger δεν
// μηδενίζεται και κάθε επόμενο τρέξιμο πέφτει στον κλάδο «υπάρχει ήδη» — δηλαδή περνάει
// χωρίς να εκτελέσει ΚΑΘΟΛΟΥ την επεξεργασία. Με OPEKEPE_AMEND_CITIZEN_INDEX=<n> το ίδιο
// spec ξαναπαίζει ολόκληρο σε φρέσκο πολίτη, που είναι ο μόνος τρόπος να επαληθευτεί
// πραγματικά μια διόρθωση στη διαδρομή amend.
const sc = scenarioCitizen('PENALTY_CLEAN', Number(process.env.OPEKEPE_AMEND_CITIZEN_INDEX ?? 3))
const FARMER: Citizen = { afm: sc.afm, password: sc.password, name: sc.name, birthYear: sc.birthYear }
const KAP_PERIOD = '2023-2027'
const SUBSIDY_YEAR = new Date().getFullYear()

const ENTITLEMENT_PARCELS = entitlementParcels(FARMER.afm)
const SUBSIDY_PARCELS = subsidyParcels(FARMER.afm)
if (SUBSIDY_PARCELS.length < 2) {
  throw new Error(`${FARMER.afm} needs >=2 SUBSIDY parcels for this amend test, found ${SUBSIDY_PARCELS.length}`)
}
// Η ροή δηλώνει ΜΟΝΟ τα δύο πρώτα τεμάχια (ένα στην υποβολή, ένα στην επεξεργασία), οπότε
// το τελικό σύνολο είναι το άθροισμα ΤΟΥΣ — όχι όλων όσων κατέχει ο αγρότης. Συνέπιπτε
// όσο οι πολίτες του σεναρίου είχαν ακριβώς 2 τεμάχια· με 3 το τεστ έπεφτε άδικα.
const TOTAL_HA =
  Math.round(SUBSIDY_PARCELS.slice(0, 2).reduce((s, p) => s + parseFloat(p.hectares), 0) * 100) / 100
const FIRST_HA = Math.round(parseFloat(SUBSIDY_PARCELS[0].hectares) * 100) / 100

const unwrap = (v: any) => (v && typeof v === 'object' && 'value' in v ? v.value : v)

test.describe.serial('farmer-portal — subsidy application amend (self-custody, :8181, live)', () => {
  test.setTimeout(240_000)

  test.beforeAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
    await openSubsidyCampaign(request, token, SUBSIDY_YEAR, 21)
  })

  test('submit with one parcel, then amend instead of opening a second application', async ({
    page,
    request,
  }) => {
    await installWalletMock(page)
    await registerApproveAndEnroll(page, request, FARMER)

    const token = await mintOpekepeToken(request)

    // ── Setup: entitlements (subsidy eligibility needs ActiveCount > 0) ──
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

      await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)

      const issuanceDeadline = Date.now() + 90_000
      let issued = false
      while (Date.now() < issuanceDeadline) {
        const res = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${FARMER.afm}`)
        if (res.ok()) {
          const body = await res.json()
          if (body?.totalCount > 0) {
            issued = true
            break
          }
        }
        await new Promise((r) => setTimeout(r, 1500))
      }
      expect(issued, 'entitlements should be issued before the ΕΑΕ can be submitted').toBe(true)
    }

    await openSubsidyCampaign(request, token, SUBSIDY_YEAR, 1)

    const appsPreCheck = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${FARMER.afm}`)
    const existingApps = appsPreCheck.ok() ? ((await appsPreCheck.json()) as any[]).map(unwrap) : []
    const already = existingApps.find(
      (a: any) => (a?.subsidyYear ?? a?.submissionYear) === SUBSIDY_YEAR,
    )
    // Set only on a fresh run (see branches below) — a prior partial run leaves no way
    // to know which parcel set is "final", so the ha check is skipped in that case.
    let expectedFinalHa: number | undefined

    if (!already) {
      // ── Step 1: submit with ONLY the first parcel — the "forgot a parcel" scenario ──
      await page.getByRole('link', { name: 'Οι αιτήσεις μου' }).click()
      await page.waitForURL('**/applications')
      await page.getByRole('button', { name: 'Νέα αίτηση Ενιαίας Ενίσχυσης' }).click()
      await page.waitForURL('**/apply', { timeout: 20_000 })

      await fillSubsidyParcel(page, 0, SUBSIDY_PARCELS[0])

      await page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' }).click()
      await page.getByRole('button', { name: 'Υποβολή αίτησης' }).click()
      await expect(page.getByRole('main').getByRole('heading', { name: 'Η αίτηση υποβλήθηκε' })).toBeVisible({
        timeout: 20_000,
      })

      const afterFirst = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${FARMER.afm}`)
      const firstApps = ((await afterFirst.json()) as any[]).map(unwrap)
      const firstApp = firstApps.find((a: any) => (a?.subsidyYear ?? a?.submissionYear) === SUBSIDY_YEAR)
      expect(firstApp, 'the one-parcel application should exist on-chain').toBeTruthy()
      expect(Math.round((firstApp.totalDeclaredHectares ?? firstApp.totalDeclaredHa) * 100) / 100).toBe(FIRST_HA)

      // ── Step 2: go back to the list — must NEVER open a blank second form ──
      // Το κουμπί είναι πλέον δυναμικό: με ενεργή αίτηση SUBMITTED λέει «Επεξεργασία
      // αίτησης», αλλιώς «Νέα αίτηση Ενιαίας Ενίσχυσης». Εδώ πρέπει ΟΠΩΣΔΗΠΟΤΕ να λέει
      // «Επεξεργασία» — αν εμφανιζόταν «Νέα αίτηση» θα σήμαινε ότι το portal προσφέρει
      // δεύτερη, ανεξάρτητη αίτηση, δηλαδή ακριβώς το κενό που κλείνει αυτό το spec.
      await page.getByRole('link', { name: 'Οι αιτήσεις μου' }).click()
      await page.waitForURL('**/applications')
      await expect(page.getByRole('button', { name: 'Νέα αίτηση Ενιαίας Ενίσχυσης' })).toHaveCount(0)
      await page.getByRole('button', { name: 'Επεξεργασία αίτησης' }).click({ timeout: 20_000 })
      await page.waitForURL('**/apply', { timeout: 20_000 })

      // Deterministic: the ΕΑΕ window is still open and nothing has closed it, so the
      // orchestrator has not touched this application — it is still SUBMITTED, and
      // SubsidyForm.tsx's isEditing branch shows, prefilled with the FIRST parcel
      // already there (proves this is the same application being edited, not an empty
      // second one). Add the missing SECOND parcel and save.
      const editHeading = page.getByRole('heading', { name: 'Επεξεργασία αίτησης ενίσχυσης' })
      await expect(editHeading).toBeVisible({ timeout: 20_000 })
      await expect(page.locator('#parcel-0-id')).toHaveValue(SUBSIDY_PARCELS[0].parcelId)

      await page.getByRole('button', { name: 'Προσθήκη' }).click()
      await fillSubsidyParcel(page, 1, SUBSIDY_PARCELS[1])

      await page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' }).click()
      await page.getByRole('button', { name: 'Υπογραφή και αποθήκευση αλλαγών' }).click()
      await expect(
        page.getByRole('main').getByRole('heading', { name: 'Η αίτηση ενίσχυσης ενημερώθηκε' }),
      ).toBeVisible({ timeout: 20_000 })
      expectedFinalHa = TOTAL_HA

      // Close the ΕΑΕ window now that the amend is done, so eligibility can be assessed
      // (mirrors subsidy-application.spec.ts) — the final check below needs it.
      await forceCloseSubsidyCampaign(request, token, SUBSIDY_YEAR)

      const eligibilityDeadline = Date.now() + 90_000
      let assessed = false
      while (Date.now() < eligibilityDeadline) {
        const res = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${FARMER.afm}`)
        if (res.ok()) {
          const apps = ((await res.json()) as any[]).map(unwrap)
          const found = apps.find((a: any) => (a?.subsidyYear ?? a?.submissionYear) === SUBSIDY_YEAR)
          if (found?.eligibleAmount > 0) {
            assessed = true
            break
          }
        }
        await new Promise((r) => setTimeout(r, 1500))
      }
      expect(assessed, 'eligibility should be assessed after the ΕΑΕ campaign closes').toBe(true)
    }

    // ── Independent verification: exactly ONE application for this farmer/year, ever ──
    const finalRes = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${FARMER.afm}`)
    expect(finalRes.ok()).toBeTruthy()
    const apps = ((await finalRes.json()) as any[]).map(unwrap)
    const thisYearApps = apps.filter((a: any) => (a?.subsidyYear ?? a?.submissionYear) === SUBSIDY_YEAR)
    expect(thisYearApps, 'exactly one application should exist for this farmer/year, not two').toHaveLength(1)

    const app = thisYearApps[0]
    expect(app.afm ?? app.farmerId).toBe(FARMER.afm)
    if (expectedFinalHa !== undefined) {
      expect(Math.round((app.totalDeclaredHectares ?? app.totalDeclaredHa) * 100) / 100).toBe(expectedFinalHa)
    }
    expect(app.eligibleAmount).toBeGreaterThan(0)
  })
})

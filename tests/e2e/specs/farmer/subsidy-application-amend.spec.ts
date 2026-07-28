import { test, expect } from '@playwright/test'
import {
  installWalletMock,
  registerApproveAndEnroll,
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
  openSubsidyCampaign,
  type Citizen,
} from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, subsidyParcels } from '../support/citizens'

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
// Which of the two (both correct) UI branches greets the farmer on that second visit is
// a genuine RACE, not a bug: OPEKEPE's orchestrator (backends/opekepe/orchestrator.go
// onApplicationSubmitted) is event-driven and calls ValidateCompleteness the instant it
// sees APPLICATION_SUBMITTED, with no delay and no campaign-window gate (unlike the
// entitlement pipeline, which is fully deadline-gated — see requireAmendDeadlinePassed).
// So in practice, by the time a human clicks through "Οι αιτήσεις μου" → "Νέα αίτηση"
// again, the application has USUALLY already advanced past SUBMITTED, and SubsidyForm.tsx
// correctly shows the read-only "already in processing" gate instead of the edit form.
// The edit branch is real and correct (and this spec verifies it fully when it wins),
// but it should not be treated as the guaranteed common case — both branches are
// asserted, and the one-application invariant is asserted regardless of which fires.
//
// Same singleton-campaign caveat as subsidy-application.spec.ts (shared KAP_PERIOD /
// SUBSIDY_YEAR window): run as its own `npx playwright test` invocation, not combined
// with subsidy-application.spec.ts or entitlement-request.spec.ts in one parallel run.

// PENALTY_CLEAN index 3 (AFM 900000736): same scenario shape as the manually-tested
// 900000700 (2 real ΛΠΙΣ parcels, <3% diff, zero penalty), but a DIFFERENT, still-fresh
// citizen — index 0 was exercised by hand, index 1 by an earlier draft of this very
// spec (now permanently past the "already submitted" branch below), and index 2 is
// reserved untouched for the user's own follow-up manual test.
const sc = scenarioCitizen('PENALTY_CLEAN', 3)
const FARMER: Citizen = { afm: sc.afm, password: sc.password, name: sc.name, birthYear: sc.birthYear }
const KAP_PERIOD = '2023-2027'
const SUBSIDY_YEAR = new Date().getFullYear()

const ENTITLEMENT_PARCELS = entitlementParcels(FARMER.afm)
const SUBSIDY_PARCELS = subsidyParcels(FARMER.afm)
if (SUBSIDY_PARCELS.length < 2) {
  throw new Error(`${FARMER.afm} needs >=2 SUBSIDY parcels for this amend test, found ${SUBSIDY_PARCELS.length}`)
}
const TOTAL_HA = Math.round(SUBSIDY_PARCELS.reduce((s, p) => s + parseFloat(p.hectares), 0) * 100) / 100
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

      await page.locator('#parcel-0-id').fill(` ${SUBSIDY_PARCELS[0].parcelId}  `, { timeout: 20_000 })
      await page.locator('#parcel-0-ha').fill(SUBSIDY_PARCELS[0].hectares)
      await page.locator('#parcel-0-type').selectOption(SUBSIDY_PARCELS[0].landType)
      await page.locator('#parcel-0-mun').fill(` ${SUBSIDY_PARCELS[0].municipality} `)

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

      // ── Step 2: go back to "Νέα αίτηση" — must NEVER open a blank second form ──
      await page.getByRole('link', { name: 'Οι αιτήσεις μου' }).click()
      await page.waitForURL('**/applications')
      await page.getByRole('button', { name: 'Νέα αίτηση Ενιαίας Ενίσχυσης' }).click()
      await page.waitForURL('**/apply', { timeout: 20_000 })

      const editHeading = page.getByRole('heading', { name: 'Επεξεργασία αίτησης ενίσχυσης' })
      const alreadyProcessingHeading = page.getByRole('heading', {
        name: 'Η αίτησή σας βρίσκεται ήδη σε επεξεργασία',
      })
      await expect(editHeading.or(alreadyProcessingHeading)).toBeVisible({ timeout: 20_000 })

      if (await editHeading.isVisible()) {
        // Fast path: the orchestrator hasn't advanced the application past SUBMITTED
        // yet, so SubsidyForm.tsx's isEditing branch is showing — prefilled with the
        // FIRST parcel already there (proves this is the same application being
        // edited, not an empty second one). Add the missing SECOND parcel and save.
        await expect(page.locator('#parcel-0-id')).toHaveValue(SUBSIDY_PARCELS[0].parcelId)

        await page.getByRole('button', { name: 'Προσθήκη' }).click()
        await page.locator('#parcel-1-id').fill(` ${SUBSIDY_PARCELS[1].parcelId}  `)
        await page.locator('#parcel-1-ha').fill(SUBSIDY_PARCELS[1].hectares)
        await page.locator('#parcel-1-type').selectOption(SUBSIDY_PARCELS[1].landType)
        await page.locator('#parcel-1-mun').fill(` ${SUBSIDY_PARCELS[1].municipality} `)

        await page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' }).click()
        await page.getByRole('button', { name: 'Υπογραφή και αποθήκευση αλλαγών' }).click()
        await expect(
          page.getByRole('main').getByRole('heading', { name: 'Η αίτηση ενίσχυσης ενημερώθηκε' }),
        ).toBeVisible({ timeout: 20_000 })
        expectedFinalHa = TOTAL_HA
      } else {
        // Common path in this environment: the orchestrator already advanced the
        // application past SUBMITTED by the time of this second visit, so the farmer
        // correctly sees the read-only "already in processing" gate — never a blank
        // second form — with a way to track the existing application's progress.
        await expect(
          page.getByRole('button', { name: 'Η πορεία της αίτησής μου' }),
        ).toBeVisible()
        expectedFinalHa = FIRST_HA
      }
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

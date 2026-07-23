import { test, expect } from '@playwright/test'
import {
  installWalletMock,
  registerApproveAndEnroll,
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
  type Citizen,
} from '../support/selfCustody'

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

const FARMER: Citizen = {
  afm: '287278327',
  password: 'Dimitrios!1962',
  name: 'Δημήτριος Παυλίδης',
  birthYear: '1962',
}
const KAP_PERIOD = '2023-2027'

// Real regional-registry parcels for this AFM (docker exec regional-db-1 psql —
// land_parcels, ENTITLEMENT view), total 19.46ha.
const PARCELS = [
  { parcelId: 'GR_GR_1185_0014_001', hectares: '3.78', landUseCode: 'AC' },
  { parcelId: 'GR_GR_1322_0075_002', hectares: '8.81', landUseCode: 'AC' },
  { parcelId: 'GR_GR_1459_0136_003', hectares: '6.87', landUseCode: 'PC' },
]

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

    for (let i = 0; i < PARCELS.length; i++) {
      if (i > 0) await page.getByRole('button', { name: 'Προσθήκη' }).click()
      await page.locator(`#p-${i}-id`).fill(PARCELS[i].parcelId)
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
    const deadline = Date.now() + 90_000
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let summary: any = null
    while (Date.now() < deadline) {
      const res = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${FARMER.afm}`)
      if (res.ok()) {
        const body = await res.json()
        if (body?.totalCount > 0) {
          summary = body
          break
        }
      }
      await new Promise((r) => setTimeout(r, 1500))
    }

    expect(summary, 'entitlements should be issued after the campaign closes').toBeTruthy()
    expect(summary.totalCount).toBe(19)

    // The declared-vs-official penalty fields (hectareDiffPct/penaltyFraction/excluded)
    // live on the NationalAllocation record (ENT_ALLOC::{farmerId}_{kapPeriod}), not on
    // the EntitlementSummary the portal reads — read it straight from CouchDB, same
    // method used for the 11-scenario pipeline verification (see
    // eae_scenarios_e2e_verification memory).
    const allocRes = await request.get(
      `http://localhost:5984/subsidychannel_entitlement-chaincode/ENT_ALLOC::${FARMER.afm}_${KAP_PERIOD}`,
      { headers: { Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}` } },
    )
    expect(allocRes.ok()).toBeTruthy()
    const alloc = await allocRes.json()
    // Declared == official hectares (19.46ha across the 3 parcels) → zero-penalty path:
    // baseCount == allocatedCount, computed off the declared/official hectares (both equal).
    expect(alloc.declaredHa).toBe(19.46)
    expect(alloc.officialHa).toBe(19.46)
    expect(alloc.hectareDiffPct).toBe(0)
    expect(alloc.penaltyFraction).toBe(0)
    expect(alloc.excluded).toBe(false)
    expect(alloc.baseCount).toBe(19)
    expect(alloc.allocatedCount).toBe(19)
  })
})

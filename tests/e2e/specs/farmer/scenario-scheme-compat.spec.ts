import { test, expect, type Page, type APIRequestContext } from '@playwright/test'
import {
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
  openSubsidyCampaign,
  forceCloseSubsidyCampaign,
} from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, subsidyParcels, type ScenarioCitizen } from '../support/citizens'

// ═══════════════════════════════════════════════════════════════════════════════
// Έλεγχος συμβατότητας προγράμματος–αγροτεμαχίου (browser, :8181, live).
//
// Ο αγρότης ANC_MOUNTAIN έχει μόνο βοσκότοπο/ορεινή γη — η Περιφέρεια πιστοποιεί
// {BISS, ANC}, ΟΧΙ CIS-COTTON (το βαμβάκι θέλει αρόσιμη γη). Υποβάλλουμε ΕΑΕ που
// ζητά επίτηδες BISS+ANC+CIS-COTTON. Το σύστημα πρέπει να ΑΦΑΙΡΕΣΕΙ μόνο το CIS-COTTON
// (μερική έγκριση — όχι απόρριψη ολόκληρης της αίτησης) και να ενημερώσει τον αγρότη.
//
// Επιβεβαιώνουμε: (α) on-chain η αίτηση εγκρίθηκε (TERMINAL) με ineligibleSchemes =
// [CIS-COTTON] και τα BISS/ANC να ΠΑΡΑΜΕΝΟΥΝ, (β) στη σελίδα «Αίτηση» εμφανίζεται η
// ειδοποίηση «Ορισμένα προγράμματα δεν εφαρμόστηκαν» με το CIS-COTTON.
// ═══════════════════════════════════════════════════════════════════════════════

const KAP_PERIOD = '2023-2027'
const YEAR = 2026
const TAG = 'ANC_MOUNTAIN'
const INDEX = 2 // φρέσκος (index 1 τον χρησιμοποιεί το scenario-eae-schemes)
const REQUESTED = ['BISS', 'ANC', 'CIS-COTTON']
const EXPECTED_DROPPED = 'CIS-COTTON'

async function seedPost(request: APIRequestContext, token: string, path: string, body: unknown, tolerate?: RegExp) {
  const res = await request.post(`http://localhost:8090${path}`, {
    headers: { Authorization: `Bearer ${token}` },
    data: body as Record<string, unknown>,
  })
  if (!res.ok()) {
    const text = await res.text()
    if (tolerate && tolerate.test(text)) return
    throw new Error(`${path} → ${res.status()} ${text}`)
  }
}

const unwrap = (v: unknown) => (v && typeof v === 'object' && 'value' in (v as Record<string, unknown>) ? (v as { value: unknown }).value : v)

interface AppView { applicationId: string; status: string; ineligibleSchemes?: string[]; schemeAmounts?: Record<string, number>; submissionYear?: number; subsidyYear?: number }

async function fetchApplication(request: APIRequestContext, afm: string): Promise<AppView | null> {
  const res = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${afm}`)
  if (!res.ok()) return null
  const apps = ((await res.json()) as unknown[]).map(unwrap) as AppView[]
  return apps.find((a) => (a.submissionYear ?? a.subsidyYear) === YEAR) ?? apps[0] ?? null
}

const TERMINAL = /APPROVED|PAYMENT_ORDER|PAYMENT_COMPLETE|EXECUTED/

async function mockWalletUnlocked(page: Page, farmerId: string) {
  await page.addInitScript((fid) => {
    ;(window as unknown as Record<string, unknown>).opekepeWallet = true
    window.addEventListener('message', (event: MessageEvent) => {
      const d = event.data as { type?: string; requestId?: string }
      if (d?.type === 'OPEKEPE_GET_STATUS') {
        window.postMessage({ type: 'OPEKEPE_GET_STATUS_RESPONSE', requestId: d.requestId,
          payload: { success: true, isEnrolled: true, isLocked: false, hasPin: true, farmerId: fid, mspId: 'FarmersMSP' } }, '*')
      } else if (d?.type === 'OPEKEPE_GET_CERT') {
        window.postMessage({ type: 'OPEKEPE_GET_CERT_RESPONSE', requestId: d.requestId,
          payload: { success: true, cert: '-----BEGIN CERTIFICATE-----\nMOCK\n-----END CERTIFICATE-----', farmerId: fid, mspId: 'FarmersMSP' } }, '*')
      }
    })
  }, farmerId)
}

let citizen: ScenarioCitizen

test.describe.serial('farmer-portal — έλεγχος συμβατότητας προγράμματος–αγροτεμαχίου (browser, :8181, live)', () => {
  test.setTimeout(240_000)

  test.beforeAll(async ({ request }) => {
    test.setTimeout(220_000)
    const token = await mintOpekepeToken(request)
    citizen = scenarioCitizen(TAG, INDEX)

    // 1) Δικαιώματα.
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    await seedPost(request, token, '/api/admin/seed/farmer', {
      farmerId: citizen.afm, fabricId: `farmer_${citizen.afm}`, fullName: citizen.name, category: 'PROFESSIONAL', birthYear: Number(citizen.birthYear),
    }, /already registered/i)
    const alreadyEnt = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${citizen.afm}`)
    if (!(alreadyEnt.ok() && (await alreadyEnt.json())?.totalCount > 0)) {
      const parcels = entitlementParcels(citizen.afm).map((p) => ({
        parcelId: p.parcelId, hectares: parseFloat(p.hectares), landUseCode: p.landUseCode,
      }))
      await seedPost(request, token, '/api/admin/seed/entitlement-request', {
        farmerId: citizen.afm, kapPeriod: KAP_PERIOD, declaredParcels: parcels,
      }, /already (exists|submitted)/i)
    }
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    {
      const deadline = Date.now() + 120_000
      let ok = false
      while (Date.now() < deadline) {
        const res = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${citizen.afm}`)
        if (res.ok() && (await res.json())?.totalCount > 0) { ok = true; break }
        await new Promise((r) => setTimeout(r, 2000))
      }
      expect(ok, `entitlements should be issued for ${TAG} (${citizen.afm})`).toBe(true)
    }

    // 2) ΕΑΕ ζητώντας ΚΑΙ το ασύμβατο CIS-COTTON (η γη είναι βοσκότοπος).
    await openSubsidyCampaign(request, token, YEAR, 21)
    const parcels = subsidyParcels(citizen.afm)
    const declaredParcels = parcels.map((p) => ({
      parcelId: p.parcelId, declaredHa: Math.round(parseFloat(p.hectares) * 100) / 100, eligibleSchemes: REQUESTED,
    }))
    const totalDeclaredHa = Math.round(declaredParcels.reduce((s, p) => s + p.declaredHa, 0) * 100) / 100
    await seedPost(request, token, '/api/admin/seed/application', {
      farmerId: citizen.afm, submissionYear: YEAR, kapPeriod: KAP_PERIOD,
      declaredParcels, totalDeclaredHa, requestedSchemes: REQUESTED,
    }, /already (exists|submitted|declared|claimed)|is already claimed/i)

    // Close the ΕΑΕ window: validation/eligibility (και άρα ο έλεγχος συμβατότητας)
    // now only start once OPEKEPE closes the year (deadline-gated όπως τα δικαιώματα).
    await forceCloseSubsidyCampaign(request, token, YEAR)

    const deadline = Date.now() + 120_000
    let last = ''
    while (Date.now() < deadline) {
      const app = await fetchApplication(request, citizen.afm)
      last = app?.status ?? ''
      if (TERMINAL.test(last) || last === 'REJECTED') break
      await new Promise((r) => setTimeout(r, 2000))
    }
    expect(TERMINAL.test(last), `${TAG} ΕΑΕ should be APPROVED/paid (partial), got «${last}»`).toBe(true)
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
    await openSubsidyCampaign(request, token, YEAR, 21)
  })

  test('on-chain: το ασύμβατο CIS-COTTON αφαιρέθηκε, τα BISS/ANC παρέμειναν', async ({ request }) => {
    const app = await fetchApplication(request, citizen.afm)
    expect(app, `application should exist for ${citizen.afm}`).toBeTruthy()
    expect(TERMINAL.test(app!.status), `status «${app!.status}»`).toBe(true)
    expect(app!.ineligibleSchemes ?? [], 'ineligibleSchemes').toContain(EXPECTED_DROPPED)
    // Τα συμβατά ΔΕΝ αφαιρέθηκαν.
    expect(app!.ineligibleSchemes ?? []).not.toContain('BISS')
    expect(app!.ineligibleSchemes ?? []).not.toContain('ANC')
  })

  test('browser: εμφανίζεται η ειδοποίηση για το πρόγραμμα που αφαιρέθηκε', async ({ page, request }) => {
    const app = await fetchApplication(request, citizen.afm)
    expect(app).toBeTruthy()
    await mockWalletUnlocked(page, `farmer_${citizen.afm}`)
    await page.goto('/login')
    await page.waitForURL('**/dashboard', { timeout: 15_000 })
    await page.goto(`/applications/${app!.applicationId}`)
    await expect(page.getByText(/Ορισμένα προγράμματα δεν εφαρμόστηκαν/).first()).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText(new RegExp(EXPECTED_DROPPED)).first()).toBeVisible({ timeout: 20_000 })
    // Δεν είναι απόρριψη — δεν υπάρχει banner «Η αίτηση δεν ολοκληρώθηκε».
    await expect(page.getByText(/Η αίτηση δεν ολοκληρώθηκε/)).toHaveCount(0)
  })
})

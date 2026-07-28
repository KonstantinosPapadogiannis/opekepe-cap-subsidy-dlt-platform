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
// Per-scenario ΕΑΕ SCHEME message verification (browser, :8181, live) — καλύπτει τα
// σχήματα ενίσχυσης που «δουλεύουν στον μηχανισμό» αλλά δεν είχαν τρέξει end-to-end
// στον browser: οικολογικά (ECO-ORGANIC/ECO-PRECISION), συνδεδεμένες (CIS-COTTON/
// -TOMATO/-PROTEIN/-DURUM), ΑΝΓ (ANC), Πυλώνας ΙΙ βιολογικά (ORG-MAINTAIN/-CONVERT)
// και ο συνδυασμός πολλών (MULTI_COMBO: BISS+CRISS+ECO-ORGANIC+ANC).
//
// Κάθε σενάριο αποκτά ΠΡΩΤΑ δικαιώματα (entitlement request με τα ΠΡΑΓΜΑΤΙΚΑ ΛΠΙΣ
// τεμάχια, μηδενική υπερ-δήλωση → zero-penalty issuance), μετά υποβάλλει ΕΑΕ με το
// συνδυασμό προγραμμάτων του (declared == validated → zero area diff). Η αξιολόγηση
// αποδέχεται τα σχήματα (buildSchemeAmounts κατανέμει, δεν απορρίπτει άγνωστο σχήμα)
// → APPROVED → εντολή πληρωμής. Επιβεβαιώνουμε ΣΤΟΝ BROWSER (σελίδα «Αίτηση»
// /applications/:id) ότι ΔΕΝ εμφανίζεται banner απόρριψης, και on-chain ότι η αίτηση
// έφτασε σε APPROVED/PAYMENT.
//
// Πολίτες seed-robust από deploy/.showcase-scenarios· index 1 (φρέσκοι, όχι ο index 0
// του χειροκίνητου οδηγού §13).
// ═══════════════════════════════════════════════════════════════════════════════

const KAP_PERIOD = '2023-2027'
const YEAR = 2026
const INDEX = 1

interface Scenario {
  tag: string
  schemes: string[]
}

const SCENARIOS: Scenario[] = [
  { tag: 'ECO_ORGANIC', schemes: ['BISS', 'ECO-ORGANIC'] },
  { tag: 'ECO_PRECISION', schemes: ['BISS', 'ECO-PRECISION'] },
  { tag: 'CIS_COTTON', schemes: ['BISS', 'CIS-COTTON'] },
  { tag: 'CIS_TOMATO', schemes: ['BISS', 'CIS-TOMATO'] },
  { tag: 'CIS_PROTEIN', schemes: ['BISS', 'CIS-PROTEIN'] },
  { tag: 'CIS_DURUM', schemes: ['BISS', 'CIS-DURUM', 'ANC'] },
  { tag: 'ANC_MOUNTAIN', schemes: ['BISS', 'ANC'] },
  { tag: 'ORG_MAINTAIN', schemes: ['BISS', 'ORG-MAINTAIN'] },
  { tag: 'ORG_CONVERT', schemes: ['BISS', 'ORG-CONVERT'] },
  { tag: 'MULTI_COMBO', schemes: ['BISS', 'CRISS', 'ECO-ORGANIC', 'ANC'] },
]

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

async function fetchApplication(request: APIRequestContext, afm: string) {
  const res = await request.get(`http://localhost:8090/api/farmer/my-applications?afm=${afm}`)
  if (!res.ok()) return null
  const apps = ((await res.json()) as unknown[]).map(unwrap) as Array<{ applicationId: string; status: string; submissionYear?: number; subsidyYear?: number }>
  return apps.find((a) => (a.submissionYear ?? a.subsidyYear) === YEAR) ?? apps[0] ?? null
}

const TERMINAL = /APPROVED|PAYMENT_ORDER|PAYMENT_COMPLETE|EXECUTED/

// Fake ΟΠΕΚΕΠΕ Wallet bridge (same protocol as src/api/wallet.ts) — unlock as this farmer.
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

const citizens = new Map<string, ScenarioCitizen>()

test.describe.serial('farmer-portal — per-scenario ΕΑΕ scheme messages (browser, :8181, live)', () => {
  test.setTimeout(300_000)

  test.beforeAll(async ({ request }) => {
    test.setTimeout(300_000) // entitlements → cascade → ΕΑΕ → assessment × 10 σενάρια
    const token = await mintOpekepeToken(request)

    // 1) Δικαιώματα πρώτα (declared == official → zero-penalty issuance).
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    for (const s of SCENARIOS) {
      const c = scenarioCitizen(s.tag, INDEX)
      citizens.set(s.tag, c)
      await seedPost(request, token, '/api/admin/seed/farmer', {
        farmerId: c.afm, fabricId: `farmer_${c.afm}`, fullName: c.name, category: 'PROFESSIONAL', birthYear: Number(c.birthYear),
      }, /already registered/i)
      const already = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${c.afm}`)
      const alreadyIssued = already.ok() && (await already.json())?.totalCount > 0
      if (!alreadyIssued) {
        const parcels = entitlementParcels(c.afm).map((p) => ({
          parcelId: p.parcelId, hectares: parseFloat(p.hectares), landUseCode: p.landUseCode,
        }))
        await seedPost(request, token, '/api/admin/seed/entitlement-request', {
          farmerId: c.afm, kapPeriod: KAP_PERIOD, declaredParcels: parcels,
        }, /already (exists|submitted)/i)
      }
    }
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const deadline = Date.now() + 120_000
      let ok = false
      while (Date.now() < deadline) {
        const res = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${c.afm}`)
        if (res.ok() && (await res.json())?.totalCount > 0) { ok = true; break }
        await new Promise((r) => setTimeout(r, 2000))
      }
      expect(ok, `entitlements should be issued for ${s.tag} (${c.afm})`).toBe(true)
    }

    // 2) ΕΑΕ με το σχήμα-συνδυασμό του κάθε σεναρίου (declared = validated → zero diff).
    await openSubsidyCampaign(request, token, YEAR, 21)
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const parcels = subsidyParcels(c.afm)
      const declaredParcels = parcels.map((p) => ({
        parcelId: p.parcelId,
        declaredHa: Math.round(parseFloat(p.hectares) * 100) / 100,
        eligibleSchemes: s.schemes,
      }))
      const totalDeclaredHa = Math.round(declaredParcels.reduce((sum, p) => sum + p.declaredHa, 0) * 100) / 100
      await seedPost(request, token, '/api/admin/seed/application', {
        farmerId: c.afm, submissionYear: YEAR, kapPeriod: KAP_PERIOD,
        declaredParcels, totalDeclaredHa, requestedSchemes: s.schemes,
      }, /already (exists|submitted|declared|claimed)|is already claimed/i)
    }

    // Close the ΕΑΕ window: validation/eligibility/approval now only start once
    // OPEKEPE closes the year (deadline-gated exactly like the entitlement flow above).
    await forceCloseSubsidyCampaign(request, token, YEAR)

    // Wait for each ΕΑΕ to reach a terminal (approved/payment) state.
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const deadline = Date.now() + 120_000
      let last = ''
      while (Date.now() < deadline) {
        const app = await fetchApplication(request, c.afm)
        last = app?.status ?? ''
        if (TERMINAL.test(last) || last === 'REJECTED') break
        await new Promise((r) => setTimeout(r, 2000))
      }
      expect(TERMINAL.test(last), `${s.tag} (${c.afm}) ΕΑΕ should be APPROVED/paid, got «${last}»`).toBe(true)
    }
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
    await openSubsidyCampaign(request, token, YEAR, 21)
  })

  for (const s of SCENARIOS) {
    test(`${s.tag} (${s.schemes.join('+')}) → approved: καμία απόρριψη στη σελίδα «Αίτηση»`, async ({ page, request }) => {
      const c = citizens.get(s.tag)!
      const app = await fetchApplication(request, c.afm)
      expect(app, `an ΕΑΕ application should exist for ${c.afm}`).toBeTruthy()
      expect(TERMINAL.test(app!.status), `${s.tag} on-chain status «${app!.status}»`).toBe(true)

      await mockWalletUnlocked(page, `farmer_${c.afm}`)
      await page.goto('/login')
      await page.waitForURL('**/dashboard', { timeout: 15_000 })
      await page.goto(`/applications/${app!.applicationId}`)

      await expect(page.getByRole('heading').first()).toBeVisible({ timeout: 20_000 })
      // Success: no rejection banner is shown.
      await expect(page.getByText(/Η αίτηση δεν ολοκληρώθηκε/)).toHaveCount(0)
    })
  }
})

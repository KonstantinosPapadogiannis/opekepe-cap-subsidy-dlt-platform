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
// Comprehensive per-scenario ΕΑΕ (Ενιαία Αίτηση Ενίσχυσης / subsidy) message
// verification (browser, :8181, live) — το αντίστοιχο του scenario-entitlements για
// τις ΑΙΤΗΣΕΙΣ. Οδηγούμε on-chain (demo-seed) κάθε περίπτωση μέχρι τελική κατάσταση και
// επιβεβαιώνουμε ΣΤΟΝ BROWSER (σελίδα «Αίτηση» /applications/:id) ότι εμφανίζεται το
// σωστό δυναμικό μήνυμα:
//   • success              — αίτηση εγκρίθηκε (χωρίς μήνυμα απόρριψης)
//   • AREA_DIFFERENCE_EXCEEDED — υπερ-δήλωση στην ΕΑΕ → πλήρης αποκλεισμός (640/2014)
//   • NO_ENTITLEMENTS      — αγρότης χωρίς ενεργά δικαιώματα → απόρριψη με σαφή λόγο
//
// Η ΕΑΕ εξαρτάται από ΕΝΕΡΓΑ δικαιώματα (eligibility gate ActiveCount>0), οπότε τα δύο
// σενάρια που ΧΡΕΙΑΖΟΝΤΑΙ δικαιώματα τα αποκτούν πρώτα (entitlement request → force-close
// → κατανομή), ενώ το NO_ENTITLEMENTS αφήνεται σκόπιμα χωρίς δικαιώματα.
// ═══════════════════════════════════════════════════════════════════════════════

const KAP_PERIOD = '2023-2027'
const YEAR = 2026

type Outcome = 'approved' | 'area-excluded' | 'no-entitlements'

interface Scenario {
  tag: string
  index: number
  needEntitlements: boolean
  declareFactor: number // πολλαπλασιαστής των validated εκταρίων στην ΕΑΕ (1 = zero-diff)
  outcome: Outcome
  // μήνυμα/κατάσταση που πρέπει να φαίνεται στη σελίδα «Αίτηση»
  assertRejected: RegExp | null
}

const SCENARIOS: Scenario[] = [
  { tag: 'NORMAL_SMALL', index: 5, needEntitlements: true, declareFactor: 1, outcome: 'approved', assertRejected: null },
  { tag: 'NORMAL_SMALL', index: 6, needEntitlements: true, declareFactor: 3, outcome: 'area-excluded', assertRejected: /υπερβολικ|αποκλεισμ|640\/2014/ },
  { tag: 'NORMAL_SMALL', index: 7, needEntitlements: false, declareFactor: 1, outcome: 'no-entitlements', assertRejected: /δεν διαθέτετε δικαιώματα|υποβάλετε πρώτα αίτηση χορήγησης δικαιωμάτων/i },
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

test.describe.serial('farmer-portal — per-scenario ΕΑΕ messages (browser, :8181, live)', () => {
  test.setTimeout(240_000)

  test.beforeAll(async ({ request }) => {
    test.setTimeout(220_000) // η αλυσίδα δικαιώματα→cascade→ΕΑΕ→assessment θέλει χρόνο
    const token = await mintOpekepeToken(request)

    // 1) Δικαιώματα πρώτα (για όσα σενάρια τα χρειάζονται).
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    for (const s of SCENARIOS) {
      const c = scenarioCitizen(s.tag, s.index)
      citizens.set(`${s.tag}#${s.index}`, c)
      await seedPost(request, token, '/api/admin/seed/farmer', {
        farmerId: c.afm, fabricId: `farmer_${c.afm}`, fullName: c.name, category: 'PROFESSIONAL', birthYear: Number(c.birthYear),
      }, /already registered/i)
      if (s.needEntitlements) {
        // declared == official → zero-penalty issuance. hectares as number (demo-seed = float64).
        const parcels = entitlementParcels(c.afm).map((p) => ({
          parcelId: p.parcelId, hectares: parseFloat(p.hectares), landUseCode: p.landUseCode,
        }))
        await seedPost(request, token, '/api/admin/seed/entitlement-request', {
          farmerId: c.afm, kapPeriod: KAP_PERIOD, declaredParcels: parcels,
        }, /already (exists|submitted)/i)
      }
    }
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    // Wait for entitlement issuance for the scenarios that need it.
    for (const s of SCENARIOS.filter((x) => x.needEntitlements)) {
      const c = citizens.get(`${s.tag}#${s.index}`)!
      const deadline = Date.now() + 90_000
      let ok = false
      while (Date.now() < deadline) {
        const res = await request.get(`http://localhost:8090/api/farmer/entitlements?afm=${c.afm}`)
        if (res.ok() && (await res.json())?.totalCount > 0) { ok = true; break }
        await new Promise((r) => setTimeout(r, 2000))
      }
      expect(ok, `entitlements should be issued for ${s.tag}#${s.index} (${c.afm})`).toBe(true)
    }

    // 2) ΕΑΕ για κάθε σενάριο (declared = validated × factor).
    await openSubsidyCampaign(request, token, YEAR, 21)
    for (const s of SCENARIOS) {
      const c = citizens.get(`${s.tag}#${s.index}`)!
      const parcels = subsidyParcels(c.afm)
      const declaredParcels = parcels.map((p) => ({
        parcelId: p.parcelId,
        declaredHa: Math.round(parseFloat(p.hectares) * s.declareFactor * 100) / 100,
        eligibleSchemes: ['BISS'],
      }))
      const totalDeclaredHa = Math.round(declaredParcels.reduce((sum, p) => sum + p.declaredHa, 0) * 100) / 100
      await seedPost(request, token, '/api/admin/seed/application', {
        farmerId: c.afm, submissionYear: YEAR, kapPeriod: KAP_PERIOD,
        declaredParcels, totalDeclaredHa, requestedSchemes: ['BISS'],
      }, /already (exists|submitted|declared|claimed)|is already claimed/i)
    }

    // Close the ΕΑΕ window: validation/eligibility/rejection now only start once
    // OPEKEPE closes the year (deadline-gated exactly like the entitlement flow above).
    await forceCloseSubsidyCampaign(request, token, YEAR)

    // Wait for each ΕΑΕ to reach a terminal-ish state.
    for (const s of SCENARIOS) {
      const c = citizens.get(`${s.tag}#${s.index}`)!
      const deadline = Date.now() + 90_000
      while (Date.now() < deadline) {
        const app = await fetchApplication(request, c.afm)
        const st = app?.status ?? ''
        if (/REJECTED|APPROVED|PAYMENT_ORDER|PAYMENT_COMPLETE|EXECUTED/.test(st)) break
        await new Promise((r) => setTimeout(r, 2000))
      }
    }
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
    await openSubsidyCampaign(request, token, YEAR, 21)
  })

  for (const s of SCENARIOS) {
    test(`${s.tag}#${s.index} → ${s.outcome}: σωστό μήνυμα στη σελίδα «Αίτηση»`, async ({ page, request }) => {
      const c = citizens.get(`${s.tag}#${s.index}`)!
      const app = await fetchApplication(request, c.afm)
      expect(app, `an ΕΑΕ application should exist for ${c.afm}`).toBeTruthy()

      await mockWalletUnlocked(page, `farmer_${c.afm}`)
      await page.goto('/login')
      await page.waitForURL('**/dashboard', { timeout: 15_000 })
      await page.goto(`/applications/${app!.applicationId}`)

      // The application id heading always renders once the detail loads.
      await expect(page.getByRole('heading').first()).toBeVisible({ timeout: 20_000 })

      if (s.assertRejected) {
        await expect(page.getByText(s.assertRejected).first()).toBeVisible({ timeout: 20_000 })
      } else {
        // success: no rejection banner is shown.
        await expect(page.getByText(/Η αίτηση δεν ολοκληρώθηκε/)).toHaveCount(0)
      }
    })
  }
})

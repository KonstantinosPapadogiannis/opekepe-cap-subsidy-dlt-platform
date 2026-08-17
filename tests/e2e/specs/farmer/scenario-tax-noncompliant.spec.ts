import { test, expect, type Page, type APIRequestContext } from '@playwright/test'
import { mintOpekepeToken, openEntitlementCampaign, forceCloseEntitlementCampaign } from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, type ScenarioCitizen } from '../support/citizens'
import { entitlementRequest, TERMINAL_ENT_STATUSES } from '../support/ledger'

// ═══════════════════════════════════════════════════════════════════════════════
// TAX_NONCOMPLIANT — per-scenario ENTITLEMENT rejection (browser, :8181, live).
//
// Το αντίστοιχο του scenario-insurance για τον αγρότη που είναι φορολογικά ΜΗ ενήμερος
// κατά την ΑΑΔΕ. Η εγγραφή του πλέον ΠΕΡΝΑΕΙ πάντα (βλ. onboarding.spec.ts — ο έλεγχος
// φορολογικής/ασφαλιστικής ενημερότητας μετακόμισε από την εγγραφή στην επαλήθευση της
// αίτησης δικαιωμάτων, μετά το κλείσιμο της καμπάνιας): οδηγούμε τον πλήρη κύκλο
// δικαιωμάτων on-chain (demo-seed farmer + αίτηση → force-close → cascade), η ΑΑΔΕ κόβει
// στη φορολογική ενημερότητα. Οι showcase πολίτες TAX_NONCOMPLIANT γεννιούνται όλοι με
// τον συγκεκριμένο κωδικό OUTSTANDING_TAX_DEBT (gen-citizens.sh: sc_ok=false →
// sc_rej="OUTSTANDING_TAX_DEBT", ποτέ τον γενικό TAX_NON_COMPLIANT — βλ. store/tax.go
// ScreenTax), κι αυτό το μήνυμα ΠΕΡΙΕΧΕΙ κι αυτό τη λέξη «φορολογικά». Επιβεβαιώνουμε
// ΣΤΟΝ BROWSER («Τα δικαιώματά μου») το σωστό δυναμικό μήνυμα:
//   «Η αίτηση δικαιωμάτων σας απορρίφθηκε» + «…δεν είστε φορολογικά ενήμερος/η…».
//
// Ο πολίτης προκύπτει seed-robust από deploy/.showcase-scenarios (support/citizens.ts).
// Το tag TAX_NONCOMPLIANT έχει 16 seeded πολίτες — χρησιμοποιούμε index 1 (ίδιο index με
// το onboarding.spec.ts) ώστε ο index 0 (900000540) να μείνει ελεύθερος για χειροκίνητη
// δοκιμή, ίδια σύμβαση με το INSURANCE_INACTIVE (οδηγός §13/7).
// ═══════════════════════════════════════════════════════════════════════════════

const KAP_PERIOD = '2023-2027'
const INDEX = 1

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

// Fake the ΟΠΕΚΕΠΕ Wallet extension bridge (same protocol as src/api/wallet.ts) so the
// real React app unlocks as this farmer and renders the live /api data. No signing here.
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

async function waitTerminal(request: APIRequestContext, afm: string) {
  const deadline = Date.now() + 90_000
  while (Date.now() < deadline) {
    // Διαβάζεται το ΚΑΘΟΛΙΚΟ, όχι το /api/farmer/entitlement-request: εκείνο απαιτεί
    // πλέον farmer session και επιστρέφει 401 ανώνυμα. Ο βρόχος εξαντλούσε τα 90 s,
    // το beforeAll πέθαινε στο δικό του όριο των 30 s, και το μήνυμα έλεγε «δεν
    // έφτασε σε τελική κατάσταση» για ροές που είχαν ολοκληρωθεί κανονικά.
    const b = await entitlementRequest(request, afm, KAP_PERIOD)
    const st = b?.status
    if (st === 'REJECTED' || st === 'COMPLETED' || st === 'ALLOCATED' || b?.excluded === true) return b
    await new Promise((r) => setTimeout(r, 2000))
  }
  return null
}

let citizen: ScenarioCitizen

test.describe.serial('farmer-portal — TAX_NONCOMPLIANT entitlement rejection (browser, :8181, live)', () => {
  test.setTimeout(180_000)

  test.beforeAll(async ({ request }, testInfo) => {
    // test.setTimeout() at describe-level only covers test bodies, not beforeAll — this
    // hook can legitimately run the full seed→force-close→waitTerminal(90s) cold path.
    testInfo.setTimeout(150_000)
    const token = await mintOpekepeToken(request)
    citizen = scenarioCitizen('TAX_NONCOMPLIANT', INDEX)

    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    await seedPost(request, token, '/api/admin/seed/farmer', {
      farmerId: citizen.afm, fabricId: `farmer_${citizen.afm}`, fullName: citizen.name,
      category: 'PROFESSIONAL', birthYear: Number(citizen.birthYear),
    }, /already registered/i)

    const already = await entitlementRequest(request, citizen.afm, KAP_PERIOD)
    const alreadyTerminal = TERMINAL_ENT_STATUSES.includes(already?.status)
    if (!alreadyTerminal) {
      // Declare the citizen's REAL ΛΠΙΣ parcels at their real hectares — the rejection
      // happens at the ΑΑΔΕ tax check regardless of area, so no over-declaration.
      const parcels = entitlementParcels(citizen.afm).map((p) => ({
        parcelId: p.parcelId, hectares: parseFloat(p.hectares), landUseCode: p.landUseCode,
      }))
      await seedPost(request, token, '/api/admin/seed/entitlement-request', {
        farmerId: citizen.afm, kapPeriod: KAP_PERIOD, declaredParcels: parcels,
      }, /already (exists|submitted)/i)
    }

    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    const b = await waitTerminal(request, citizen.afm)
    expect(b, `TAX_NONCOMPLIANT (${citizen.afm}) should reach a terminal state`).toBeTruthy()
    expect(b?.status, `TAX_NONCOMPLIANT (${citizen.afm}) should be REJECTED on-chain`).toBe('REJECTED')
    expect(String(b?.rejectionCode ?? '')).toBe('OUTSTANDING_TAX_DEBT')
  })

  test.afterAll(async ({ request }) => {
    // Leave a normal ~21-day window so a manual farmer can still submit afterwards.
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
  })

  test('TAX_NONCOMPLIANT → rejected: σωστό φορολογικό μήνυμα στη σελίδα «Τα δικαιώματά μου»', async ({ page }) => {
    await mockWalletUnlocked(page, `farmer_${citizen.afm}`)
    await page.goto('/login')
    await page.waitForURL('**/dashboard', { timeout: 15_000 })
    await page.goto('/entitlements')
    await expect(page.getByText(/Η αίτηση δικαιωμάτων σας απορρίφθηκε/).first()).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText(/φορολογικά/i).first()).toBeVisible({ timeout: 20_000 })
  })
})

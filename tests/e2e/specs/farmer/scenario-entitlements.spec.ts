import { test, expect, type Page, type APIRequestContext } from '@playwright/test'
import { mintOpekepeToken, openEntitlementCampaign, forceCloseEntitlementCampaign } from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, type ScenarioCitizen } from '../support/citizens'
import { entitlementRequest, TERMINAL_ENT_STATUSES } from '../support/ledger'

// ═══════════════════════════════════════════════════════════════════════════════
// Comprehensive per-scenario ENTITLEMENT message verification (browser, :8181, live).
//
// Για ΚΑΘΕ είδος αγρότη/σεναρίου οδηγούμε τον πλήρη κύκλο δικαιωμάτων on-chain μέσω των
// demo-seed endpoints (inject farmer + αίτηση με τα ΠΡΑΓΜΑΤΙΚΑ ΛΠΙΣ αγροτεμάχιά του,
// δηλωμένα στο declaredHa του σεναρίου → over/under-declaration), force-close ώστε να
// τρέξει η cascade (ΑΑΔΕ tax → Περιφέρεια land → Υπουργείο κατανομή), και μετά ανοίγουμε
// τη σελίδα «Τα δικαιώματά μου» στον browser για να επιβεβαιώσουμε ότι εμφανίζεται το
// ΣΩΣΤΟ δυναμικό μήνυμα ανά περίπτωση. Έτσι ένας manual tester βρίσκει κάθε σενάριο
// ήδη οδηγημένο και σωστά διατυπωμένο.
//
// Οι πολίτες προκύπτουν seed-robust από deploy/.showcase-scenarios (support/citizens.ts),
// σε «φρέσκα» indices ώστε να μη συγκρούονται με άλλα specs.
// ═══════════════════════════════════════════════════════════════════════════════

const KAP_PERIOD = '2023-2027'

type Outcome = 'success' | 'young-bonus' | 'rejected' | 'penalty' | 'excluded'

interface Scenario {
  tag: string
  index: number
  category: 'PROFESSIONAL' | 'YOUNG'
  outcome: Outcome
  heading: RegExp
  message: RegExp
}

const SCENARIOS: Scenario[] = [
  {
    tag: 'NORMAL_MEDIUM', index: 6, category: 'PROFESSIONAL', outcome: 'success',
    heading: /Τα δικαιώματά μου/,
    message: /Δικαιώματα ενίσχυσης και αγροτεμάχια/,
  },
  {
    tag: 'YOUNG_UNDER_CAP', index: 2, category: 'YOUNG', outcome: 'young-bonus',
    heading: /Συμπληρωματική στήριξη νέων γεωργών/,
    message: /λαμβάνετε προσαύξηση/,
  },
  {
    tag: 'TAX_NONCOMPLIANT', index: 4, category: 'PROFESSIONAL', outcome: 'rejected',
    heading: /Η αίτηση δικαιωμάτων σας απορρίφθηκε/,
    message: /φορολογ|οφειλ|ΑΑΔΕ/,
  },
  {
    tag: 'PENALTY_50', index: 2, category: 'PROFESSIONAL', outcome: 'penalty',
    heading: /Εφαρμόστηκε μείωση λόγω υπερ-δήλωσης/,
    message: /επιβεβαιώθηκαν|απόκλιση|640\/2014/,
  },
  {
    tag: 'EXCLUDED_DIFF', index: 2, category: 'PROFESSIONAL', outcome: 'excluded',
    heading: /Δεν χορηγήθηκαν δικαιώματα/,
    message: /υπερβολικής υπερ-δήλωσης|αποκλείστηκε|640\/2014/,
  },
]

// scaledParcels — declare the citizen's REAL ΛΠΙΣ parcelIds (verification finds them),
// but with hectares scaled so the total == the scenario's declaredHa (== officialHa for
// the clean scenarios, > officialHa for the penalty/exclusion tiers).
function scaledParcels(citizen: ScenarioCitizen) {
  const real = entitlementParcels(citizen.afm)
  const realTotal = real.reduce((s, p) => s + parseFloat(p.hectares), 0)
  const factor = realTotal > 0 ? citizen.declaredHa / realTotal : 1
  return real.map((p) => ({
    parcelId: p.parcelId,
    hectares: Math.round(parseFloat(p.hectares) * factor * 100) / 100,
    landUseCode: p.landUseCode,
  }))
}

async function seedPost(request: APIRequestContext, token: string, path: string, body: unknown, tolerate?: RegExp) {
  const res = await request.post(`http://localhost:8090${path}`, {
    headers: { Authorization: `Bearer ${token}` },
    data: body as Record<string, unknown>,
  })
  if (!res.ok()) {
    const text = await res.text()
    // Idempotent: a prior run may have already injected this farmer/request on-chain
    // (Fabric state can't be reset the way Postgres can) — that's the desired end state.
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

// Poll the farmer-facing entitlement-request endpoint until the request reaches a
// terminal state (REJECTED, or COMPLETED/ALLOCATED after the allocation).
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

const citizens = new Map<string, ScenarioCitizen>()

test.describe.serial('farmer-portal — per-scenario entitlement messages (browser, :8181, live)', () => {
  test.setTimeout(180_000)

  test.beforeAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)

    // Inject every scenario's farmer + entitlement request while the window is OPEN.
    for (const s of SCENARIOS) {
      const c = scenarioCitizen(s.tag, s.index)
      citizens.set(s.tag, c)
      await seedPost(request, token, '/api/admin/seed/farmer', {
        farmerId: c.afm, fabricId: `farmer_${c.afm}`, fullName: c.name,
        category: s.category, birthYear: Number(c.birthYear),
        // Το μητρώο δεν δέχεται πλέον νέο γεωργό χωρίς σύνδεσμο πτυχίου: η ιδιότητα
        // προϋποθέτει τίτλο σπουδών που είδε υπάλληλος του ΟΠΕΚΕΠΕ. Στην πραγματική
        // διαδρομή το PDF αποθηκεύεται στο IPFS κατά την εγγραφή· εδώ το seed περνά
        // απευθείας τον σύνδεσμο που θα είχε προκύψει από εκείνον τον έλεγχο.
        ...(s.category === 'YOUNG' ? { degreeIpfs: `QmSeededDiploma${c.afm}` } : {}),
      }, /already registered/i)
      const already = await entitlementRequest(request, c.afm, KAP_PERIOD)
      const alreadyTerminal = TERMINAL_ENT_STATUSES.includes(already?.status)
      if (!alreadyTerminal) {
        await seedPost(request, token, '/api/admin/seed/entitlement-request', {
          farmerId: c.afm, kapPeriod: KAP_PERIOD, declaredParcels: scaledParcels(c),
        }, /already (exists|submitted)/i)
      }
    }

    // One close drives the verification/allocation cascade for all of them at once.
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const b = await waitTerminal(request, c.afm)
      expect(b, `scenario ${s.tag} (${c.afm}) should reach a terminal state`).toBeTruthy()
    }
  })

  test.afterAll(async ({ request }) => {
    // Leave a normal ~21-day window so a manual farmer can still submit afterwards.
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
  })

  for (const s of SCENARIOS) {
    test(`${s.tag} → ${s.outcome}: σωστό μήνυμα στη σελίδα «Τα δικαιώματά μου»`, async ({ page }) => {
      const c = citizens.get(s.tag)!
      await mockWalletUnlocked(page, `farmer_${c.afm}`)
      // Unlock via the real /login → auto-redirect to /dashboard (same as dashboard.spec),
      // then navigate to «Τα δικαιώματά μου». The wallet mock re-answers on each nav.
      await page.goto('/login')
      await page.waitForURL('**/dashboard', { timeout: 15_000 })
      await page.goto('/entitlements')
      await expect(page.getByText(s.heading).first()).toBeVisible({ timeout: 20_000 })
      await expect(page.getByText(s.message).first()).toBeVisible({ timeout: 20_000 })
    })
  }
})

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
// ΕΑΕ ESCALATION — υψηλής αξίας αιτήσεις (> €100k) → δύο-φασικό dual-control με το
// Υπουργείο (browser, :8181, live). Καλύπτει το κομμάτι που «δουλεύει στον μηχανισμό»
// αλλά δεν είχε τρέξει end-to-end στον browser.
//
// Ροή που οδηγείται εδώ:
//   1) Δικαιώματα (μεγάλη εκμετάλλευση ~466-480 ha, zero-penalty) → issuance.
//   2) ΕΑΕ (declared == validated) → AssessEligibility: finalAmount > €100.000 άρα
//      RequiresEscalation=true· το APPLICATION key κλειδώνεται AND(OpekepeMSP,MinistryMSP)
//      και ο orchestrator ΣΤΑΜΑΤΑΕΙ στο ELIGIBILITY_ASSESSED (autoApproveEscalated=false).
//   3) Phase-1: το Υπουργείο καταγράφει σύμφωνη γνώμη (ministry-portal → ministry backend
//      :8093 /api/applications/:id/approve → RecordMinistryDecision, υπογραφή MinistryMSP).
//   4) Phase-2: ο ΟΠΕΚΕΠΕ ολοκληρώνει (opekepe backend :8090 → FinalizeApprovalDecision,
//      co-endorsed OPEKEPE+Ministry) → APPROVED → εντολή πληρωμής.
// Επιβεβαιώνουμε (α) ότι η αίτηση ΟΝΤΩΣ escalate-άρισε (η ministry-consent κλήση πέρασε,
// το chaincode την επιτρέπει ΜΟΝΟ σε escalated αιτήσεις), (β) on-chain τελική APPROVED/
// PAYMENT, (γ) ΣΤΟΝ BROWSER καμία απόρριψη στη σελίδα «Αίτηση».
//
// ESCALATION_CLEAR (PROFESSIONAL, 480 ha × €210 = €100.800) και YOUNG_ESCALATION
// (YOUNG, 466 ha + 25% προσαύξηση νέου). Πολίτες seed-robust, index 1.
// ═══════════════════════════════════════════════════════════════════════════════

const KAP_PERIOD = '2023-2027'
const YEAR = 2026
const INDEX = 1
const KEYCLOAK_URL = 'http://localhost:8080'
const OPEKEPE_API = 'http://localhost:8090'
const MINISTRY_API = 'http://localhost:8093'

interface Scenario {
  tag: string
  category: 'PROFESSIONAL' | 'YOUNG'
  schemes: string[]
}

const SCENARIOS: Scenario[] = [
  { tag: 'ESCALATION_CLEAR', category: 'PROFESSIONAL', schemes: ['BISS', 'CRISS'] },
  { tag: 'YOUNG_ESCALATION', category: 'YOUNG', schemes: ['BISS', 'CRISS', 'CIS-YF'] },
]

async function mintMinistryToken(request: APIRequestContext): Promise<string> {
  const res = await request.post(`${KEYCLOAK_URL}/realms/ministry/protocol/openid-connect/token`, {
    form: { grant_type: 'password', client_id: 'ministry-portal', username: 'k.dimou', password: 'ministry2026' },
  })
  return (await res.json()).access_token as string
}

async function seedPost(request: APIRequestContext, token: string, path: string, body: unknown, tolerate?: RegExp) {
  const res = await request.post(`${OPEKEPE_API}${path}`, {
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

// netAmount = το finalAmount της αξιολόγησης (ΜΕΤΑ την προσαύξηση νέου γεωργού) — αυτό
// είναι το ποσό στο οποίο κρίνεται η escalation. eligibleAmount = gross (προ-bonus).
interface AppView { applicationId: string; status: string; eligibleAmount?: number; netAmount?: number; submissionYear?: number; subsidyYear?: number }

async function fetchApplication(request: APIRequestContext, afm: string): Promise<AppView | null> {
  const res = await request.get(`${OPEKEPE_API}/api/farmer/my-applications?afm=${afm}`)
  if (!res.ok()) return null
  const apps = ((await res.json()) as unknown[]).map(unwrap) as AppView[]
  return apps.find((a) => (a.submissionYear ?? a.subsidyYear) === YEAR) ?? apps[0] ?? null
}

const TERMINAL = /APPROVED|PAYMENT_ORDER|PAYMENT_COMPLETE|EXECUTED/
// Η escalation ενεργοποιείται όταν finalAmount > policy.escalation.thresholdEuros
// (cap-2026-v1.json = €100.000). Ο orchestrator ΔΕΝ auto-finalise-άρει escalated
// αιτήσεις (autoApproveEscalated=false): μένουν στο ELIGIBILITY_ASSESSED μέχρι να
// καταγραφεί σύμφωνη γνώμη Υπουργείου (phase-1) + οριστικοποίηση ΟΠΕΚΕΠΕ (phase-2).
// Άρα μια αίτηση > €100k που έφτασε APPROVED/PAYMENT αποδεικνύει, idempotently, ότι
// το δύο-φασικό dual-control ΟΝΤΩΣ εκτελέστηκε — δεν υπάρχει άλλη διαδρομή προς έγκριση.
const ESCALATION_THRESHOLD = 100_000

async function waitStatus(request: APIRequestContext, afm: string, pred: (s: string) => boolean, ms: number) {
  const deadline = Date.now() + ms
  let last = ''
  while (Date.now() < deadline) {
    const app = await fetchApplication(request, afm)
    last = app?.status ?? ''
    if (pred(last)) return last
    await new Promise((r) => setTimeout(r, 2000))
  }
  return last
}

// driveEscalation runs the two-phase Ministry/OPEKEPE decision on an escalated
// application. Returns 'escalated' if the Ministry consent was accepted (the chaincode
// permits RecordMinistryDecision ONLY for escalated applications), 'not-escalated' if
// the amount did not cross the threshold (then the orchestrator finalises on its own).
async function driveEscalation(request: APIRequestContext, ministryToken: string, opekepeToken: string, appId: string): Promise<'escalated' | 'not-escalated'> {
  const mres = await request.post(`${MINISTRY_API}/api/applications/${appId}/approve`, {
    headers: { Authorization: `Bearer ${ministryToken}` },
  })
  if (!mres.ok()) {
    const t = await mres.text()
    if (/does not require Ministry escalation/i.test(t)) return 'not-escalated'
    throw new Error(`ministry consent ${appId} → ${mres.status()} ${t}`)
  }
  const ores = await request.post(`${OPEKEPE_API}/api/applications/${appId}/approve`, {
    headers: { Authorization: `Bearer ${opekepeToken}` },
  })
  if (!ores.ok()) {
    const t = await ores.text()
    // Tolerate a benign race: the app may already be APPROVED by the time we finalise.
    if (!/already|APPROVED|ELIGIBILITY_ASSESSED/i.test(t)) {
      throw new Error(`opekepe finalize ${appId} → ${ores.status()} ${t}`)
    }
  }
  return 'escalated'
}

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

test.describe.serial('farmer-portal — ΕΑΕ escalation dual-control (browser, :8181, live)', () => {
  test.setTimeout(300_000)

  test.beforeAll(async ({ request }) => {
    test.setTimeout(300_000)
    const token = await mintOpekepeToken(request)
    const ministryToken = await mintMinistryToken(request)

    // 1) Δικαιώματα (μεγάλη εκμετάλλευση, zero-penalty).
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    for (const s of SCENARIOS) {
      const c = scenarioCitizen(s.tag, INDEX)
      citizens.set(s.tag, c)
      await seedPost(request, token, '/api/admin/seed/farmer', {
        farmerId: c.afm, fabricId: `farmer_${c.afm}`, fullName: c.name, category: s.category, birthYear: Number(c.birthYear),
        // Το μητρώο δεν δέχεται πλέον νέο γεωργό χωρίς σύνδεσμο πτυχίου: η ιδιότητα
        // προϋποθέτει τίτλο σπουδών που είδε υπάλληλος του ΟΠΕΚΕΠΕ. Στην πραγματική
        // διαδρομή το PDF αποθηκεύεται στο IPFS κατά την εγγραφή· εδώ το seed περνά
        // απευθείας τον σύνδεσμο που θα είχε προκύψει από εκείνον τον έλεγχο.
        ...(s.category === 'YOUNG' ? { degreeIpfs: `QmSeededDiploma${c.afm}` } : {}),
      }, /already registered/i)
      const already = await request.get(`${OPEKEPE_API}/api/farmer/entitlements?afm=${c.afm}`)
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
        const res = await request.get(`${OPEKEPE_API}/api/farmer/entitlements?afm=${c.afm}`)
        if (res.ok() && (await res.json())?.totalCount > 0) { ok = true; break }
        await new Promise((r) => setTimeout(r, 2000))
      }
      expect(ok, `entitlements should be issued for ${s.tag} (${c.afm})`).toBe(true)
    }

    // 2) ΕΑΕ (declared == validated → zero diff, high value → escalation).
    await openSubsidyCampaign(request, token, YEAR, 21)
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const parcels = subsidyParcels(c.afm)
      const declaredParcels = parcels.map((p) => ({
        parcelId: p.parcelId, declaredHa: Math.round(parseFloat(p.hectares) * 100) / 100, eligibleSchemes: s.schemes,
      }))
      const totalDeclaredHa = Math.round(declaredParcels.reduce((sum, p) => sum + p.declaredHa, 0) * 100) / 100
      await seedPost(request, token, '/api/admin/seed/application', {
        farmerId: c.afm, submissionYear: YEAR, kapPeriod: KAP_PERIOD,
        declaredParcels, totalDeclaredHa, requestedSchemes: s.schemes,
      }, /already (exists|submitted|declared|claimed)|is already claimed/i)
    }

    // Close the ΕΑΕ window: validation/eligibility (και άρα η ίδια η escalation) now
    // only start once OPEKEPE closes the year (deadline-gated όπως τα δικαιώματα).
    await forceCloseSubsidyCampaign(request, token, YEAR)

    // 3+4) Για κάθε αίτηση: περίμενε ELIGIBILITY_ASSESSED (escalation stall) ή terminal.
    // Στο FIRST run η αίτηση κολλάει στο ELIGIBILITY_ASSESSED (escalated) → οδηγούμε τη
    // δύο-φασική απόφαση Υπουργείου/ΟΠΕΚΕΠΕ. Σε re-run είναι ήδη terminal → skip (η
    // επαλήθευση παρακάτω βασίζεται στο persistent eligibleAmount, όχι στο transient state).
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const st = await waitStatus(request, c.afm, (x) => x === 'ELIGIBILITY_ASSESSED' || TERMINAL.test(x) || x === 'REJECTED', 150_000)
      const app = await fetchApplication(request, c.afm)
      if (st === 'ELIGIBILITY_ASSESSED' && app) {
        await driveEscalation(request, ministryToken, token, app.applicationId)
        await waitStatus(request, c.afm, (x) => TERMINAL.test(x), 90_000)
      }
    }
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
    await openSubsidyCampaign(request, token, YEAR, 21)
  })

  for (const s of SCENARIOS) {
    test(`${s.tag} → escalated → approved: δύο-φασικό dual-control + καμία απόρριψη στη «Αίτηση»`, async ({ page, request }) => {
      const c = citizens.get(s.tag)!
      const app = await fetchApplication(request, c.afm)
      expect(app, `an ΕΑΕ application should exist for ${c.afm}`).toBeTruthy()

      // (α) On-chain τελική κατάσταση APPROVED/πληρωμή.
      expect(TERMINAL.test(app!.status), `${s.tag} on-chain status «${app!.status}»`).toBe(true)

      // (β) Το finalAmount (netAmount, ΜΕΤΑ την προσαύξηση νέου) ήταν > €100k → μπορούσε
      // να εγκριθεί ΜΟΝΟ μέσω του δύο-φασικού dual-control (ο orchestrator δεν
      // auto-finalise-άρει escalated). Idempotent — το ποσό persist-άρει on-chain.
      expect(app!.netAmount ?? 0, `${s.tag} (${c.afm}) finalAmount(netAmount)=${app!.netAmount} έπρεπε να ξεπερνά το κατώφλι escalation`).toBeGreaterThan(ESCALATION_THRESHOLD)

      // (γ) Στον browser: η σελίδα «Αίτηση» φορτώνει χωρίς banner απόρριψης.
      await mockWalletUnlocked(page, `farmer_${c.afm}`)
      await page.goto('/login')
      await page.waitForURL('**/dashboard', { timeout: 15_000 })
      await page.goto(`/applications/${app!.applicationId}`)
      await expect(page.getByRole('heading').first()).toBeVisible({ timeout: 20_000 })
      await expect(page.getByText(/Η αίτηση δεν ολοκληρώθηκε/)).toHaveCount(0)
    })
  }
})

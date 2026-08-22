import { test, expect, type Page, type APIRequestContext } from '@playwright/test'
import { mkdirSync, statSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { mintOpekepeToken, openEntitlementCampaign, forceCloseEntitlementCampaign } from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, type ScenarioCitizen } from '../support/citizens'
import {
  entitlementAllocation,
  entitlementRequest,
  entitlementSummary,
  farmerRecord,
  TERMINAL_ENT_STATUSES,
} from '../support/ledger'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const KAP_PERIOD = '2023-2027'
const POLICY = JSON.parse(
  readFileSync('/home/papadooo/Desktop/OPEKEPE-HLF/deploy/policies/cap-2026-v1.json', 'utf8'),
) as Record<string, unknown>
const COUCH_ENT = 'http://localhost:5984/subsidychannel_entitlement-chaincode'
const COUCH_AUTH = { Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}` }

interface Scenario {
  tag: string
  index: number
  category: 'PROFESSIONAL' | 'YOUNG'
  heading: RegExp
  file: string
}

const SCENARIOS: Scenario[] = [
  {
    tag: 'YOUNG_UNDER_CAP',
    index: 3,
    category: 'YOUNG',
    heading: /Συμπληρωματική στήριξη νέων γεωργών/,
    file: '02-young-04-entitlements-bonus.png',
  },
  {
    tag: 'TAX_NONCOMPLIANT',
    index: 4,
    category: 'PROFESSIONAL',
    heading: /Η αίτηση δικαιωμάτων σας απορρίφθηκε/,
    file: '03-tax-01-entitlements-rejected.png',
  },
  {
    tag: 'PENALTY_50',
    index: 3,
    category: 'PROFESSIONAL',
    heading: /Εφαρμόστηκε μείωση λόγω υπερ-δήλωσης/,
    file: '04-penalty-01-reduction-50.png',
  },
  {
    tag: 'PENALTY_100',
    index: 3,
    category: 'PROFESSIONAL',
    heading: /Δεν χορηγήθηκαν δικαιώματα \(ποινή 100%\)/,
    file: '04-penalty-02-penalty-100.png',
  },
  {
    tag: 'EXCLUDED_DIFF',
    index: 3,
    category: 'PROFESSIONAL',
    heading: /υπερβολικής υπερ-δήλωσης|αποκλείστηκε/,
    file: '04-penalty-03-excluded.png',
  },
]

function shot(page: { screenshot: (o: object) => Promise<Buffer> }, name: string) {
  mkdirSync(OUT, { recursive: true })
  const dest = path.join(OUT, name)
  return page.screenshot({ path: dest, fullPage: false, type: 'png' }).then(() => {
    console.log('saved', dest, statSync(dest).size)
  })
}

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

function stripCouch(doc: Record<string, unknown> | null) {
  if (!doc) return null
  const { _id, _rev, ...rest } = doc
  return rest
}

async function seedPost(
  request: APIRequestContext,
  token: string,
  path: string,
  body: unknown,
  tolerate?: RegExp,
) {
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

async function couchDoc(request: APIRequestContext, key: string) {
  const res = await request.get(`${COUCH_ENT}/${encodeURIComponent(key)}`, { headers: COUCH_AUTH })
  if (!res.ok()) return null
  const body = (await res.json()) as Record<string, unknown>
  return body?.error ? null : stripCouch(body)
}

async function mockWalletAndSession(page: Page, afm: string) {
  const farmerId = `farmer_${afm}`
  await page.addInitScript(
    ({ fid, citizenAfm }) => {
      localStorage.setItem(
        'opekepe-farmer-session',
        JSON.stringify({
          token: 'e2e-photo-session',
          afm: citizenAfm,
          expiresAt: Date.now() + 7 * 24 * 60 * 60 * 1000,
        }),
      )
      localStorage.setItem(
        'opekepe-auth',
        JSON.stringify({
          state: {
            farmerId: citizenAfm,
            afm: citizenAfm,
            cert: '-----BEGIN CERTIFICATE-----\nMOCK\n-----END CERTIFICATE-----',
            isEnrolled: true,
            sessionActive: true,
            orgPortal: 'farmer',
            registrationStatus: 'enrolled',
          },
          version: 0,
        }),
      )
      ;(window as unknown as Record<string, unknown>).opekepeWallet = Object.freeze({
        version: '1.0.0-e2e-mock',
        provider: 'OPEKEPE-Wallet-Extension',
      })
      window.addEventListener('message', (event: MessageEvent) => {
        if (event.source !== window) return
        const d = event.data as { type?: string; requestId?: string }
        if (!d?.type || !d.type.startsWith('OPEKEPE_') || d.type.endsWith('_RESPONSE')) return
        const reply = (payload: Record<string, unknown>) =>
          window.postMessage({ type: `${d.type}_RESPONSE`, requestId: d.requestId, payload }, '*')
        if (d.type === 'OPEKEPE_GET_STATUS') {
          reply({
            success: true,
            isEnrolled: true,
            isLocked: false,
            needsSetup: false,
            farmerId: fid,
            mspId: 'FarmersMSP',
            version: '1.0.0-e2e-mock',
            capabilities: ['SIGN_FABRIC', 'SIGN_SESSION'],
          })
        } else if (d.type === 'OPEKEPE_IS_UNLOCKED') {
          reply({ success: true, unlocked: true })
        } else if (d.type === 'OPEKEPE_GET_CERT') {
          reply({
            success: true,
            cert: '-----BEGIN CERTIFICATE-----\nMOCK\n-----END CERTIFICATE-----',
            farmerId: fid,
            mspId: 'FarmersMSP',
          })
        }
      })
    },
    { fid: farmerId, citizenAfm: afm },
  )
}

async function fulfillFarmerFromLedger(page: Page, request: APIRequestContext, afm: string) {
  const reqDoc = stripCouch(await entitlementRequest(request, afm, KAP_PERIOD))
  const alloc = stripCouch(await entitlementAllocation(request, afm, KAP_PERIOD))
  const mergedReq = reqDoc
    ? {
        ...reqDoc,
        ...(alloc
          ? {
              penaltyFraction: alloc.penaltyFraction,
              excluded: alloc.excluded,
              exclusionCode: alloc.exclusionCode,
              hectareDiffPct: alloc.hectareDiffPct,
              officialHa: alloc.officialHa,
              allocatedCount: alloc.allocatedCount,
              baseCount: alloc.baseCount,
              bonusCount: alloc.bonusCount,
              cappedByMaxHectares: alloc.cappedByMaxHectares,
              cappedBonusByMaxHectares: alloc.cappedBonusByMaxHectares,
              youngFarmerAgeExceeded: alloc.youngFarmerAgeExceeded,
            }
          : {}),
      }
    : null
  const sum = stripCouch(await entitlementSummary(request, afm, KAP_PERIOD))
  const farmer = stripCouch(await farmerRecord(request, afm))
  const campaign = await couchDoc(request, `ENT_CAMPAIGN::${KAP_PERIOD}`)

  await page.route('**/api/farmer/**', async (route) => {
    const url = route.request().url()
    const method = route.request().method()
    if (method === 'POST' && url.includes('/session/challenge')) {
      return route.fulfill({ json: { nonce: 'aabbcc', expiresAt: new Date(Date.now() + 60_000).toISOString() } })
    }
    if (method === 'POST' && /\/api\/farmer\/session\/?(\?|$)/.test(url)) {
      return route.fulfill({
        json: { token: 'e2e-photo-session', afm, expiresAt: new Date(Date.now() + 86400_000).toISOString() },
      })
    }
    if (url.includes('/api/farmer/entitlement-request')) {
      if (!mergedReq) return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not found"}' })
      return route.fulfill({ json: mergedReq })
    }
    if (url.includes('/api/farmer/entitlements')) {
      const count = Number((sum as { totalCount?: number; activeCount?: number } | null)?.totalCount
        ?? (sum as { activeCount?: number } | null)?.activeCount
        ?? 0)
      if (!sum || count <= 0) {
        return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no entitlements found"}' })
      }
      return route.fulfill({ json: sum })
    }
    if (url.includes('/api/farmer/entitlement-campaign')) {
      return route.fulfill({ json: campaign ?? { status: 'CLOSED', kapPeriod: KAP_PERIOD } })
    }
    if (url.includes('/api/farmer/profile')) {
      return route.fulfill({
        json: farmer ?? { farmerId: afm, afm, fullName: '', category: 'PROFESSIONAL' },
      })
    }
    if (url.includes('/api/farmer/parcels')) {
      return route.fulfill({ json: [] })
    }
    if (url.includes('/api/farmer/my-applications')) {
      return route.fulfill({ json: [] })
    }
    if (url.includes('/api/farmer/policy')) {
      return route.fulfill({ json: POLICY })
    }
    return route.continue()
  })
}

async function waitTerminal(request: APIRequestContext, afm: string) {
  const deadline = Date.now() + 90_000
  while (Date.now() < deadline) {
    const b = await entitlementRequest(request, afm, KAP_PERIOD)
    const st = b?.status
    if (st === 'REJECTED' || st === 'COMPLETED' || st === 'ALLOCATED' || b?.excluded === true) return b
    await new Promise((r) => setTimeout(r, 2000))
  }
  return null
}

const citizens = new Map<string, ScenarioCitizen>()

test.describe.serial('chapter 8 outcome screenshots', () => {
  test.use({ viewport: { width: 1440, height: 900 } })
  test.setTimeout(180_000)

  test.beforeAll(async ({ request }, testInfo) => {
    testInfo.setTimeout(150_000)
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    for (const s of SCENARIOS) {
      const c = scenarioCitizen(s.tag, s.index)
      citizens.set(s.tag, c)
      await seedPost(
        request,
        token,
        '/api/admin/seed/farmer',
        {
          farmerId: c.afm,
          fabricId: `farmer_${c.afm}`,
          fullName: c.name,
          category: s.category,
          birthYear: Number(c.birthYear),
          ...(s.category === 'YOUNG' ? { degreeIpfs: `QmSeededDiploma${c.afm}` } : {}),
        },
        /already registered/i,
      )
      const already = await entitlementRequest(request, c.afm, KAP_PERIOD)
      if (!TERMINAL_ENT_STATUSES.includes(already?.status)) {
        await seedPost(
          request,
          token,
          '/api/admin/seed/entitlement-request',
          { farmerId: c.afm, kapPeriod: KAP_PERIOD, declaredParcels: scaledParcels(c) },
          /already (exists|submitted)/i,
        )
      }
    }
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    for (const s of SCENARIOS) {
      const c = citizens.get(s.tag)!
      const b = await waitTerminal(request, c.afm)
      expect(b, `${s.tag} (${c.afm}) terminal`).toBeTruthy()
    }
  })

  test.afterAll(async ({ request }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)
  })

  for (const s of SCENARIOS) {
    test(`${s.tag} screenshot`, async ({ page, request }) => {
      const c = citizens.get(s.tag)!
      await mockWalletAndSession(page, c.afm)
      await fulfillFarmerFromLedger(page, request, c.afm)
      await page.goto('/entitlements', { waitUntil: 'domcontentloaded' })
      await expect(page.getByText(s.heading).first()).toBeVisible({ timeout: 20_000 })
      await page.waitForTimeout(400)
      await shot(page, s.file)
    })
  }
})

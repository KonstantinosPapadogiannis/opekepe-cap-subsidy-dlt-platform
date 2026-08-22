/**
 * Complete Evangelia Αντωνίου 900000392 film (Stefanos replacement).
 * Keep 02-young-01/02/03/05-diploma-page. Overwrite 00, 04, 06–10.
 * NEVER approve 900000459. NEVER touch Theodora payment.
 */
import { test, expect, type APIRequestContext, type Page } from '@playwright/test'
import { mkdirSync, readFileSync, statSync } from 'node:fs'
import path from 'node:path'
import { loginAs } from '../support/keycloak'
import {
  installWalletMock,
  fetchEnrollmentSecret,
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
} from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, type ScenarioCitizen } from '../support/citizens'
import {
  entitlementRequest,
  entitlementAllocation,
  entitlementSummary,
  farmerRecord,
  TERMINAL_ENT_STATUSES,
} from '../support/ledger'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const KAP = '2023-2027'
const Y = scenarioCitizen('YOUNG_UNDER_CAP', 5)
const POLICY = JSON.parse(
  readFileSync('/home/papadooo/Desktop/OPEKEPE-HLF/deploy/policies/cap-2026-v1.json', 'utf8'),
) as Record<string, unknown>
const COUCH = 'http://localhost:5984/subsidychannel_entitlement-chaincode'
const AUTH = { Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}` }

function shot(page: Page, name: string, full = true) {
  mkdirSync(OUT, { recursive: true })
  const dest = path.join(OUT, name)
  return page.screenshot({ path: dest, fullPage: full, type: 'png' }).then(() => {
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

async function seedPost(
  request: APIRequestContext,
  token: string,
  pathName: string,
  body: unknown,
  tolerate?: RegExp,
) {
  const res = await request.post(`http://localhost:8090${pathName}`, {
    headers: { Authorization: `Bearer ${token}` },
    data: body as Record<string, unknown>,
  })
  if (!res.ok()) {
    const text = await res.text()
    if (tolerate && tolerate.test(text)) return
    throw new Error(`${pathName} → ${res.status()} ${text}`)
  }
}

function stripCouch(d: Record<string, unknown> | null) {
  if (!d) return null
  const o = { ...d }
  delete o._id
  delete o._rev
  delete o._attachments
  return o
}

async function couchDoc(request: APIRequestContext, key: string) {
  const res = await request.get(`${COUCH}/${encodeURIComponent(key)}`, { headers: AUTH })
  if (!res.ok()) return null
  const body = (await res.json()) as Record<string, unknown>
  return body?.error ? null : stripCouch(body)
}

async function fulfillFarmerFromLedger(page: Page, request: APIRequestContext, afm: string) {
  const reqDoc = stripCouch(await entitlementRequest(request, afm, KAP))
  const alloc = stripCouch(await entitlementAllocation(request, afm, KAP))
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
  const sum = stripCouch(await entitlementSummary(request, afm, KAP))
  const farmer = stripCouch(await farmerRecord(request, afm))
  const campaign = await couchDoc(request, `ENT_CAMPAIGN::${KAP}`)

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
      if (!mergedReq) return route.fulfill({ status: 404, body: '{}' })
      return route.fulfill({ json: mergedReq })
    }
    if (url.includes('/api/farmer/entitlements')) {
      const count = Number(
        (sum as { totalCount?: number } | null)?.totalCount ?? (sum as { activeCount?: number } | null)?.activeCount ?? 0,
      )
      if (!sum || count <= 0) return route.fulfill({ status: 404, body: '{}' })
      return route.fulfill({ json: sum })
    }
    if (url.includes('/api/farmer/entitlement-campaign')) {
      return route.fulfill({ json: campaign ?? { status: 'CLOSED', kapPeriod: KAP } })
    }
    if (url.includes('/api/farmer/profile')) {
      return route.fulfill({ json: farmer ?? { farmerId: afm, afm, category: 'YOUNG' } })
    }
    if (url.includes('/api/farmer/parcels')) return route.fulfill({ json: [] })
    if (url.includes('/api/farmer/my-applications')) return route.fulfill({ json: [] })
    if (url.includes('/api/farmer/policy')) return route.fulfill({ json: POLICY })
    return route.continue()
  })
}

test.describe.serial('ch8 Evangelia rest of film', () => {
  test.use({ viewport: { width: 1440, height: 900 } })
  test.setTimeout(180_000)

  test('00 taxisnet AFM+password (do not submit)', async ({ page }) => {
    expect(Y.afm).toBe('900000392')
    await page.goto('/register')
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(Y.afm)
    await page.locator('input[name="password"]').fill(Y.password)
    await page.waitForTimeout(400)
    await shot(page, '02-young-00-taxisnet.png', false)
  })

  test('01 approve Evangelia only', async ({ browser }) => {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8175',
    })
    const page = await ctx.newPage()
    await loginAs(page, 'opekepe')
    await page.goto('/admin/registration-requests')
    await expect(page.getByText(Y.afm)).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText('900000459')).toBeVisible()
    const row = page.locator('tr', { hasText: Y.afm })
    await row.getByRole('button', { name: 'Έγκριση' }).click()
    await expect(page.getByText(Y.afm)).toBeHidden({ timeout: 20_000 })
    await expect(page.getByText('900000459')).toBeVisible()
    await ctx.close()
  })

  test('02 enroll wallet + dashboard', async ({ page, request }) => {
    const secret = await fetchEnrollmentSecret(request, Y.afm, 40_000)
    await installWalletMock(page)
    await page.goto(`/enroll?afm=${Y.afm}`)
    await page.getByRole('button', { name: 'Συνέχεια' }).click()
    await page.getByLabel('ΑΦΜ').fill(Y.afm)
    await page.getByLabel('Κωδικός εγγραφής (μίας χρήσης)').fill(secret)
    await page.waitForTimeout(400)
    await shot(page, '02-young-06-wallet-enroll.png', true)
    await page.getByRole('button', { name: 'Έκδοση πιστοποιητικού' }).click()
    await page.waitForURL('**/dashboard', { timeout: 30_000 })
    await expect(page.getByText(Y.afm).first()).toBeVisible({ timeout: 20_000 })
    await shot(page, '02-young-07-dashboard.png', true)
  })

  test('03 OPEKEPE farmer card', async ({ browser }) => {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8175',
    })
    const op = await ctx.newPage()
    await loginAs(op, 'opekepe')
    await op.goto(`/admin/farmers/${Y.afm}`)
    await expect(op.getByText(Y.afm).first()).toBeVisible({ timeout: 20_000 })
    await shot(op, '02-young-08-opekepe-farmer-detail.png', true)
    await ctx.close()
  })

  test('04 entitlements 25% + AADE + regional', async ({ page, request, browser }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP, 1)
    const already = await entitlementRequest(request, Y.afm, KAP)
    if (!TERMINAL_ENT_STATUSES.includes(already?.status)) {
      await seedPost(
        request,
        token,
        '/api/admin/seed/entitlement-request',
        { farmerId: Y.afm, kapPeriod: KAP, declaredParcels: scaledParcels(Y) },
        /already (exists|submitted)/i,
      )
    }
    await forceCloseEntitlementCampaign(request, token, KAP)
    const deadline = Date.now() + 90_000
    while (Date.now() < deadline) {
      const b = await entitlementRequest(request, Y.afm, KAP)
      if (b?.status === 'COMPLETED' || b?.status === 'ALLOCATED') break
      await new Promise((r) => setTimeout(r, 2000))
    }
    await openEntitlementCampaign(request, token, KAP, 21)

    await fulfillFarmerFromLedger(page, request, Y.afm)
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
      { fid: `farmer_${Y.afm}`, citizenAfm: Y.afm },
    )
    await page.goto('/entitlements', { waitUntil: 'domcontentloaded' })
    await expect(page.getByText('Συμπληρωματική στήριξη νέων γεωργών')).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText(Y.afm).first()).toBeVisible()
    await shot(page, '02-young-04-entitlements-bonus.png', true)

    const aade = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8176',
    })
    const ap = await aade.newPage()
    await loginAs(ap, 'aade')
    await ap.goto('/aade/entitlements')
    await ap.waitForTimeout(1200)
    const afmHit = ap.getByText(Y.afm)
    if (await afmHit.first().isVisible().catch(() => false)) await afmHit.first().click()
    await ap.waitForTimeout(600)
    await shot(ap, '02-young-09-aade.png', true)
    await aade.close()

    const regional = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8177',
    })
    const rp = await regional.newPage()
    await loginAs(rp, 'regional')
    await rp.goto('/regional/parcels')
    await rp.waitForTimeout(800)
    const box = rp.getByPlaceholder(/ΑΦΜ|αναζήτηση/i).first()
    if (await box.isVisible().catch(() => false)) await box.fill(Y.afm)
    await rp.waitForTimeout(600)
    await shot(rp, '02-young-10-regional.png', true)
    await regional.close()
  })

  test('05 recapture dashboard + OPEKEPE card after entitlements', async ({ page, request, browser }) => {
    await fulfillFarmerFromLedger(page, request, Y.afm)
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
      { fid: `farmer_${Y.afm}`, citizenAfm: Y.afm },
    )
    await page.goto('/dashboard', { waitUntil: 'domcontentloaded' })
    await expect(page.getByText(Y.afm).first()).toBeVisible({ timeout: 20_000 })
    await page.waitForTimeout(1500)
    await shot(page, '02-young-07-dashboard.png', true)

    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8175',
    })
    const op = await ctx.newPage()
    await loginAs(op, 'opekepe')
    await op.goto(`/admin/farmers/${Y.afm}`)
    await expect(op.getByText('Ευαγγελία Αντωνίου').first()).toBeVisible({ timeout: 20_000 })
    await op.waitForTimeout(800)
    await shot(op, '02-young-08-opekepe-farmer-detail.png', true)
    await ctx.close()
  })
})

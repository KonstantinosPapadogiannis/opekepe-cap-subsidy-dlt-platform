/**
 * Fill Chapter 8 screenshot gaps:
 *  - campaigns CLOSED then reopen (never leave them closed)
 *  - Stefanos 900000380 entitlements + 25% (ledger fulfill, same AFM)
 *  - diploma PDF via OPEKEPE read-proxy for the same AFM
 * NEVER SEPA. NEVER approve 900000459.
 */
import { test, expect, type APIRequestContext, type Page } from '@playwright/test'
import { mkdirSync, statSync, writeFileSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { loginAs } from '../support/keycloak'
import {
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
  openSubsidyCampaign,
  forceCloseSubsidyCampaign,
} from '../support/selfCustody'
import {
  entitlementRequest,
  entitlementAllocation,
  entitlementSummary,
  farmerRecord,
} from '../support/ledger'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const KAP = '2023-2027'
const YEAR = 2026
const AFM = '900000380'
const COUCH = 'http://localhost:5984/subsidychannel_entitlement-chaincode'
const AUTH = { Authorization: `Basic ${Buffer.from('admin:adminpw').toString('base64')}` }
const POLICY = JSON.parse(
  readFileSync('/home/papadooo/Desktop/OPEKEPE-HLF/deploy/policies/cap-2026-v1.json', 'utf8'),
) as Record<string, unknown>

function shot(page: Page, name: string, full = true) {
  mkdirSync(OUT, { recursive: true })
  const dest = path.join(OUT, name)
  return page.screenshot({ path: dest, fullPage: full, type: 'png' }).then(() => {
    console.log('saved', dest, statSync(dest).size)
  })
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

test.describe.serial('ch8 fill screenshot gaps', () => {
  test.use({ viewport: { width: 1440, height: 900 } })
  test.setTimeout(180_000)

  test('campaigns OPEN → CLOSED → reopen OPEN', async ({ browser, request }) => {
    const token = await mintOpekepeToken(request)
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8175',
    })
    const page = await ctx.newPage()
    await loginAs(page, 'opekepe')

    await openEntitlementCampaign(request, token, KAP, 21)
    await openSubsidyCampaign(request, token, YEAR, 21)
    await page.goto('/admin/campaigns')
    await expect(page.getByRole('heading', { name: /Περίοδοι Υποβολής/ })).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText('ΑΝΟΙΧΤΗ').first()).toBeVisible({ timeout: 15_000 })
    await page.waitForTimeout(800)
    await shot(page, '01-theodora-20-opekepe-campaigns.png', true)

    try {
      await forceCloseEntitlementCampaign(request, token, KAP)
    } catch (e) {
      if (!/already|not OPEN|CLOSED/i.test(String(e))) throw e
    }
    try {
      await forceCloseSubsidyCampaign(request, token, YEAR)
    } catch (e) {
      if (!/already|not OPEN|CLOSED/i.test(String(e))) throw e
    }
    await page.reload({ waitUntil: 'domcontentloaded' })
    await expect(page.getByText('ΚΛΕΙΣΤΗ').first()).toBeVisible({ timeout: 20_000 })
    await page.waitForTimeout(800)
    await shot(page, '01-theodora-20b-opekepe-campaigns-closed.png', true)

    await openEntitlementCampaign(request, token, KAP, 21)
    await openSubsidyCampaign(request, token, YEAR, 21)
    await page.reload({ waitUntil: 'domcontentloaded' })
    await expect(page.getByText('ΑΝΟΙΧΤΗ').first()).toBeVisible({ timeout: 20_000 })
    await ctx.close()
  })

  test('Stefanos diploma PDF via staff read-proxy', async ({ page, request }) => {
    const token = await mintOpekepeToken(request)
    const listRes = await request.get('http://localhost:8090/api/admin/registration-requests?status=enrolled', {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(listRes.ok()).toBeTruthy()
    const rows = ((await listRes.json()) as Array<{ id: string; afm: string }>) ?? []
    const row = rows.find((r) => r.afm === AFM)
    expect(row, 'enrolled registration for 900000380').toBeTruthy()
    const pdfRes = await request.get(`http://localhost:8090/api/admin/registration-requests/${row!.id}/diploma`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(pdfRes.ok()).toBeTruthy()
    const buf = Buffer.from(await pdfRes.body())
    expect(buf.subarray(0, 4).toString()).toBe('%PDF')
    const pdfPath = path.join(OUT, 'diploma-900000380.pdf')
    writeFileSync(pdfPath, buf)
    const html = path.join(OUT, '_diploma-preview.html')
    writeFileSync(
      html,
      `<!DOCTYPE html><html lang="el"><head><meta charset="utf-8"><title>Πτυχίο</title>
<style>body{margin:0;background:#1b2a24;font-family:sans-serif}
.bar{background:#fff;padding:12px 20px;font-size:16px;border-bottom:1px solid #ddd}
embed{width:100%;height:90vh;border:0}</style></head>
<body><div class="bar">Πτυχίο νέου γεωργού — Στέφανος Καρανίκας · ΑΦΜ 900000380</div>
<embed src="diploma-900000380.pdf" type="application/pdf"></body></html>`,
    )
    await page.goto(`file://${html}`)
    await page.waitForTimeout(2000)
    await shot(page, '02-young-05-diploma-preview.png', false)
  })

  test('Stefanos entitlements 25% bonus', async ({ page, request }) => {
    await mockWalletAndSession(page, AFM)
    await fulfillFarmerFromLedger(page, request, AFM)
    await page.goto('/entitlements', { waitUntil: 'domcontentloaded' })
    await expect(page.getByText('Συμπληρωματική στήριξη νέων γεωργών')).toBeVisible({ timeout: 20_000 })
    await expect(page.getByText(AFM).first()).toBeVisible()
    await shot(page, '02-young-04-entitlements-bonus.png', true)
  })
})

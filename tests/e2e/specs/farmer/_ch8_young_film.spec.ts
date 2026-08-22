/**
 * One young farmer, one film: registration → OPEKEPE Προβολή+Έγκριση → enroll → bonus.
 * Citizen: YOUNG_UNDER_CAP[4] Στέφανος Καρανίκας 900000380 (not on-chain yet).
 * NEVER approve 900000459. NEVER SEPA. Re-open entitlement campaign after close.
 */
import { test, expect, type APIRequestContext, type Page } from '@playwright/test'
import { mkdirSync, statSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { loginAs } from '../support/keycloak'
import {
  mintOpekepeToken,
  openEntitlementCampaign,
  forceCloseEntitlementCampaign,
} from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels, type ScenarioCitizen } from '../support/citizens'
import { entitlementRequest, TERMINAL_ENT_STATUSES } from '../support/ledger'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const KAP_PERIOD = '2023-2027'
const Y = scenarioCitizen('YOUNG_UNDER_CAP', 4)

function shot(page: Page, name: string, full = true) {
  mkdirSync(OUT, { recursive: true })
  const dest = path.join(OUT, name)
  return page.screenshot({ path: dest, fullPage: full, type: 'png' }).then(() => {
    console.log('saved', dest, statSync(dest).size)
  })
}

async function diplomaPdf(page: Page, citizen: ScenarioCitizen): Promise<string> {
  const file = path.join(os.tmpdir(), `diploma-${citizen.afm}.pdf`)
  const p = await page.context().newPage()
  await p.setContent(`<!DOCTYPE html><html lang="el"><head><meta charset="utf-8">
<style>
@page { size: A4; margin: 24mm; }
body { font-family: DejaVu Sans, sans-serif; text-align: center; }
h1 { font-size: 18px; letter-spacing: .08em; }
.n { font-size: 22px; margin: 24px 0; }
</style></head><body>
<h1>ΓΕΩΠΟΝΙΚΟ ΠΑΝΕΠΙΣΤΗΜΙΟ ΑΘΗΝΩΝ</h1>
<p>ΠΤΥΧΙΟ</p>
<p>Βεβαιώνεται ότι ο</p>
<p class="n">${citizen.name}</p>
<p>ΑΦΜ ${citizen.afm}</p>
<p>ολοκλήρωσε τις σπουδές γεωπονίας.</p>
</body></html>`)
  await p.pdf({ path: file, format: 'A4' })
  await p.close()
  return file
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

test.describe.serial('ch8 young farmer one-person film', () => {
  test.use({ viewport: { width: 1440, height: 900 } })
  test.setTimeout(180_000)

  test('01 form + pending', async ({ page }) => {
    expect(Y.afm).toBe('900000380')
    await page.goto('/register')
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(Y.afm)
    await shot(page, '02-young-00-taxisnet.png', false)
    await page.locator('input[name="password"]').fill(Y.password)
    await page.locator('button[type="submit"], input[type="submit"]').first().click()
    await page.waitForURL('**/register/application', { timeout: 20_000 })
    await page.getByLabel('Κατηγορία γεωργού').selectOption('YOUNG')
    await page.getByLabel('Έτος γέννησης').fill(Y.birthYear)
    await page.locator('input[type=file]').setInputFiles(await diplomaPdf(page, Y))
    await page.getByLabel('Τηλέφωνο επικοινωνίας').fill('6971234567')
    await page.getByRole('checkbox').check()
    await page.waitForTimeout(400)
    await shot(page, '02-young-01-diploma-form.png', true)
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await page.waitForURL(/\/register\/pending/, { timeout: 30_000 })
    await expect(page.getByRole('heading', { name: /εξετάζεται/ })).toBeVisible()
    await shot(page, '02-young-02-pending.png', true)
  })

  test('02 OPEKEPE Προβολή + Έγκριση (όχι 900000459)', async ({ browser }) => {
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
    await shot(page, '02-young-03-opekepe-queue.png', true)
    await row.getByRole('button', { name: 'Προβολή' }).click()
    await expect(page.getByRole('heading', { name: /Πτυχίο νέου γεωργού/ })).toBeVisible({ timeout: 10_000 })
    await page.waitForTimeout(1200)
    await shot(page, '02-young-05-diploma-preview.png', false)
    await page.keyboard.press('Escape')
    await row.getByRole('button', { name: 'Έγκριση' }).click()
    await expect(page.getByText(Y.afm)).toBeHidden({ timeout: 20_000 })
    await ctx.close()
  })

  test('03 OPEKEPE καρτέλα ίδιου γεωργού', async ({ browser }) => {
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

  test('04 δικαιώματα + προσαύξηση 25% + πύλες ελέγχου', async ({ page, request, browser }) => {
    const token = await mintOpekepeToken(request)
    await openEntitlementCampaign(request, token, KAP_PERIOD, 1)
    const already = await entitlementRequest(request, Y.afm, KAP_PERIOD)
    if (!TERMINAL_ENT_STATUSES.includes(already?.status)) {
      await seedPost(
        request,
        token,
        '/api/admin/seed/entitlement-request',
        { farmerId: Y.afm, kapPeriod: KAP_PERIOD, declaredParcels: scaledParcels(Y) },
        /already (exists|submitted)/i,
      )
    }
    await forceCloseEntitlementCampaign(request, token, KAP_PERIOD)
    const deadline = Date.now() + 90_000
    while (Date.now() < deadline) {
      const b = await entitlementRequest(request, Y.afm, KAP_PERIOD)
      if (b?.status === 'COMPLETED' || b?.status === 'ALLOCATED') break
      await new Promise((r) => setTimeout(r, 2000))
    }
    await openEntitlementCampaign(request, token, KAP_PERIOD, 21)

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
    await page.waitForTimeout(2500)
    await shot(page, '02-young-04-entitlements-bonus.png', true)
    await expect(page.getByText(/Συμπληρωματική στήριξη νέων γεωργών|προσαύξηση|δικαιώμα/i).first()).toBeVisible({
      timeout: 5_000,
    })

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
})

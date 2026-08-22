/**
 * 1) Execute Theodora's SEPA (user asked) + farmer paid proof + observer export.
 * 2) New young farmer Ευαγγελία 900000392: Προβολή πτυχίου στο ΟΠΕΚΕΠΕ (Στέφανος already enrolled).
 * NEVER approve 900000459.
 */
import { test, expect, type APIRequestContext, type Page } from '@playwright/test'
import { mkdirSync, statSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { loginAs } from '../support/keycloak'
import { scenarioCitizen, type ScenarioCitizen } from '../support/citizens'
import { subsidyApplication } from '../support/ledger'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const AFM = '900001155'
const APP = 'aa66c0c3eadc4ed47c5197f2727a3722ca2d076f81bc7e729dad36b881b15650'
const Y = scenarioCitizen('YOUNG_UNDER_CAP', 5)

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
@page { size: A4; margin: 22mm; }
body { font-family: DejaVu Sans, Liberation Sans, sans-serif; text-align: center; color: #111; }
.bar { background: #1f4a38; color: #fff; padding: 28px 16px; margin: -22mm -22mm 24px; }
h1 { font-size: 18px; margin: 0; }
.n { font-size: 26px; margin: 28px 0 12px; }
</style></head><body>
<div class="bar"><h1>ΓΕΩΠΟΝΙΚΟ ΠΑΝΕΠΙΣΤΗΜΙΟ ΑΘΗΝΩΝ</h1>
<p style="margin:8px 0 0;font-size:13px">Τμήμα Επιστήμης Φυτικής Παραγωγής</p></div>
<p style="letter-spacing:.25em;font-size:22px;font-weight:700">ΠΤΥΧΙΟ</p>
<p>Βεβαιώνεται ότι η</p>
<p class="n">${citizen.name}</p>
<p>ΑΦΜ ${citizen.afm}</p>
<p>ολοκλήρωσε τις σπουδές γεωπονίας και ανακηρύσσεται πτυχιούχος.</p>
</body></html>`)
  await p.pdf({ path: file, format: 'A4', printBackground: true })
  await p.close()
  return file
}

async function mockFarmerSession(page: Page, afm: string) {
  await page.addInitScript((citizenAfm) => {
    localStorage.setItem(
      'opekepe-farmer-session',
      JSON.stringify({ token: 'e2e-photo-session', afm: citizenAfm, expiresAt: Date.now() + 86400000 * 7 }),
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
          farmerId: `farmer_${citizenAfm}`,
          mspId: 'FarmersMSP',
        })
      } else if (d.type === 'OPEKEPE_IS_UNLOCKED') reply({ success: true, unlocked: true })
      else if (d.type === 'OPEKEPE_GET_CERT') {
        reply({
          success: true,
          cert: '-----BEGIN CERTIFICATE-----\nMOCK\n-----END CERTIFICATE-----',
          farmerId: `farmer_${citizenAfm}`,
          mspId: 'FarmersMSP',
        })
      } else if (d.type === 'OPEKEPE_SIGN_SESSION') reply({ success: true, signature: 'aa', nonce: 'bb' })
    })
  }, afm)
}

async function waitPaid(request: APIRequestContext) {
  const deadline = Date.now() + 60_000
  while (Date.now() < deadline) {
    const app = await subsidyApplication(request, AFM, 2026)
    const st = app?.status as string | undefined
    if (st === 'PAYMENT_COMPLETED' || st === 'PAYMENT_COMPLETE') return app
    await new Promise((r) => setTimeout(r, 1500))
  }
  return null
}

test.describe.serial('ch8 payment + new young diploma preview', () => {
  test.use({ viewport: { width: 1440, height: 900 } })
  test.setTimeout(180_000)

  test('execute Theodora SEPA', async ({ browser }) => {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8179',
    })
    const page = await ctx.newPage()
    await loginAs(page, 'bank')
    await page.goto('/bank/orders')
    const row = page.locator('tr', { hasText: /Τσιώνη|900001155/ })
    await expect(row.getByRole('button', { name: 'Εκτέλεση' })).toBeVisible({ timeout: 20_000 })
    await row.getByRole('button', { name: 'Εκτέλεση' }).click()
    await expect(page.getByRole('heading', { name: /Έγκριση εκτέλεσης/ })).toBeVisible({ timeout: 10_000 })
    await shot(page, '01-theodora-25-bank-execute-confirm.png', false)
    await page.getByRole('button', { name: 'Εκτέλεση πληρωμής' }).click()
    await expect(page.getByText(/εκτελέστηκε επιτυχώς/)).toBeVisible({ timeout: 30_000 })
    await page.waitForTimeout(600)
    await shot(page, '01-theodora-26-bank-executed.png', true)
    await page.goto('/bank/history')
    await page.waitForTimeout(1200)
    await shot(page, '01-theodora-27-bank-history.png', true)
    await ctx.close()
  })

  test('farmer portal shows paid', async ({ page, request }) => {
    const paid = await waitPaid(request)
    expect(paid, 'Theodora application should be PAYMENT_COMPLETED').toBeTruthy()
    await mockFarmerSession(page, AFM)
    await page.route('**/api/farmer/**', async (route) => {
      const url = route.request().url()
      const method = route.request().method()
      if (method === 'POST' && url.includes('/session/challenge')) {
        return route.fulfill({ json: { nonce: 'aabbcc', expiresAt: new Date(Date.now() + 60_000).toISOString() } })
      }
      if (method === 'POST' && /\/api\/farmer\/session\/?(\?|$)/.test(url)) {
        return route.fulfill({
          json: { token: 'e2e-photo-session', afm: AFM, expiresAt: new Date(Date.now() + 86400_000).toISOString() },
        })
      }
      if (url.includes('/api/farmer/application?') || url.includes('/api/farmer/application&')) {
        return route.fulfill({ json: paid })
      }
      if (url.includes('/api/farmer/my-applications')) {
        return route.fulfill({ json: [paid] })
      }
      if (url.includes('/api/farmer/profile')) {
        return route.fulfill({
          json: { farmerId: AFM, afm: AFM, fullName: 'Θεοδώρα Τσιώνη', category: 'PROFESSIONAL' },
        })
      }
      if (url.includes('/api/farmer/application-history')) {
        return route.fulfill({ json: [] })
      }
      return route.continue()
    })
    await page.goto(`/applications/${APP}`, { waitUntil: 'domcontentloaded' })
    await expect(page.getByText(/καταβληθεί|Πληρώθηκε|PAYMENT/i).first()).toBeVisible({ timeout: 20_000 })
    await shot(page, '01-theodora-28-farmer-paid.png', true)
  })

  test('observer export after payment', async ({ browser }) => {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8180',
    })
    const page = await ctx.newPage()
    await loginAs(page, 'observer')
    await page.goto('/observer')
    await page.waitForTimeout(1200)
    await shot(page, '01-theodora-29-observer-dashboard.png', true)
    await page.goto('/observer/transactions')
    await page.waitForTimeout(1200)
    await shot(page, '01-theodora-30-observer-transactions.png', true)
    await page.goto('/observer/export')
    await expect(page.getByRole('heading', { name: /Εξαγωγή/ })).toBeVisible({ timeout: 15_000 })
    await page.waitForTimeout(800)
    await shot(page, '01-theodora-31-observer-export.png', true)
    await ctx.close()
  })

  test('new young farmer: form + OPEKEPE Προβολή real PDF', async ({ page, browser }) => {
    expect(Y.afm).toBe('900000392')
    await page.goto('/register')
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(Y.afm)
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
    await shot(page, '02-young-02-pending.png', true)

    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8175',
    })
    const op = await ctx.newPage()
    await loginAs(op, 'opekepe')
    await op.goto('/admin/registration-requests')
    await expect(op.getByText(Y.afm)).toBeVisible({ timeout: 20_000 })
    const row = op.locator('tr', { hasText: Y.afm })
    await shot(op, '02-young-03-opekepe-queue.png', true)
    await row.getByRole('button', { name: 'Προβολή' }).click()
    await expect(op.getByRole('heading', { name: /Πτυχίο νέου γεωργού/ })).toBeVisible({ timeout: 10_000 })
    await op.waitForTimeout(1500)
    await shot(op, '02-young-05-diploma-preview.png', false)
    const openTab = op.getByRole('link', { name: /Άνοιγμα σε νέα καρτέλα/ })
    if (await openTab.isVisible().catch(() => false)) {
      const [pdfPage] = await Promise.all([ctx.waitForEvent('page'), openTab.click()])
      await pdfPage.waitForLoadState('domcontentloaded')
      await pdfPage.waitForTimeout(2000)
      await pdfPage.screenshot({
        path: path.join(OUT, '02-young-05b-diploma-tab.png'),
        type: 'png',
      })
      console.log('saved diploma tab', path.join(OUT, '02-young-05b-diploma-tab.png'))
    }
    await ctx.close()
  })
})

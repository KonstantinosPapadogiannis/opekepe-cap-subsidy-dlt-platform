import { test } from '@playwright/test'
import { mkdirSync, statSync, writeFileSync, mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { installWalletMock } from '../support/selfCustody'
import { scenarioCitizen, entitlementParcels } from '../support/citizens'
import { loginAs } from '../support/keycloak'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'
const FARMER = scenarioCitizen('ESCALATION_CLEAR', 1)
const YOUNG = scenarioCitizen('YOUNG_UNDER_CAP', 11)
const PARCELS = entitlementParcels(FARMER.afm)

function shot(page: { screenshot: (o: object) => Promise<Buffer> }, name: string, full = true) {
  mkdirSync(OUT, { recursive: true })
  const dest = path.join(OUT, name)
  return page.screenshot({ path: dest, fullPage: full, type: 'png' }).then(() => {
    console.log('saved', dest, statSync(dest).size)
  })
}

function diplomaPdf(afm: string): string {
  const file = path.join(mkdtempSync(path.join(tmpdir(), 'opekepe-ch8-')), `diploma-${afm}.pdf`)
  writeFileSync(file, '%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n')
  return file
}

async function fetchRecoverySecret(
  request: { get: (u: string) => Promise<{ ok: () => boolean; json: () => Promise<unknown> }> },
  afm: string,
): Promise<string> {
  const deadline = Date.now() + 25_000
  while (Date.now() < deadline) {
    const listRes = await request.get('http://localhost:8025/api/v1/messages?limit=40')
    if (listRes.ok()) {
      const list = (await listRes.json()) as { messages: Array<{ ID: string; Subject: string; Snippet: string }> }
      for (const hit of list.messages.filter((m) => m.Subject.includes('ανάκτησης'))) {
        const msgRes = await request.get(`http://localhost:8025/api/v1/message/${hit.ID}`)
        const msg = (await msgRes.json()) as { Text: string }
        if (!msg.Text.includes(afm)) continue
        const m = /Κωδικός \(μία χρήση\):\s*(\S+)/.exec(msg.Text)
        if (m) return m[1]
      }
    }
    await new Promise((r) => setTimeout(r, 800))
  }
  throw new Error(`recovery secret for ${afm} not in Mailpit`)
}

test.describe.serial('chapter 8 missing screenshots', () => {
  test.use({ viewport: { width: 1440, height: 900 } })
  test.setTimeout(180_000)

  test('01 landing + taxisnet + Theodora registration form (no submit)', async ({ page }) => {
    await page.goto('http://localhost:8181/', { waitUntil: 'domcontentloaded' })
    await page.getByRole('button', { name: 'Εγγραφή νέου χρήστη' }).first().waitFor({ timeout: 20_000 })
    await page.waitForTimeout(1200)
    await shot(page, '35-farmer-landing.png', false)

    await page.route('**/api/farmer/registration-eligibility**', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          allowed: true,
          code: 'MAY_REGISTER',
          title: 'Επιτρέπεται η εγγραφή',
          message: '',
        }),
      })
    })

    await page.goto('http://localhost:8181/register', { waitUntil: 'domcontentloaded' })
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(FARMER.afm)
    await page.waitForTimeout(400)
    await shot(page, '36-taxisnet-login.png', false)

    await page.locator('input[name="password"]').fill(FARMER.password)
    await page.locator('button[type="submit"], input[type="submit"]').first().click()
    await page.waitForURL('**/register/application', { timeout: 20_000 })
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).waitFor({ timeout: 15_000 })
    await page.getByLabel('Έτος γέννησης').fill(FARMER.birthYear)
    await page.getByLabel('Τηλέφωνο επικοινωνίας').fill('6971234567')
    await page.getByRole('checkbox').check()
    await page.waitForTimeout(400)
    await shot(page, '37-farmer-registration-form.png', true)
  })

  test('02 young-farmer diploma form + submit (not Theodora)', async ({ page }) => {
    await page.goto('http://localhost:8181/register', { waitUntil: 'domcontentloaded' })
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(YOUNG.afm)
    await page.locator('input[name="password"]').fill(YOUNG.password)
    await page.locator('button[type="submit"], input[type="submit"]').first().click()
    await page.waitForURL('**/register/application', { timeout: 20_000 })
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).waitFor({ timeout: 15_000 })
    await page.getByLabel('Κατηγορία γεωργού').selectOption('YOUNG')
    await page.getByLabel('Έτος γέννησης').fill(YOUNG.birthYear)
    await page.locator('input[type=file]').setInputFiles(diplomaPdf(YOUNG.afm))
    await page.getByRole('checkbox').check()
    await page.waitForTimeout(400)
    await shot(page, '38-young-farmer-diploma-form.png', true)

    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await page.waitForURL(/\/register\/pending/, { timeout: 25_000 })
    await page.waitForTimeout(500)
    await shot(page, '39-young-farmer-pending.png', true)
  })

  test('03 OPEKEPE diploma queue (young farmer, do not approve)', async ({ browser }) => {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8175',
    })
    const page = await ctx.newPage()
    await loginAs(page, 'opekepe')
    await page.goto('http://localhost:8175/admin/registration-requests', { waitUntil: 'domcontentloaded' })
    await page.getByText('Εκκρεμείς αιτήσεις').waitFor({ timeout: 20_000 })
    await page.getByText(/Mailpit/).locator('xpath=ancestor::div[contains(@class,"rounded")][1]').evaluate((el) => {
      ;(el as HTMLElement).style.display = 'none'
    }).catch(() => undefined)
    await page.waitForTimeout(400)
    await shot(page, '40-opekepe-registration-diploma-queue.png', true)
    await ctx.close()
  })

  test('04 ministry pending queue (will be empty — already decided)', async ({ browser }) => {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      baseURL: 'http://localhost:8178',
    })
    const page = await ctx.newPage()
    await loginAs(page, 'ministry')
    await page.goto('http://localhost:8178/ministry/approvals', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await shot(page, '42-ministry-approvals-now-empty.png', true)
    await ctx.close()
  })

  test('05 Theodora entitlement request form (hide issued entitlements, do not submit)', async ({
    page,
    request,
  }) => {
    await installWalletMock(page)
    await page.route((url) => {
      try {
        const u = new URL(url)
        return u.pathname === '/api/farmer/entitlements'
      } catch {
        return false
      }
    }, async (route) => {
      if (route.request().method() === 'GET') {
        await route.fulfill({
          status: 404,
          contentType: 'application/json',
          body: JSON.stringify({ error: 'no entitlements found' }),
        })
        return
      }
      await route.continue()
    })

    await page.goto('http://localhost:8181/recover', { waitUntil: 'domcontentloaded' })
    await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
    await page.locator('input[name="afm"]').fill(FARMER.afm)
    await page.locator('input[name="password"]').fill(FARMER.password)
    await page.locator('button[type="submit"], input[type="submit"]').first().click()
    await page.waitForURL('**/recover/confirm', { timeout: 20_000 })
    await page.getByRole('button', { name: 'Υποβολή αιτήματος ανάκτησης' }).click()
    await page.waitForURL('**/recover/approved', { timeout: 20_000 })
    await page.getByRole('button', { name: /Συνέχεια στην έκδοση πιστοποιητικού/ }).click()
    await page.waitForURL(/\/enroll/, { timeout: 10_000 })
    const secret = await fetchRecoverySecret(request, FARMER.afm)
    await page.getByRole('button', { name: 'Συνέχεια' }).click()
    await page.getByLabel('ΑΦΜ').fill(FARMER.afm)
    await page.getByLabel('Κωδικός εγγραφής (μίας χρήσης)').fill(secret)
    await page.getByRole('button', { name: 'Έκδοση πιστοποιητικού' }).click()
    await page.waitForURL('**/dashboard', { timeout: 20_000 })

    const startBtn = page.getByRole('button', { name: 'Ξεκινήστε την αίτηση' })
    if (await startBtn.isVisible({ timeout: 8_000 }).catch(() => false)) {
      await startBtn.click()
    } else {
      await page.getByRole('link', { name: 'Δικαιώματά μου' }).click()
      await page.waitForURL('**/entitlements', { timeout: 15_000 })
      await page
        .getByRole('button', { name: /Ξεκινήστε την αίτηση|Αίτηση χορήγησης|Επεξεργασία/ })
        .first()
        .click()
    }
    await page.waitForURL('**/entitlements/request', { timeout: 15_000 })

    const lpis = page.locator('#p-0-id')
    if (!(await lpis.inputValue().catch(() => ''))) {
      for (let i = 0; i < PARCELS.length; i++) {
        if (i > 0) await page.getByRole('button', { name: 'Προσθήκη' }).click()
        await page.locator(`#p-${i}-id`).fill(PARCELS[i].parcelId)
        await page.locator(`#p-${i}-ha`).fill(PARCELS[i].hectares)
        await page.locator(`#p-${i}-use`).selectOption(PARCELS[i].landUseCode)
      }
    }
    await page.waitForTimeout(500)
    await page.locator('[role="status"]').filter({ hasText: 'δεν αποκρίνεται' }).evaluate((el) => {
      ;(el as HTMLElement).style.display = 'none'
    }).catch(() => undefined)
    await shot(page, '43-entitlement-request-form.png', true)

    const review = page.getByRole('button', { name: 'Συνέχεια στον έλεγχο' })
    if (await review.isVisible().catch(() => false)) {
      await review.click()
      await page.getByRole('heading', { name: /Ελέγξτε τα στοιχεία/ }).waitFor({ timeout: 10_000 })
      await page.waitForTimeout(400)
      await page.locator('[role="status"]').filter({ hasText: 'δεν αποκρίνεται' }).evaluate((el) => {
        ;(el as HTMLElement).style.display = 'none'
      }).catch(() => undefined)
      await shot(page, '44-entitlement-request-review.png', true)
    }
  })
})

import { test, expect, type Page, type APIRequestContext } from '@playwright/test'
import { execSync } from 'node:child_process'
import { readdirSync, writeFileSync, mkdtempSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { scenarioCitizen } from '../support/citizens'

// ═══════════════════════════════════════════════════════════════════════════════
// E2E for the YOUNG-FARMER GATE end to end (:8181 + :8175 backend, live).
//
// Background: the gate existed on paper but never actually ran. The auto-approval
// path wrote the TAX AUTHORITY's derived category on-chain instead of the one the
// farmer declared, so anyone ≤40 who left the dropdown on «Επαγγελματίας» was
// silently promoted to YOUNG and collected the 25% supplement without a single
// human ever seeing a diploma. Separately, a rejected application was a dead end:
// the reason was stored but never sent, and the waiting screen polled forever.
//
// Each scenario drives the real UI and the real Taxisnet PKCE OAuth against the mock
// IdP, exactly like onboarding.spec.ts. Citizens are resolved seed-robustly by
// use-case from deploy/.showcase-scenarios — never hard-coded ΑΦΜ. YOUNG_UNDER_CAP
// citizens are tax-compliant AND ≤40, which is precisely the population the old bug
// mis-promoted. High indices keep them clear of the other specs' citizens.
// ═══════════════════════════════════════════════════════════════════════════════

const APPROVED = scenarioCitizen('YOUNG_UNDER_CAP', 8) // gate holds → officer approves
const REJECTED = scenarioCitizen('YOUNG_UNDER_CAP', 9) // gate holds → officer rejects
const STAYS_PRO = scenarioCitizen('YOUNG_UNDER_CAP', 10) // ≤40 but declares PROFESSIONAL
const NO_DIPLOMA = scenarioCitizen('YOUNG_UNDER_CAP', 11) // never completes a submission

const API = 'http://localhost:8090'
const MAILPIT = 'http://localhost:8025'
const REJECT_REASON = 'Ο τίτλος σπουδών ανήκει σε άλλο πρόσωπο.'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const DIPLOMA_DIR = process.env.OPEKEPE_DIPLOMA_DIR ?? path.resolve(__dirname, '../../fixtures/diplomas')

// diplomaFor resolves the citizen's own diploma from the (gitignored) fixtures folder.
// If the fixtures aren't present on this clone, a minimal valid PDF is generated
// instead: the backend accepts any file whose magic bytes are "%PDF-", so the gate is
// still exercised end to end without depending on binaries that aren't in the repo.
function diplomaFor(afm: string): string {
  try {
    const own = readdirSync(DIPLOMA_DIR).find((f) => f.includes(afm) && f.toLowerCase().endsWith('.pdf'))
    if (own) return path.join(DIPLOMA_DIR, own)
  } catch {
    /* fixtures folder absent — fall through to the generated PDF */
  }
  const file = path.join(mkdtempSync(path.join(tmpdir(), 'opekepe-diploma-')), `diploma-${afm}.pdf`)
  writeFileSync(file, '%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n')
  return file
}

function resetRegistration(afm: string): boolean {
  try {
    execSync(`docker exec opekepe-db-1 psql -U opekepe -d opekepe -c "DELETE FROM registration_requests WHERE afm='${afm}'"`,
      { stdio: 'ignore', timeout: 15_000 })
    return true
  } catch {
    return false
  }
}

// taxisnetLogin drives the REAL PKCE OAuth login and returns the access token captured
// off the wire (the store never persists it), so a spec can also call the API directly
// as that citizen. Same helper shape as onboarding.spec.ts.
async function taxisnetLogin(page: Page, afm: string, password: string): Promise<string> {
  const tokenResp = page.waitForResponse(
    (r) => r.url().includes('/oauth/token') && r.request().method() === 'POST',
    { timeout: 20_000 },
  )
  await page.goto('/register')
  await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
  await page.locator('input[name="afm"]').fill(afm)
  await page.locator('input[name="password"]').fill(password)
  await page.locator('button[type="submit"], input[type="submit"]').first().click()
  await page.waitForURL('**/register/application', { timeout: 20_000 })
  try {
    const resp = await tokenResp
    return ((await resp.json()) as { access_token?: string }).access_token ?? ''
  } catch {
    return ''
  }
}

async function mintOpekepeToken(request: APIRequestContext): Promise<string> {
  const res = await request.post('http://localhost:8080/realms/opekepe/protocol/openid-connect/token', {
    form: { grant_type: 'password', client_id: 'opekepe-portal', username: 'm.papadaki', password: 'opekepe2026' },
  })
  return (await res.json()).access_token as string
}

// pendingRequestId finds the citizen's row in the staff queue — the same list the
// OPEKEPE officer sees in the portal.
async function pendingRequestId(request: APIRequestContext, token: string, afm: string): Promise<string> {
  const res = await request.get(`${API}/api/admin/registration-requests`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  expect(res.ok()).toBeTruthy()
  const list = (await res.json()) as Array<{ id: string; afm: string; status: string }>
  const row = list.find((r) => r.afm === afm)
  expect(row, `${afm} should be waiting in the staff queue`).toBeTruthy()
  return row!.id
}

// Serial: scenario 3 approves the application scenario 1 submitted, and each scenario
// mutates persistent state (registration row + CA identity + on-chain farmer).
test.describe.serial('farmer-portal — young-farmer gate (:8181, live)', () => {
  test.setTimeout(120_000)

  test('1. the gate HOLDS: YOUNG + diploma is never auto-approved', async ({ page }) => {
    resetRegistration(APPROVED.afm)
    await taxisnetLogin(page, APPROVED.afm, APPROVED.password)

    await page.getByLabel('Κατηγορία γεωργού').selectOption('YOUNG')
    await expect(page.getByText('Πτυχίο / Τίτλος σπουδών')).toBeVisible()
    await page.getByLabel('Έτος γέννησης').fill(APPROVED.birthYear)
    await page.locator('input[type=file]').setInputFiles(diplomaFor(APPROVED.afm))
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()

    // Tax-compliant, so the OLD behaviour was to auto-approve. Every YOUNG applicant
    // must now wait for a human to look at the diploma instead.
    await expect(page).toHaveURL(/\/register\/pending/, { timeout: 30_000 })
    await expect(page.getByRole('heading', { name: 'Η αίτησή σας εξετάζεται' })).toBeVisible()
    await page.screenshot({ path: 'test-results/young-gate-1-pending.png', fullPage: true })
  })

  test('2. YOUNG without a diploma is refused by the form AND by the API', async ({ page, request }) => {
    resetRegistration(NO_DIPLOMA.afm)
    const token = await taxisnetLogin(page, NO_DIPLOMA.afm, NO_DIPLOMA.password)

    await page.getByLabel('Κατηγορία γεωργού').selectOption('YOUNG')
    await page.getByLabel('Έτος γέννησης').fill(NO_DIPLOMA.birthYear)
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page.getByText(/απαιτείται η μεταφόρτωση του πτυχίου/)).toBeVisible({ timeout: 5_000 })
    await expect(page).toHaveURL(/\/register\/application/)

    // The form guard is a courtesy, not the control: bypassing the UI entirely and
    // posting YOUNG with no CID must still be refused by the backend.
    expect(token, 'a Taxisnet token should be captured from the /oauth/token exchange').toBeTruthy()
    const res = await request.post(`${API}/api/farmer/registration-request`, {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        afm: NO_DIPLOMA.afm, fullName: NO_DIPLOMA.name, email: 'x@example.gr',
        phone: '6970000000', category: 'YOUNG', birthYear: Number(NO_DIPLOMA.birthYear),
      },
    })
    expect(res.status()).toBe(400)
  })

  test('3. officer approves → on-chain category YOUNG WITH the diploma link', async ({ request }) => {
    // Continues scenario 1's application (serial ordering below), so the citizen is
    // already waiting in the queue with a pinned diploma.
    const token = await mintOpekepeToken(request)
    const id = await pendingRequestId(request, token, APPROVED.afm)
    const approve = await request.post(`${API}/api/admin/registration-requests/${id}/approve`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(approve.ok()).toBeTruthy()

    const profile = await request.get(`${API}/api/farmer/profile?afm=${APPROVED.afm}`)
    expect(profile.ok()).toBeTruthy()
    const farmer = await profile.json()
    // Both halves of CIS-YF are now on the ledger: the category the farmer asked for,
    // and the immutable link to the degree an officer reviewed before approving.
    expect(farmer.category).toBe('YOUNG')
    expect(farmer.degreeIpfs, 'the approved young farmer must carry a diploma CID').toBeTruthy()
  })

  test('4. officer rejects → the waiting screen moves on its own and shows the reason', async ({ page, request }) => {
    resetRegistration(REJECTED.afm)
    await taxisnetLogin(page, REJECTED.afm, REJECTED.password)
    await page.getByLabel('Κατηγορία γεωργού').selectOption('YOUNG')
    await page.getByLabel('Έτος γέννησης').fill(REJECTED.birthYear)
    await page.locator('input[type=file]').setInputFiles(diplomaFor(REJECTED.afm))
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page).toHaveURL(/\/register\/pending/, { timeout: 30_000 })

    // The officer rejects while the farmer is still sitting on the waiting screen.
    const token = await mintOpekepeToken(request)
    const id = await pendingRequestId(request, token, REJECTED.afm)
    const reject = await request.post(`${API}/api/admin/registration-requests/${id}/reject`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { reason: REJECT_REASON },
    })
    expect(reject.ok()).toBeTruthy()

    // The 3s poll must carry the farmer to the rejection screen by itself — no reload,
    // no manual navigation. Before this, they stayed on "under review" forever.
    await expect(page).toHaveURL(/\/register\/rejected/, { timeout: 20_000 })
    await expect(page.getByRole('heading', { name: 'Η αίτησή σας δεν εγκρίθηκε' })).toBeVisible()
    await expect(page.getByText(REJECT_REASON)).toBeVisible()
    await page.screenshot({ path: 'test-results/young-gate-4-rejected.png', fullPage: true })

    // …and the same reason must have reached them by email.
    await expect(async () => {
      const res = await request.get(`${MAILPIT}/api/v1/search?query=${encodeURIComponent(REJECTED.afm)}`)
      expect(res.ok()).toBeTruthy()
      const msgs = (await res.json()).messages as Array<{ ID: string; Subject: string }>
      const mail = msgs.find((m) => m.Subject.includes('Απόρριψη αίτησης εγγραφής'))
      expect(mail, 'a rejection email should be waiting in Mailpit').toBeTruthy()
      const body = await (await request.get(`${MAILPIT}/api/v1/message/${mail!.ID}`)).json()
      expect(body.Text).toContain(REJECT_REASON)
    }).toPass({ timeout: 20_000 })
  })

  test('5. NO silent promotion: ≤40 declaring PROFESSIONAL stays PROFESSIONAL', async ({ page, request }) => {
    resetRegistration(STAYS_PRO.afm)
    await taxisnetLogin(page, STAYS_PRO.afm, STAYS_PRO.password)

    // Category left at its «Επαγγελματίας» default. Filling in a birth year that makes
    // them ≤40 surfaces the informational notice — they must not lose the supplement
    // merely because they never noticed the dropdown.
    await page.getByLabel('Έτος γέννησης').fill(STAYS_PRO.birthYear)
    await expect(page.getByText('Ενδέχεται να δικαιούστε την κατηγορία «Νέος Γεωργός»')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Αλλαγή σε Νέο Γεωργό' })).toBeVisible()
    await page.screenshot({ path: 'test-results/young-gate-5-hint.png', fullPage: true })

    // Submitting without answering the notice is blocked once, so the choice is deliberate.
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page.getByText(/Απαντήστε πρώτα στην ενημέρωση/)).toBeVisible({ timeout: 5_000 })

    // They knowingly stay a professional.
    await page.getByRole('button', { name: 'Συνέχεια ως Επαγγελματίας' }).click()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page).toHaveURL(/\/register\/approved/, { timeout: 30_000 })

    // THE REGRESSION: the tax authority derives YOUNG from this citizen's age, and the
    // old auto-approval wrote that derived category on-chain. The ledger must record
    // what the farmer declared — and with no diploma, YOUNG would be refused anyway.
    const profile = await request.get(`${API}/api/farmer/profile?afm=${STAYS_PRO.afm}`)
    expect(profile.ok()).toBeTruthy()
    const farmer = await profile.json()
    expect(farmer.category, 'the tax authority must not silently promote a self-declared professional').toBe('PROFESSIONAL')
    expect(farmer.degreeIpfs ?? '').toBe('')

    // And the stored request confirms this went through the AUTOMATIC branch — the very
    // path that used to overwrite the declared category with the tax authority's.
    const token = await mintOpekepeToken(request)
    const res = await request.get(`${API}/api/admin/registration-requests?status=approved`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    const rows = ((await res.json()) ?? []) as Array<{ afm: string; category: string; approvedBy: string }>
    const row = rows.find((r) => r.afm === STAYS_PRO.afm)
    expect(row, 'the approved request should be retrievable by status').toBeTruthy()
    expect(row!.approvedBy).toBe('auto')
    expect(row!.category).toBe('PROFESSIONAL')
  })
})

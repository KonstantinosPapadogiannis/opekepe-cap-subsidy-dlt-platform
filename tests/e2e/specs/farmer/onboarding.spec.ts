import { test, expect, type Page } from '@playwright/test'
import { execSync } from 'node:child_process'
import { scenarioCitizen } from '../support/citizens'

// E2E for the farmer ONBOARDING flow (:8181, live real-backend mode) — the second
// half of BUGS.md item #5: /register → real Taxisnet OAuth login → registration →
// hybrid approval (auto for tax-compliant, staff for non-compliant) → /enroll.
//
// The Taxisnet mock IdP (:8182) is driven for REAL (PKCE authorize → login form →
// callback → token exchange), exactly the flow in src/api/oauth.ts. Citizens are
// resolved by USE-CASE from deploy/.showcase-scenarios (seed-robust — see
// support/citizens.ts), never hard-coded ΑΦΜ that drift on every reseed:
//
//   • NORMAL_SMALL[1]     — tax-compliant PROFESSIONAL → auto-approved on submit.
//   • TAX_NONCOMPLIANT[1] — tax NON-compliant → pending, needs OPEKEPE staff approval.
//
// index 1 (not 0) picks a "fresh" citizen the earlier scenarios didn't already enrol.
// The two submitting tests mutate persistent state (registration DB row + CA
// identity + on-chain farmer), so they reset the citizen's DB row first for
// idempotency (best-effort docker exec — skipped if unavailable).

const COMPLIANT = scenarioCitizen('NORMAL_SMALL', 1)
const NONCOMPLIANT = scenarioCitizen('TAX_NONCOMPLIANT', 1)

// resetRegistration removes the citizen's registration row so the submitting tests
// are repeatable (the on-chain RegisterFarmer + CA re-register are already tolerated
// by approveAndNotify). Best-effort: if docker isn't reachable the test still runs
// and simply tolerates an "already registered" outcome.
function resetRegistration(afm: string): boolean {
  try {
    execSync(`docker exec opekepe-db-1 psql -U opekepe -d opekepe -c "DELETE FROM registration_requests WHERE afm='${afm}'"`,
      { stdio: 'ignore', timeout: 15_000 })
    return true
  } catch {
    return false
  }
}

// taxisnetLogin drives the REAL PKCE OAuth login against the Taxisnet mock and lands
// on /register/application with the citizen's identity resolved from userinfo. It
// returns the Taxisnet access token captured from the real /oauth/token exchange
// (the store does not persist it to localStorage, so we grab it off the wire).
async function taxisnetLogin(page: Page, afm: string, password: string): Promise<string> {
  const tokenResp = page.waitForResponse(
    (r) => r.url().includes('/oauth/token') && r.request().method() === 'POST',
    { timeout: 20_000 },
  )
  await page.goto('/register') // auto-starts startTaxisnetLogin() → redirect to :8182
  // Taxisnet login form (stable field names afm/password, csrf auto-filled by its JS).
  await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
  await page.locator('input[name="afm"]').fill(afm)
  await page.locator('input[name="password"]').fill(password)
  await page.locator('button[type="submit"], input[type="submit"]').first().click()
  // Back on the portal after the token exchange, on the registration form.
  await page.waitForURL('**/register/application', { timeout: 20_000 })
  try {
    const resp = await tokenResp
    return ((await resp.json()) as { access_token?: string }).access_token ?? ''
  } catch {
    return ''
  }
}

test.describe('farmer-portal — onboarding (register → approval → enroll) (:8181, live)', () => {
  test('/register starts the real Taxisnet OAuth login', async ({ page }) => {
    await page.goto('/register')
    // startTaxisnetLogin() redirects to the Taxisnet mock IdP authorize/login page.
    await expect(page.locator('input[name="afm"]')).toBeVisible({ timeout: 15_000 })
    await expect(page.locator('input[name="password"]')).toBeVisible()
  })

  test('real Taxisnet login resolves the citizen identity on the registration form', async ({ page }) => {
    await taxisnetLogin(page, COMPLIANT.afm, COMPLIANT.password)
    // The registration form shows the identity pulled from the REAL userinfo endpoint.
    await expect(page.getByText(COMPLIANT.afm)).toBeVisible({ timeout: 10_000 })
    await expect(page.getByText(COMPLIANT.name)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' })).toBeVisible()
  })

  test('tax-compliant citizen → submit → AUTO-APPROVED (hybrid approval, automatic branch)', async ({ page }) => {
    resetRegistration(COMPLIANT.afm)
    await taxisnetLogin(page, COMPLIANT.afm, COMPLIANT.password)
    await page.getByLabel('Έτος γέννησης').fill(COMPLIANT.birthYear)
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    // Compliant → backend auto-approves (tax-screen) → lands on the approved screen.
    await expect(page).toHaveURL(/\/register\/approved/, { timeout: 25_000 })
    await expect(page.getByRole('heading', { name: 'Η αίτησή σας εγκρίθηκε' })).toBeVisible()
    await expect(page.getByRole('button', { name: /Συνέχεια στην έκδοση πιστοποιητικού/ })).toBeVisible()
    // The on-chain farmer now exists (RegisterFarmer ran during approveAndNotify).
    const profile = await page.request.get(`http://localhost:8090/api/farmer/profile?afm=${COMPLIANT.afm}`)
    expect(profile.ok()).toBeTruthy()
    expect((await profile.json()).fullName).toContain(COMPLIANT.name.split(' ')[0])
  })

  test('tax NON-compliant citizen → submit → PENDING, then OPEKEPE staff approves', async ({ page, request }) => {
    resetRegistration(NONCOMPLIANT.afm)
    await taxisnetLogin(page, NONCOMPLIANT.afm, NONCOMPLIANT.password)
    await page.getByLabel('Έτος γέννησης').fill(NONCOMPLIANT.birthYear)
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    // Non-compliant → NOT auto-approved → stays pending, awaiting a human decision.
    await expect(page).toHaveURL(/\/register\/pending/, { timeout: 25_000 })
    await expect(page.getByRole('heading', { name: 'Η αίτησή σας εξετάζεται' })).toBeVisible()

    // Hybrid approval — the OPEKEPE side. Mint a staff token and drive the real admin
    // endpoints: the pending request must be listed, then approved (→ on-chain farmer).
    const tok = await mintOpekepeToken(request)
    const listRes = await request.get('http://localhost:8090/api/admin/registration-requests', {
      headers: { Authorization: `Bearer ${tok}` },
    })
    expect(listRes.ok()).toBeTruthy()
    const list = (await listRes.json()) as Array<{ id: string; afm: string; status: string }>
    const pending = list.find((r) => r.afm === NONCOMPLIANT.afm)
    expect(pending, 'the non-compliant registration should be in the staff pending queue').toBeTruthy()
    const approveRes = await request.post(`http://localhost:8090/api/admin/registration-requests/${pending!.id}/approve`, {
      headers: { Authorization: `Bearer ${tok}` },
    })
    expect(approveRes.ok()).toBeTruthy()
    // On-chain farmer now exists after the staff approval.
    const profile = await request.get(`http://localhost:8090/api/farmer/profile?afm=${NONCOMPLIANT.afm}`)
    expect(profile.ok()).toBeTruthy()
  })

  // ── adversarial / edge scenarios (no successful mutation → fully repeatable) ──

  test('registration-request without a Taxisnet token → 401', async ({ request }) => {
    const res = await request.post('http://localhost:8090/api/farmer/registration-request', {
      data: { afm: COMPLIANT.afm, fullName: 'x' },
    })
    expect(res.status()).toBe(401)
  })

  test('registration-request for a DIFFERENT ΑΦΜ than the Taxisnet identity → 403', async ({ page, request }) => {
    const token = await taxisnetLogin(page, COMPLIANT.afm, COMPLIANT.password)
    expect(token, 'a Taxisnet token should be captured from the /oauth/token exchange').toBeTruthy()
    const res = await request.post('http://localhost:8090/api/farmer/registration-request', {
      headers: { Authorization: `Bearer ${token}` },
      data: { afm: '000000000', fullName: 'Someone Else' },
    })
    expect(res.status()).toBe(403)
  })

  test('enroll with a WRONG secret fails closed with 401, not 502 (bug #13 regression)', async ({ request }) => {
    // The endpoint expects a JSON body {afm, secret, csr}; it forwards the CSR to the
    // FarmersMSP CA with Basic-auth farmer_<afm>:secret. A wrong secret → CA auth
    // failure → a clean 401 (pre-fix this leaked as a 502; see BUGS.md #13).
    const res = await request.post('http://localhost:8090/api/farmer/enroll', {
      data: { afm: COMPLIANT.afm, secret: 'totally-wrong-secret', csr: '-----BEGIN CERTIFICATE REQUEST-----\nMOCK\n-----END CERTIFICATE REQUEST-----' },
    })
    expect(res.status()).toBe(401)
  })

  test('/enroll page renders the certificate-issuance UI', async ({ page }) => {
    await page.goto('/enroll')
    // The enrollment screen (Enrollment.tsx) — proves the route renders standalone.
    await expect(page.getByText(/πιστοποιητικ|εγγραφ|κωδικ/i).first()).toBeVisible({ timeout: 15_000 })
  })
})

async function mintOpekepeToken(request: import('@playwright/test').APIRequestContext): Promise<string> {
  const res = await request.post('http://localhost:8080/realms/opekepe/protocol/openid-connect/token', {
    form: { grant_type: 'password', client_id: 'opekepe-portal', username: 'm.papadaki', password: 'opekepe2026' },
  })
  return (await res.json()).access_token as string
}

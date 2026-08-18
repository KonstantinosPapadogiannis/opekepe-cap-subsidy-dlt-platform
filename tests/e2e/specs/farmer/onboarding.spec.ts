import { test, expect, type Page } from '@playwright/test'
import { execSync } from 'node:child_process'
import { scenarioCitizen } from '../support/citizens'
import { farmerRecord } from '../support/ledger'

// E2E for the farmer ONBOARDING flow (:8181, live real-backend mode) — the second
// half of BUGS.md item #5: /register → real Taxisnet OAuth login → registration →
// approval (auto for everyone; staff review only for the young-farmer diploma gate)
// → /enroll.
//
// The Taxisnet mock IdP (:8182) is driven for REAL (PKCE authorize → login form →
// callback → token exchange), exactly the flow in src/api/oauth.ts. Citizens are
// resolved by USE-CASE from deploy/.showcase-scenarios (seed-robust — see
// support/citizens.ts), never hard-coded ΑΦΜ that drift on every reseed:
//
//   • NORMAL_SMALL[1]        — tax-compliant PROFESSIONAL → auto-approved on submit.
//   • TAX_NONCOMPLIANT[1]    — tax NON-compliant → ALSO auto-approved on submit. The
//     ΑΑΔΕ tax/insurance check no longer gates registration: in real life it is
//     required before PAYMENT (Ν.4174/2013), not before joining the Μητρώο Αγροτών, and
//     it is a periodic condition (can change every campaign) unlike a permanent
//     identity fact such as the young-farmer diploma. The check now fires later, at
//     entitlement-request verification after the campaign closes — see
//     scenario-tax-noncompliant.spec.ts and scenario-insurance.spec.ts.
//   • INSURANCE_INACTIVE[1]  — tax-compliant but insurance-inactive → ALSO auto-
//     approved on submit, same relocation as above.
//
// index 1 (not 0) picks a "fresh" citizen the earlier scenarios didn't already enrol.
// INSURANCE_INACTIVE only has 2 members and index 0 (900002000) is the reserved
// manual/demo candidate (docs/13. E2E TESTING SCENARIOS GUIDE.md §7, same convention
// scenario-insurance.spec.ts already follows) — this suite uses index 1 to stay out
// of its way. The submitting tests mutate persistent state (registration DB row + CA
// identity + on-chain farmer), so they reset the citizen's DB row first for
// idempotency (best-effort docker exec — skipped if unavailable).

const COMPLIANT = scenarioCitizen('NORMAL_SMALL', 1)
const NONCOMPLIANT = scenarioCitizen('TAX_NONCOMPLIANT', 1)
const INSURANCE_INACTIVE = scenarioCitizen('INSURANCE_INACTIVE', 1)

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
    // Ο έλεγχος επιλεξιμότητας (RegisterApplication) στέλνει τον ήδη εγγεγραμμένο
    // στο /register/blocked αντί να του δείξει φόρμα, οπότε αυτό το test χρειάζεται
    // πλέον καθαρή γραμμή για να δει φόρμα — όπως ήδη κάνουν όσα υποβάλλουν.
    resetRegistration(COMPLIANT.afm)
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
    // Διαβάζεται το ΜΗΤΡΩΟ ΤΟΥ ΚΑΘΟΛΙΚΟΥ, όχι το /api/farmer/profile: εκείνο απαιτεί
    // πλέον farmer session και επιστρέφει 401 — και σε αυτό το σημείο ο πολίτης ΔΕΝ
    // έχει ακόμη πορτοφόλι: μόλις εγκρίθηκε, το πιστοποιητικό εκδίδεται στο επόμενο
    // βήμα (/enroll). Άρα εδώ δεν ΜΠΟΡΕΙ να υπάρξει session, εξ ορισμού της ροής.
    const profile = await farmerRecord(page.request, COMPLIANT.afm)
    expect(profile, 'ο γεωργός πρέπει να υπάρχει on-chain μετά την έγκριση').toBeTruthy()
    expect(profile.fullName).toContain(COMPLIANT.name.split(' ')[0])
  })

  test('tax NON-compliant citizen → submit → registration succeeds regardless (tax check moved to entitlement stage)', async ({ page }) => {
    resetRegistration(NONCOMPLIANT.afm)
    await taxisnetLogin(page, NONCOMPLIANT.afm, NONCOMPLIANT.password)
    await page.getByLabel('Έτος γέννησης').fill(NONCOMPLIANT.birthYear)
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    // Registration no longer screens tax/insurance status — that check now fires at
    // entitlement-request verification, after the campaign closes (see
    // scenario-tax-noncompliant.spec.ts). A tax-non-compliant citizen registers
    // exactly like any other citizen.
    await expect(page).toHaveURL(/\/register\/approved/, { timeout: 25_000 })
    await expect(page.getByRole('heading', { name: 'Η αίτησή σας εγκρίθηκε' })).toBeVisible()
    // Διαβάζεται το ΜΗΤΡΩΟ ΤΟΥ ΚΑΘΟΛΙΚΟΥ, όχι το /api/farmer/profile: εκείνο απαιτεί
    // πλέον farmer session και επιστρέφει 401 — και σε αυτό το σημείο ο πολίτης ΔΕΝ
    // έχει ακόμη πορτοφόλι: μόλις εγκρίθηκε, το πιστοποιητικό εκδίδεται στο επόμενο
    // βήμα (/enroll). Άρα εδώ δεν ΜΠΟΡΕΙ να υπάρξει session, εξ ορισμού της ροής.
    const profile = await farmerRecord(page.request, NONCOMPLIANT.afm)
    expect(profile, 'ο γεωργός πρέπει να υπάρχει on-chain μετά την έγκριση').toBeTruthy()
    expect(profile.fullName).toContain(NONCOMPLIANT.name.split(' ')[0])
  })

  test('tax-compliant but INSURANCE-inactive citizen → submit → registration succeeds regardless (tax check moved to entitlement stage)', async ({ page }) => {
    resetRegistration(INSURANCE_INACTIVE.afm)
    await taxisnetLogin(page, INSURANCE_INACTIVE.afm, INSURANCE_INACTIVE.password)
    await page.getByLabel('Έτος γέννησης').fill(INSURANCE_INACTIVE.birthYear)
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    // Same relocation as above: an insurance-inactive citizen also registers
    // successfully now. The insurance check still exists and still fires — see
    // scenario-insurance.spec.ts, which proves it at entitlement-request verification.
    await expect(page).toHaveURL(/\/register\/approved/, { timeout: 25_000 })
    await expect(page.getByRole('heading', { name: 'Η αίτησή σας εγκρίθηκε' })).toBeVisible()
    // Διαβάζεται το ΜΗΤΡΩΟ ΤΟΥ ΚΑΘΟΛΙΚΟΥ, όχι το /api/farmer/profile: εκείνο απαιτεί
    // πλέον farmer session και επιστρέφει 401 — και σε αυτό το σημείο ο πολίτης ΔΕΝ
    // έχει ακόμη πορτοφόλι: μόλις εγκρίθηκε, το πιστοποιητικό εκδίδεται στο επόμενο
    // βήμα (/enroll). Άρα εδώ δεν ΜΠΟΡΕΙ να υπάρξει session, εξ ορισμού της ροής.
    const profile = await farmerRecord(page.request, INSURANCE_INACTIVE.afm)
    expect(profile, 'ο γεωργός πρέπει να υπάρχει on-chain μετά την έγκριση').toBeTruthy()
    expect(profile.fullName).toContain(INSURANCE_INACTIVE.name.split(' ')[0])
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

  test('enroll with a WRONG secret fails closed with 401, not 502 (bug #13 regression)', async ({ page, request }) => {
    // Το 401 προϋποθέτει ότι το αίτημα ΕΦΤΑΣΕ στην Αρχή Πιστοποίησης. Από τη στιγμή
    // που ο φύλακας διπλοεγγραφής (onboarding_guard.go) μπήκε ΜΠΡΟΣΤΑ από το CA, ένα
    // ΑΦΜ χωρίς εγκεκριμένη αίτηση κόβεται με 409 και δεν φτάνει ποτέ εκεί — που
    // σημαίνει ότι το test θα «περνούσε» χωρίς να ελέγχει πια τίποτα από το #13.
    // Γι' αυτό ανοίγει πρώτα το παράθυρο έκδοσης, μέσω της κανονικής ροής.
    resetRegistration(COMPLIANT.afm)
    await taxisnetLogin(page, COMPLIANT.afm, COMPLIANT.password)
    await page.getByLabel('Έτος γέννησης').fill(COMPLIANT.birthYear)
    await page.getByRole('checkbox').check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page).toHaveURL(/\/register\/approved/, { timeout: 25_000 })

    // The endpoint expects a JSON body {afm, secret, csr}; it forwards the CSR to the
    // FarmersMSP CA with Basic-auth farmer_<afm>:secret. A wrong secret → CA auth
    // failure → a clean 401 (pre-fix this leaked as a 502; see BUGS.md #13).
    const res = await request.post('http://localhost:8090/api/farmer/enroll', {
      data: { afm: COMPLIANT.afm, secret: 'totally-wrong-secret', csr: '-----BEGIN CERTIFICATE REQUEST-----\nMOCK\n-----END CERTIFICATE REQUEST-----' },
    })
    expect(res.status()).toBe(401)
  })

  test('enroll for an ΑΦΜ with no approved registration is refused BEFORE the CA is contacted', async ({ request }) => {
    // Ο κωδικός του email δεν είναι μιας χρήσης στη μεριά του Fabric CA
    // (maxenrollments: -1). Το «μία φορά» το επιβάλλει η κατάσταση της αίτησης, και
    // το πρώτο σκαλί της είναι ότι χωρίς εγκεκριμένη αίτηση δεν εκδίδεται τίποτα —
    // ούτε καν γίνεται προσπάθεια αυθεντικοποίησης στην Αρχή Πιστοποίησης.
    resetRegistration(COMPLIANT.afm)
    const res = await request.post('http://localhost:8090/api/farmer/enroll', {
      data: { afm: COMPLIANT.afm, secret: 'anything', csr: '-----BEGIN CERTIFICATE REQUEST-----\nMOCK\n-----END CERTIFICATE REQUEST-----' },
    })
    expect(res.status()).toBe(409)
    expect((await res.json()).error).toMatch(/εγκεκριμένη αίτηση/)
  })

  test('/enroll page renders the certificate-issuance UI', async ({ page }) => {
    await page.goto('/enroll')
    // The enrollment screen (Enrollment.tsx) — proves the route renders standalone.
    await expect(page.getByText(/πιστοποιητικ|εγγραφ|κωδικ/i).first()).toBeVisible({ timeout: 15_000 })
  })
})

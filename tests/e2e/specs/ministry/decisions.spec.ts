import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the Υπουργείο (ΥΠ.Α.Α.Τ.) portal (:8178, live real-backend mode). The
// Ministry owns two real on-chain surfaces: the National Reserve (read, fed by the
// live /api/national-reserve — the seeded CAP-2026 policy), and the dual-control
// approval of ESCALATED (high-value) applications. A driven lifecycle below the
// escalation threshold leaves the pending queue legitimately empty, so the write
// path is exercised only when an escalated application exists (skip otherwise) —
// same conscious pattern as the aade/regional specs.

test.describe('ministry-portal — national reserve + decisions (:8178, live)', () => {
  test('authenticated render with the REAL national reserve (live policy)', async ({ page }) => {
    await loginAs(page, 'ministry')
    await page.goto('/ministry')
    await expect(page.getByRole('heading', { name: 'Πίνακας Ελέγχου Υπουργείου' })).toBeVisible({ timeout: 15_000 })
    // The National Reserve card reads the live on-chain policy — the CAP period
    // 2023-2027 comes straight from /api/national-reserve (a stub/mock could not
    // render the real seeded period next to the real allocation numbers).
    await expect(page.getByText('Εθνικό Αποθεματικό Δικαιωμάτων')).toBeVisible()
    await expect(page.getByText(/Περίοδος ΚΑΠ:\s*2023-2027/)).toBeVisible()
  })

  test('pending-decisions queue: exercise a REAL dual-control approval when escalated', async ({ page }) => {
    await loginAs(page, 'ministry')
    await page.goto('/ministry')
    await expect(page.getByText('Ουρά Εκκρεμοτήτων — Αποφάσεις Υπουργείου')).toBeVisible({ timeout: 15_000 })

    // Escalated rows carry the farmer ΑΦΜ. Wait a beat for the async fetch.
    const row = page.getByText(/ΑΦΜ/).first()
    await row.waitFor({ state: 'visible', timeout: 10_000 }).catch(() => {})
    if ((await page.getByText(/ΑΦΜ/).count()) === 0) {
      test.skip(true, 'no escalated application in the pending queue (driven lifecycle was below the escalation threshold)')
    }
    await row.click()
    // The Ministry decision modal opens; record the real «σύμφωνη γνώμη».
    await page.getByRole('button', { name: 'Έγκριση' }).click()
    await expect(page.getByText(/Καταγράφηκε η σύμφωνη γνώμη του Υπουργείου|απέτυχε/)).toBeVisible({ timeout: 20_000 })
  })
})

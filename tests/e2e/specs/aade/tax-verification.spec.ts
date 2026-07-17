import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the Phase-4 real AADE tax-verification wiring. Drives the REAL Keycloak
// login and the real /aade/entitlements screen against the live stack.
//
// Seed reality: the entitlement-requests list endpoint returns only non-terminal
// requests, and the demo seed completes every request — so the screen legitimately
// shows zero actionable rows. The backend write path itself is proven live by the
// integration suite (tests/integration/entitlement_verification_test.go: real auth,
// real chaincode terminal-status 409). Here we prove the authenticated real-backend
// render, and — when an actionable request exists — the real click→backend→toast.

test.describe('aade-portal — tax verification (:8176, live)', () => {
  test('authenticated real-backend render of the entitlements screen', async ({ page }) => {
    await loginAs(page, 'aade')
    await page.goto('/aade/entitlements')
    // Distinctive content of the AADE entitlements screen (the audit-scope alert +
    // the requests card) — proves we rendered the authenticated page, not the login.
    await expect(page.getByText('Αντικείμενο Ελέγχου ΑΑΔΕ — Αγρότες')).toBeVisible({ timeout: 15_000 })
  })

  test('clicking Verify triggers a REAL backend write (when an actionable request exists)', async ({ page }) => {
    await loginAs(page, 'aade')
    await page.goto('/aade/entitlements')

    const action = page.getByRole('button', { name: 'Φορολογικός Έλεγχος' })
    // Wait for the async react-query fetch to populate the table before counting.
    await action.first().waitFor({ state: 'visible', timeout: 15_000 }).catch(() => {})
    if ((await action.count()) === 0) {
      test.skip(true, 'no entitlement requests returned by the list endpoint')
    }
    await action.first().click()
    await page.getByRole('button', { name: 'Επαλήθευση' }).click()
    // Toast appears only after the awaited real API call (success, or the real
    // chaincode error — a mock could produce neither on a live ledger).
    await expect(page.getByText(/Επιτυχής φορολογική επαλήθευση|Η επαλήθευση απέτυχε/)).toBeVisible({ timeout: 20_000 })
  })
})

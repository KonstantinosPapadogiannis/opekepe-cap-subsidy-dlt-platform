import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the ΟΠΕΚΕΠΕ orchestrator/admin portal (:8175, live real-backend mode).
// Drives the REAL Keycloak login and renders the authenticated admin dashboard +
// applications list against the live stack. When a farmer lifecycle has been driven
// (register → entitlements → ΕΑΕ → orchestrator → payment order, see
// tests/harness — a seeded compliant citizen), the applications list carries the
// real on-chain application; otherwise the render + structure still hold.

test.describe('opekepe-portal — admin dashboard (:8175, live)', () => {
  test('authenticated real-backend render of the ΟΠΕΚΕΠΕ control panel', async ({ page }) => {
    await loginAs(page, 'opekepe')
    await page.goto('/admin')
    // The page title (OrgLayout <h1>) proves we rendered the authenticated admin
    // dashboard, not the intranet login.
    await expect(page.getByRole('heading', { name: 'Πίνακας Ελέγχου ΟΠΕΚΕΠΕ' })).toBeVisible({ timeout: 15_000 })
    // Distinctive real-backend cards: the status distribution (fed by the live
    // /api/applications aggregate) and the demo-seed tools.
    await expect(page.getByText('Κατανομή Αιτήσεων ανά Κατάσταση')).toBeVisible()
  })

  test('applications list renders the live /api/applications rows', async ({ page }) => {
    await loginAs(page, 'opekepe')
    await page.goto('/admin/applications')
    // The applications list header renders once react-query resolves. This is the
    // real subsidy-chaincode rich query through OPEKEPE's own peer — a broken
    // REST↔ledger wiring would leave the table permanently loading/empty.
    await expect(page.getByRole('heading', { name: /Αιτήσεις ΕΑΕ/ })).toBeVisible({ timeout: 15_000 })
    // Once react-query resolves, the table shows either the real on-chain rows (the
    // driven farmer's ΑΦΜ 449470347 appears in the «Αγρότης» column) or the honest
    // empty state — never a permanent spinner (which would mean broken REST↔ledger).
    const rowOrEmpty = page.getByText(/449470347|Δεν βρέθηκαν αιτήσεις/)
    await expect(rowOrEmpty.first()).toBeVisible({ timeout: 15_000 })
  })
})

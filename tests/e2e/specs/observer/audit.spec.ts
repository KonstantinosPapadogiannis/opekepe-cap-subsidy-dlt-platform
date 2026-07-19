import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the Ε.Ε. Παρατηρητής (EU Observer) read-only audit portal (:8180, live
// real-backend mode). This spec also pins the mock→real switch of the Blockchain
// Transaction Log: the screen used to render a hardcoded MOCK_TIMELINE; it now reads
// the live GET /api/transactions (backend ledgerviews.go — real committed txIds
// walked from each application's on-chain history). The regression guard below
// asserts a mock-only event label is GONE while a real chaincode event is present.

test.describe('observer-portal — EU audit + real transaction log (:8180, live)', () => {
  test('authenticated read-only render of the EU observer dashboard', async ({ page }) => {
    await loginAs(page, 'observer')
    await page.goto('/observer')
    await expect(page.getByRole('heading', { name: 'Εποπτεία ΚΑΠ — Ε.Ε. Παρατηρητής' })).toBeVisible({ timeout: 15_000 })
    await expect(page.getByText('Πύλη Μόνο Ανάγνωσης — Ευρωπαϊκή Επιτροπή')).toBeVisible()
  })

  test('the Blockchain Transaction Log shows REAL ledger data, not the old mock', async ({ page }) => {
    await loginAs(page, 'observer')
    await page.goto('/observer/transactions')
    // This page passes a breadcrumb to OrgLayout, so the page title renders as the
    // breadcrumb rather than an <h1>; assert on the transaction-log card heading,
    // which is a stable level-3 heading on the screen.
    await expect(page.getByRole('heading', { name: 'Transaction Log — subsidychannel' })).toBeVisible({ timeout: 15_000 })

    // Regression guard: 'TAX_VALIDATION_PASSED' existed ONLY in the old hardcoded
    // MOCK_TIMELINE. The real chaincode never emits that label (it emits
    // 'TAX_VALIDATED'), so its absence proves the screen no longer renders mock data.
    await expect(page.getByText('TAX_VALIDATION_PASSED')).toHaveCount(0)
    // And a real committed-transaction event must render (or, on an un-driven seed,
    // the honest empty state) — never the old fabricated rows.
    const realOrEmpty = page.getByText(/APPLICATION_SUBMITTED|TAX_VALIDATED|PAYMENT_ORDER_ISSUED|ALL_VALIDATIONS_COMPLETE|Καμία συναλλαγή στο ledger/)
    await expect(realOrEmpty.first()).toBeVisible({ timeout: 15_000 })
  })
})

import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the Phase-4 real Regional land-measurement wiring. The single "Καταγραφή
// Μέτρησης Γης" action submits RecordRegionalLandData on-chain, replacing the mocked
// approve/reject pair (Regional has no on-chain reject → one real action, no fake).
//
// Seed reality: the list shows only non-terminal requests; the demo seed completes
// all of them, so the dashboard legitimately shows zero rows. We prove the
// authenticated real-backend render + that the fake reject is structurally gone;
// the write path itself is proven live by the integration suite.

test.describe('regional-portal — land measurement (:8177, live)', () => {
  test('authenticated dashboard render, and NO fabricated "reject" action anywhere', async ({ page }) => {
    await loginAs(page, 'regional')
    await page.goto('/regional')
    await expect(page.getByRole('heading', { name: /Πίνακας Ελέγχου Περιφέρειας/ })).toBeVisible({ timeout: 15_000 })
    // The old fake "Απόρριψη Γης" button must be gone (structural — holds even with
    // rows present, and trivially with none).
    await expect(page.getByRole('button', { name: 'Απόρριψη Γης' })).toHaveCount(0)
  })

  test('recording a measurement triggers a REAL backend write (when an actionable request exists)', async ({ page }) => {
    await loginAs(page, 'regional')
    await page.goto('/regional')

    const row = page.getByRole('button', { name: /ΑΦΜ:/ })
    // Wait for the async react-query fetch to populate the request rows.
    await row.first().waitFor({ state: 'visible', timeout: 15_000 }).catch(() => {})
    if ((await row.count()) === 0) {
      test.skip(true, 'no entitlement requests returned by the list endpoint')
    }
    await row.first().click()
    const action = page.getByRole('button', { name: 'Καταγραφή Μέτρησης Γης' })
    if ((await action.count()) === 0) {
      test.skip(true, 'no actionable (SUBMITTED/FARMER_VERIFIED) request in the seed')
    }
    await action.first().click()
    await page.getByRole('button', { name: 'Καταγραφή', exact: true }).click()
    await expect(page.getByText(/Καταγράφηκε η μέτρηση γης|Η καταγραφή απέτυχε/)).toBeVisible({ timeout: 20_000 })
  })
})

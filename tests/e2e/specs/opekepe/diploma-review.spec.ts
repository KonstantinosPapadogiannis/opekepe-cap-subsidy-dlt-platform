import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the young-farmer diploma gate on the ΟΠΕΚΕΠΕ registration-review screen
// (:8175, live real-backend mode). A gated YOUNG registration holds at pending_review
// with its diploma stored on the private IPFS/Kubo node; staff see the CID and stream
// the PDF through the backend read-proxy into an inline <object>.
//
// Idempotent by design (the ledger/registration state cannot be reset per-run): the
// column structure is always asserted; the CID + PDF preview are asserted only when a
// pending young-farmer with an uploaded diploma is present.

test.describe('opekepe-portal — young-farmer diploma review (:8175, live)', () => {
  test('registration review shows the Πτυχίο column and streams the PDF read-proxy', async ({ page }) => {
    await loginAs(page, 'opekepe')
    await page.goto('/admin/registration-requests')

    // Authenticated review screen rendered (not the intranet login).
    await expect(page.getByRole('heading', { name: /Αιτήσεις Εγγραφής/ })).toBeVisible({ timeout: 15_000 })

    // The diploma-gate column header is always present.
    await expect(page.getByText('Πτυχίο', { exact: true }).first()).toBeVisible({ timeout: 15_000 })

    // If a pending young-farmer with an uploaded diploma exists, exercise the read-proxy.
    const viewBtn = page.getByRole('button', { name: 'Προβολή' }).first()
    if (await viewBtn.isVisible({ timeout: 5_000 }).catch(() => false)) {
      await viewBtn.click()
      const pdf = page.locator("object[type='application/pdf']")
      await expect(pdf).toBeVisible({ timeout: 15_000 })
      // The staff-authed blob fetch (Bearer header) yields a blob: object-URL — proof
      // the read-proxy streamed real PDF bytes from the Kubo node, not an <iframe src>.
      const data = await pdf.getAttribute('data')
      expect(data ?? '').toMatch(/^blob:/)
    }
  })
})

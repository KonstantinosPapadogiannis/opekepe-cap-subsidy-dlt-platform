/**
 * Extra Chapter 8 shots: OPEKEPE campaigns (read-only) + diploma Προβολή modal.
 * NEVER close a campaign. NEVER approve 900000459.
 */
import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'
import path from 'path'
import fs from 'fs'

const OUT = '/home/papadooo/Documents/chapter8-screenshots'

test.use({ viewport: { width: 1440, height: 900 } })

test('opekepe campaigns + diploma preview — no mutations', async ({ page }) => {
  test.setTimeout(90_000)
  fs.mkdirSync(OUT, { recursive: true })
  await loginAs(page, 'opekepe')

  await page.goto('/admin/campaigns')
  await expect(page.getByRole('heading', { name: /Περίοδοι Υποβολής/ })).toBeVisible({ timeout: 20_000 })
  await page.waitForTimeout(1500)
  await page.screenshot({
    path: path.join(OUT, '06-opekepe-campaigns.png'),
    fullPage: true,
  })

  await page.goto('/admin/registration-requests')
  await expect(page.getByText(/Εκκρεμείς αιτήσεις/)).toBeVisible({ timeout: 20_000 })
  await page.waitForTimeout(800)

  const preview = page.getByRole('button', { name: 'Προβολή' }).first()
  await expect(preview).toBeVisible()
  await preview.click()
  await expect(page.getByRole('heading', { name: /Πτυχίο νέου γεωργού/ })).toBeVisible({ timeout: 10_000 })
  await page.waitForTimeout(1500)
  await page.screenshot({
    path: path.join(OUT, '02-young-05-diploma-preview.png'),
    fullPage: false,
  })
  await page.keyboard.press('Escape')
})

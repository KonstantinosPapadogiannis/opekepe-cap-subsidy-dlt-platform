import { test, expect } from '@playwright/test'
import { taxisnetLogin } from '../support/selfCustody'
import { execSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

// E2E for the young-farmer diploma gate on the registration form (:8181, live).
// Requires the backend AND the farmer portal built with the gate flag ON
// (DIPLOMA_GATE_ENABLED / VITE_DIPLOMA_GATE_ENABLED = true). With the flag OFF the
// diploma field is not rendered and the test skips itself.
//
// The diploma PDF is resolved portably: OPEKEPE_DIPLOMA_DIR env override, else the
// gitignored repo fixtures folder (tests/e2e/fixtures/diplomas — see its README).
// No absolute machine paths, so it runs on any clone that has dropped the PDFs in.

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const DIPLOMA_DIR = process.env.OPEKEPE_DIPLOMA_DIR ?? path.resolve(__dirname, '../../fixtures/diplomas')

function firstDiploma(): string | null {
  try {
    const pdf = readdirSync(DIPLOMA_DIR).find((f) => f.toLowerCase().endsWith('.pdf'))
    return pdf ? path.join(DIPLOMA_DIR, pdf) : null
  } catch {
    return null
  }
}

const CITIZEN = { afm: '398749058', password: 'Sofia@1995' } // YOUNG, tax-compliant

test.describe('farmer-portal — young-farmer diploma gate (:8181, live)', () => {
  test('PROFESSIONAL form unchanged; YOUNG requires a diploma → gated to pending', async ({ page }) => {
    const pdf = firstDiploma()
    test.skip(!pdf, `no diploma PDF in ${DIPLOMA_DIR} (see fixtures/diplomas/README.md)`)

    // Best-effort reset for repeatability (tolerates docker being unreachable).
    try {
      execSync(`docker exec opekepe-db-1 psql -U opekepe -d opekepe -c "DELETE FROM registration_requests WHERE afm='${CITIZEN.afm}'"`,
        { stdio: 'ignore', timeout: 15_000 })
    } catch { /* ignore */ }

    await taxisnetLogin(page, CITIZEN.afm, CITIZEN.password)
    await expect(page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' })).toBeVisible({ timeout: 15_000 })

    // PROFESSIONAL (default) — the form is unchanged: NO diploma field.
    expect(await page.locator('input[type=file]').count()).toBe(0)

    // YOUNG → the diploma field appears (flag ON).
    await page.getByLabel('Κατηγορία γεωργού').selectOption('YOUNG')
    if (await page.locator('input[type=file]').count() === 0) {
      test.skip(true, 'diploma gate flag is OFF in this build — nothing to test')
    }
    await expect(page.getByText('Πτυχίο / Τίτλος σπουδών')).toBeVisible()

    await page.getByLabel('Έτος γέννησης').fill('1995')
    await page.getByRole('checkbox').check()

    // Gate: submit without a file → inline error, no navigation.
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page.getByText(/απαιτείται η μεταφόρτωση του πτυχίου/)).toBeVisible({ timeout: 5_000 })

    // Attach the diploma and submit → upload + divert → pending (even though compliant).
    await page.locator('input[type=file]').setInputFiles(pdf!)
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page).toHaveURL(/\/register\/pending/, { timeout: 25_000 })
  })
})

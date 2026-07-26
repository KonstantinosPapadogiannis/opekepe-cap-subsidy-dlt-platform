import { test, expect } from '@playwright/test'
import { resetRegistration, taxisnetLogin } from '../support/selfCustody'
import { scenarioCitizen } from '../support/citizens'

// ═══════════════════════════════════════════════════════════════════════════════
// Φόρμα εγγραφής — πεδίο «Έτος γέννησης» (browser, :8181, live).
//
// (1) Το πεδίο ξεκινά ΚΕΝΟ (όχι προσυμπληρωμένο 1980).
// (2) Δέχεται μόνο ψηφία, έως 4.
// (3) Υποβολή με κενό/άκυρο έτος → σαφές μήνυμα, δεν προχωράει.
// ═══════════════════════════════════════════════════════════════════════════════

test.describe.serial('farmer-portal — φόρμα εγγραφής: έτος γέννησης', () => {
  test.setTimeout(90_000)

  test('το πεδίο ξεκινά κενό και ζητά έγκυρο έτος στην υποβολή', async ({ page }) => {
    const c = scenarioCitizen('NORMAL_SMALL', 9) // φρέσκος, μη-εγγεγραμμένος
    resetRegistration(c.afm)
    await taxisnetLogin(page, c.afm, c.password)

    const birthYear = page.getByLabel('Έτος γέννησης')
    await expect(birthYear).toBeVisible({ timeout: 15_000 })

    // (1) Ξεκινά κενό.
    await expect(birthYear).toHaveValue('')

    // (2) Δέχεται μόνο ψηφία, έως 4.
    await birthYear.fill('')
    await birthYear.pressSequentially('19a8b5x9')
    await expect(birthYear).toHaveValue('1985')

    // (3) Κενό έτος → σφάλμα, δεν προχωράει.
    await birthYear.fill('')
    await page.getByRole('checkbox').first().check()
    await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
    await expect(page.getByText(/Συμπληρώστε έγκυρο έτος γέννησης/)).toBeVisible({ timeout: 10_000 })
    await expect(page).toHaveURL(/\/register\/application/) // παρέμεινε στη φόρμα
  })
})

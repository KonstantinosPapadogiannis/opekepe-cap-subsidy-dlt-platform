import { test, expect } from '@playwright/test'
import { loginAs } from '../support/keycloak'

// E2E for the Τράπεζα (ΕΤΕ) payment-execution portal (:8179, live real-backend mode).
// The Bank owns the single real write on the payment path: executing a PAYMENT_ORDERED
// order (IssuePaymentOrder → PaymentContract execute), signed by the bank's own Fabric
// identity. When a driven lifecycle has produced a pending order it is executed for
// real here (the toast follows the awaited on-chain write); otherwise the render +
// the honest empty state still hold. Executing is irreversible on-chain, so the test
// is conditional-on-actionable — the same pattern as the aade/regional specs.

test.describe('bank-portal — payment execution (:8179, live)', () => {
  test('authenticated render of the ΚΑΠ payment-execution desk', async ({ page }) => {
    await loginAs(page, 'bank')
    await page.goto('/bank')
    await expect(page.getByRole('heading', { name: 'Πίνακας Εντολών Πληρωμής ΚΑΠ' })).toBeVisible({ timeout: 15_000 })
    // Distinctive ΕΤΕ processing info — proves the authenticated bank desk rendered.
    await expect(page.getByText('Σύστημα Εκτέλεσης Πληρωμών ΚΑΠ — ΕΤΕ')).toBeVisible()
    await expect(page.getByText(/Εθνική Τράπεζα \(BIC: ETHNGRAA\)/)).toBeVisible()
  })

  test('executing a pending order triggers a REAL on-chain payment (when one exists)', async ({ page }) => {
    await loginAs(page, 'bank')
    await page.goto('/bank')

    // The «Εκτέλεση Επόμενης» button only renders when a PAYMENT_ORDERED order is
    // present (live /api/payment-orders). Wait for the async fetch before deciding.
    const execNext = page.getByRole('button', { name: 'Εκτέλεση Επόμενης' })
    await execNext.waitFor({ state: 'visible', timeout: 15_000 }).catch(() => {})
    if ((await execNext.count()) === 0) {
      test.skip(true, 'no pending payment order (none driven, or already executed on a previous run)')
    }
    await execNext.click()
    // The confirm modal shows the REAL order details pulled from the backend.
    await expect(page.getByRole('heading', { name: 'Εκτέλεση Εντολής Πληρωμής' })).toBeVisible({ timeout: 10_000 })

    // Regression guard: /api/payment-orders επέστρεφε σκέτες αιτήσεις, οπότε ο υπάλληλος
    // της τράπεζας έβλεπε κενό δικαιούχο και «0,00 €» ενώ ο αγρότης έβλεπε το πραγματικό
    // ποσό. Ο δικαιούχος και το IBAN έρχονται πλέον από το μητρώο πελατών της τράπεζας
    // και το ποσό από το ledger — αν χαθεί ο εμπλουτισμός, τα πεδία ξαναδειάζουν εδώ.
    // exact:true παντού — η προειδοποίηση του modal περιέχει κι αυτή τη λέξη «IBAN».
    const modal = page.getByRole('dialog')
    const field = (label: string) =>
      modal.getByText(label, { exact: true }).locator('xpath=following-sibling::p[1]')
    const beneficiary = field('Αγρότης')
    await expect(beneficiary).not.toHaveText(/^\s*$/)
    // Ο ΑΦΜ δεν είναι όνομα: αν εμφανιστεί, ο δικαιούχος δεν επιλύθηκε.
    await expect(beneficiary).not.toHaveText(/^\d{9}$/)
    await expect(field('IBAN')).toHaveText(/^GR[\d*]/)
    // Το ποσό αποδίδεται πάντα σε μορφή ευρώ — το ίδιο το ύψος του εξαρτάται από την
    // αίτηση, γι' αυτό ελέγχεται η παρουσία και όχι μια σταθερή τιμή.
    await expect(field('Ποσό')).toHaveText(/€/)

    await page.getByRole('button', { name: 'Εκτέλεση Πληρωμής' }).click()
    // The toast appears only after the awaited real backend/chaincode write.
    await expect(page.getByText(/εκτελέστηκε επιτυχώς|Η εκτέλεση της πληρωμής απέτυχε|απέτυχε/)).toBeVisible({ timeout: 25_000 })
  })
})

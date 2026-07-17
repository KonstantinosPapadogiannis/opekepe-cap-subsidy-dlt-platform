import { test, expect } from '@playwright/test'

// Ο πραγματικός αγρότης ξεκλειδώνει μέσω της επέκτασης ΟΠΕΚΕΠΕ Wallet (δικό
// της χωριστό E2E θέμα — private key hardware boundary, δεν το προσομοιώνουμε
// εδώ). Αυτό το spec οδηγεί το ΠΡΑΓΜΑΤΙΚΟ React app (App.tsx/WalletSync/
// RequireSession/Dashboard) πάνω σε ΠΡΑΓΜΑΤΙΚΟ, ήδη seeded backend — ψεύτικο
// είναι ΜΟΝΟ το postMessage bridge προς την επέκταση (window.opekepeWallet +
// OPEKEPE_GET_STATUS_RESPONSE), ακριβώς το πρωτόκολλο του src/api/wallet.ts.
// Ο ΑΦΜ 207450327 είναι το ίδιο seeded farmer που επαληθεύει και το
// tests/integration/entitlement_flow_test.go απευθείας στο CouchDB — αν αλλάξει
// το seed, ενημέρωσε ΚΑΙ τα δύο.
const SEEDED_FARMER_ID = 'farmer_207450327'
const SEEDED_AFM = '207450327'
const EXPECTED_ENTITLEMENTS = 54

async function mockWalletUnlocked(page: import('@playwright/test').Page) {
  await page.addInitScript(
    ({ farmerId }) => {
      ;(window as unknown as Record<string, unknown>).opekepeWallet = true
      window.addEventListener('message', (event: MessageEvent) => {
        const d = event.data as { type?: string; requestId?: string }
        if (d?.type !== 'OPEKEPE_GET_STATUS') return
        window.postMessage(
          {
            type: 'OPEKEPE_GET_STATUS_RESPONSE',
            requestId: d.requestId,
            payload: {
              success: true,
              isEnrolled: true,
              isLocked: false,
              hasPin: true,
              farmerId,
              mspId: 'FarmersMSP',
            },
          },
          '*',
        )
      })
    },
    { farmerId: SEEDED_FARMER_ID },
  )
}

test.describe('farmer-portal dashboard (:8181, live backend + ledger data)', () => {
  test('unlock μέσω wallet → auto-redirect στο dashboard με πραγματικά seeded στοιχεία', async ({ page }) => {
    await mockWalletUnlocked(page)

    await page.goto('/login')

    // Login.tsx κάνει auto-navigate('/dashboard') μόλις δει isUnlocked===true —
    // δεν χρειάζεται κλικ.
    await page.waitForURL('**/dashboard', { timeout: 10_000 })

    // Όνομα + ΑΦΜ έρχονται από GET /api/farmer/profile (πραγματικό backend, όχι
    // MOCK_MODE) — το ίδιο FARMER::207450327 doc που διαβάζει και το integration
    // suite απευθείας από το CouchDB.
    await expect(page.getByRole('heading', { name: /Χριστίνα Παππά/ })).toBeVisible()
    // Ίδιο ΑΦΜ εμφανίζεται και στο sidebar/header — στοχεύουμε το συγκεκριμένο
    // greeting block κάτω από τον τίτλο (μοναδικό: περιέχει και την κατηγορία).
    await expect(page.getByText(`ΑΦΜ ${SEEDED_AFM} · Επαγγελματίας γεωργός`)).toBeVisible()

    // Στατιστικό «Δικαιώματα ενίσχυσης» έρχεται από GET /api/farmer/entitlements
    // (entitlements.totalCount) — ίδιο ENT_SUMMARY doc με το integration suite.
    // Η τιμή (Stat.tsx) είναι sibling του label, όχι child — φιλτράρουμε την
    // κάρτα (.glass) που περιέχει το label και ψάχνουμε την τιμή μέσα σε αυτήν.
    // Δύο κάρτες δείχνουν το ίδιο νούμερο (stat + λεπτομέρεια) — .first() αρκεί,
    // το σημαντικό είναι ότι αντανακλά το ΠΡΑΓΜΑΤΙΚΟ ENT_SUMMARY doc.
    const entitlementsStat = page.locator('div.glass').filter({ hasText: 'Δικαιώματα ενίσχυσης' }).first()
    await expect(entitlementsStat).toContainText(String(EXPECTED_ENTITLEMENTS))
  })

  test('χωρίς wallet (καμία επέκταση) το /login δείχνει "η επέκταση δεν αποκρίνεται"', async ({ page }) => {
    // Χωρίς mockWalletUnlocked: window.opekepeWallet ΔΕΝ ορίζεται, ακριβώς όπως
    // σε browser χωρίς εγκατεστημένη επέκταση — wallet.getStatus() reject-άρει
    // άμεσα, το Login.tsx μένει με status===null (βλ. src/pages/Login.tsx:118).
    await page.goto('/login')

    await expect(page.getByText(/Η επέκταση δεν αποκρίνεται/)).toBeVisible({ timeout: 10_000 })
  })
})

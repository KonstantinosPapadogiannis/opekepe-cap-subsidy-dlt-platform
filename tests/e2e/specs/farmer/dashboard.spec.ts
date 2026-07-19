import { test, expect } from '@playwright/test'

// Ο πραγματικός αγρότης ξεκλειδώνει μέσω της επέκτασης ΟΠΕΚΕΠΕ Wallet (δικό
// της χωριστό E2E θέμα — private key hardware boundary, δεν το προσομοιώνουμε
// εδώ). Αυτό το spec οδηγεί το ΠΡΑΓΜΑΤΙΚΟ React app (App.tsx/WalletSync/
// RequireSession/Dashboard) πάνω σε ΠΡΑΓΜΑΤΙΚΟ, ήδη seeded backend — ψεύτικο
// είναι ΜΟΝΟ το postMessage bridge προς την επέκταση (window.opekepeWallet +
// OPEKEPE_GET_STATUS_RESPONSE), ακριβώς το πρωτόκολλο του src/api/wallet.ts.
// Ο ΑΦΜ 449470347 (Ιωάννης Κωνσταντίνου) είναι ο farmer που δημιουργεί ο driven
// lifecycle (tests/harness — compliant citizen, register → entitlements → ΕΑΕ →
// payment order): 3 LPIS αγροτεμάχια = 54.12 ha → 54 δικαιώματα, ίδιο ΑΦΜ που
// επαληθεύει και το tests/integration/entitlement_flow_test.go απευθείας στο
// CouchDB. Αν αλλάξει ο driven farmer, ενημέρωσε ΚΑΙ τα δύο.
const SEEDED_FARMER_ID = 'farmer_449470347'
const SEEDED_AFM = '449470347'
const EXPECTED_ENTITLEMENTS = 54

async function mockWalletUnlocked(page: import('@playwright/test').Page) {
  await page.addInitScript(
    ({ farmerId }) => {
      ;(window as unknown as Record<string, unknown>).opekepeWallet = true
      window.addEventListener('message', (event: MessageEvent) => {
        const d = event.data as { type?: string; requestId?: string }
        // GET_STATUS drives the lock/enroll mirror (WalletSync → RequireSession).
        if (d?.type === 'OPEKEPE_GET_STATUS') {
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
          return
        }
        // GET_CERT is now awaited by WalletSync before it flips `walletChecked`
        // (it re-hydrates the public cert into the store after a fresh browser).
        // Without answering it the app would block on the 30s call-timeout and sit
        // on the global spinner — so answer with a placeholder public cert (this
        // dashboard render never signs, so the cert value is irrelevant here).
        if (d?.type === 'OPEKEPE_GET_CERT') {
          window.postMessage(
            {
              type: 'OPEKEPE_GET_CERT_RESPONSE',
              requestId: d.requestId,
              payload: { success: true, cert: '-----BEGIN CERTIFICATE-----\nMOCK\n-----END CERTIFICATE-----', farmerId, mspId: 'FarmersMSP' },
            },
            '*',
          )
          return
        }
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
    // MOCK_MODE) — το ίδιο FARMER::449470347 doc που διαβάζει και το integration
    // suite απευθείας από το CouchDB.
    // The dashboard heading first shows the ΑΦΜ, then swaps to the name once the
    // GET /api/farmer/profile react-query resolves — allow for that fetch.
    await expect(page.getByRole('heading', { name: /Ιωάννης Κωνσταντίνου/ })).toBeVisible({ timeout: 15_000 })
    // Ίδιο ΑΦΜ εμφανίζεται και στο sidebar/header — στοχεύουμε το συγκεκριμένο
    // greeting block κάτω από τον τίτλο (μοναδικό: περιέχει και την κατηγορία).
    await expect(page.getByText(`ΑΦΜ ${SEEDED_AFM} · Επαγγελματίας γεωργός`)).toBeVisible({ timeout: 15_000 })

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

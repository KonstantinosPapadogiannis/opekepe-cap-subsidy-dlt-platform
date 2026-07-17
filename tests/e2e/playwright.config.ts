import { defineConfig, devices } from '@playwright/test'

// Χρησιμοποιεί το root tests/package.json — @playwright/test εγκαθίσταται μία
// φορά εκεί, όχι ξανά μέσα στο e2e/. Στοχεύει το ήδη σηκωμένο dev stack
// (tests/harness/stack.sh up), ΔΕΝ ξεκινάει δικό του webServer — το farmer
// portal εδώ είναι ένα ολόκληρο Docker Compose stack (backend + Fabric peer +
// CouchDB), όχι κάτι που ξεκινάει με ένα `npm run dev`.
export default defineConfig({
  testDir: './specs',
  timeout: 30_000,
  fullyParallel: true,
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: process.env.OPEKEPE_TEST_FARMER_PORTAL_URL ?? 'http://localhost:8181',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
  ],
})

import { type Page, expect } from '@playwright/test'

// Seeded demo staff per org realm (deploy/keycloak/realms/*.json). The org portals
// run in real-backend mode (commit ea985a7), so E2E drives the REAL Keycloak login
// form — no MOCK_MODE bypass — with these credentials. Password convention: <org>2026.
// Verified against deploy/keycloak/realms/*.json (one seeded staff account per org).
export const STAFF: Record<string, { username: string; password: string; role: string }> = {
  opekepe: { username: 'm.papadaki', password: 'opekepe2026', role: 'OFFICER' },
  aade: { username: 'e.nikolaou', password: 'aade2026', role: 'OFFICER' },
  regional: { username: 'd.makris', password: 'regional2026', role: 'OFFICER' },
  ministry: { username: 'k.dimou', password: 'ministry2026', role: 'OFFICER' },
  bank: { username: 'v.theodorou', password: 'bank2026', role: 'OFFICER' },
  observer: { username: 'l.rossi', password: 'observer2026', role: 'AUDITOR' },
}

// loginAs navigates to the portal root (which, in real-backend mode, redirects to
// the org's Keycloak realm), fills the standard Keycloak login form, and waits to
// land back on the portal. The Keycloak form field ids (#username/#password/
// #kc-login) are stable across Keycloak versions.
export async function loginAs(page: Page, org: keyof typeof STAFF): Promise<void> {
  const creds = STAFF[org]
  if (!creds) throw new Error(`no seeded staff for org ${org}`)

  await page.goto('/')

  // The org portals show their own intranet login page with a button that starts
  // the Keycloak redirect (they do NOT auto-redirect). Click it if present.
  const startBtn = page.getByRole('button', { name: /Σύνδεση μέσω εσωτερικού δικτύου/ })
  if (await startBtn.isVisible({ timeout: 10_000 }).catch(() => false)) {
    await startBtn.click()
  }

  // Now the real Keycloak login form (#username/#password/#kc-login — stable ids).
  const username = page.locator('#username')
  if (await username.isVisible({ timeout: 15_000 }).catch(() => false)) {
    await username.fill(creds.username)
    await page.locator('#password').fill(creds.password)
    await page.locator('#kc-login, [type="submit"]').first().click()
  }

  // Back on the portal, authenticated (the intranet login button is gone).
  await expect(page.getByRole('button', { name: /Σύνδεση μέσω εσωτερικού δικτύου/ }))
    .toHaveCount(0, { timeout: 20_000 })
}

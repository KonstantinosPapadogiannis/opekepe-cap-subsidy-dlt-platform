import { defineConfig, devices } from '@playwright/test'

// Targets the already-running dev stack (tests/harness/stack.sh up) — this does NOT
// start its own webServer, because each "portal" here is a whole Docker Compose
// stack (backend + Fabric peer + CouchDB), not a `npm run dev`.
//
// One Playwright PROJECT per portal, each scoped to its own specs/<portal>/ folder
// with its own baseURL (dev host-publish port map). Env overrides let a non-default
// deployment retarget any portal without touching this file.
const url = (envKey: string, fallback: string) => process.env[envKey] ?? fallback

const PORTALS = [
  { name: 'farmer', baseURL: url('OPEKEPE_TEST_FARMER_PORTAL_URL', 'http://localhost:8181') },
  { name: 'opekepe', baseURL: url('OPEKEPE_TEST_OPEKEPE_PORTAL_URL', 'http://localhost:8175') },
  { name: 'aade', baseURL: url('OPEKEPE_TEST_AADE_PORTAL_URL', 'http://localhost:8176') },
  { name: 'regional', baseURL: url('OPEKEPE_TEST_REGIONAL_PORTAL_URL', 'http://localhost:8177') },
  { name: 'ministry', baseURL: url('OPEKEPE_TEST_MINISTRY_PORTAL_URL', 'http://localhost:8178') },
  { name: 'bank', baseURL: url('OPEKEPE_TEST_BANK_PORTAL_URL', 'http://localhost:8179') },
  { name: 'observer', baseURL: url('OPEKEPE_TEST_OBSERVER_PORTAL_URL', 'http://localhost:8180') },
]

export default defineConfig({
  testDir: './specs',
  timeout: 30_000,
  fullyParallel: true,
  retries: 0,
  reporter: [['list']],
  use: {
    trace: 'retain-on-failure',
  },
  projects: PORTALS.map((p) => ({
    name: p.name,
    testMatch: `**/specs/${p.name}/**/*.spec.ts`,
    use: { ...devices['Desktop Chrome'], baseURL: p.baseURL },
  })),
})

/**
 * E2E: wallet-extension lock lifecycle (setup → unlock → lock → alarm → restart).
 *
 * Drives the REAL popup + REAL background service worker inside a Chromium profile
 * with the unpacked extension loaded (Playwright's documented pattern for MV3
 * extensions: launchPersistentContext + --load-extension). Every action goes through
 * chrome.runtime.sendMessage exactly like the popup itself, and BUILD_CSR/STORE_CERT
 * are pure local crypto/storage (see background.js) — no backend or Fabric network is
 * needed to reach the "enrolled" state, so this is fully self-contained.
 *
 * Extensions cannot run headless (same constraint in Playwright/Puppeteer/Chrome
 * itself) — this always launches headed.
 *
 * Run: node --experimental-strip-types unit/frontend/wallet-extension/e2e/lock-flow.e2e.ts
 * (from tests/), or `npm run test:e2e:wallet` (see tests/package.json).
 */
import { chromium } from '@playwright/test'
import type { BrowserContext, Page, Worker } from '@playwright/test'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const EXTENSION_PATH = path.resolve(__dirname, '../../../../../frontends/wallet-extension')
const TEST_PASSWORD = 'correct horse battery staple'

let passed = 0
let failed = 0

function assert(cond: unknown, msg: string): asserts cond {
  if (!cond) throw new Error(msg)
}

async function step(label: string, fn: () => Promise<void>) {
  try {
    await fn()
    passed++
    console.log(`  \x1b[32m✓\x1b[0m ${label}`)
  } catch (err) {
    failed++
    console.error(`  \x1b[31m✗\x1b[0m ${label}`)
    console.error(`    ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function getServiceWorker(context: BrowserContext): Promise<Worker> {
  const existing = context.serviceWorkers()[0]
  return existing ?? context.waitForEvent('serviceworker')
}

// Sent from the popup page, not sw.evaluate() — a service worker self-messaging
// chrome.runtime.sendMessage back to its own onMessage listener is flaky/unreliable
// ("Could not establish connection"), whereas popup→background is the real,
// standard message path the extension actually uses in production.
async function sendToBackground(popup: Page, type: string, payload: unknown = null) {
  return popup.evaluate(
    ({ type, payload }) => chrome.runtime.sendMessage({ type, payload }),
    { type, payload },
  )
}

async function launchWithExtension(userDataDir: string) {
  return chromium.launchPersistentContext(userDataDir, {
    headless: false,
    args: [`--disable-extensions-except=${EXTENSION_PATH}`, `--load-extension=${EXTENSION_PATH}`],
  })
}

async function main() {
  const userDataDir = mkdtempSync(path.join(tmpdir(), 'opekepe-wallet-e2e-'))
  console.log(`\nΟΠΕΚΕΠΕ Wallet — lock-flow E2E`)
  console.log(`  extension: ${EXTENSION_PATH}`)
  console.log(`  profile:   ${userDataDir}\n`)

  let context: BrowserContext | undefined
  try {
    context = await launchWithExtension(userDataDir)
    let sw = await getServiceWorker(context)
    const extensionId = sw.url().split('/')[2]
    const popupUrl = `chrome-extension://${extensionId}/popup.html`
    let popup: Page | undefined

    await step('fresh profile: popup shows "not enrolled"', async () => {
      popup = await context!.newPage()
      await popup.goto(popupUrl)
      await popup.waitForSelector('#screen-not-enrolled:not([hidden])', { timeout: 5000 })
    })

    await step('BUILD_CSR generates a key and returns a CSR (pure local crypto, no network)', async () => {
      const res: any = await sendToBackground(popup!, 'BUILD_CSR', { afm: '900000005' })
      assert(res?.success, `BUILD_CSR failed: ${JSON.stringify(res)}`)
      assert(typeof res.csrPEM === 'string' && res.csrPEM.includes('CERTIFICATE REQUEST'), 'missing csrPEM')
    })

    await step('STORE_CERT persists a synthetic test certificate', async () => {
      const res: any = await sendToBackground(popup!, 'STORE_CERT', {
        cert: '-----BEGIN CERTIFICATE-----\nTESTCERT\n-----END CERTIFICATE-----',
        farmerId: '900000005',
        mspId: 'FarmersMSP',
      })
      assert(res?.success, `STORE_CERT failed: ${JSON.stringify(res)}`)
    })

    await step('popup now routes to the setup screen (needsSetup)', async () => {
      await popup!.reload()
      await popup!.waitForSelector('#screen-setup:not([hidden])', { timeout: 5000 })
    })

    await step('submitting one password + confirm unlocks straight into the identity screen', async () => {
      await popup!.fill('#setup-pass', TEST_PASSWORD)
      await popup!.fill('#setup-pass2', TEST_PASSWORD)
      await popup!.click('#btn-setup')
      await popup!.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 5000 })
    })

    await step('while unlocked, SIGN_FABRIC passes the lock gate (fails later on decoding garbage, not on "κλειδωμένο")', async () => {
      const res: any = await sendToBackground(popup!, 'SIGN_FABRIC', { signBytes: btoa('not-real-protobuf'), kind: 'proposal' })
      assert(res?.success === false, 'expected SIGN_FABRIC to fail on garbage bytes')
      assert(!/κλειδωμένο/.test(res.error ?? ''), `expected a decode failure, got the lock gate instead: ${res.error}`)
    })

    await step('clicking "Κλείδωμα" shows the locked screen', async () => {
      await popup!.click('#btn-lock')
      await popup!.waitForSelector('#screen-locked:not([hidden])', { timeout: 5000 })
    })

    await step('CORE FIX: once locked, SIGN_FABRIC is refused — the cached key is actually gone from memory', async () => {
      const res: any = await sendToBackground(popup!, 'SIGN_FABRIC', { signBytes: btoa('anything'), kind: 'proposal' })
      assert(res?.success === false, 'expected SIGN_FABRIC to fail while locked')
      assert(/κλειδωμένο/.test(res.error ?? ''), `expected the lock gate to refuse, got: ${res.error}`)
    })

    await step('a wrong password on the locked screen is rejected and stays locked', async () => {
      await popup!.fill('#unlock-pass', 'definitely the wrong password')
      await popup!.click('#btn-unlock')
      await popup!.waitForSelector('#unlock-error:not([hidden])', { timeout: 5000 })
      const hidden = await popup!.getAttribute('#screen-unlocked', 'hidden')
      assert(hidden !== null, 'a wrong password must not unlock the wallet')
    })

    await step('the correct password unlocks again', async () => {
      await popup!.fill('#unlock-pass', TEST_PASSWORD)
      await popup!.click('#btn-unlock')
      await popup!.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 5000 })
    })

    await step('PROACTIVE AUTO-LOCK: firing the wallet-auto-lock alarm locks the wallet with no user interaction', async () => {
      // Force-reschedule the SAME named alarm touchSession() creates, 1s out, and let
      // the real browser fire it — exercising the actual chrome.alarms.onAlarm
      // listener in background.js, not a simulation of it.
      await sw.evaluate(() => chrome.alarms.create('wallet-auto-lock', { when: Date.now() + 1000 }))
      await popup!.waitForTimeout(2500)
      await popup!.reload()
      await popup!.waitForSelector('#screen-locked:not([hidden])', { timeout: 5000 })
    })

    await step('unlock once more, then close and relaunch the profile (simulating a browser restart)', async () => {
      await popup!.fill('#unlock-pass', TEST_PASSWORD)
      await popup!.click('#btn-unlock')
      await popup!.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 5000 })

      await context!.close()
      context = await launchWithExtension(userDataDir)
      sw = await getServiceWorker(context)
      popup = await context.newPage()
      await popup.goto(popupUrl)
      // Exactly ONE locked screen exists now (the old needs-passphrase/locked split
      // is gone) — a restart always lands here, never on a second/different screen.
      await popup.waitForSelector('#screen-locked:not([hidden])', { timeout: 5000 })
    })

    await step('unlocks correctly after the simulated restart', async () => {
      await popup!.fill('#unlock-pass', TEST_PASSWORD)
      await popup!.click('#btn-unlock')
      await popup!.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 5000 })
    })

    await step('EXPORT_FULL_BACKUP rejects a wrong wallet password (no separate backup secret exists)', async () => {
      const res: any = await sendToBackground(popup!, 'EXPORT_FULL_BACKUP', { password: 'definitely not the wallet password' })
      assert(res?.success === false, 'expected EXPORT_FULL_BACKUP to refuse a wrong password')
    })

    await step('full-backup export (SAME wallet password) + CLEAR_WALLET + import restores the identity and unlocks immediately', async () => {
      const exportRes: any = await sendToBackground(popup!, 'EXPORT_FULL_BACKUP', { password: TEST_PASSWORD })
      assert(exportRes?.success, `EXPORT_FULL_BACKUP failed: ${JSON.stringify(exportRes)}`)

      const clearRes: any = await sendToBackground(popup!, 'CLEAR_WALLET')
      assert(clearRes?.success, `CLEAR_WALLET failed: ${JSON.stringify(clearRes)}`)

      const importRes: any = await sendToBackground(popup!, 'IMPORT_FULL_BACKUP', {
        bundle: exportRes.bundle,
        passphrase: TEST_PASSWORD,
      })
      assert(importRes?.success, `IMPORT_FULL_BACKUP failed: ${JSON.stringify(importRes)}`)
      assert(importRes.farmerId === '900000005', `unexpected restored farmerId: ${importRes.farmerId}`)

      const status: any = await sendToBackground(popup!, 'GET_STATUS')
      assert(status.isEnrolled && status.isLocked === false, `expected unlocked+enrolled after restore, got: ${JSON.stringify(status)}`)
    })
  } finally {
    await context?.close().catch(() => {})
    rmSync(userDataDir, { recursive: true, force: true })
  }

  console.log(`\n${passed} passed, ${failed} failed\n`)
  process.exit(failed > 0 ? 1 : 0)
}

main().catch((err) => {
  console.error('E2E run crashed:', err)
  process.exit(1)
})

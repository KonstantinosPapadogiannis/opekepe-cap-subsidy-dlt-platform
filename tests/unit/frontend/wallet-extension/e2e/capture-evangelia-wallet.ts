/**
 * Chapter 5 figures: real ΟΠΕΚΕΠΕ Wallet UI for Ευαγγελία Αντωνίου (ΑΦΜ 900000392).
 * Tab mode so the password form is never cropped; clip to the card so Word can
 * scale the UI to page width (not a 380×720 postage stamp, not a 1440×900 desert).
 * deviceScaleFactor 3 for print. No Fabric. Headed Chromium + unpacked extension.
 *
 * From tests/: npm run test:e2e:wallet:capture-evangelia
 */
import { chromium } from '@playwright/test'
import type { BrowserContext, Page, Worker } from '@playwright/test'
import { mkdirSync, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const EXTENSION_PATH = path.resolve(__dirname, '../../../../../frontends/wallet-extension')
const OUT = '/home/papadooo/Documents/chapter8-screenshots/wallet-evangelia'
const AFM = '900000392'
const PASS = 'Evangelia392!'
const VIEWPORT = { width: 1440, height: 900 } as const
const CARD_PAD = 36

async function getServiceWorker(context: BrowserContext): Promise<Worker> {
  const existing = context.serviceWorkers()[0]
  return existing ?? context.waitForEvent('serviceworker')
}

async function sendToBackground(popup: Page, type: string, payload: unknown = null) {
  return popup.evaluate(
    ({ type, payload }) => chrome.runtime.sendMessage({ type, payload }),
    { type, payload },
  )
}

async function dress(page: Page) {
  await page.addStyleTag({
    content: `
      * { caret-color: transparent !important; }
      html, body { scrollbar-width: none !important; }
      body.tab-mode {
        padding: 48px 0 64px !important;
        min-height: 0 !important;
        height: auto !important;
        align-items: flex-start !important;
      }
      body.tab-mode .app-header,
      body.tab-mode .app-body { width: 420px !important; }
      body.tab-mode .app-body {
        flex: 0 0 auto !important;
        height: auto !important;
      }
    `,
  })
}

async function settle(page: Page) {
  await page.evaluate(() => {
    const el = document.activeElement
    if (el instanceof HTMLElement) el.blur()
  })
  await page.waitForTimeout(120)
}

async function fitCard(page: Page) {
  await page.setViewportSize(VIEWPORT)
  await settle(page)
  const needed = await page.evaluate((pad) => {
    const h = document.querySelector('.app-header')
    const b = document.querySelector('.app-body')
    if (!h || !b) return 900
    const top = h.getBoundingClientRect().top + window.scrollY
    const bottom = b.getBoundingClientRect().bottom + window.scrollY
    return Math.ceil(bottom - top + pad * 2 + 80)
  }, CARD_PAD)
  await page.setViewportSize({ width: VIEWPORT.width, height: Math.max(VIEWPORT.height, needed) })
  await page.evaluate(() => {
    document.querySelector('.app-header')?.scrollIntoView({ block: 'start' })
  })
  await page.waitForTimeout(80)
}

async function shot(page: Page, name: string) {
  await fitCard(page)
  const dest = path.join(OUT, name)
  const clip = await page.evaluate((pad) => {
    const h = document.querySelector('.app-header')
    const b = document.querySelector('.app-body')
    if (!h || !b) throw new Error('wallet card missing')
    const hr = h.getBoundingClientRect()
    const br = b.getBoundingClientRect()
    return {
      x: Math.max(0, hr.left - pad),
      y: Math.max(0, hr.top - pad),
      width: Math.ceil(hr.width + pad * 2),
      height: Math.ceil(br.bottom - hr.top + pad * 2),
    }
  }, CARD_PAD)
  await page.screenshot({
    path: dest,
    type: 'png',
    animations: 'disabled',
    caret: 'hide',
    clip,
    scale: 'device',
  })
  const { size } = statSync(dest)
  console.log('saved', dest, `${clip.width}x${clip.height} css, ${size}b`)
  if (size < 20_000) throw new Error(`screenshot too small: ${name}`)
}

async function main() {
  mkdirSync(OUT, { recursive: true })
  const userDataDir = mkdtempSync(path.join(tmpdir(), 'wallet-eva-'))
  let context: BrowserContext | undefined
  try {
    context = await chromium.launchPersistentContext(userDataDir, {
      headless: false,
      viewport: VIEWPORT,
      deviceScaleFactor: 3,
      acceptDownloads: true,
      colorScheme: 'dark',
      args: [
        `--disable-extensions-except=${EXTENSION_PATH}`,
        `--load-extension=${EXTENSION_PATH}`,
        '--hide-scrollbars',
      ],
    })
    const sw = await getServiceWorker(context)
    const extensionId = sw.url().split('/')[2]
    const popupUrl = `chrome-extension://${extensionId}/popup.html`

    const popup = context.pages()[0] ?? (await context.newPage())
    await popup.setViewportSize(VIEWPORT)
    await popup.goto(`${popupUrl}?ctx=tab`, { waitUntil: 'domcontentloaded' })
    await popup.waitForFunction(() => document.body.classList.contains('tab-mode'))
    await dress(popup)
    await popup.waitForTimeout(250)
    await popup.waitForSelector('#screen-not-enrolled:not([hidden])', { timeout: 8000 })
    await shot(popup, '01-popup-keni-tautotita.png')

    const csr: any = await sendToBackground(popup, 'BUILD_CSR', { afm: AFM })
    if (!csr?.success) throw new Error(`BUILD_CSR ${JSON.stringify(csr)}`)
    const store: any = await sendToBackground(popup, 'STORE_CERT', {
      cert: '-----BEGIN CERTIFICATE-----\nTESTCERT-EVANGELIA\n-----END CERTIFICATE-----',
      farmerId: AFM,
      mspId: 'FarmersMSP',
    })
    if (!store?.success) throw new Error(`STORE_CERT ${JSON.stringify(store)}`)

    await popup.goto(`${popupUrl}?ctx=tab`, { waitUntil: 'domcontentloaded' })
    await popup.waitForFunction(() => document.body.classList.contains('tab-mode'))
    await dress(popup)
    await popup.waitForSelector('#screen-setup:not([hidden])', { timeout: 8000 })
    await popup.waitForSelector('#btn-setup', { state: 'visible' })
    await shot(popup, '02-orismos-kodikou-pin-adeio.png')

    await popup.fill('#setup-pass', PASS)
    await popup.fill('#setup-pass2', PASS)
    await shot(popup, '03-orismos-kodikou-pin-simpliromeno.png')
    await popup.click('#btn-setup')
    await popup.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 8000 })
    await popup.waitForFunction(() => document.getElementById('v-farmer')?.textContent?.includes('900000392'))
    await shot(popup, '04-xekleidomeno-afm-evangelia.png')

    await popup.click('#btn-backup-toggle')
    await popup.waitForSelector('#backup-export-form:not([hidden])')
    await popup.locator('#btn-backup-export').scrollIntoViewIfNeeded()
    await shot(popup, '05-antigrafo-asfaleias-forma.png')
    await popup.fill('#backup-export-pass', PASS)

    const [download] = await Promise.all([
      popup.waitForEvent('download', { timeout: 15_000 }),
      popup.click('#btn-backup-export'),
    ])
    const backupPath = path.join(OUT, `opekepe-wallet-backup-${AFM}.json`)
    await download.saveAs(backupPath)
    await popup.waitForTimeout(400)
    await shot(popup, '06-antigrafo-asfaleias-oloklirothike.png')

    await popup.click('#btn-lock')
    await popup.waitForSelector('#screen-locked:not([hidden])', { timeout: 8000 })
    await popup.waitForSelector('#btn-unlock', { state: 'visible' })
    await shot(popup, '07-kleidomeno-pin.png')
    await popup.fill('#unlock-pass', PASS)
    await shot(popup, '08-kleidomeno-pin-simpliromeno.png')
    await popup.click('#btn-unlock')
    await popup.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 8000 })
    await shot(popup, '09-xekleidoma-meta-to-pin.png')

    const wiped: any = await sendToBackground(popup, 'CLEAR_WALLET')
    if (!wiped?.success) throw new Error(`CLEAR_WALLET ${JSON.stringify(wiped)}`)

    await popup.goto(`${popupUrl}?ctx=tab&view=restore`, { waitUntil: 'domcontentloaded' })
    await popup.waitForFunction(() => document.body.classList.contains('tab-mode'))
    await dress(popup)
    await popup.waitForSelector('#screen-not-enrolled:not([hidden])', { timeout: 8000 })
    await popup.waitForSelector('#restore-form:not([hidden])', { timeout: 5000 })
    await popup.locator('#btn-restore').scrollIntoViewIfNeeded()
    await shot(popup, '10-epanafora-forma-adeia.png')
    await popup.locator('#restore-file').setInputFiles(backupPath)
    await popup.waitForTimeout(200)
    await shot(popup, '11-epanafora-arxeio-epilegmeno.png')
    await popup.fill('#restore-pass', PASS)
    await shot(popup, '12-epanafora-kodikos-simpliromenos.png')
    await popup.click('#btn-restore')
    await popup.waitForSelector('#screen-unlocked:not([hidden])', { timeout: 12_000 })
    await popup.waitForFunction(() => document.getElementById('v-farmer')?.textContent?.includes('900000392'))
    await popup.waitForTimeout(300)
    await shot(popup, '13-epanafora-oloklirothike-afm.png')

    writeFileSync(
      path.join(OUT, 'README.txt'),
      `Wallet Ευαγγελία Αντωνίου ΑΦΜ ${AFM} — πραγματικό UI επέκτασης (tab mode)
====================================================================
Κάρτα 420px + περιθώριο, deviceScaleFactor 3. Ολόκληρη φόρμα κωδικού, χωρίς κοπή.
Όχι 380×720. Όχι seed phrase. Αντίγραφο = κρυπτογραφημένο JSON.

01 κενή ταυτότητα
02 ορισμός κωδικού (άδειο, ολόκληρη φόρμα + κουμπί Αποθήκευση)
03 ορισμός κωδικού (συμπληρωμένο)
04 ξεκλείδωτο, ΑΦΜ 900000392
05 φόρμα πλήρους αντιγράφου
06 λήψη αντιγράφου ολοκληρώθηκε (+ opekepe-wallet-backup-900000392.json)
07 κλειδωμένο
08 κλειδωμένο με κωδικό συμπληρωμένο
09 ξεκλείδωμα
10 επαναφορά (κενή φόρμα)
11 αρχείο .json επιλεγμένο
12 κωδικός επαναφοράς συμπληρωμένος
13 ταυτότητα επανήλθε, ίδιο ΑΦΜ

Πιστοποιητικό συνθετικό (STORE_CERT) — UI και ΑΦΜ, όχι CA παραγωγής.
`,
    )
    console.log('OK', OUT)
  } finally {
    await context?.close()
    rmSync(userDataDir, { recursive: true, force: true })
  }
}

main().catch((err) => {
  console.error(err)
  process.exit(1)
})

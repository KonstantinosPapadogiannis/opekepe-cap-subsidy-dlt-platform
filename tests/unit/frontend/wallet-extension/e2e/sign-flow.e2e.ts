/**
 * E2E: wallet-extension SIGN_FABRIC verification gate + protobuf fail-closed hardening.
 *
 * Companion to lock-flow.e2e.ts. Drives the REAL background service worker inside a
 * headed Chromium profile with the unpacked extension loaded, and feeds SIGN_FABRIC
 * realistic, hand-built Fabric proposals through chrome.runtime.sendMessage — exactly
 * the path the farmer-portal uses. This exercises the ACTUAL protobuf.js decoder (incl.
 * the fail-closed duplicate-singular-field hardening) and the handleSignFabric gate
 * running in a real browser, not a jsdom/node shim.
 *
 * The happy-path case also verifies the returned signature against the wallet's own
 * exported public key (Node crypto) — proof the whole decode→gate→sign chain is live.
 *
 * Run: node --experimental-strip-types unit/frontend/wallet-extension/e2e/sign-flow.e2e.ts  (from tests/)
 */
import { chromium } from '@playwright/test'
import type { BrowserContext, Page, Worker } from '@playwright/test'
import { verify as nodeVerify, createPublicKey } from 'node:crypto'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const EXTENSION_PATH = path.resolve(__dirname, '../../../../../frontends/wallet-extension')
const PASSWORD = 'correct horse battery staple'
const AFM = '900000005'
const WALLET_CERT = '-----BEGIN CERTIFICATE-----\nWALLETIDENTITYAAAA\n-----END CERTIFICATE-----'
const FOREIGN_CERT = '-----BEGIN CERTIFICATE-----\nSOMEONEELSEBBBB\n-----END CERTIFICATE-----'
const REGISTER_FN = 'ApplicationContract:RegisterApplication'

let passed = 0
let failed = 0
function assert(cond: unknown, msg: string): asserts cond { if (!cond) throw new Error(msg) }
async function step(label: string, fn: () => Promise<void>) {
  try { await fn(); passed++; console.log(`  \x1b[32m✓\x1b[0m ${label}`) }
  catch (err) { failed++; console.error(`  \x1b[31m✗\x1b[0m ${label}`); console.error(`    ${err instanceof Error ? err.message : String(err)}`) }
}

// ── protobuf wire writer (Node side; only base64 crosses into the page) ──
const enc = new TextEncoder()
function encVarint(n: number): Uint8Array {
  let v = BigInt(n); const out: number[] = []
  do { let b = Number(v & 0x7fn); v >>= 7n; if (v > 0n) b |= 0x80; out.push(b) } while (v > 0n)
  return Uint8Array.from(out)
}
function cat(ps: Uint8Array[]): Uint8Array {
  const t = ps.reduce((n, p) => n + p.length, 0); const o = new Uint8Array(t); let i = 0
  for (const p of ps) { o.set(p, i); i += p.length } return o
}
const tag = (f: number, w: number) => encVarint((f << 3) | w)
const bf = (f: number, b: Uint8Array) => cat([tag(f, 2), encVarint(b.length), b])
const sf = (f: number, s: string) => bf(f, enc.encode(s))
const vf = (f: number, n: number) => cat([tag(f, 0), encVarint(n)])

function buildProposal(o: { mspId?: string; certPEM?: string; fn?: string; appJSON?: string; dupChannelId?: boolean } = {}): string {
  const { mspId = 'FarmersMSP', certPEM = WALLET_CERT, fn = REGISTER_FN, appJSON = `{"farmerId":"${AFM}"}`, dupChannelId = false } = o
  const chParts = [vf(1, 3), sf(4, 'mychannel')]
  if (dupChannelId) chParts.push(sf(4, 'EVIL-CHANNEL')) // duplicate singular field 4 → must be refused
  chParts.push(sf(5, 'tx-abc'))
  const ch = cat(chParts)
  const si = cat([sf(1, mspId), sf(2, certPEM)])
  const header = cat([bf(1, ch), bf(2, bf(1, si))])
  const ccInput = cat([bf(1, enc.encode(fn)), bf(1, enc.encode(appJSON))])
  const ccSpec = cat([bf(2, sf(2, 'subsidy-chaincode')), bf(3, ccInput)])
  const proposal = cat([bf(1, header), bf(2, bf(1, bf(1, ccSpec)))])
  return Buffer.from(proposal).toString('base64')
}

async function getServiceWorker(context: BrowserContext): Promise<Worker> {
  return context.serviceWorkers()[0] ?? context.waitForEvent('serviceworker')
}
async function send(popup: Page, type: string, payload: unknown = null) {
  return popup.evaluate(({ type, payload }) => chrome.runtime.sendMessage({ type, payload }), { type, payload })
}

async function main() {
  const userDataDir = mkdtempSync(path.join(tmpdir(), 'opekepe-wallet-sign-e2e-'))
  console.log(`\nΟΠΕΚΕΠΕ Wallet — sign-flow E2E`)
  console.log(`  extension: ${EXTENSION_PATH}\n`)

  let context: BrowserContext | undefined
  try {
    context = await chromium.launchPersistentContext(userDataDir, {
      headless: false,
      args: [`--disable-extensions-except=${EXTENSION_PATH}`, `--load-extension=${EXTENSION_PATH}`],
    })
    const sw = await getServiceWorker(context)
    const extensionId = sw.url().split('/')[2]
    const popup = await context.newPage()
    await popup.goto(`chrome-extension://${extensionId}/popup.html`)

    // ── enrollment (real crypto, no network) ──
    await step('enroll: BUILD_CSR + SET_PASSWORD + STORE_CERT', async () => {
      assert((await send(popup, 'BUILD_CSR', { afm: AFM }) as any)?.success, 'BUILD_CSR failed')
      assert((await send(popup, 'SET_PASSWORD', { password: PASSWORD }) as any)?.success, 'SET_PASSWORD failed')
      assert((await send(popup, 'STORE_CERT', { cert: WALLET_CERT, farmerId: AFM, mspId: 'FarmersMSP' }) as any)?.success, 'STORE_CERT failed')
    })

    // ── HAPPY PATH: valid proposal signs, and the signature genuinely verifies ──
    await step('valid self-consistent proposal → signs, and the DER signature verifies against the wallet key', async () => {
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({}), kind: 'proposal' })
      assert(res?.success, `expected success, got ${JSON.stringify(res)}`)
      assert(res.decoded?.farmerId === AFM && res.decoded?.fn === REGISTER_FN, `unexpected decoded: ${JSON.stringify(res.decoded)}`)

      const ks: any = await send(popup, 'EXPORT_KEYSTORE')
      const pubPEM = ks.keystore.publicKeyPEM as string
      const pubKeyObj = createPublicKey(pubPEM)
      const proposalBytes = Buffer.from(buildProposal({}), 'base64')
      const ok = nodeVerify('sha256', proposalBytes, { key: pubKeyObj, dsaEncoding: 'der' }, Buffer.from(res.signature, 'base64'))
      assert(ok, 'returned signature did NOT verify against the wallet public key')
    })

    // ── GATE: each rejection branch, real background.js ──
    await step('REJECT: creator MSP is not FarmersMSP (org impersonation)', async () => {
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({ mspId: 'OpekepeMSP' }), kind: 'proposal' })
      assert(res?.success === false && /unexpected proposal MSP/.test(res.error), `got ${JSON.stringify(res)}`)
    })
    await step('REJECT: creator cert is not this wallet (substituted identity)', async () => {
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({ certPEM: FOREIGN_CERT }), kind: 'proposal' })
      assert(res?.success === false && /creator is not this wallet/.test(res.error), `got ${JSON.stringify(res)}`)
    })
    await step('REJECT: unexpected chaincode function (Cancel instead of Register)', async () => {
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({ fn: 'ApplicationContract:CancelApplication' }), kind: 'proposal' })
      assert(res?.success === false && /unexpected chaincode function/.test(res.error), `got ${JSON.stringify(res)}`)
    })
    await step('REJECT: filing for a DIFFERENT ΑΦΜ than the enrolled identity', async () => {
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({ appJSON: '{"farmerId":"800000999"}' }), kind: 'proposal' })
      assert(res?.success === false && /does not match the enrolled identity/.test(res.error), `got ${JSON.stringify(res)}`)
    })

    // ── THE CHANGE UNDER TEST: protobuf fail-closed on a duplicated singular field ──
    await step('REJECT (hardening): duplicated channel_id (parser differential) → "ambiguous protobuf message"', async () => {
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({ dupChannelId: true }), kind: 'proposal' })
      assert(res?.success === false, `expected refusal, got ${JSON.stringify(res)}`)
      assert(/ambiguous protobuf message: singular field 4/.test(res.error), `expected the fail-closed error, got: ${res.error}`)
    })

    // ── lock gate still refuses everything ──
    await step('REJECT: once locked, even a perfectly valid proposal is refused', async () => {
      assert((await send(popup, 'LOCK_WALLET') as any)?.success, 'LOCK_WALLET failed')
      const res: any = await send(popup, 'SIGN_FABRIC', { signBytes: buildProposal({}), kind: 'proposal' })
      assert(res?.success === false && /κλειδωμένο/.test(res.error), `got ${JSON.stringify(res)}`)
    })
  } finally {
    await context?.close().catch(() => {})
    rmSync(userDataDir, { recursive: true, force: true })
  }

  console.log(`\n${passed} passed, ${failed} failed\n`)
  process.exit(failed > 0 ? 1 : 0)
}

main().catch((err) => { console.error('E2E run crashed:', err); process.exit(1) })

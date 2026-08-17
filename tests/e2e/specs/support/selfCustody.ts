import { execSync } from 'node:child_process'
import type { Page, APIRequestContext } from '@playwright/test'

// Shared self-custody E2E helpers for the farmer portal (:8181, live real-backend
// mode) — real Taxisnet OAuth, real Mailpit-delivered enrollment secret, and a
// REAL P-256 wallet mock (ECDSA keypair generated in-page, CSR built and Fabric
// proposals/transactions signed with actual Web Crypto — only the extension's
// window.postMessage bridge is mocked, not the cryptography). Mirrors
// frontends/wallet-extension/src/der.js exactly (low-S DER normalisation, PKCS#10
// CSR assembled by hand) since that file cannot be imported into a page context.
//
// IMPORTANT: installWalletMock must be called before any navigation that could
// reload the document (page.goto). The mock's keypair lives in page-JS memory;
// react-router client-side navigate() calls preserve it, a hard reload does not.
// After enrollment, navigate onward via UI clicks (links/buttons), never goto().

const OPEKEPE_API = 'http://localhost:8090'
const KEYCLOAK_URL = 'http://localhost:8080'
const MAILPIT_API = 'http://localhost:8025'

export interface Citizen {
  afm: string
  password: string
  name: string
  birthYear: string
}

// resetRegistration removes the citizen's registration row so submitting tests are
// repeatable (adapted verbatim from onboarding.spec.ts). Best-effort: if docker
// isn't reachable the test still runs and tolerates an "already registered" outcome.
export function resetRegistration(afm: string): boolean {
  try {
    execSync(
      `docker exec opekepe-db-1 psql -U opekepe -d opekepe -c "DELETE FROM registration_requests WHERE afm='${afm}'"`,
      { stdio: 'ignore', timeout: 15_000 },
    )
    return true
  } catch {
    return false
  }
}

// taxisnetLogin drives the REAL PKCE OAuth login against the Taxisnet mock and lands
// on /register/application (adapted verbatim from onboarding.spec.ts).
export async function taxisnetLogin(page: Page, afm: string, password: string): Promise<void> {
  await page.goto('/register') // auto-starts startTaxisnetLogin() → redirect to :8182
  await page.locator('input[name="afm"]').waitFor({ state: 'visible', timeout: 15_000 })
  await page.locator('input[name="afm"]').fill(afm)
  await page.locator('input[name="password"]').fill(password)
  await page.locator('button[type="submit"], input[type="submit"]').first().click()
  await page.waitForURL('**/register/application', { timeout: 20_000 })
}

// fetchEnrollmentSecret polls Mailpit for the "registration approved" email and
// extracts the one-time enrollment secret ("Κωδικός (μία χρήση): tmp-xxxxxxxx").
export async function fetchEnrollmentSecret(
  request: APIRequestContext,
  afm: string,
  timeoutMs = 20_000,
): Promise<string> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const listRes = await request.get(`${MAILPIT_API}/api/v1/messages?limit=25`)
    if (listRes.ok()) {
      const list = (await listRes.json()) as { messages: Array<{ ID: string; Subject: string; Snippet: string }> }
      const hit = list.messages.find(
        (m) => m.Subject.includes('Εγκρίθηκε η αίτηση εγγραφής') && m.Snippet.includes(afm),
      )
      if (hit) {
        const msgRes = await request.get(`${MAILPIT_API}/api/v1/message/${hit.ID}`)
        const msg = (await msgRes.json()) as { Text: string }
        const m = /Κωδικός \(μία χρήση\):\s*(\S+)/.exec(msg.Text)
        if (m) return m[1]
      }
    }
    await new Promise((r) => setTimeout(r, 800))
  }
  throw new Error(`enrollment secret email for ΑΦΜ ${afm} not found in Mailpit within ${timeoutMs}ms`)
}

// installWalletMock injects a REAL ECDSA P-256 wallet into the page: it answers the
// exact window.postMessage protocol frontends/farmer-portal/src/api/wallet.ts speaks
// (OPEKEPE_GET_STATUS / OPEKEPE_BUILD_CSR / OPEKEPE_STORE_CERT / OPEKEPE_GET_CERT /
// OPEKEPE_SIGN_FABRIC / OPEKEPE_IS_UNLOCKED), sets window.opekepeWallet (the presence
// flag frontends/wallet-extension/inject.js sets — isWalletInstalled() checks it) and
// fires 'opekepe-wallet-ready'. Crypto logic is der.js inlined verbatim (P-256
// keygen, low-S DER signature normalisation, hand-built PKCS#10 CSR).
export async function installWalletMock(page: Page): Promise<void> {
  await page.addInitScript(() => {
    // ── der.js, inlined (Web Crypto only, no chrome.* / extension deps) ──────
    const N = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n
    const HALF_N = N >> 1n

    function encodeLen(n: number): number[] {
      if (n < 0x80) return [n]
      const bytes: number[] = []
      let v = n
      while (v > 0) {
        bytes.unshift(v & 0xff)
        v >>= 8
      }
      return [0x80 | bytes.length, ...bytes]
    }
    function tlv(tag: number, content: Uint8Array): Uint8Array {
      return Uint8Array.from([tag, ...encodeLen(content.length), ...content])
    }
    function concat(parts: Uint8Array[]): Uint8Array {
      const total = parts.reduce((n, p) => n + p.length, 0)
      const out = new Uint8Array(total)
      let o = 0
      for (const p of parts) {
        out.set(p, o)
        o += p.length
      }
      return out
    }
    const seq = (...parts: Uint8Array[]) => tlv(0x30, concat(parts))
    const set = (...parts: Uint8Array[]) => tlv(0x31, concat(parts))
    const utf8 = (s: string) => tlv(0x0c, new TextEncoder().encode(s))
    function integer(be: Uint8Array): Uint8Array {
      let i = 0
      while (i < be.length - 1 && be[i] === 0) i++
      let body = be.slice(i)
      if (body[0] & 0x80) body = Uint8Array.from([0x00, ...body])
      return tlv(0x02, body)
    }
    function bigToBytes(v: bigint, length: number): Uint8Array {
      const out = new Uint8Array(length)
      for (let i = length - 1; i >= 0; i--) {
        out[i] = Number(v & 0xffn)
        v >>= 8n
      }
      return out
    }
    const OID_COMMON_NAME = Uint8Array.from([0x06, 0x03, 0x55, 0x04, 0x03])
    const ALG_ECDSA_SHA256 = Uint8Array.from([
      0x30, 0x0a, 0x06, 0x08, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x02,
    ])

    function rawSigToDer(raw: ArrayBuffer): Uint8Array {
      const sig = new Uint8Array(raw)
      const rBytes = sig.slice(0, 32)
      let sVal = 0n
      for (const b of sig.slice(32, 64)) sVal = (sVal << 8n) | BigInt(b)
      if (sVal > HALF_N) sVal = N - sVal
      return seq(integer(rBytes), integer(bigToBytes(sVal, 32)))
    }
    function toB64(bytes: Uint8Array): string {
      let s = ''
      for (const b of bytes) s += String.fromCharCode(b)
      return btoa(s)
    }
    function toPEM(der: Uint8Array, label: string): string {
      const b64 = toB64(der).match(/.{1,64}/g)?.join('\n') ?? ''
      return `-----BEGIN ${label}-----\n${b64}\n-----END ${label}-----`
    }
    async function buildCSR(keyPair: CryptoKeyPair, commonName: string): Promise<string> {
      const spki = new Uint8Array(await crypto.subtle.exportKey('spki', keyPair.publicKey))
      const subject = seq(set(seq(OID_COMMON_NAME, utf8(commonName))))
      const version = integer(Uint8Array.from([0x00]))
      const attributes = Uint8Array.from([0xa0, 0x00])
      const certificationRequestInfo = seq(version, subject, spki, attributes)
      const rawSig = await crypto.subtle.sign(
        { name: 'ECDSA', hash: { name: 'SHA-256' } },
        keyPair.privateKey,
        certificationRequestInfo,
      )
      const signature = tlv(0x03, Uint8Array.from([0x00, ...rawSigToDer(rawSig)]))
      const csr = seq(certificationRequestInfo, ALG_ECDSA_SHA256, signature)
      return toPEM(csr, 'CERTIFICATE REQUEST')
    }
    async function signFabric(privateKey: CryptoKey, message: Uint8Array): Promise<string> {
      const raw = await crypto.subtle.sign({ name: 'ECDSA', hash: { name: 'SHA-256' } }, privateKey, message)
      return toB64(rawSigToDer(raw))
    }
    function b64ToBytes(b64: string): Uint8Array {
      const bin = atob(b64)
      const out = new Uint8Array(bin.length)
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
      return out
    }

    // ── mock wallet state (page-JS memory — survives client-side nav only) ───
    let keyPair: CryptoKeyPair | null = null
    let storedCert: string | null = null
    let storedFarmerId: string | null = null
    let storedMspId: string | null = null

    // Presence flag: mirrors frontends/wallet-extension/inject.js exactly —
    // isWalletInstalled() in api/wallet.ts checks window.opekepeWallet.
    ;(window as unknown as Record<string, unknown>).opekepeWallet = Object.freeze({
      version: '1.0.0-e2e-mock',
      provider: 'OPEKEPE-Wallet-Extension',
    })
    window.dispatchEvent(new CustomEvent('opekepe-wallet-ready', { detail: { version: '1.0.0-e2e-mock' } }))

    window.addEventListener('message', (event: MessageEvent) => {
      if (event.source !== window) return
      const d = event.data as { type?: string; payload?: unknown; requestId?: string }
      if (!d?.type || !d.type.startsWith('OPEKEPE_') || d.type.endsWith('_RESPONSE')) return

      const reply = (payload: Record<string, unknown>) =>
        window.postMessage({ type: `${d.type}_RESPONSE`, requestId: d.requestId, payload }, '*')

      ;(async () => {
        try {
          switch (d.type) {
            case 'OPEKEPE_GET_STATUS': {
              reply({
                success: true,
                isEnrolled: !!storedCert,
                isLocked: false,
                needsSetup: false,
                farmerId: storedFarmerId,
                mspId: storedMspId,
                // ΧΩΡΙΣ ΑΥΤΑ ΤΑ ΔΥΟ ΠΕΔΙΑ ΤΟ E2E ΕΒΓΑΖΕ ΛΑΘΟΣ ΔΙΑΓΝΩΣΗ.
                //
                // Η πύλη (api/session.ts) ξεχωρίζει «παλιά επέκταση» από «σφάλμα
                // διακομιστή» ΜΟΝΟ από την παρουσία του `capabilities`. Όσο το mock
                // δεν το έστελνε, η αποτυχία του SIGN_SESSION έπεφτε στον κλάδο
                // `stale-extension` και η σελίδα ζητούσε από τον χρήστη να πατήσει
                // «Reload» σε μια επέκταση που ήταν μια χαρά — δηλαδή το test
                // κατηγορούσε τον κώδικα παραγωγής για δικό του κενό.
                version: '1.0.0-e2e-mock',
                capabilities: ['SIGN_FABRIC', 'SIGN_SESSION'],
              })
              break
            }
            case 'OPEKEPE_IS_UNLOCKED': {
              reply({ success: true, unlocked: true })
              break
            }
            case 'OPEKEPE_BUILD_CSR': {
              const { afm } = d.payload as { afm: string }
              keyPair = (await crypto.subtle.generateKey(
                { name: 'ECDSA', namedCurve: 'P-256' },
                true,
                ['sign', 'verify'],
              )) as CryptoKeyPair
              const csrPEM = await buildCSR(keyPair, `farmer_${afm}`)
              const spki = new Uint8Array(await crypto.subtle.exportKey('spki', keyPair.publicKey))
              reply({ success: true, csrPEM, fabricId: `farmer_${afm}`, publicKeyPEM: toPEM(spki, 'PUBLIC KEY') })
              break
            }
            case 'OPEKEPE_STORE_CERT': {
              const { cert, farmerId, mspId } = d.payload as { cert: string; farmerId: string; mspId?: string }
              storedCert = cert
              storedFarmerId = farmerId
              storedMspId = mspId ?? 'FarmersMSP'
              reply({ success: true })
              break
            }
            case 'OPEKEPE_GET_CERT': {
              if (!storedCert) {
                reply({ success: false, error: 'no cert stored' })
                break
              }
              reply({ success: true, cert: storedCert, farmerId: storedFarmerId, mspId: storedMspId })
              break
            }
            case 'OPEKEPE_SIGN_FABRIC': {
              if (!keyPair) {
                reply({ success: false, error: 'no key generated' })
                break
              }
              const { signBytes, kind, expected } = d.payload as {
                signBytes: string
                kind: string
                expected?: { afm?: string; fn?: string; txId?: string }
              }
              const message = b64ToBytes(signBytes)
              // Το ΠΡΑΓΜΑΤΙΚΟ πορτοφόλι (background.js) αποκωδικοποιεί την πρόταση και
              // αρνείται να υπογράψει αν το ωφέλιμο φορτίο δεν φέρει τον ΑΦΜ του. Όσο
              // αυτό το mock υπέγραφε τυφλά, τα E2E έμεναν πράσινα ενώ η επεξεργασία ΕΑΕ
              // ήταν σπασμένη στην παραγωγή. Ελαφρύς αλλά ισοδύναμος έλεγχος: ο ΑΦΜ
              // πρέπει να εμφανίζεται μέσα στα bytes της πρότασης (το application JSON
              // ταξιδεύει αυτούσιο μέσα τους).
              if (kind === 'proposal' && expected?.afm) {
                let raw = ''
                for (const b of message) raw += String.fromCharCode(b)
                if (!raw.includes(`"farmerId":"${expected.afm}"`)) {
                  reply({
                    success: false,
                    error: 'application AFM does not match this wallet — refusing to sign',
                  })
                  break
                }
              }
              const signature = await signFabric(keyPair.privateKey, message)
              reply({ success: true, signature, decoded: {} })
              break
            }
            case 'OPEKEPE_SIGN_SESSION': {
              // Ο αγρότης δεν έχει κωδικό στον server· η ταυτότητά του ΕΙΝΑΙ αυτό το
              // κλειδί. Ο server δίνει nonce μιας χρήσης και ζητά υπογραφή.
              if (!keyPair || !storedCert) {
                reply({ success: false, error: 'wallet not enrolled' })
                break
              }
              const { nonce } = d.payload as { nonce?: string }
              // Ο ΙΔΙΟΣ ΦΡΟΥΡΟΣ ΜΕ ΤΟ ΠΡΑΓΜΑΤΙΚΟ ΠΟΡΤΟΦΟΛΙ, ΣΚΟΠΙΜΑ.
              //
              // Το background.js αρνείται να υπογράψει ό,τι δεν είναι hex nonce
              // εκδομένο από τον server — έτσι ένας κακόβουλος ιστότοπος δεν μπορεί
              // να μετατρέψει το πορτοφόλι σε μηχανή τυφλών υπογραφών. Αν το mock
              // υπέγραφε τυφλά, μια παλινδρόμηση που χαλάρωνε τον έλεγχο θα περνούσε
              // πράσινη — το ίδιο λάθος που είχε κρύψει σπασμένη επεξεργασία ΕΑΕ στο
              // SIGN_FABRIC παραπάνω.
              if (typeof nonce !== 'string' || !/^[0-9a-f]+$/i.test(nonce)) {
                reply({
                  success: false,
                  error: 'nonce must be a server-issued hex challenge — refusing to sign',
                })
                break
              }
              // Διαχωρισμός πεδίου: ΠΑΝΤΑ SESSION_PREFIX + nonce. Πρέπει να ταυτίζεται
              // με το frontends/wallet-extension/background.js:51 και με το
              // backends/opekepe/farmer_session.go:61 — τρία σημεία, μία συμβολοσειρά.
              const sessionMsg = new TextEncoder().encode(`opekepe-farmer-session:${nonce}`)
              reply({
                success: true,
                signature: await signFabric(keyPair.privateKey, sessionMsg),
                cert: storedCert,
                farmerId: storedFarmerId,
              })
              break
            }
            default:
              break
          }
        } catch (err) {
          reply({ success: false, error: err instanceof Error ? err.message : String(err) })
        }
      })()
    })
  })
}

// registerApproveAndEnroll drives the full real self-custody onboarding sequence for
// a compliant citizen: reset → Taxisnet OAuth login → submit registration → wait for
// auto-approval → fetch the Mailpit secret → drive /enroll → land on /dashboard.
// installWalletMock MUST be called (by the caller) before this, on the same `page`,
// since it must be registered before the FIRST navigation.
export async function registerApproveAndEnroll(
  page: Page,
  request: APIRequestContext,
  citizen: Citizen,
): Promise<void> {
  resetRegistration(citizen.afm)
  await taxisnetLogin(page, citizen.afm, citizen.password)
  await page.getByLabel('Έτος γέννησης').fill(citizen.birthYear)
  await page.getByRole('checkbox').check()
  await page.getByRole('button', { name: 'Υποβολή αίτησης εγγραφής' }).click()
  await page.waitForURL(/\/register\/approved/, { timeout: 25_000 })
  await page.getByRole('button', { name: /Συνέχεια στην έκδοση πιστοποιητικού/ }).click()
  await page.waitForURL(/\/enroll/, { timeout: 10_000 })

  const secret = await fetchEnrollmentSecret(request, citizen.afm)

  // Step 1 → 2 (extension already "installed" via installWalletMock's addInitScript).
  await page.getByRole('button', { name: 'Συνέχεια' }).click()
  await page.getByLabel('ΑΦΜ').fill(citizen.afm)
  await page.getByLabel('Κωδικός εγγραφής (μίας χρήσης)').fill(secret)
  await page.getByRole('button', { name: 'Έκδοση πιστοποιητικού' }).click()
  // Step 3 (issuing) → step 4 (activation poll) → auto-redirect once the mock
  // wallet reports isEnrolled/!needsSetup/!isLocked (true immediately after STORE_CERT).
  await page.waitForURL('**/dashboard', { timeout: 20_000 })
}

export async function mintOpekepeToken(request: APIRequestContext): Promise<string> {
  const res = await request.post(`${KEYCLOAK_URL}/realms/opekepe/protocol/openid-connect/token`, {
    form: { grant_type: 'password', client_id: 'opekepe-portal', username: 'm.papadaki', password: 'opekepe2026' },
  })
  return (await res.json()).access_token as string
}

async function postAdminCampaign(
  request: APIRequestContext,
  token: string,
  path: string,
  body: Record<string, unknown>,
  tolerateAlreadyOpen = false,
): Promise<void> {
  const res = await request.post(`${OPEKEPE_API}${path}`, {
    headers: { Authorization: `Bearer ${token}` },
    data: body,
  })
  if (!res.ok()) {
    const text = await res.text()
    if (tolerateAlreadyOpen && /an OPEN .*campaign already exists/i.test(text)) return
    throw new Error(`${path} failed: ${res.status()} ${text}`)
  }
}

// openEntitlementCampaign is idempotent: opening a period that's already OPEN (e.g.
// left open by a prior run) is treated as success rather than failing the setup —
// what matters to the caller is "the window is open", not "I personally opened it".
export async function openEntitlementCampaign(
  request: APIRequestContext,
  token: string,
  kapPeriod: string,
  days = 1,
): Promise<void> {
  await postAdminCampaign(request, token, '/api/admin/campaign/entitlement/open', { kapPeriod, days }, true)
}

export async function forceCloseEntitlementCampaign(
  request: APIRequestContext,
  token: string,
  kapPeriod: string,
): Promise<void> {
  await postAdminCampaign(request, token, '/api/admin/campaign/entitlement/force-close', { kapPeriod })
}

// Idempotent for the same reason as openEntitlementCampaign above.
export async function openSubsidyCampaign(
  request: APIRequestContext,
  token: string,
  year: number,
  days = 1,
): Promise<void> {
  await postAdminCampaign(request, token, '/api/admin/campaign/subsidy/open', { year, days }, true)
}

export async function forceCloseSubsidyCampaign(
  request: APIRequestContext,
  token: string,
  year: number,
): Promise<void> {
  await postAdminCampaign(request, token, '/api/admin/campaign/subsidy/force-close', { year })
}

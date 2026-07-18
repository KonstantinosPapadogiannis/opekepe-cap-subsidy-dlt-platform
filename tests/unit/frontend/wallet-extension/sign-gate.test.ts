// @vitest-environment node
//
// ADVERSARIAL coverage of the wallet's single most security-critical decision:
// SIGN_FABRIC's "never sign what you cannot verify" gate in background.js.
//
// The existing der/protobuf tests cover the PRIMITIVES (decodeProposal, signFabric)
// and the e2e lock-flow test only ever feeds SIGN_FABRIC *garbage* bytes (it asserts
// the lock gate, not the verification gate). Nothing exercised the actual decision
// logic — reject a foreign MSP, a cert that isn't this wallet, an unexpected chaincode
// function, or an ΑΦΜ that isn't the enrolled farmer's — against a REALISTIC, well-formed
// Fabric proposal. This file does, by driving the REAL background.js service worker
// (imported under a chrome.* shim + fake-indexeddb), exactly like the popup does.
//
// Because the whole chain runs for real (decode → gate → ECDSA sign with the cached
// key), the happy-path case can also assert that the returned signature actually
// verifies against the wallet's own public key over the exact signBytes — an
// end-to-end proof, not a shape check.

import 'fake-indexeddb/auto'
import { describe, it, expect, beforeEach } from 'vitest'
import { verify as nodeVerify, createPublicKey } from 'node:crypto'

// ── protobuf wire writer (independent dual of parseProto — NOT imported from source) ──
const enc = new TextEncoder()

function encVarint(n: bigint | number): Uint8Array {
  let v = BigInt(n)
  const out: number[] = []
  do {
    let b = Number(v & 0x7fn)
    v >>= 7n
    if (v > 0n) b |= 0x80
    out.push(b)
  } while (v > 0n)
  return Uint8Array.from(out)
}
function concatBytes(parts: Uint8Array[]): Uint8Array {
  const total = parts.reduce((n, p) => n + p.length, 0)
  const out = new Uint8Array(total)
  let o = 0
  for (const p of parts) { out.set(p, o); o += p.length }
  return out
}
const tag = (field: number, wire: number) => encVarint((field << 3) | wire)
const bytesField = (field: number, bytes: Uint8Array) => concatBytes([tag(field, 2), encVarint(bytes.length), bytes])
const strField = (field: number, s: string) => bytesField(field, enc.encode(s))
const varintField = (field: number, n: bigint | number) => concatBytes([tag(field, 0), encVarint(n)])

const WALLET_CERT = '-----BEGIN CERTIFICATE-----\nWALLETIDENTITYAAAA\n-----END CERTIFICATE-----'
const FOREIGN_CERT = '-----BEGIN CERTIFICATE-----\nSOMEONEELSEBBBB\n-----END CERTIFICATE-----'
const AFM = '800000123'
const REGISTER_FN = 'ApplicationContract:RegisterApplication'

function buildProposal(opts: {
  channelId?: string; txId?: string; mspId?: string; certPEM?: string
  fn?: string; appJSON?: string
} = {}): Uint8Array {
  const {
    channelId = 'mychannel', txId = 'tx-abc', mspId = 'FarmersMSP',
    certPEM = WALLET_CERT, fn = REGISTER_FN, appJSON = `{"farmerId":"${AFM}"}`,
  } = opts
  const channelHeader = concatBytes([varintField(1, 3), strField(4, channelId), strField(5, txId)])
  const serializedIdentity = concatBytes([strField(1, mspId), strField(2, certPEM)])
  const signatureHeader = bytesField(1, serializedIdentity)
  const header = concatBytes([bytesField(1, channelHeader), bytesField(2, signatureHeader)])
  const chaincodeId = strField(2, 'subsidy-chaincode')
  const chaincodeInput = concatBytes([bytesField(1, enc.encode(fn)), bytesField(1, enc.encode(appJSON))])
  const chaincodeSpec = concatBytes([bytesField(2, chaincodeId), bytesField(3, chaincodeInput)])
  const ccProposalPayload = bytesField(1, bytesField(1, chaincodeSpec))
  return concatBytes([bytesField(1, header), bytesField(2, ccProposalPayload)])
}

function buildEnvelopePayload(opts: { channelId?: string; txId?: string } = {}): Uint8Array {
  const { channelId = 'mychannel', txId = 'tx-abc' } = opts
  const channelHeader = concatBytes([varintField(1, 3), strField(4, channelId), strField(5, txId)])
  const header = bytesField(1, channelHeader)
  return bytesField(1, header) // common.Payload { header:1 }
}

const b64 = (bytes: Uint8Array) => Buffer.from(bytes).toString('base64')

// ── chrome.* shim: fresh Map-backed session, captured message listener ────────────
const sessionStore = new Map<string, unknown>()
const messageListeners: Array<(m: any, s: any, r: (v: any) => void) => void> = []
;(globalThis as any).chrome = {
  runtime: {
    onMessage: { addListener: (fn: any) => messageListeners.push(fn) },
    onInstalled: { addListener: () => {} },
  },
  storage: {
    session: {
      async get(key: string) { return sessionStore.has(key) ? { [key]: sessionStore.get(key) } : {} },
      async set(obj: Record<string, unknown>) { for (const [k, v] of Object.entries(obj)) sessionStore.set(k, v) },
      async remove(key: string) { sessionStore.delete(key) },
    },
  },
  alarms: { create: () => {}, clear: () => {}, onAlarm: { addListener: () => {} } },
  tabs: { query: async () => [], sendMessage: () => Promise.resolve() },
}

// Import the REAL service worker (registers the onMessage listener) + storage (to reset state).
const storage = await import('../../../../frontends/wallet-extension/src/storage.js')
await import('../../../../frontends/wallet-extension/background.js')

/** Invoke the real background message handler exactly like the popup/content bridge does. */
function invoke(message: any): Promise<any> {
  return new Promise((resolve) => messageListeners[0](message, {}, resolve))
}

/** Full first-time enrollment: key + CSR → password (encrypt at rest, cache, unlock) → cert. */
async function enroll(afm = AFM, cert = WALLET_CERT) {
  const csr = await invoke({ type: 'BUILD_CSR', payload: { afm } })
  expect(csr.success).toBe(true)
  expect(await invoke({ type: 'SET_PASSWORD', payload: { password: 'correct horse battery staple' } })).toMatchObject({ success: true })
  expect(await invoke({ type: 'STORE_CERT', payload: { cert, farmerId: afm, mspId: 'FarmersMSP' } })).toMatchObject({ success: true })
}

beforeEach(async () => {
  sessionStore.clear()
  await storage.clearKeys()
  await storage.clearCert()
})

describe('SIGN_FABRIC proposal gate — happy path signs and the signature is genuinely valid', () => {
  it('signs a well-formed, self-consistent proposal and the DER signature verifies against the wallet key', async () => {
    await enroll()
    const proposal = buildProposal({})
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(proposal), kind: 'proposal' } })

    expect(res.success).toBe(true)
    expect(res.decoded).toMatchObject({ fn: REGISTER_FN, farmerId: AFM, channelId: 'mychannel', txId: 'tx-abc' })

    // End-to-end: the returned base64 low-S DER signature must verify against THIS wallet's
    // public key over the EXACT bytes we asked it to sign — not merely be well-shaped.
    const pub = await storage.getPublicKey()
    const spki = new Uint8Array(await crypto.subtle.exportKey('spki', pub as CryptoKey))
    const pubKeyObj = createPublicKey({ key: Buffer.from(spki), format: 'der', type: 'spki' })
    const sigDer = Buffer.from(res.signature, 'base64')
    const ok = nodeVerify('sha256', Buffer.from(proposal), { key: pubKeyObj, dsaEncoding: 'der' }, sigDer)
    expect(ok).toBe(true)
  })

  it('honours an explicit expected.fn / expected.afm when they match', async () => {
    await enroll()
    const res = await invoke({
      type: 'SIGN_FABRIC',
      payload: { signBytes: b64(buildProposal({})), kind: 'proposal', expected: { fn: REGISTER_FN, afm: AFM } },
    })
    expect(res.success).toBe(true)
  })
})

describe('SIGN_FABRIC proposal gate — refuses to sign anything it cannot vouch for', () => {
  beforeEach(async () => { await enroll() })

  it('rejects a proposal whose creator MSP is not FarmersMSP (impersonating an org identity)', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({ mspId: 'OpekepeMSP' })), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/unexpected proposal MSP/)
  })

  it('rejects a proposal whose creator certificate is NOT this wallet (substituted identity)', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({ certPEM: FOREIGN_CERT })), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/creator is not this wallet/)
  })

  it('rejects a proposal for an unexpected chaincode function (e.g. Cancel instead of Register)', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({ fn: 'ApplicationContract:CancelApplication' })), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/unexpected chaincode function/)
  })

  it('rejects filing for a DIFFERENT ΑΦΜ than the enrolled identity (the core impersonation guard)', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({ appJSON: '{"farmerId":"800000999"}' })), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/does not match the enrolled identity/)
  })

  it('rejects when caller-supplied expected.afm disagrees with the proposal payload', async () => {
    const res = await invoke({
      type: 'SIGN_FABRIC',
      payload: { signBytes: b64(buildProposal({})), kind: 'proposal', expected: { afm: '800000999' } },
    })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/does not match this wallet/)
  })

  it('rejects a proposal whose application argument is not valid JSON', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({ appJSON: 'not-json-at-all' })), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/not a valid application/)
  })

  it('rejects when signBytes is missing entirely', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/signBytes is required/)
  })
})

describe('SIGN_FABRIC transaction gate — binds the second signature to the approved proposal', () => {
  beforeEach(async () => { await enroll() })

  it('signs the endorsed envelope when its txId matches the approved proposal', async () => {
    const res = await invoke({
      type: 'SIGN_FABRIC',
      payload: { signBytes: b64(buildEnvelopePayload({ txId: 'tx-abc' })), kind: 'transaction', expected: { txId: 'tx-abc' } },
    })
    expect(res.success).toBe(true)
    expect(res.decoded).toMatchObject({ txId: 'tx-abc', channelId: 'mychannel' })
  })

  it('refuses to sign an envelope whose txId does not match the approved proposal (swapped transaction)', async () => {
    const res = await invoke({
      type: 'SIGN_FABRIC',
      payload: { signBytes: b64(buildEnvelopePayload({ txId: 'tx-EVIL' })), kind: 'transaction', expected: { txId: 'tx-abc' } },
    })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/does not match the approved proposal/)
  })
})

describe('SIGN_FABRIC lock gate — a locked wallet signs nothing, even a perfectly valid proposal', () => {
  it('refuses to sign once the wallet is locked (cached key wiped)', async () => {
    await enroll()
    expect(await invoke({ type: 'LOCK_WALLET' })).toMatchObject({ success: true })

    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({})), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/κλειδωμένο/)
  })

  it('a fresh (unenrolled) wallet also refuses SIGN_FABRIC', async () => {
    const res = await invoke({ type: 'SIGN_FABRIC', payload: { signBytes: b64(buildProposal({})), kind: 'proposal' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/κλειδωμένο/)
  })
})

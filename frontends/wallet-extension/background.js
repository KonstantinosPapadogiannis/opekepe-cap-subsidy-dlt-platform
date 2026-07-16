/**
 * OPEKEPE Wallet — Service Worker (Background Script)
 *
 * Holds the farmer's self-custody identity (FarmersMSP). The private key is a
 * non-extractable ECDSA P-256 key in IndexedDB — it never leaves the device.
 *
 * Responsibilities:
 *   • enrollment  — generate a key, build a PKCS#10 CSR (BUILD_CSR); the page sends
 *     the CSR to the OPEKEPE enrollment proxy and stores the issued cert (STORE_CERT).
 *   • signing     — SIGN_FABRIC decodes the EXACT bytes it is about to sign, verifies
 *     they belong to this wallet and match the intended action, and only THEN signs
 *     (low-S DER). The wallet never signs blindly what the server hands it.
 */

import { generateKeyPair, exportPublicKey } from './src/crypto.js'
import { buildCSR, signFabric } from './src/der.js'
import { decodeProposal, decodeEnvelopePayload, normalisePEM } from './src/protobuf.js'
import {
  storeKeyPair,
  getPrivateKey,
  getPublicKey,
  clearKeys,
  storeCert,
  getCert,
  clearCert,
  isWalletReady,
} from './src/storage.js'
import {
  hasPin, setPin, verifyPin, isSessionUnlocked, touchSession, lockSession,
  requireUnlocked, requireUnlockedOrNoPin, storeWebAuthnId, getWebAuthnId,
} from './src/lock.js'

const FARMERS_MSP = 'FarmersMSP'
const REGISTER_APPLICATION_FN = 'ApplicationContract:RegisterApplication'

// ─── Message handler ───────────────────────────────────────────────

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  handleMessage(message)
    .then(sendResponse)
    .catch((err) => sendResponse({ success: false, error: err.message ?? String(err) }))
  return true // keep the channel open for async work
})

async function handleMessage(message) {
  switch (message.type) {
    case 'GET_STATUS':
      return getStatus()
    case 'BUILD_CSR':
      return handleBuildCSR(message.payload)
    case 'STORE_CERT':
      return handleStoreCert(message.payload)
    case 'SIGN_FABRIC':
      return handleSignFabric(message.payload)
    case 'GET_CERT':
      return handleGetCert()
    case 'EXPORT_KEYSTORE':
      return handleExportKeystore()
    case 'CLEAR_WALLET':
      return handleClearWallet()
    case 'SET_PIN':
      return handleSetPin(message.payload)
    case 'UNLOCK_WALLET':
      return handleUnlock(message.payload)
    case 'IS_UNLOCKED':
      return { success: true, unlocked: await isSessionUnlocked() }
    case 'LOCK_WALLET':
      await lockSession()
      broadcastState()
      return { success: true }
    case 'STORE_WEBAUTHN_ID':
      await storeWebAuthnId(message.payload?.credentialId)
      await touchSession()
      return { success: true }
    default:
      throw new Error(`Unknown message type: ${message.type}`)
  }
}

// ─── Handlers ──────────────────────────────────────────────────────

async function getStatus() {
  const ready = await isWalletReady()
  if (!ready) return { success: true, isEnrolled: false }
  const certData = await getCert()
  return {
    success: true,
    isEnrolled: true,
    isLocked: !(await isSessionUnlocked()),
    hasPin: await hasPin(),
    farmerId: certData?.farmerId ?? null,
    mspId: certData?.mspId ?? null,
    certStoredAt: certData?.storedAt ?? null,
  }
}

/**
 * Generate a fresh key pair (non-extractable) and build a CSR for it.
 * @param {{ afm: string }} payload
 * @returns {{ success, csrPEM, fabricId, publicKeyPEM }}
 */
async function handleBuildCSR(payload) {
  await requireUnlockedOrNoPin()
  const { afm } = payload ?? {}
  if (!afm) throw new Error('afm is required')
  const fabricId = `farmer_${afm}`

  const keyPair = await generateKeyPair()
  await storeKeyPair(keyPair)

  const csrPEM = await buildCSR(keyPair, fabricId)
  const publicKeyPEM = await exportPublicKey(keyPair.publicKey)
  return { success: true, csrPEM, fabricId, publicKeyPEM }
}

/**
 * Store the X.509 certificate issued by the FarmersMSP CA.
 * @param {{ cert: string, farmerId: string, mspId?: string }} payload
 */
async function handleStoreCert(payload) {
  await requireUnlockedOrNoPin()
  const { cert, farmerId, mspId = FARMERS_MSP } = payload ?? {}
  if (!cert) throw new Error('cert is required')
  if (!farmerId) throw new Error('farmerId is required')
  await storeCert(cert, farmerId, mspId)
  return { success: true }
}

/**
 * Decode, VERIFY, then sign the exact bytes for one offline-signing step.
 * @param {{ signBytes: string, kind: 'proposal'|'transaction', expected?: object }} payload
 * @returns {{ success, signature, decoded }}
 */
async function handleSignFabric(payload) {
  await requireUnlocked()
  const { signBytes, kind, expected = {} } = payload ?? {}
  if (!signBytes) throw new Error('signBytes is required')

  const privateKey = await getPrivateKey()
  if (!privateKey) throw new Error('Wallet not enrolled — no private key found')
  const certData = await getCert()
  if (!certData) throw new Error('Wallet not enrolled — no certificate found')

  const bytes = b64ToBytes(signBytes)
  let decoded

  if (kind === 'transaction') {
    // Second signature: the endorsed transaction envelope. Bind it to the proposal
    // the farmer already approved by matching the transaction id.
    const env = decodeEnvelopePayload(bytes)
    if (expected.txId && env.txId !== expected.txId) {
      throw new Error('transaction id does not match the approved proposal — refusing to sign')
    }
    decoded = { channelId: env.channelId, txId: env.txId }
  } else {
    // First signature: the proposal. Verify creator == THIS wallet and that the
    // action/AFM are exactly what the farmer intends — never sign blindly.
    const p = decodeProposal(bytes)
    if (p.creatorMspId !== FARMERS_MSP) {
      throw new Error(`unexpected proposal MSP '${p.creatorMspId}' — refusing to sign`)
    }
    if (normalisePEM(p.creatorCertPEM) !== normalisePEM(certData.pem)) {
      throw new Error('proposal creator is not this wallet — refusing to sign')
    }
    const wantFn = expected.fn || REGISTER_APPLICATION_FN
    if (p.fn !== wantFn) {
      throw new Error(`unexpected chaincode function '${p.fn}' — refusing to sign`)
    }
    let appFarmerId = ''
    try {
      appFarmerId = JSON.parse(p.args[0] ?? '{}').farmerId ?? ''
    } catch {
      throw new Error('proposal payload is not a valid application — refusing to sign')
    }
    if (expected.afm && appFarmerId !== expected.afm) {
      throw new Error('application AFM does not match this wallet — refusing to sign')
    }
    if (certData.farmerId && appFarmerId && appFarmerId !== certData.farmerId) {
      throw new Error('application AFM does not match the enrolled identity — refusing to sign')
    }
    decoded = { channelId: p.channelId, txId: p.txId, fn: p.fn, farmerId: appFarmerId }
  }

  const signature = await signFabric(privateKey, bytes)
  return { success: true, signature, decoded }
}

async function handleGetCert() {
  const certData = await getCert()
  if (!certData) throw new Error('No certificate stored')
  return { success: true, cert: certData.pem, farmerId: certData.farmerId, mspId: certData.mspId }
}

/**
 * Export a PUBLIC keystore (cert + public key + metadata). The private key is a
 * non-extractable CryptoKey, so it is — by design — never included.
 * @returns {{ success, keystore }}
 */
async function handleExportKeystore() {
  const certData = await getCert()
  if (!certData) throw new Error('Wallet not enrolled — nothing to export')
  const publicKey = await getPublicKey()
  const publicKeyPEM = publicKey ? await exportPublicKey(publicKey) : null
  return {
    success: true,
    keystore: {
      type: 'OPEKEPE-Wallet-Public-Keystore',
      version: '1.0.0',
      farmerId: certData.farmerId,
      mspId: certData.mspId,
      algorithm: 'ECDSA P-256',
      certificatePEM: certData.pem,
      publicKeyPEM,
      storedAt: certData.storedAt,
      exportedAt: new Date().toISOString(),
      note: 'Public material only — the private key is non-extractable and never leaves the device.',
    },
  }
}

async function handleClearWallet() {
  await Promise.all([clearKeys(), clearCert()])
  await lockSession()
  await chrome.storage.local.remove(['wallet_pin_hash', 'wallet_webauthn_id'])
  broadcastState()
  return { success: true }
}

async function handleSetPin(payload) {
  await setPin(payload?.pin)
  await touchSession()
  broadcastState()
  return { success: true }
}

async function handleUnlock(payload) {
  if (payload?.credentialId) {
    const stored = await getWebAuthnId()
    if (stored && stored === payload.credentialId) {
      await touchSession()
      broadcastState()
      return { success: true, method: 'webauthn' }
    }
    throw new Error('Άγνωστο βιομετρικό credential')
  }
  await verifyPin(payload?.pin)
  broadcastState()
  return { success: true, method: 'pin' }
}

/**
 * Ενημερώνει ΑΜΕΣΑ κάθε ανοιχτή καρτέλα της πύλης όταν αλλάζει η κατάσταση
 * κλειδώματος (unlock/lock/setPin/clear). Έτσι το portal δεν περιμένει το
 * επόμενο polling — ο συγχρονισμός είναι ακαριαίος. Στέλνει σε content scripts·
 * καρτέλες χωρίς το content script απλώς αγνοούνται.
 */
async function broadcastState() {
  try {
    const status = await getStatus()
    const tabs = await chrome.tabs.query({})
    for (const t of tabs) {
      if (!t.id) continue
      try {
        chrome.tabs.sendMessage(t.id, { type: 'WALLET_STATE_CHANGED', status }).catch(() => {})
      } catch {
        /* καρτέλα χωρίς content script — αγνόησε */
      }
    }
  } catch {
    /* ignore */
  }
}

// ─── helpers ────────────────────────────────────────────────────────
function b64ToBytes(b64) {
  return Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
}

// ─── Install / startup ─────────────────────────────────────────────
chrome.runtime.onInstalled.addListener(({ reason }) => {
  if (reason === 'install') console.log('[OPEKEPE Wallet] Extension installed.')
})
console.log('[OPEKEPE Wallet] Service worker started.')

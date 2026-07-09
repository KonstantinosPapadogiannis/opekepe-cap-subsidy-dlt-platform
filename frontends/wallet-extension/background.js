/**
 * OPEKEPE Wallet — Service Worker (Background Script)
 * Handles all cryptographic operations and key management.
 */

import { generateKeyPair, sign, exportPublicKey } from './src/crypto.js'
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

// ─── Message handler ───────────────────────────────────────────────

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  handleMessage(message)
    .then(sendResponse)
    .catch((err) => sendResponse({ success: false, error: err.message ?? String(err) }))
  return true // keep message channel open for async
})

/**
 * Route incoming messages to the correct handler.
 * @param {{ type: string, payload?: any }} message
 * @returns {Promise<any>}
 */
async function handleMessage(message) {
  switch (message.type) {
    case 'GET_STATUS':
      return getStatus()

    case 'GENERATE_KEYPAIR':
      return handleGenerateKeyPair(message.payload)

    case 'SIGN_PAYLOAD':
      return handleSignPayload(message.payload)

    case 'GET_CERT':
      return handleGetCert()

    case 'STORE_CERT':
      return handleStoreCert(message.payload)

    case 'EXPORT_KEYSTORE':
      return handleExportKeystore()

    case 'IMPORT_KEYSTORE':
      return handleImportKeystore(message.payload)

    case 'CLEAR_WALLET':
      return handleClearWallet()

    default:
      throw new Error(`Unknown message type: ${message.type}`)
  }
}

// ─── Handlers ──────────────────────────────────────────────────────

/**
 * Return current wallet status.
 */
async function getStatus() {
  const ready = await isWalletReady()
  if (!ready) {
    return { success: true, isEnrolled: false }
  }
  const certData = await getCert()
  return {
    success: true,
    isEnrolled: true,
    farmerId: certData?.farmerId ?? null,
    mspId: certData?.mspId ?? null,
    certStoredAt: certData?.storedAt ?? null,
  }
}

/**
 * Generate a new ECDSA P-256 key pair and store it.
 * Returns the public key in PEM format for CSR construction.
 * @param {{ farmerId: string }} payload
 */
async function handleGenerateKeyPair(payload) {
  const { farmerId } = payload ?? {}
  if (!farmerId) throw new Error('farmerId is required')

  // Generate and store
  const keyPair = await generateKeyPair()
  await storeKeyPair(keyPair)

  // Export public key for CSR
  const publicKeyPEM = await exportPublicKey(keyPair.publicKey)

  return {
    success: true,
    publicKeyPEM,
    farmerId,
    algorithm: 'ECDSA-P256',
  }
}

/**
 * Sign a payload string with the stored private key.
 * @param {{ data: string }} payload
 */
async function handleSignPayload(payload) {
  const { data } = payload ?? {}
  if (!data) throw new Error('data is required')

  const privateKey = await getPrivateKey()
  if (!privateKey) throw new Error('Wallet not enrolled — no private key found')

  const signature = await sign(privateKey, data)
  return { success: true, signature }
}

/**
 * Return the stored certificate PEM.
 */
async function handleGetCert() {
  const certData = await getCert()
  if (!certData) throw new Error('No certificate stored')
  return {
    success: true,
    cert: certData.pem,
    farmerId: certData.farmerId,
    mspId: certData.mspId,
  }
}

/**
 * Store an X.509 certificate issued by OPEKEPE CA.
 * @param {{ cert: string, farmerId: string, mspId?: string }} payload
 */
async function handleStoreCert(payload) {
  const { cert, farmerId, mspId = 'opekepeMSP' } = payload ?? {}
  if (!cert) throw new Error('cert is required')
  if (!farmerId) throw new Error('farmerId is required')

  await storeCert(cert, farmerId, mspId)
  return { success: true }
}

/**
 * Export wallet metadata (not the private key — it's non-extractable).
 * Returns a keystore object with public key + cert that can be backed up.
 */
async function handleExportKeystore() {
  const publicKey = await getPublicKey()
  const certData = await getCert()

  if (!publicKey || !certData) {
    throw new Error('Wallet not enrolled')
  }

  const publicKeyPEM = await exportPublicKey(publicKey)

  return {
    success: true,
    keystore: {
      version: '1.0',
      algorithm: 'ECDSA-P256',
      farmerId: certData.farmerId,
      mspId: certData.mspId,
      publicKeyPEM,
      certPEM: certData.pem,
      exportedAt: new Date().toISOString(),
      note: 'Private key is non-exportable. This backup contains only the public key and certificate.',
    },
  }
}

/**
 * Import a previously exported keystore.
 * Only imports the certificate (private key cannot be imported — non-extractable).
 * @param {{ keystore: object }} payload
 */
async function handleImportKeystore(payload) {
  const { keystore } = payload ?? {}
  if (!keystore) throw new Error('keystore is required')

  const { farmerId, mspId, certPEM } = keystore
  if (!farmerId || !certPEM) {
    throw new Error('Invalid keystore: missing farmerId or certPEM')
  }

  await storeCert(certPEM, farmerId, mspId ?? 'opekepeMSP')
  return { success: true, farmerId }
}

/**
 * Clear all wallet data (logout).
 */
async function handleClearWallet() {
  await Promise.all([clearKeys(), clearCert()])
  return { success: true }
}

// ─── Install / startup ─────────────────────────────────────────────

chrome.runtime.onInstalled.addListener(({ reason }) => {
  if (reason === 'install') {
    console.log('[OPEKEPE Wallet] Extension installed successfully.')
  }
})

// Signal to the dApp that the extension is available
// (content.js bridges this to the page)
console.log('[OPEKEPE Wallet] Service worker started.')

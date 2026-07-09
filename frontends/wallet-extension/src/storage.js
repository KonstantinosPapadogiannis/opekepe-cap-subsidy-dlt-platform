/**
 * IndexedDB wrapper for storing CryptoKey pairs.
 *
 * Non-extractable CryptoKey objects can be stored in IndexedDB and
 * survive service worker restarts — unlike in-memory variables.
 * The private key is non-extractable, so it can never be read as raw bytes.
 */

const DB_NAME = 'opekepe-wallet'
const DB_VERSION = 1
const KEY_STORE = 'keys'
const CERT_STORE = 'certs'

/**
 * Open (or create) the IndexedDB database.
 * @returns {Promise<IDBDatabase>}
 */
export function openDB() {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION)

    req.onupgradeneeded = (event) => {
      const db = event.target.result

      if (!db.objectStoreNames.contains(KEY_STORE)) {
        db.createObjectStore(KEY_STORE, { keyPath: 'id' })
      }

      if (!db.objectStoreNames.contains(CERT_STORE)) {
        db.createObjectStore(CERT_STORE, { keyPath: 'id' })
      }
    }

    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

/**
 * Store an ECDSA CryptoKeyPair in IndexedDB.
 * @param {CryptoKeyPair} keyPair
 * @returns {Promise<void>}
 */
export async function storeKeyPair(keyPair) {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(KEY_STORE, 'readwrite')
    const store = tx.objectStore(KEY_STORE)
    const req = store.put({
      id: 'farmer-keypair',
      privateKey: keyPair.privateKey,
      publicKey: keyPair.publicKey,
      createdAt: new Date().toISOString(),
    })
    req.onsuccess = () => resolve()
    req.onerror = () => reject(req.error)
  })
}

/**
 * Retrieve the stored private key.
 * @returns {Promise<CryptoKey|null>}
 */
export async function getPrivateKey() {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(KEY_STORE, 'readonly')
    const store = tx.objectStore(KEY_STORE)
    const req = store.get('farmer-keypair')
    req.onsuccess = () => resolve(req.result?.privateKey ?? null)
    req.onerror = () => reject(req.error)
  })
}

/**
 * Retrieve the stored public key.
 * @returns {Promise<CryptoKey|null>}
 */
export async function getPublicKey() {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(KEY_STORE, 'readonly')
    const store = tx.objectStore(KEY_STORE)
    const req = store.get('farmer-keypair')
    req.onsuccess = () => resolve(req.result?.publicKey ?? null)
    req.onerror = () => reject(req.error)
  })
}

/**
 * Delete all stored keys.
 * @returns {Promise<void>}
 */
export async function clearKeys() {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(KEY_STORE, 'readwrite')
    const store = tx.objectStore(KEY_STORE)
    const req = store.clear()
    req.onsuccess = () => resolve()
    req.onerror = () => reject(req.error)
  })
}

/**
 * Store a certificate (PEM string).
 * @param {string} certPEM
 * @param {string} farmerId
 * @param {string} mspId
 * @returns {Promise<void>}
 */
export async function storeCert(certPEM, farmerId, mspId) {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(CERT_STORE, 'readwrite')
    const store = tx.objectStore(CERT_STORE)
    const req = store.put({
      id: 'farmer-cert',
      pem: certPEM,
      farmerId,
      mspId,
      storedAt: new Date().toISOString(),
    })
    req.onsuccess = () => resolve()
    req.onerror = () => reject(req.error)
  })
}

/**
 * Retrieve the stored certificate.
 * @returns {Promise<{pem: string, farmerId: string, mspId: string, storedAt: string}|null>}
 */
export async function getCert() {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(CERT_STORE, 'readonly')
    const store = tx.objectStore(CERT_STORE)
    const req = store.get('farmer-cert')
    req.onsuccess = () => resolve(req.result ?? null)
    req.onerror = () => reject(req.error)
  })
}

/**
 * Clear all stored certificates.
 * @returns {Promise<void>}
 */
export async function clearCert() {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(CERT_STORE, 'readwrite')
    const store = tx.objectStore(CERT_STORE)
    const req = store.clear()
    req.onsuccess = () => resolve()
    req.onerror = () => reject(req.error)
  })
}

/**
 * Check if the wallet has been set up (has keys + cert).
 * @returns {Promise<boolean>}
 */
export async function isWalletReady() {
  const [pk, cert] = await Promise.all([getPrivateKey(), getCert()])
  return pk !== null && cert !== null
}

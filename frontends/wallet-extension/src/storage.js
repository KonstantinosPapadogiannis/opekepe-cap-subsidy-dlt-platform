/**
 * IndexedDB wrapper for storing the farmer's wallet material.
 *
 * The public key and certificate carry no confidentiality requirement and are
 * stored as plain CryptoKey/PEM records — CryptoKey objects survive IndexedDB's
 * structured-clone round trip and service worker restarts natively.
 *
 * The PRIVATE key is different: it is only ever persisted as an AES-GCM
 * ciphertext envelope (see keystore.js's encryptBytes/decryptBytes), never as a
 * raw CryptoKey — see storeEncryptedPrivateKey. The one exception is the brief
 * window during first-time enrollment between BUILD_CSR (background.js) and the
 * popup's setup screen submitting the wallet password: storePendingPrivateKey
 * holds the freshly-generated key in plaintext just long enough to survive a
 * service-worker restart until SET_PASSWORD encrypts and clears it — see
 * background.js.
 */

const DB_NAME = 'opekepe-wallet'
const DB_VERSION = 1
const KEY_STORE = 'keys'
const CERT_STORE = 'certs'

const PUBLIC_KEY_ID = 'farmer-publickey'
const PENDING_PRIVATE_KEY_ID = 'farmer-privatekey-pending'
const PRIVATE_KEY_ENVELOPE_ID = 'farmer-privatekey-envelope'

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

function put(storeName, record) {
  return openDB().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(storeName, 'readwrite')
        const req = tx.objectStore(storeName).put(record)
        req.onsuccess = () => resolve()
        req.onerror = () => reject(req.error)
      }),
  )
}

function get(storeName, id) {
  return openDB().then(
    (db) =>
      new Promise((resolve, reject) => {
        const tx = db.transaction(storeName, 'readonly')
        const req = tx.objectStore(storeName).get(id)
        req.onsuccess = () => resolve(req.result ?? null)
        req.onerror = () => reject(req.error)
      }),
  )
}

/**
 * Store the (permanent, unencrypted) ECDSA public key.
 * @param {CryptoKey} publicKey
 * @returns {Promise<void>}
 */
export async function storePublicKey(publicKey) {
  await put(KEY_STORE, { id: PUBLIC_KEY_ID, publicKey, createdAt: new Date().toISOString() })
}

/**
 * Retrieve the stored public key.
 * @returns {Promise<CryptoKey|null>}
 */
export async function getPublicKey() {
  const record = await get(KEY_STORE, PUBLIC_KEY_ID)
  return record?.publicKey ?? null
}

/**
 * Store the freshly-generated private key IN PLAINTEXT for the brief window
 * between CSR generation and the setup screen submitting the wallet password.
 * Callers must clearPendingPrivateKey() as soon as it has been encrypted into
 * an envelope via storeEncryptedPrivateKey — see background.js's SET_PASSWORD
 * handler.
 * @param {CryptoKey} privateKey
 * @returns {Promise<void>}
 */
export async function storePendingPrivateKey(privateKey) {
  await put(KEY_STORE, { id: PENDING_PRIVATE_KEY_ID, privateKey, createdAt: new Date().toISOString() })
}

/**
 * @returns {Promise<CryptoKey|null>}
 */
export async function getPendingPrivateKey() {
  const record = await get(KEY_STORE, PENDING_PRIVATE_KEY_ID)
  return record?.privateKey ?? null
}

/**
 * @returns {Promise<void>}
 */
export async function clearPendingPrivateKey() {
  const db = await openDB()
  return new Promise((resolve, reject) => {
    const tx = db.transaction(KEY_STORE, 'readwrite')
    const req = tx.objectStore(KEY_STORE).delete(PENDING_PRIVATE_KEY_ID)
    req.onsuccess = () => resolve()
    req.onerror = () => reject(req.error)
  })
}

/**
 * Store the private key at rest as an AES-GCM ciphertext envelope produced by
 * keystore.js's encryptBytes — never a raw CryptoKey.
 * @param {{kdf: object, cipher: object, ciphertext: string}} envelope
 * @returns {Promise<void>}
 */
export async function storeEncryptedPrivateKey(envelope) {
  await put(KEY_STORE, { id: PRIVATE_KEY_ENVELOPE_ID, envelope, createdAt: new Date().toISOString() })
}

/**
 * @returns {Promise<{kdf: object, cipher: object, ciphertext: string}|null>}
 */
export async function getEncryptedPrivateKeyEnvelope() {
  const record = await get(KEY_STORE, PRIVATE_KEY_ENVELOPE_ID)
  return record?.envelope ?? null
}

/**
 * Delete all stored keys (public key, pending plaintext key, encrypted envelope).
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
  await put(CERT_STORE, { id: 'farmer-cert', pem: certPEM, farmerId, mspId, storedAt: new Date().toISOString() })
}

/**
 * Retrieve the stored certificate.
 * @returns {Promise<{pem: string, farmerId: string, mspId: string, storedAt: string}|null>}
 */
export async function getCert() {
  return get(CERT_STORE, 'farmer-cert')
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
 * Check if the wallet has been set up: a certificate plus SOME form of private
 * key material (pending plaintext during first enrollment, or the encrypted
 * envelope once a wallet password has been set).
 * @returns {Promise<boolean>}
 */
export async function isWalletReady() {
  const [envelope, pending, cert] = await Promise.all([
    getEncryptedPrivateKeyEnvelope(),
    getPendingPrivateKey(),
    getCert(),
  ])
  return (envelope !== null || pending !== null) && cert !== null
}

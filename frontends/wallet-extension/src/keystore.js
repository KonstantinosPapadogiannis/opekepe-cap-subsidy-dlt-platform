/**
 * Passphrase-based AES-GCM envelope crypto, shared by two independent callers:
 *
 *  1. background.js's at-rest private-key protection (storage.js's
 *     storeEncryptedPrivateKey/getEncryptedPrivateKeyEnvelope) — the SAME
 *     passphrase the farmer sets once, used every time the wallet needs
 *     unlocking after a browser restart.
 *  2. The full-wallet backup export/import below — a portable, human-movable
 *     file for cold storage or device migration, with its OWN independent
 *     passphrase (deliberately not required to match #1).
 *
 * This module is pure crypto with no chrome.* / storage.js dependency, so it
 * can be unit-tested in isolation and reused by either caller. Callers own all
 * persistence (IndexedDB, chrome.storage.session).
 *
 * A wrong passphrase always fails the same way — a clean AES-GCM auth-tag
 * mismatch turned into a plain Error — never a partial/garbled result.
 */

const KEYSTORE_TYPE = 'OPEKEPE-Wallet-Full-Backup'
const KEYSTORE_VERSION = '1.0.0'
const PBKDF2_ITERATIONS = 600_000
const SALT_BYTES = 16
const IV_BYTES = 12
const MIN_PASSPHRASE_LENGTH = 8
const ECDSA_PARAMS = { name: 'ECDSA', namedCurve: 'P-256' }

export function toB64(bytes) {
  return btoa(String.fromCharCode(...new Uint8Array(bytes)))
}

export function fromB64(b64) {
  return Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
}

/**
 * Derive an AES-GCM key from a passphrase via PBKDF2. Exported separately so
 * it can be unit-tested and reasoned about on its own.
 * @param {string} passphrase
 * @param {Uint8Array} salt
 * @param {number} iterations
 * @returns {Promise<CryptoKey>}
 */
export async function deriveKeyFromPassphrase(passphrase, salt, iterations = PBKDF2_ITERATIONS) {
  const baseKey = await crypto.subtle.importKey(
    'raw',
    new TextEncoder().encode(passphrase),
    'PBKDF2',
    false,
    ['deriveKey'],
  )
  return crypto.subtle.deriveKey(
    { name: 'PBKDF2', salt, iterations, hash: 'SHA-256' },
    baseKey,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt'],
  )
}

/**
 * Encrypt arbitrary bytes under a passphrase, producing a self-describing
 * envelope (fresh random salt + IV every call — no nonce reuse).
 * @param {Uint8Array|ArrayBuffer} bytes
 * @param {string} passphrase — must be at least MIN_PASSPHRASE_LENGTH characters
 * @returns {Promise<{kdf: object, cipher: object, ciphertext: string}>}
 */
export async function encryptBytes(bytes, passphrase) {
  if (!passphrase || passphrase.length < MIN_PASSPHRASE_LENGTH) {
    throw new Error(`Ο κωδικός πρέπει να έχει τουλάχιστον ${MIN_PASSPHRASE_LENGTH} χαρακτήρες`)
  }
  const salt = crypto.getRandomValues(new Uint8Array(SALT_BYTES))
  const iv = crypto.getRandomValues(new Uint8Array(IV_BYTES))
  const aesKey = await deriveKeyFromPassphrase(passphrase, salt)
  const ciphertext = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, aesKey, bytes)
  return {
    kdf: { name: 'PBKDF2', hash: 'SHA-256', iterations: PBKDF2_ITERATIONS, salt: toB64(salt) },
    cipher: { name: 'AES-GCM', iv: toB64(iv) },
    ciphertext: toB64(ciphertext),
  }
}

/**
 * Reverse of encryptBytes. A wrong passphrase or corrupted envelope throws a
 * clean, generic error rather than propagating the raw DOMException.
 * @param {{kdf: object, cipher: object, ciphertext: string}} envelope
 * @param {string} passphrase
 * @returns {Promise<Uint8Array>}
 */
export async function decryptBytes(envelope, passphrase) {
  if (!passphrase) {
    throw new Error('Ο κωδικός πρόσβασης είναι υποχρεωτικός')
  }
  const salt = fromB64(envelope.kdf.salt)
  const iv = fromB64(envelope.cipher.iv)
  const aesKey = await deriveKeyFromPassphrase(passphrase, salt, envelope.kdf.iterations)
  try {
    const plaintext = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, aesKey, fromB64(envelope.ciphertext))
    return new Uint8Array(plaintext)
  } catch {
    throw new Error('Λάθος κωδικός πρόσβασης ή κατεστραμμένο αρχείο')
  }
}

/**
 * Bundle the private key, public key AND certificate into one portable,
 * AES-GCM-encrypted backup file, so a farmer can back up the wallet for cold
 * storage or migrate it to a new device.
 * @param {{privateKey: CryptoKey, publicKey: CryptoKey, certData: {pem: string, farmerId: string, mspId: string}}} wallet
 * @param {string} passphrase — a dedicated export passphrase, independent of the at-rest one.
 * @returns {Promise<object>} JSON-serializable bundle
 */
export async function exportEncryptedKeystore({ privateKey, publicKey, certData } = {}, passphrase) {
  if (!privateKey || !publicKey || !certData) {
    throw new Error('Δεν υπάρχει πλήρες πορτοφόλι για εξαγωγή')
  }

  const [privatePkcs8, publicSpki] = await Promise.all([
    crypto.subtle.exportKey('pkcs8', privateKey),
    crypto.subtle.exportKey('spki', publicKey),
  ])

  const payload = {
    privateKeyPKCS8: toB64(privatePkcs8),
    publicKeySPKI: toB64(publicSpki),
    certificatePEM: certData.pem,
    farmerId: certData.farmerId,
    mspId: certData.mspId,
  }
  const plaintext = new TextEncoder().encode(JSON.stringify(payload))
  const envelope = await encryptBytes(plaintext, passphrase)

  return {
    type: KEYSTORE_TYPE,
    version: KEYSTORE_VERSION,
    farmerId: certData.farmerId,
    ...envelope,
    createdAt: new Date().toISOString(),
  }
}

/**
 * Reverse of exportEncryptedKeystore: decrypt a backup bundle and return the
 * restored key material + cert data. Does NOT touch storage.js — the caller
 * (background.js) decides how/where to persist the result, since the at-rest
 * envelope is re-encrypted under whatever passphrase the caller is using.
 * @param {object} bundle — a bundle produced by exportEncryptedKeystore
 * @param {string} passphrase
 * @returns {Promise<{privateKey: CryptoKey, publicKey: CryptoKey, privateKeyPKCS8B64: string, certificatePEM: string, farmerId: string, mspId: string}>}
 */
export async function importEncryptedKeystore(bundle, passphrase) {
  if (!bundle || bundle.type !== KEYSTORE_TYPE) {
    throw new Error('Μη έγκυρο αρχείο αντιγράφου')
  }

  const decrypted = await decryptBytes(bundle, passphrase)
  let plaintext
  try {
    plaintext = JSON.parse(new TextDecoder().decode(decrypted))
  } catch {
    throw new Error('Λάθος κωδικός πρόσβασης ή κατεστραμμένο αρχείο')
  }

  const privateKey = await crypto.subtle.importKey(
    'pkcs8',
    fromB64(plaintext.privateKeyPKCS8),
    ECDSA_PARAMS,
    true,
    ['sign'],
  )
  const publicKey = await crypto.subtle.importKey(
    'spki',
    fromB64(plaintext.publicKeySPKI),
    ECDSA_PARAMS,
    true,
    ['verify'],
  )

  return {
    privateKey,
    publicKey,
    privateKeyPKCS8B64: plaintext.privateKeyPKCS8,
    certificatePEM: plaintext.certificatePEM,
    farmerId: plaintext.farmerId,
    mspId: plaintext.mspId,
  }
}

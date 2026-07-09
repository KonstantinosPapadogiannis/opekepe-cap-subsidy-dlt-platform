/**
 * Web Crypto API operations for OPEKEPE Wallet
 * All key operations use ECDSA P-256 (non-extractable private key)
 */

/**
 * Generate an ECDSA P-256 key pair.
 * Private key is non-extractable — it lives only in the browser's key store.
 * @returns {Promise<CryptoKeyPair>}
 */
export async function generateKeyPair() {
  return crypto.subtle.generateKey(
    { name: 'ECDSA', namedCurve: 'P-256' },
    false, // non-extractable private key
    ['sign', 'verify'],
  )
}

/**
 * Sign a string payload using ECDSA P-256 + SHA-256.
 * @param {CryptoKey} privateKey
 * @param {string} data
 * @returns {Promise<string>} base64-encoded DER signature
 */
export async function sign(privateKey, data) {
  const encoder = new TextEncoder()
  const encoded = encoder.encode(data)
  const signature = await crypto.subtle.sign(
    { name: 'ECDSA', hash: { name: 'SHA-256' } },
    privateKey,
    encoded,
  )
  return btoa(String.fromCharCode(...new Uint8Array(signature)))
}

/**
 * Export a public key as PEM-encoded SPKI.
 * @param {CryptoKey} publicKey
 * @returns {Promise<string>} PEM string
 */
export async function exportPublicKey(publicKey) {
  const exported = await crypto.subtle.exportKey('spki', publicKey)
  const b64 = btoa(String.fromCharCode(...new Uint8Array(exported)))
  const lines = b64.match(/.{1,64}/g)?.join('\n') ?? b64
  return `-----BEGIN PUBLIC KEY-----\n${lines}\n-----END PUBLIC KEY-----`
}

/**
 * Verify an ECDSA signature.
 * @param {CryptoKey} publicKey
 * @param {string} data - original string
 * @param {string} signatureB64 - base64 DER signature
 * @returns {Promise<boolean>}
 */
export async function verify(publicKey, data, signatureB64) {
  const encoder = new TextEncoder()
  const encoded = encoder.encode(data)
  const sigBytes = Uint8Array.from(atob(signatureB64), (c) => c.charCodeAt(0))
  return crypto.subtle.verify(
    { name: 'ECDSA', hash: { name: 'SHA-256' } },
    publicKey,
    sigBytes,
    encoded,
  )
}

/**
 * Import a public key from PEM-encoded SPKI.
 * @param {string} pem
 * @returns {Promise<CryptoKey>}
 */
export async function importPublicKeyFromPEM(pem) {
  const b64 = pem
    .replace('-----BEGIN PUBLIC KEY-----', '')
    .replace('-----END PUBLIC KEY-----', '')
    .replace(/\s/g, '')
  const der = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
  return crypto.subtle.importKey(
    'spki',
    der.buffer,
    { name: 'ECDSA', namedCurve: 'P-256' },
    true,
    ['verify'],
  )
}

/**
 * Compute SHA-256 hash of a string.
 * @param {string} data
 * @returns {Promise<string>} hex string
 */
export async function sha256(data) {
  const encoder = new TextEncoder()
  const buffer = await crypto.subtle.digest('SHA-256', encoder.encode(data))
  return Array.from(new Uint8Array(buffer))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('')
}

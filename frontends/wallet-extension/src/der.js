/**
 * DER/ASN.1 helpers for Hyperledger Fabric self-custody signing.
 *
 * Two things Fabric needs that Web Crypto does not give us directly:
 *   1. LOW-S DER signatures. Web Crypto ECDSA outputs raw r‖s (IEEE P1363) and
 *      does NOT guarantee s ≤ n/2. Fabric REJECTS high-S signatures (malleability
 *      guard), so we normalise s and DER-encode, exactly like Fabric's own signer.
 *   2. A PKCS#10 CSR built from a NON-EXTRACTABLE key. No CSR builder exists in
 *      Web Crypto, so we assemble the ASN.1 by hand and sign it with the key that
 *      never leaves the device.
 */

// NIST P-256 group order n, and n/2.
const N = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n
const HALF_N = N >> 1n

// ── low-level DER ───────────────────────────────────────────────────────────
function encodeLen(n) {
  if (n < 0x80) return [n]
  const bytes = []
  let v = n
  while (v > 0) {
    bytes.unshift(v & 0xff)
    v >>= 8
  }
  return [0x80 | bytes.length, ...bytes]
}

function tlv(tag, content) {
  return Uint8Array.from([tag, ...encodeLen(content.length), ...content])
}

function concat(parts) {
  const total = parts.reduce((n, p) => n + p.length, 0)
  const out = new Uint8Array(total)
  let o = 0
  for (const p of parts) {
    out.set(p, o)
    o += p.length
  }
  return out
}

const seq = (...parts) => tlv(0x30, concat(parts))
const set = (...parts) => tlv(0x31, concat(parts))
const utf8 = (s) => tlv(0x0c, new TextEncoder().encode(s))

// Encode a DER INTEGER from big-endian bytes (strip leading zeros; keep sign bit clear).
function integer(be) {
  let i = 0
  while (i < be.length - 1 && be[i] === 0) i++
  let body = be.slice(i)
  if (body[0] & 0x80) body = Uint8Array.from([0x00, ...body])
  return tlv(0x02, body)
}

function bigToBytes(v, length) {
  const out = new Uint8Array(length)
  for (let i = length - 1; i >= 0; i--) {
    out[i] = Number(v & 0xffn)
    v >>= 8n
  }
  return out
}

// Pre-encoded OIDs / algorithm identifiers.
const OID_COMMON_NAME = Uint8Array.from([0x06, 0x03, 0x55, 0x04, 0x03]) // 2.5.4.3
// AlgorithmIdentifier for ecdsa-with-SHA256 (1.2.840.10045.4.3.2), no params.
const ALG_ECDSA_SHA256 = Uint8Array.from([
  0x30, 0x0a, 0x06, 0x08, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x02,
])

// ── public API ──────────────────────────────────────────────────────────────

/**
 * Convert a raw ECDSA P-256 signature (64 bytes r‖s from Web Crypto) into a
 * low-S DER signature accepted by Fabric.
 * @param {ArrayBuffer|Uint8Array} raw
 * @returns {Uint8Array} DER SEQUENCE { INTEGER r, INTEGER s }
 */
export function rawSigToDer(raw) {
  const sig = raw instanceof Uint8Array ? raw : new Uint8Array(raw)
  if (sig.length !== 64) throw new Error(`unexpected ECDSA signature length ${sig.length}`)
  const rBytes = sig.slice(0, 32)
  let sVal = 0n
  for (const b of sig.slice(32, 64)) sVal = (sVal << 8n) | BigInt(b)
  if (sVal > HALF_N) sVal = N - sVal // low-S normalisation
  return seq(integer(rBytes), integer(bigToBytes(sVal, 32)))
}

/** Base64-encode a byte array. */
export function toB64(bytes) {
  let s = ''
  for (const b of bytes) s += String.fromCharCode(b)
  return btoa(s)
}

/** Wrap DER bytes as PEM with the given label. */
function toPEM(der, label) {
  const b64 = toB64(der).match(/.{1,64}/g)?.join('\n') ?? ''
  return `-----BEGIN ${label}-----\n${b64}\n-----END ${label}-----`
}

/**
 * Build a PKCS#10 CSR (PEM) for the given key pair, signed by the private key.
 * The private key may be non-extractable — we only sign with it.
 * @param {CryptoKeyPair} keyPair
 * @param {string} commonName  subject CN (cosmetic; Fabric CA sets CN = enrollment id)
 * @returns {Promise<string>} CSR in PEM form
 */
export async function buildCSR(keyPair, commonName) {
  const spki = new Uint8Array(await crypto.subtle.exportKey('spki', keyPair.publicKey))

  const subject = seq(set(seq(OID_COMMON_NAME, utf8(commonName))))
  const version = integer(Uint8Array.from([0x00]))
  const attributes = Uint8Array.from([0xa0, 0x00]) // [0] IMPLICIT SET OF Attribute (empty)

  const certificationRequestInfo = seq(version, subject, spki, attributes)

  const rawSig = await crypto.subtle.sign(
    { name: 'ECDSA', hash: { name: 'SHA-256' } },
    keyPair.privateKey,
    certificationRequestInfo,
  )
  const signature = tlv(0x03, Uint8Array.from([0x00, ...rawSigToDer(rawSig)])) // BIT STRING

  const csr = seq(certificationRequestInfo, ALG_ECDSA_SHA256, signature)
  return toPEM(csr, 'CERTIFICATE REQUEST')
}

/**
 * Sign a raw message with ECDSA/SHA-256 and return a low-S DER signature (base64).
 * The message is the exact bytes Fabric will hash — signing here does the SHA-256
 * internally, so the result equals ECDSA over the gateway's Digest (no double hash).
 * @param {CryptoKey} privateKey
 * @param {Uint8Array} message
 * @returns {Promise<string>} base64 low-S DER signature
 */
export async function signFabric(privateKey, message) {
  const raw = await crypto.subtle.sign(
    { name: 'ECDSA', hash: { name: 'SHA-256' } },
    privateKey,
    message,
  )
  return toB64(rawSigToDer(raw))
}

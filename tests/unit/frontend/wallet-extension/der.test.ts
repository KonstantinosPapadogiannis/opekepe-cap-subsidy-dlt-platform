// @vitest-environment node
//
// jsdom's window.crypto has no .subtle (verified: `typeof window.crypto.subtle === 'undefined'`),
// but der.js needs real Web Crypto (ECDSA sign, SPKI export). Node's global `crypto` has full
// WebCrypto support, so these tests run in the `node` environment instead of the suite default.
//
// DER parsing here is a small, independent reader — NOT reused from der.js — so these tests
// actually verify der.js's *output bytes*, not just that der.js agrees with itself.

import { describe, it, expect } from 'vitest'
import { verify as nodeVerify, createPublicKey } from 'node:crypto'
import { rawSigToDer, toB64, buildCSR, signFabric } from '../../../../frontends/wallet-extension/src/der.js'

// NIST P-256 group order, written independently of der.js's own constant.
const N = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n
const HALF_N = N >> 1n

function bigToBytes(v: bigint, length: number): Uint8Array {
  const out = new Uint8Array(length)
  for (let i = length - 1; i >= 0; i--) {
    out[i] = Number(v & 0xffn)
    v >>= 8n
  }
  return out
}

function readTLV(buf: Uint8Array, pos: number) {
  const tag = buf[pos]
  const lenByte = buf[pos + 1]
  let len: number
  let headerLen: number
  if (lenByte < 0x80) {
    len = lenByte
    headerLen = 2
  } else {
    const n = lenByte & 0x7f
    len = 0
    for (let i = 0; i < n; i++) len = (len << 8) | buf[pos + 2 + i]
    headerLen = 2 + n
  }
  const contentStart = pos + headerLen
  const contentEnd = contentStart + len
  return { tag, start: pos, contentStart, contentEnd, next: contentEnd }
}

function readSeqChildren(buf: Uint8Array, start: number, end: number) {
  const children: ReturnType<typeof readTLV>[] = []
  let pos = start
  while (pos < end) {
    const t = readTLV(buf, pos)
    children.push(t)
    pos = t.next
  }
  return children
}

function bytesToBigInt(buf: Uint8Array, start: number, end: number): bigint {
  let v = 0n
  for (let i = start; i < end; i++) v = (v << 8n) | BigInt(buf[i])
  return v
}

function decodeSignatureSeq(der: Uint8Array) {
  const outer = readTLV(der, 0)
  expect(outer.tag).toBe(0x30) // SEQUENCE
  const [rNode, sNode] = readSeqChildren(der, outer.contentStart, outer.contentEnd)
  expect(rNode.tag).toBe(0x02) // INTEGER
  expect(sNode.tag).toBe(0x02)
  return {
    r: bytesToBigInt(der, rNode.contentStart, rNode.contentEnd),
    s: bytesToBigInt(der, sNode.contentStart, sNode.contentEnd),
    rNode,
    sNode,
  }
}

function pemToDer(pem: string): Uint8Array {
  const b64 = pem.replace(/-----BEGIN [^-]+-----/, '').replace(/-----END [^-]+-----/, '').replace(/\s/g, '')
  return Uint8Array.from(Buffer.from(b64, 'base64'))
}

describe('rawSigToDer', () => {
  it('leaves s unchanged when s <= N/2', () => {
    const r = bigToBytes(1n, 32)
    const sVal = HALF_N - 5n
    const s = bigToBytes(sVal, 32)
    const raw = new Uint8Array([...r, ...s])
    const { s: outS } = decodeSignatureSeq(rawSigToDer(raw))
    expect(outS).toBe(sVal)
  })

  it('leaves s unchanged exactly at s === N/2 (boundary, not flipped)', () => {
    const r = bigToBytes(1n, 32)
    const s = bigToBytes(HALF_N, 32)
    const raw = new Uint8Array([...r, ...s])
    const { s: outS } = decodeSignatureSeq(rawSigToDer(raw))
    expect(outS).toBe(HALF_N)
  })

  it('flips s to N - s when s > N/2 (low-S normalisation)', () => {
    const r = bigToBytes(1n, 32)
    const sVal = HALF_N + 5n
    const s = bigToBytes(sVal, 32)
    const raw = new Uint8Array([...r, ...s])
    const { s: outS } = decodeSignatureSeq(rawSigToDer(raw))
    expect(outS).toBe(N - sVal)
  })

  it('prepends 0x00 to an INTEGER whose high bit is set (stays non-negative)', () => {
    const r = new Uint8Array(32)
    r[0] = 0x80 // high bit set — DER INTEGER must not look negative
    const s = bigToBytes(5n, 32)
    const raw = new Uint8Array([...r, ...s])
    const { rNode } = decodeSignatureSeq(rawSigToDer(raw))
    const len = rNode.contentEnd - rNode.contentStart
    expect(len).toBe(33)
  })

  it('throws on a signature that is not 64 bytes', () => {
    expect(() => rawSigToDer(new Uint8Array(63))).toThrow(/unexpected ECDSA signature length/)
    expect(() => rawSigToDer(new Uint8Array(65))).toThrow(/unexpected ECDSA signature length/)
  })
})

describe('toB64', () => {
  it('matches an independent base64 encoding (Node Buffer) across the full byte range', () => {
    const bytes = [0, 1, 2, 127, 128, 253, 254, 255]
    expect(toB64(Uint8Array.from(bytes))).toBe(Buffer.from(bytes).toString('base64'))
  })

  it('encodes an empty array as an empty string', () => {
    expect(toB64(new Uint8Array(0))).toBe('')
  })
})

async function genKeyPair(extractable = false) {
  return crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, extractable, ['sign', 'verify'])
}

describe('buildCSR', () => {
  it('builds a structurally valid, self-verifying CSR with the given CN, from a non-extractable key', async () => {
    const keyPair = await genKeyPair(false)
    const commonName = 'farmer_12345678'
    const pem = await buildCSR(keyPair, commonName)

    expect(pem.startsWith('-----BEGIN CERTIFICATE REQUEST-----')).toBe(true)
    expect(pem.trim().endsWith('-----END CERTIFICATE REQUEST-----')).toBe(true)

    const der = pemToDer(pem)
    const outer = readTLV(der, 0)
    expect(outer.tag).toBe(0x30)
    const [certReqInfo, algId, signature] = readSeqChildren(der, outer.contentStart, outer.contentEnd)
    expect(certReqInfo.tag).toBe(0x30)
    expect(algId.tag).toBe(0x30)
    expect(signature.tag).toBe(0x03) // BIT STRING

    const [version, subject, spki] = readSeqChildren(der, certReqInfo.contentStart, certReqInfo.contentEnd)
    expect(version.tag).toBe(0x02)
    expect(subject.tag).toBe(0x30)

    const [rdnSet] = readSeqChildren(der, subject.contentStart, subject.contentEnd)
    expect(rdnSet.tag).toBe(0x31) // SET
    const [atav] = readSeqChildren(der, rdnSet.contentStart, rdnSet.contentEnd)
    const [oid, cnValue] = readSeqChildren(der, atav.contentStart, atav.contentEnd)
    expect(oid.tag).toBe(0x06) // OID (commonName, 2.5.4.3)
    expect(cnValue.tag).toBe(0x0c) // UTF8String
    const cnBytes = der.slice(cnValue.contentStart, cnValue.contentEnd)
    expect(new TextDecoder().decode(cnBytes)).toBe(commonName)

    // Independently verify the signature over certificationRequestInfo using Node's crypto,
    // against a public key exported straight from the (real) key pair — not parsed back out
    // of the CSR — so this genuinely cross-checks buildCSR's signing step.
    const spkiBytes = new Uint8Array(await crypto.subtle.exportKey('spki', keyPair.publicKey))
    const pubKeyObj = createPublicKey({ key: Buffer.from(spkiBytes), format: 'der', type: 'spki' })
    // Full TLV bytes (tag+length+content) — this is exactly what buildCSR signed, since
    // `certificationRequestInfo` in der.js already includes its own SEQUENCE tag+length.
    const certReqInfoBytes = der.slice(certReqInfo.start, certReqInfo.next)
    // BIT STRING content: first byte is the "unused bits" count (0 here), rest is the DER signature.
    const sigDer = der.slice(signature.contentStart + 1, signature.contentEnd)
    const ok = nodeVerify('sha256', Buffer.from(certReqInfoBytes), { key: pubKeyObj, dsaEncoding: 'der' }, Buffer.from(sigDer))
    expect(ok).toBe(true)
    // spki region should also match, confirming the CSR actually embeds this key's public part.
    // Compare content-only (strip each side's own outer SEQUENCE tag+length independently, no
    // hardcoded offset) since buildCSR splices the *whole* exported SPKI buffer in as one TLV.
    const spkiOuter = readTLV(spkiBytes, 0)
    expect(der.slice(spki.contentStart, spki.contentEnd)).toEqual(
      spkiBytes.slice(spkiOuter.contentStart, spkiOuter.contentEnd),
    )
  })
})

describe('signFabric', () => {
  it('produces a base64 low-S DER signature that Node independently verifies', async () => {
    const keyPair = await genKeyPair(true)
    const message = new TextEncoder().encode('proposal-bytes-to-sign')
    const sigB64 = await signFabric(keyPair.privateKey, message)

    const sigDer = Uint8Array.from(Buffer.from(sigB64, 'base64'))
    const { s } = decodeSignatureSeq(sigDer)
    expect(s <= HALF_N).toBe(true) // low-S guaranteed

    const spkiBytes = new Uint8Array(await crypto.subtle.exportKey('spki', keyPair.publicKey))
    const pubKeyObj = createPublicKey({ key: Buffer.from(spkiBytes), format: 'der', type: 'spki' })
    const ok = nodeVerify('sha256', Buffer.from(message), { key: pubKeyObj, dsaEncoding: 'der' }, Buffer.from(sigDer))
    expect(ok).toBe(true)
  })

  it('rejects verification against a tampered message (adversarial: no accidental universal-verify bug)', async () => {
    const keyPair = await genKeyPair(true)
    const message = new TextEncoder().encode('original')
    const sigB64 = await signFabric(keyPair.privateKey, message)
    const sigDer = Uint8Array.from(Buffer.from(sigB64, 'base64'))

    const spkiBytes = new Uint8Array(await crypto.subtle.exportKey('spki', keyPair.publicKey))
    const pubKeyObj = createPublicKey({ key: Buffer.from(spkiBytes), format: 'der', type: 'spki' })
    const tampered = new TextEncoder().encode('tampered')
    const ok = nodeVerify('sha256', Buffer.from(tampered), { key: pubKeyObj, dsaEncoding: 'der' }, Buffer.from(sigDer))
    expect(ok).toBe(false)
  })
})

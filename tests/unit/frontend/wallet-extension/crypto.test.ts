// @vitest-environment node
//
// Needs real Web Crypto (jsdom's window.crypto has no .subtle) — same rationale as der.test.ts.

import { describe, it, expect } from 'vitest'
import { verify as nodeVerify, createPublicKey } from 'node:crypto'
import {
  generateKeyPair,
  sign,
  verify,
  exportPublicKey,
  importPublicKeyFromPEM,
  sha256,
} from '../../../../frontends/wallet-extension/src/crypto.js'

describe('generateKeyPair', () => {
  it('produces an extractable ECDSA P-256 key pair (needed for the encrypted full-backup/export flow — see keystore.js)', async () => {
    const { privateKey, publicKey } = await generateKeyPair()
    expect(privateKey.algorithm).toMatchObject({ name: 'ECDSA', namedCurve: 'P-256' })
    expect(privateKey.extractable).toBe(true)
    expect(publicKey.extractable).toBe(true)
    await expect(crypto.subtle.exportKey('pkcs8', privateKey)).resolves.toBeInstanceOf(ArrayBuffer)
    await expect(crypto.subtle.exportKey('spki', publicKey)).resolves.toBeInstanceOf(ArrayBuffer)
  })
})

describe('sign / verify', () => {
  it('round-trips: verify(publicKey, data, sign(privateKey, data)) is true', async () => {
    const { privateKey, publicKey } = await generateKeyPair()
    const sigB64 = await sign(privateKey, 'hello fabric')
    expect(await verify(publicKey, 'hello fabric', sigB64)).toBe(true)
  })

  it('rejects a signature checked against different data (tampered payload)', async () => {
    const { privateKey, publicKey } = await generateKeyPair()
    const sigB64 = await sign(privateKey, 'original')
    expect(await verify(publicKey, 'tampered', sigB64)).toBe(false)
  })

  it('rejects a signature checked against a different key pair entirely', async () => {
    const a = await generateKeyPair()
    const b = await generateKeyPair()
    const sigB64 = await sign(a.privateKey, 'hello')
    expect(await verify(b.publicKey, 'hello', sigB64)).toBe(false)
  })

  it('produces a raw (IEEE P1363 r||s) signature — independently verifiable by node:crypto with dsaEncoding "ieee-p1363", NOT as DER', async () => {
    const { privateKey, publicKey } = await generateKeyPair()
    const sigB64 = await sign(privateKey, 'cross-check')
    const sigBytes = Buffer.from(sigB64, 'base64')
    expect(sigBytes.length).toBe(64) // r(32) || s(32), no DER framing

    const spki = new Uint8Array(await crypto.subtle.exportKey('spki', publicKey))
    const pubKeyObj = createPublicKey({ key: Buffer.from(spki), format: 'der', type: 'spki' })
    const ok = nodeVerify(
      'sha256',
      Buffer.from('cross-check'),
      { key: pubKeyObj, dsaEncoding: 'ieee-p1363' },
      sigBytes,
    )
    expect(ok).toBe(true)
  })
})

describe('exportPublicKey / importPublicKeyFromPEM', () => {
  it('exports PEM framed with headers and 64-char-wrapped base64 body', async () => {
    const { publicKey } = await generateKeyPair()
    const pem = await exportPublicKey(publicKey)
    expect(pem.startsWith('-----BEGIN PUBLIC KEY-----\n')).toBe(true)
    expect(pem.endsWith('-----END PUBLIC KEY-----')).toBe(true)
    const body = pem.split('\n').slice(1, -1)
    for (const line of body.slice(0, -1)) expect(line.length).toBe(64)
  })

  it('round-trips through PEM: imported key verifies a signature made by the original key pair', async () => {
    const { privateKey, publicKey } = await generateKeyPair()
    const pem = await exportPublicKey(publicKey)
    const imported = await importPublicKeyFromPEM(pem)

    const sigB64 = await sign(privateKey, 'pem round trip')
    expect(await verify(imported, 'pem round trip', sigB64)).toBe(true)
  })

  it('imported key is verify-only (cannot be misused to sign)', async () => {
    const { publicKey } = await generateKeyPair()
    const imported = await importPublicKeyFromPEM(await exportPublicKey(publicKey))
    expect(imported.usages).toEqual(['verify'])
    expect(imported.type).toBe('public')
  })
})

describe('sha256', () => {
  it('matches known SHA-256 test vectors', async () => {
    expect(await sha256('')).toBe('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855')
    expect(await sha256('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
  })

  it('is sensitive to every input byte (avalanche sanity check, not just length)', async () => {
    const a = await sha256('input-a')
    const b = await sha256('input-b')
    expect(a).not.toBe(b)
    expect(a).toHaveLength(64)
  })
})

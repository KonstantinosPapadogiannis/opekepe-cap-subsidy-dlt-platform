// @vitest-environment node
//
// storage.js talks to the global `indexedDB` directly (not `window.indexedDB`), and round-trips
// real CryptoKey objects (public key) plus plain ciphertext envelopes (private key) — so this
// needs both a Web-Crypto-capable environment (Node's built-in global `crypto`, see der.test.ts)
// and an IndexedDB polyfill. `fake-indexeddb/auto` registers `indexedDB`/`IDBKeyRange` as
// globals, matching what storage.js expects.
//
// fake-indexeddb keeps its database in memory for the lifetime of the process, so tests share
// state unless explicitly cleared — beforeEach resets both object stores via storage.js's own
// clear functions (no reaching into IndexedDB internals).

import 'fake-indexeddb/auto'
import { describe, it, expect, beforeEach } from 'vitest'
import * as storage from '../../../../frontends/wallet-extension/src/storage.js'

async function genKeyPair(extractable = false) {
  return crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, extractable, ['sign', 'verify'])
}

const FAKE_ENVELOPE = { kdf: { name: 'PBKDF2', salt: 'abc' }, cipher: { name: 'AES-GCM', iv: 'def' }, ciphertext: 'ghi' }

beforeEach(async () => {
  await storage.clearKeys()
  await storage.clearCert()
})

describe('public key storage', () => {
  it('returns null before anything is stored', async () => {
    expect(await storage.getPublicKey()).toBeNull()
  })

  it('round-trips a stored public key as a real, usable CryptoKey', async () => {
    const keyPair = await genKeyPair()
    await storage.storePublicKey(keyPair.publicKey)

    const publicKey = await storage.getPublicKey()
    expect(publicKey).not.toBeNull()
    expect((publicKey as CryptoKey).type).toBe('public')
    expect((publicKey as CryptoKey).algorithm).toMatchObject({ name: 'ECDSA', namedCurve: 'P-256' })

    const jwkOriginal = await crypto.subtle.exportKey('jwk', keyPair.publicKey)
    const jwkStored = await crypto.subtle.exportKey('jwk', publicKey as CryptoKey)
    expect(jwkStored).toEqual(jwkOriginal)
  })

  it('storePublicKey overwrites the previous entry rather than accumulating', async () => {
    const first = await genKeyPair()
    const second = await genKeyPair()
    await storage.storePublicKey(first.publicKey)
    await storage.storePublicKey(second.publicKey)

    const stored = await storage.getPublicKey()
    const firstJwk = await crypto.subtle.exportKey('jwk', first.publicKey)
    const secondJwk = await crypto.subtle.exportKey('jwk', second.publicKey)
    const storedJwk = await crypto.subtle.exportKey('jwk', stored as CryptoKey)
    expect(storedJwk).toEqual(secondJwk)
    expect(storedJwk).not.toEqual(firstJwk)
  })
})

describe('pending (plaintext) private key storage — brief pre-passphrase window', () => {
  it('returns null before anything is stored', async () => {
    expect(await storage.getPendingPrivateKey()).toBeNull()
  })

  it('round-trips a real, usable CryptoKey', async () => {
    const keyPair = await genKeyPair()
    await storage.storePendingPrivateKey(keyPair.privateKey)

    const pending = await storage.getPendingPrivateKey()
    expect(pending).not.toBeNull()
    expect((pending as CryptoKey).type).toBe('private')

    const message = new TextEncoder().encode('round-trip check')
    const sig = await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, pending as CryptoKey, message)
    const ok = await crypto.subtle.verify({ name: 'ECDSA', hash: 'SHA-256' }, keyPair.publicKey, sig, message)
    expect(ok).toBe(true)
  })

  it('clearPendingPrivateKey removes it without touching the public key', async () => {
    const keyPair = await genKeyPair()
    await storage.storePendingPrivateKey(keyPair.privateKey)
    await storage.storePublicKey(keyPair.publicKey)

    await storage.clearPendingPrivateKey()

    expect(await storage.getPendingPrivateKey()).toBeNull()
    expect(await storage.getPublicKey()).not.toBeNull()
  })
})

describe('encrypted private key envelope storage (at rest)', () => {
  it('returns null before anything is stored', async () => {
    expect(await storage.getEncryptedPrivateKeyEnvelope()).toBeNull()
  })

  it('round-trips the exact envelope object given to it (opaque ciphertext, never decrypted here)', async () => {
    await storage.storeEncryptedPrivateKey(FAKE_ENVELOPE)
    expect(await storage.getEncryptedPrivateKeyEnvelope()).toEqual(FAKE_ENVELOPE)
  })

  it('storeEncryptedPrivateKey overwrites the previous envelope rather than accumulating', async () => {
    await storage.storeEncryptedPrivateKey(FAKE_ENVELOPE)
    const other = { ...FAKE_ENVELOPE, ciphertext: 'different' }
    await storage.storeEncryptedPrivateKey(other)
    expect(await storage.getEncryptedPrivateKeyEnvelope()).toEqual(other)
  })
})

describe('cert storage', () => {
  it('returns null before anything is stored', async () => {
    expect(await storage.getCert()).toBeNull()
  })

  it('round-trips PEM + farmerId + mspId, and stamps storedAt', async () => {
    const pem = '-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----'
    await storage.storeCert(pem, 'farmer_afm123', 'FarmersMSP')

    const cert = await storage.getCert()
    expect(cert).toMatchObject({ pem, farmerId: 'farmer_afm123', mspId: 'FarmersMSP' })
    expect(typeof cert!.storedAt).toBe('string')
    expect(Number.isNaN(Date.parse(cert!.storedAt))).toBe(false)
  })

  it('clearCert empties the cert store without touching the key store', async () => {
    await storage.storeEncryptedPrivateKey(FAKE_ENVELOPE)
    await storage.storeCert('-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----', 'farmer_1', 'FarmersMSP')

    await storage.clearCert()

    expect(await storage.getCert()).toBeNull()
    expect(await storage.getEncryptedPrivateKeyEnvelope()).not.toBeNull() // untouched
  })
})

describe('clearKeys', () => {
  it('empties public key, pending plaintext key AND the encrypted envelope, without touching certs', async () => {
    const keyPair = await genKeyPair()
    await storage.storePublicKey(keyPair.publicKey)
    await storage.storePendingPrivateKey(keyPair.privateKey)
    await storage.storeEncryptedPrivateKey(FAKE_ENVELOPE)
    await storage.storeCert('-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----', 'farmer_1', 'FarmersMSP')

    await storage.clearKeys()

    expect(await storage.getPublicKey()).toBeNull()
    expect(await storage.getPendingPrivateKey()).toBeNull()
    expect(await storage.getEncryptedPrivateKeyEnvelope()).toBeNull()
    expect(await storage.getCert()).not.toBeNull() // untouched
  })
})

describe('isWalletReady', () => {
  it('is false with nothing stored', async () => {
    expect(await storage.isWalletReady()).toBe(false)
  })

  it('is false with only a pending private key (no cert yet)', async () => {
    await storage.storePendingPrivateKey((await genKeyPair()).privateKey)
    expect(await storage.isWalletReady()).toBe(false)
  })

  it('is false with only an encrypted envelope (no cert yet)', async () => {
    await storage.storeEncryptedPrivateKey(FAKE_ENVELOPE)
    expect(await storage.isWalletReady()).toBe(false)
  })

  it('is false with only a cert stored (no private key material)', async () => {
    await storage.storeCert('-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----', 'farmer_1', 'FarmersMSP')
    expect(await storage.isWalletReady()).toBe(false)
  })

  it('is true with a pending plaintext key + cert (mid-enrollment, before passphrase is set)', async () => {
    await storage.storePendingPrivateKey((await genKeyPair()).privateKey)
    await storage.storeCert('-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----', 'farmer_1', 'FarmersMSP')
    expect(await storage.isWalletReady()).toBe(true)
  })

  it('is true with the encrypted envelope + cert (fully set up)', async () => {
    await storage.storeEncryptedPrivateKey(FAKE_ENVELOPE)
    await storage.storeCert('-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----', 'farmer_1', 'FarmersMSP')
    expect(await storage.isWalletReady()).toBe(true)
  })
})

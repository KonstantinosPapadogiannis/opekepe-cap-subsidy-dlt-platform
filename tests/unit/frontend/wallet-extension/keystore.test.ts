// @vitest-environment node
//
// Needs real Web Crypto (jsdom's window.crypto has no .subtle) — same rationale as crypto.test.ts.
// keystore.js is pure crypto with no chrome.*/storage.js dependency, so no IndexedDB polyfill needed.

import { describe, it, expect } from 'vitest'
import { generateKeyPair, sign, verify } from '../../../../frontends/wallet-extension/src/crypto.js'
import {
  deriveKeyFromPassphrase,
  encryptBytes,
  decryptBytes,
  exportEncryptedKeystore,
  importEncryptedKeystore,
} from '../../../../frontends/wallet-extension/src/keystore.js'

const CERT_PEM = '-----BEGIN CERTIFICATE-----\nFAKE\n-----END CERTIFICATE-----'
const FARMER_ID = 'farmer_012345678'
const MSP_ID = 'FarmersMSP'

async function seedWallet() {
  const keyPair = await generateKeyPair()
  const certData = { pem: CERT_PEM, farmerId: FARMER_ID, mspId: MSP_ID }
  return { keyPair, certData }
}

describe('deriveKeyFromPassphrase', () => {
  it('is deterministic: same passphrase + salt + iterations → keys that decrypt each other\'s ciphertext', async () => {
    const salt = crypto.getRandomValues(new Uint8Array(16))
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const keyA = await deriveKeyFromPassphrase('correct horse battery staple', salt, 1000)
    const keyB = await deriveKeyFromPassphrase('correct horse battery staple', salt, 1000)

    const ciphertext = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, keyA, new TextEncoder().encode('hi'))
    const plaintext = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, keyB, ciphertext)
    expect(new TextDecoder().decode(plaintext)).toBe('hi')
  })

  it('produces a non-extractable AES-GCM key (defense in depth: derived key never leaves crypto.subtle)', async () => {
    const salt = crypto.getRandomValues(new Uint8Array(16))
    const key = await deriveKeyFromPassphrase('some passphrase 1234', salt, 1000)
    expect(key.extractable).toBe(false)
    expect(key.algorithm).toMatchObject({ name: 'AES-GCM', length: 256 })
  })
})

describe('encryptBytes / decryptBytes — shared envelope primitive', () => {
  it('round-trips arbitrary bytes', async () => {
    const plaintext = new TextEncoder().encode('some private key bytes, in spirit')
    const envelope = await encryptBytes(plaintext, 'a strong passphrase 123')
    const decrypted = await decryptBytes(envelope, 'a strong passphrase 123')
    expect(new TextDecoder().decode(decrypted)).toBe('some private key bytes, in spirit')
  })

  it('uses a fresh random salt and IV on every call (no nonce reuse)', async () => {
    const plaintext = new TextEncoder().encode('same input twice')
    const envelopeA = await encryptBytes(plaintext, 'a strong passphrase 123')
    const envelopeB = await encryptBytes(plaintext, 'a strong passphrase 123')
    expect(envelopeA.kdf.salt).not.toBe(envelopeB.kdf.salt)
    expect(envelopeA.cipher.iv).not.toBe(envelopeB.cipher.iv)
    expect(envelopeA.ciphertext).not.toBe(envelopeB.ciphertext)
  })

  it('rejects a passphrase shorter than the minimum length', async () => {
    await expect(encryptBytes(new Uint8Array([1, 2, 3]), 'short')).rejects.toThrow()
  })

  it('rejects an empty passphrase', async () => {
    await expect(encryptBytes(new Uint8Array([1, 2, 3]), '')).rejects.toThrow()
  })

  it('decryptBytes fails cleanly on the wrong passphrase (AES-GCM auth-tag mismatch, not a crash)', async () => {
    const envelope = await encryptBytes(new TextEncoder().encode('secret'), 'correct passphrase 123')
    await expect(decryptBytes(envelope, 'totally wrong passphrase')).rejects.toThrow()
  })

  it('decryptBytes fails cleanly on corrupted ciphertext', async () => {
    const envelope = await encryptBytes(new TextEncoder().encode('secret'), 'a strong passphrase 123')
    const tampered = { ...envelope, ciphertext: envelope.ciphertext.slice(0, -4) + 'AAAA' }
    await expect(decryptBytes(tampered, 'a strong passphrase 123')).rejects.toThrow()
  })

  it('decryptBytes rejects a missing passphrase', async () => {
    const envelope = await encryptBytes(new TextEncoder().encode('secret'), 'a strong passphrase 123')
    await expect(decryptBytes(envelope, '')).rejects.toThrow()
  })
})

describe('exportEncryptedKeystore / importEncryptedKeystore round trip', () => {
  it('restores a private key that still signs data verifiable by the original public key', async () => {
    const { keyPair, certData } = await seedWallet()
    const bundle = await exportEncryptedKeystore(
      { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData },
      'a strong export passphrase',
    )

    const result = await importEncryptedKeystore(bundle, 'a strong export passphrase')
    expect(result.farmerId).toBe(FARMER_ID)
    expect(result.mspId).toBe(MSP_ID)
    expect(result.certificatePEM).toBe(CERT_PEM)

    const sigB64 = await sign(result.privateKey, 'recovered wallet payload')
    expect(await verify(keyPair.publicKey, 'recovered wallet payload', sigB64)).toBe(true)
  })

  it('bundle carries no Chrome-extension-specific fields (forward-compatible file format)', async () => {
    const { keyPair, certData } = await seedWallet()
    const bundle = await exportEncryptedKeystore(
      { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData },
      'a strong export passphrase',
    )
    const keys = Object.keys(bundle).sort()
    expect(keys).toEqual(['ciphertext', 'cipher', 'createdAt', 'farmerId', 'kdf', 'type', 'version'].sort())
    expect(bundle.type).toBe('OPEKEPE-Wallet-Full-Backup')
  })

  it('encrypts under a fresh random salt and IV on every export (no nonce reuse)', async () => {
    const { keyPair, certData } = await seedWallet()
    const wallet = { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData }
    const bundleA = await exportEncryptedKeystore(wallet, 'a strong export passphrase')
    const bundleB = await exportEncryptedKeystore(wallet, 'a strong export passphrase')
    expect(bundleA.kdf.salt).not.toBe(bundleB.kdf.salt)
    expect(bundleA.cipher.iv).not.toBe(bundleB.cipher.iv)
    expect(bundleA.ciphertext).not.toBe(bundleB.ciphertext)
  })
})

describe('exportEncryptedKeystore adversarial cases', () => {
  it('rejects a passphrase shorter than the minimum length', async () => {
    const { keyPair, certData } = await seedWallet()
    await expect(
      exportEncryptedKeystore({ privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData }, 'short'),
    ).rejects.toThrow()
  })

  it('rejects an empty passphrase', async () => {
    const { keyPair, certData } = await seedWallet()
    await expect(
      exportEncryptedKeystore({ privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData }, ''),
    ).rejects.toThrow()
  })

  it('refuses to export when no wallet material is given', async () => {
    await expect(exportEncryptedKeystore({}, 'a strong export passphrase')).rejects.toThrow()
  })

  it('refuses to export a key pair with no cert data', async () => {
    const { keyPair } = await seedWallet()
    await expect(
      exportEncryptedKeystore({ privateKey: keyPair.privateKey, publicKey: keyPair.publicKey }, 'a strong export passphrase'),
    ).rejects.toThrow()
  })
})

describe('importEncryptedKeystore adversarial cases', () => {
  it('fails cleanly on the wrong passphrase (AES-GCM auth-tag mismatch, not a crash)', async () => {
    const { keyPair, certData } = await seedWallet()
    const bundle = await exportEncryptedKeystore(
      { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData },
      'correct passphrase 123',
    )
    await expect(importEncryptedKeystore(bundle, 'totally wrong passphrase')).rejects.toThrow()
  })

  it('fails cleanly on corrupted ciphertext', async () => {
    const { keyPair, certData } = await seedWallet()
    const bundle = await exportEncryptedKeystore(
      { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData },
      'a strong export passphrase',
    )
    const tampered = { ...bundle, ciphertext: bundle.ciphertext.slice(0, -4) + 'AAAA' }
    await expect(importEncryptedKeystore(tampered, 'a strong export passphrase')).rejects.toThrow()
  })

  it('rejects a bundle with the wrong "type" tag (not an OPEKEPE keystore file)', async () => {
    const { keyPair, certData } = await seedWallet()
    const bundle = await exportEncryptedKeystore(
      { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData },
      'a strong export passphrase',
    )
    const wrongType = { ...bundle, type: 'SomeOtherWalletFormat' }
    await expect(importEncryptedKeystore(wrongType, 'a strong export passphrase')).rejects.toThrow()
  })

  it('rejects a missing passphrase', async () => {
    const { keyPair, certData } = await seedWallet()
    const bundle = await exportEncryptedKeystore(
      { privateKey: keyPair.privateKey, publicKey: keyPair.publicKey, certData },
      'a strong export passphrase',
    )
    await expect(importEncryptedKeystore(bundle, '')).rejects.toThrow()
  })
})

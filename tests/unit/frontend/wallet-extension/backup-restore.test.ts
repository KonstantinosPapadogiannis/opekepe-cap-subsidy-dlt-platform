// @vitest-environment node
//
// Coverage of the message handlers in background.js that sign-gate.test.ts and
// the lock-flow/sign-flow e2e specs never exercise: BUILD_CSR/STORE_CERT/GET_CERT
// (enrollment), EXPORT_KEYSTORE (public export), EXPORT_FULL_BACKUP/IMPORT_FULL_BACKUP
// (encrypted device-migration bundle) and CLEAR_WALLET (wipe). These are the wallet's
// second most security-sensitive surface after SIGN_FABRIC: a bug here either leaks
// the private key (EXPORT_KEYSTORE accidentally including it), restores a wallet
// under the wrong passphrase, or fails to fully wipe on CLEAR_WALLET. Driven against
// the REAL background.js service worker (chrome.* shim + fake-indexeddb), exactly
// like sign-gate.test.ts.

import 'fake-indexeddb/auto'
import { describe, it, expect, beforeEach } from 'vitest'

const WALLET_CERT = '-----BEGIN CERTIFICATE-----\nWALLETIDENTITYAAAA\n-----END CERTIFICATE-----'
const AFM = '800000123'
const PASSWORD = 'correct horse battery staple'
const BACKUP_PASSPHRASE = 'a different very strong backup passphrase'

// ── chrome.* shim: fresh Map-backed session, captured message listener ────────────
const sessionStore = new Map<string, unknown>()
const messageListeners: Array<(m: any, s: any, r: (v: any) => void) => void> = []
;(globalThis as any).chrome = {
  runtime: {
    onMessage: { addListener: (fn: any) => messageListeners.push(fn) },
    onInstalled: { addListener: () => {} },
    // Το GET_STATUS επιστρέφει `version` από το manifest από τότε που προστέθηκε το
    // SIGN_SESSION. Χωρίς αυτό το stub, ΚΑΘΕ GET_STATUS πετούσε «getManifest is not
    // a function» και γύριζε {success:false} — τέσσερα tests εδώ κοκκίνιζαν με
    // μήνυμα που έδειχνε προς τη ροή εγγραφής, όχι προς το shim.
    getManifest: () => ({ version: '1.0.0' }),
  },
  storage: {
    session: {
      async get(key: string) { return sessionStore.has(key) ? { [key]: sessionStore.get(key) } : {} },
      async set(obj: Record<string, unknown>) { for (const [k, v] of Object.entries(obj)) sessionStore.set(k, v) },
      async remove(key: string) { sessionStore.delete(key) },
    },
  },
  alarms: { create: () => {}, clear: () => {}, onAlarm: { addListener: () => {} } },
  tabs: { query: async () => [], sendMessage: () => Promise.resolve() },
}

// Import the REAL service worker (registers the onMessage listener) + storage (to reset state).
const storage = await import('../../../../frontends/wallet-extension/src/storage.js')
await import('../../../../frontends/wallet-extension/background.js')

/** Invoke the real background message handler exactly like the popup/content bridge does. */
function invoke(message: any): Promise<any> {
  return new Promise((resolve) => messageListeners[0](message, {}, resolve))
}

/** Full first-time enrollment: key + CSR → password (encrypt at rest, cache, unlock) → cert. */
async function enroll(afm = AFM, cert = WALLET_CERT) {
  const csr = await invoke({ type: 'BUILD_CSR', payload: { afm } })
  expect(csr.success).toBe(true)
  expect(await invoke({ type: 'SET_PASSWORD', payload: { password: PASSWORD } })).toMatchObject({ success: true })
  expect(await invoke({ type: 'STORE_CERT', payload: { cert, farmerId: afm, mspId: 'FarmersMSP' } })).toMatchObject({ success: true })
  return csr
}

beforeEach(async () => {
  sessionStore.clear()
  await storage.clearKeys()
  await storage.clearCert()
})

describe('Enrollment — BUILD_CSR / STORE_CERT / GET_CERT', () => {
  it('rejects BUILD_CSR without an afm', async () => {
    const res = await invoke({ type: 'BUILD_CSR', payload: {} })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/afm is required/)
  })

  it('BUILD_CSR on a fresh wallet returns a CSR and public key without requiring unlock first', async () => {
    const res = await invoke({ type: 'BUILD_CSR', payload: { afm: AFM } })
    expect(res.success).toBe(true)
    expect(res.fabricId).toBe(`farmer_${AFM}`)
    expect(res.csrPEM).toContain('CERTIFICATE REQUEST')
    expect(res.publicKeyPEM).toContain('PUBLIC KEY')
  })

  it('rejects STORE_CERT missing cert or farmerId', async () => {
    await invoke({ type: 'BUILD_CSR', payload: { afm: AFM } })
    const noCert = await invoke({ type: 'STORE_CERT', payload: { farmerId: AFM } })
    expect(noCert.success).toBe(false)
    expect(noCert.error).toMatch(/cert is required/)

    const noFarmerId = await invoke({ type: 'STORE_CERT', payload: { cert: WALLET_CERT } })
    expect(noFarmerId.success).toBe(false)
    expect(noFarmerId.error).toMatch(/farmerId is required/)
  })

  it('GET_CERT fails cleanly before enrollment', async () => {
    const res = await invoke({ type: 'GET_CERT' })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/No certificate stored/)
  })

  it('GET_CERT returns exactly what STORE_CERT persisted, end to end through enrollment', async () => {
    await enroll()
    const res = await invoke({ type: 'GET_CERT' })
    expect(res).toMatchObject({ success: true, cert: WALLET_CERT, farmerId: AFM, mspId: 'FarmersMSP' })
  })

  it('GET_STATUS reflects isEnrolled/needsSetup/isLocked transitions across the enrollment flow', async () => {
    expect(await invoke({ type: 'GET_STATUS' })).toMatchObject({ success: true, isEnrolled: false })

    await invoke({ type: 'BUILD_CSR', payload: { afm: AFM } })
    // Key generated + pending, but no password set yet and no cert stored — still not "enrolled"
    // (isEnrolled is driven by isWalletReady(), which requires a stored cert).
    expect(await invoke({ type: 'GET_STATUS' })).toMatchObject({ success: true, isEnrolled: false })

    await invoke({ type: 'STORE_CERT', payload: { cert: WALLET_CERT, farmerId: AFM, mspId: 'FarmersMSP' } })
    const beforePassword = await invoke({ type: 'GET_STATUS' })
    expect(beforePassword).toMatchObject({ success: true, isEnrolled: true, needsSetup: true, isLocked: true })

    await invoke({ type: 'SET_PASSWORD', payload: { password: PASSWORD } })
    const afterPassword = await invoke({ type: 'GET_STATUS' })
    expect(afterPassword).toMatchObject({ success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: AFM })
  })
})

describe('EXPORT_KEYSTORE — public-only export, never leaks the private key', () => {
  it('fails cleanly when nothing is enrolled', async () => {
    const res = await invoke({ type: 'EXPORT_KEYSTORE' })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/nothing to export/)
  })

  it('exports cert + public key metadata, and the JSON contains no private-key material', async () => {
    await enroll()
    const res = await invoke({ type: 'EXPORT_KEYSTORE' })
    expect(res.success).toBe(true)
    expect(res.keystore).toMatchObject({
      type: 'OPEKEPE-Wallet-Public-Keystore',
      farmerId: AFM,
      mspId: 'FarmersMSP',
      certificatePEM: WALLET_CERT,
    })
    expect(res.keystore.publicKeyPEM).toContain('PUBLIC KEY')

    const serialized = JSON.stringify(res.keystore)
    expect(serialized).not.toMatch(/PRIVATE KEY/)
    expect(serialized.toLowerCase()).not.toContain('pkcs8')
  })

  it('works even while locked (no unlock gate on the public export)', async () => {
    await enroll()
    await invoke({ type: 'LOCK_WALLET' })
    const res = await invoke({ type: 'EXPORT_KEYSTORE' })
    expect(res.success).toBe(true)
  })
})

describe('EXPORT_FULL_BACKUP — encrypted device-migration bundle', () => {
  it('refuses when the wallet is locked', async () => {
    await enroll()
    await invoke({ type: 'LOCK_WALLET' })
    const res = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: PASSWORD } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/κλειδωμένο/)
  })

  it('refuses with the wrong at-rest password even while nominally unlocked', async () => {
    await enroll()
    const res = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: 'totally wrong password' } })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/Λάθος κωδικός|κατεστραμμένο/)
  })

  it('produces an encrypted bundle whose ciphertext contains no plaintext key/cert material', async () => {
    await enroll()
    const res = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: PASSWORD } })
    expect(res.success).toBe(true)
    expect(res.bundle).toMatchObject({ type: 'OPEKEPE-Wallet-Full-Backup', farmerId: AFM })
    expect(res.bundle.ciphertext).toBeTruthy()
    expect(res.bundle.kdf).toBeTruthy()
    expect(res.bundle.cipher).toBeTruthy()

    const serialized = JSON.stringify(res.bundle)
    expect(serialized).not.toContain(WALLET_CERT)
    expect(serialized).not.toMatch(/PRIVATE KEY/)
  })
})

describe('IMPORT_FULL_BACKUP — restores a full wallet from an EXPORT_FULL_BACKUP bundle', () => {
  it('round-trips: export from one enrolled wallet, wipe, import restores cert/farmerId/mspId and can sign again', async () => {
    await enroll()
    const exported = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: PASSWORD } })
    expect(exported.success).toBe(true)

    await invoke({ type: 'CLEAR_WALLET' })
    expect(await invoke({ type: 'GET_STATUS' })).toMatchObject({ isEnrolled: false })

    const imported = await invoke({
      type: 'IMPORT_FULL_BACKUP',
      payload: { bundle: exported.bundle, passphrase: PASSWORD },
    })
    expect(imported).toMatchObject({ success: true, farmerId: AFM, mspId: 'FarmersMSP' })

    const status = await invoke({ type: 'GET_STATUS' })
    expect(status).toMatchObject({ isEnrolled: true, needsSetup: false, isLocked: false, farmerId: AFM })

    const cert = await invoke({ type: 'GET_CERT' })
    expect(cert).toMatchObject({ success: true, cert: WALLET_CERT, farmerId: AFM })
  })

  it('re-encrypts the restored key at rest under the exact passphrase supplied to IMPORT_FULL_BACKUP', async () => {
    // handleExportFullBackup verifies `password` against the at-rest envelope and
    // reuses that same value as the bundle's encryption passphrase (background.js:264-277)
    // — so a bundle from this device only ever decrypts with PASSWORD. handleImportFullBackup
    // then re-encrypts the recovered key at rest under that same passphrase value
    // (background.js:299): after import, UNLOCK must accept exactly it and reject others.
    await enroll()
    const exported = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: PASSWORD } })
    await invoke({ type: 'CLEAR_WALLET' })

    const imported = await invoke({
      type: 'IMPORT_FULL_BACKUP',
      payload: { bundle: exported.bundle, passphrase: PASSWORD },
    })
    expect(imported.success).toBe(true)

    // Session is unlocked immediately post-import (no extra prompt) ...
    expect(await invoke({ type: 'GET_STATUS' })).toMatchObject({ isLocked: false })

    // ... and the vault at rest is now keyed to the import passphrase.
    await invoke({ type: 'LOCK_WALLET' })
    const wrongUnlock = await invoke({ type: 'UNLOCK', payload: { password: BACKUP_PASSPHRASE } })
    expect(wrongUnlock.success).toBe(false)

    const rightUnlock = await invoke({ type: 'UNLOCK', payload: { password: PASSWORD } })
    expect(rightUnlock.success).toBe(true)
  })

  it('rejects a corrupted/foreign bundle (wrong type tag)', async () => {
    const res = await invoke({
      type: 'IMPORT_FULL_BACKUP',
      payload: { bundle: { type: 'not-a-real-backup' }, passphrase: PASSWORD },
    })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/Μη έγκυρο αρχείο/)
  })

  it('rejects a real bundle with the wrong passphrase, and leaves no partial state behind', async () => {
    await enroll()
    const exported = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: PASSWORD } })
    await invoke({ type: 'CLEAR_WALLET' })

    const res = await invoke({
      type: 'IMPORT_FULL_BACKUP',
      payload: { bundle: exported.bundle, passphrase: 'nope not it' },
    })
    expect(res.success).toBe(false)
    expect(res.error).toMatch(/Λάθος κωδικός|κατεστραμμένο/)

    // Failed import must not have left a half-restored wallet.
    expect(await invoke({ type: 'GET_STATUS' })).toMatchObject({ isEnrolled: false })
  })

  it('IMPORT_FULL_BACKUP onto an ALREADY-enrolled, unlocked wallet overwrites its identity (device replaces its own key)', async () => {
    await enroll('800000123')
    const otherWallet = await (async () => {
      // Build a second, independent enrolled identity in isolation to export from.
      await invoke({ type: 'CLEAR_WALLET' })
      await enroll('800000999', '-----BEGIN CERTIFICATE-----\nOTHERWALLETXXXX\n-----END CERTIFICATE-----')
      const bundle = await invoke({ type: 'EXPORT_FULL_BACKUP', payload: { password: PASSWORD } })
      await invoke({ type: 'CLEAR_WALLET' })
      return bundle
    })()

    await enroll('800000123')
    const imported = await invoke({
      type: 'IMPORT_FULL_BACKUP',
      payload: { bundle: otherWallet.bundle, passphrase: PASSWORD },
    })
    expect(imported).toMatchObject({ success: true, farmerId: '800000999' })

    const status = await invoke({ type: 'GET_STATUS' })
    expect(status.farmerId).toBe('800000999')
  })
})

describe('CLEAR_WALLET — full wipe', () => {
  it('clears keys, cert and the unlock session; wallet reverts to fresh/unenrolled', async () => {
    await enroll()
    expect(await invoke({ type: 'IS_UNLOCKED' })).toMatchObject({ unlocked: true })

    const res = await invoke({ type: 'CLEAR_WALLET' })
    expect(res.success).toBe(true)

    expect(await invoke({ type: 'GET_STATUS' })).toMatchObject({ success: true, isEnrolled: false })
    expect(await invoke({ type: 'IS_UNLOCKED' })).toMatchObject({ unlocked: false })
    expect(await invoke({ type: 'GET_CERT' })).toMatchObject({ success: false })

    // A fresh BUILD_CSR after clearing must work exactly like true first enrollment.
    const csr = await invoke({ type: 'BUILD_CSR', payload: { afm: AFM } })
    expect(csr.success).toBe(true)
  })

  it('is idempotent — clearing an already-empty wallet does not throw', async () => {
    const res = await invoke({ type: 'CLEAR_WALLET' })
    expect(res.success).toBe(true)
  })
})

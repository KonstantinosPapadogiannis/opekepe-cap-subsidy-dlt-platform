// @vitest-environment node
//
// lock.js is plain async logic with no DOM dependency, but there is no real `chrome.*` API
// outside an extension context, so each test gets a fresh, Map-backed fake of
// chrome.storage.session (matching the real async get/set/remove shape — get(key) resolves to
// `{[key]: value}` or `{}` if absent) plus a spy-backed fake of chrome.alarms.create/clear.

import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'

function makeFakeStorageArea() {
  const map = new Map<string, unknown>()
  return {
    async get(key: string) {
      return map.has(key) ? { [key]: map.get(key) } : {}
    },
    async set(obj: Record<string, unknown>) {
      for (const [k, v] of Object.entries(obj)) map.set(k, v)
    },
    async remove(key: string) {
      map.delete(key)
    },
  }
}

function makeFakeAlarms() {
  return {
    create: vi.fn(),
    clear: vi.fn(),
  }
}

let lock: typeof import('../../../../frontends/wallet-extension/src/lock.js')
let fakeAlarms: ReturnType<typeof makeFakeAlarms>

beforeEach(async () => {
  vi.resetModules()
  fakeAlarms = makeFakeAlarms()
  ;(globalThis as any).chrome = {
    storage: {
      session: makeFakeStorageArea(),
    },
    alarms: fakeAlarms,
  }
  lock = await import('../../../../frontends/wallet-extension/src/lock.js')
})

afterEach(() => {
  vi.useRealTimers()
})

describe('session lifecycle (touch / lock / expiry)', () => {
  it('is locked by default, unlocked after touchSession, locked again after lockSession', async () => {
    expect(await lock.isSessionUnlocked()).toBe(false)
    await lock.touchSession()
    expect(await lock.isSessionUnlocked()).toBe(true)
    await lock.lockSession()
    expect(await lock.isSessionUnlocked()).toBe(false)
  })

  it('expires exactly after the 30-minute unlock window', async () => {
    vi.useFakeTimers()
    await lock.touchSession()
    expect(await lock.isSessionUnlocked()).toBe(true)

    vi.advanceTimersByTime(30 * 60 * 1000 - 1)
    expect(await lock.isSessionUnlocked()).toBe(true)

    vi.advanceTimersByTime(2)
    expect(await lock.isSessionUnlocked()).toBe(false)
  })

  it('survives being re-imported (simulating a service-worker restart) because state lives in the fake chrome.storage.session, not module memory', async () => {
    await lock.touchSession()
    vi.resetModules()
    const reimported = await import('../../../../frontends/wallet-extension/src/lock.js')
    expect(await reimported.isSessionUnlocked()).toBe(true)
  })
})

describe('cached decrypted private key (chrome.storage.session, memory-only)', () => {
  it('hasCachedKey is false and getCachedKey is null before anything is cached', async () => {
    expect(await lock.hasCachedKey()).toBe(false)
    expect(await lock.getCachedKey()).toBeNull()
  })

  it('round-trips a base64 PKCS8 string via cacheKey/getCachedKey', async () => {
    await lock.cacheKey('ZmFrZS1wa2NzOC1ieXRlcw==')
    expect(await lock.hasCachedKey()).toBe(true)
    expect(await lock.getCachedKey()).toBe('ZmFrZS1wa2NzOC1ieXRlcw==')
  })

  it('clearCachedKey removes it', async () => {
    await lock.cacheKey('ZmFrZS1wa2NzOC1ieXRlcw==')
    await lock.clearCachedKey()
    expect(await lock.hasCachedKey()).toBe(false)
    expect(await lock.getCachedKey()).toBeNull()
  })

  it('survives being re-imported (simulating a service-worker restart) because it lives in chrome.storage.session, not module memory', async () => {
    await lock.cacheKey('ZmFrZS1wa2NzOC1ieXRlcw==')
    vi.resetModules()
    const reimported = await import('../../../../frontends/wallet-extension/src/lock.js')
    expect(await reimported.hasCachedKey()).toBe(true)
    expect(await reimported.getCachedKey()).toBe('ZmFrZS1wa2NzOC1ieXRlcw==')
  })

  it('lockSession() DOES clear the cached key — this is the core retrofit fix (previously it deliberately did not, which was the bug)', async () => {
    await lock.cacheKey('ZmFrZS1wa2NzOC1ieXRlcw==')
    await lock.touchSession()
    expect(await lock.isSessionUnlocked()).toBe(true)

    await lock.lockSession()

    expect(await lock.isSessionUnlocked()).toBe(false)
    expect(await lock.hasCachedKey()).toBe(false)
    expect(await lock.getCachedKey()).toBeNull()
  })

  it('session expiry (30-min timeout) alone does NOT clear the cached key — only an explicit lock (click or alarm) does', async () => {
    vi.useFakeTimers()
    await lock.cacheKey('ZmFrZS1wa2NzOC1ieXRlcw==')
    await lock.touchSession()

    vi.advanceTimersByTime(30 * 60 * 1000 + 1)
    expect(await lock.isSessionUnlocked()).toBe(false)
    expect(await lock.hasCachedKey()).toBe(true)
  })
})

describe('chrome.alarms — proactive auto-lock scheduling', () => {
  it('touchSession schedules the auto-lock alarm ~30 minutes out', async () => {
    const before = Date.now()
    await lock.touchSession()
    expect(fakeAlarms.create).toHaveBeenCalledTimes(1)
    const [name, opts] = fakeAlarms.create.mock.calls[0]
    expect(name).toBe(lock.AUTO_LOCK_ALARM)
    expect(opts.when).toBeGreaterThanOrEqual(before + 30 * 60 * 1000)
  })

  it('a second touchSession call reschedules the alarm rather than leaving the old one in place', async () => {
    await lock.touchSession()
    await lock.touchSession()
    expect(fakeAlarms.create).toHaveBeenCalledTimes(2)
  })

  it('lockSession clears the auto-lock alarm', async () => {
    await lock.touchSession()
    await lock.lockSession()
    expect(fakeAlarms.clear).toHaveBeenCalledWith(lock.AUTO_LOCK_ALARM)
  })
})

describe('requireUnlocked', () => {
  it('throws when the session is locked', async () => {
    await expect(lock.requireUnlocked()).rejects.toThrow(/κλειδωμένο/)
  })

  it('resolves silently when the session is unlocked', async () => {
    await lock.touchSession()
    await expect(lock.requireUnlocked()).resolves.toBeUndefined()
  })
})

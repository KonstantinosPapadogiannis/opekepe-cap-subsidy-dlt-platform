// inject.js is the MAIN-world presence flag the portal (farmer-portal/src/api/wallet.ts,
// hooks/useWallet.ts) polls for. Its entire job is: set `window.opekepeWallet` exactly
// once, frozen, and fire `opekepe-wallet-ready` so a portal that mounted first can still
// detect it without a reload. Never had any test — a silent regression here (e.g. losing
// idempotency or the freeze) would make the portal either hang on "Βήμα 1: Εγκατάσταση
// Wallet" forever, or let something clobber the provider object at runtime.
//
// NOTE: `import()`'s argument must be a string LITERAL (not a variable) for Vite/Vitest
// to statically rebase the relative path — hence the repeated literal below rather than
// a shared constant.

import { describe, it, expect, beforeEach, vi } from 'vitest'

beforeEach(() => {
  vi.resetModules()
  // @ts-expect-error test-only cleanup of a global left by a previous import
  delete window.opekepeWallet
})

describe('inject.js — MAIN-world provider presence flag', () => {
  it('sets window.opekepeWallet with the expected shape', async () => {
    await import('../../../../frontends/wallet-extension/inject.js')
    expect(window.opekepeWallet).toEqual({ version: '1.0.0', provider: 'OPEKEPE-Wallet-Extension' })
  })

  it('freezes the provider object so nothing can tamper with it at runtime', async () => {
    await import('../../../../frontends/wallet-extension/inject.js')
    expect(Object.isFrozen(window.opekepeWallet)).toBe(true)
    // ESM modules run in strict mode, so writing to a frozen object throws rather
    // than silently no-oping — either way, the value must never change.
    expect(() => { (window.opekepeWallet as any).version = '9.9.9' }).toThrow()
    expect(window.opekepeWallet!.version).toBe('1.0.0')
  })

  it('dispatches an opekepe-wallet-ready CustomEvent carrying the version', async () => {
    const handler = vi.fn()
    window.addEventListener('opekepe-wallet-ready', handler)
    await import('../../../../frontends/wallet-extension/inject.js')
    expect(handler).toHaveBeenCalledTimes(1)
    const evt = handler.mock.calls[0][0] as CustomEvent
    expect(evt.detail).toEqual({ version: '1.0.0' })
    window.removeEventListener('opekepe-wallet-ready', handler)
  })

  it('is idempotent — re-running the IIFE never clobbers an existing provider or re-fires the event', async () => {
    await import('../../../../frontends/wallet-extension/inject.js')
    const firstRef = window.opekepeWallet

    const handler = vi.fn()
    window.addEventListener('opekepe-wallet-ready', handler)
    vi.resetModules()
    await import('../../../../frontends/wallet-extension/inject.js') // simulates SPA re-injection of the content script bundle
    window.removeEventListener('opekepe-wallet-ready', handler)

    expect(window.opekepeWallet).toBe(firstRef) // same object, never replaced
    expect(handler).not.toHaveBeenCalled() // no spurious second "ready" event
  })
})

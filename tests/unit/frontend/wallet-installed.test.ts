import { describe, it, expect, afterEach } from 'vitest'
import { isWalletInstalled } from '../../../frontends/farmer-portal/src/api/wallet'

// isWalletInstalled gates the entire self-custody flow: the enrollment/signing UI
// only proceeds when the ΟΠΕΚΕΠΕ Wallet extension has injected window.opekepeWallet.

describe('isWalletInstalled', () => {
  afterEach(() => {
    delete (window as unknown as Record<string, unknown>).opekepeWallet
  })

  it('is false when the extension global is absent', () => {
    expect(isWalletInstalled()).toBe(false)
  })

  it('is true once window.opekepeWallet is injected', () => {
    ;(window as unknown as Record<string, unknown>).opekepeWallet = { version: '1.0' }
    expect(isWalletInstalled()).toBe(true)
  })
})

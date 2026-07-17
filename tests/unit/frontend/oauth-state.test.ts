import { describe, it, expect, beforeEach } from 'vitest'
import { validateOAuthState } from '../../../frontends/farmer-portal/src/api/oauth'

// validateOAuthState is the CSRF guard for the Taxisnet OAuth callback: the state
// echoed back by the IdP must equal the single-use value we stashed in
// sessionStorage before redirecting. A mismatch (tampered/replayed callback) or a
// missing value must fail closed. jsdom provides sessionStorage.

describe('validateOAuthState', () => {
  beforeEach(() => sessionStorage.clear())

  it('accepts a matching state and consumes it (single-use)', () => {
    sessionStorage.setItem('oauth_state', 'abc123')
    expect(validateOAuthState('abc123')).toBe(true)
    // consumed → a replay of the same state now fails
    expect(validateOAuthState('abc123')).toBe(false)
  })

  it('rejects a tampered/mismatched state', () => {
    sessionStorage.setItem('oauth_state', 'expected')
    expect(validateOAuthState('attacker-supplied')).toBe(false)
  })

  it('rejects when no state was stored (nothing to match)', () => {
    expect(validateOAuthState('anything')).toBe(false)
  })

  it('rejects a null received state', () => {
    sessionStorage.setItem('oauth_state', 'expected')
    expect(validateOAuthState(null)).toBe(false)
  })
})

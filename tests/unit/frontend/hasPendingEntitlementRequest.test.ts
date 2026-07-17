import { describe, it, expect, beforeEach } from 'vitest'
import {
  hasPendingEntitlementRequest,
  markEntitlementRequestPending,
  KAP_PERIOD,
} from '../../../frontends/farmer-portal/src/api/farmer'

// Testάρει καθαρή, side-effect-free λογική (localStorage) — δεν χρειάζεται mock
// του './client' (axios.create() στο import time δεν κάνει network call).
describe('hasPendingEntitlementRequest / markEntitlementRequestPending', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('returns false when nothing was ever marked', () => {
    expect(hasPendingEntitlementRequest('123456789')).toBe(false)
  })

  it('returns false for a null AFM without touching localStorage', () => {
    expect(hasPendingEntitlementRequest(null)).toBe(false)
  })

  it('returns true after marking, scoped to the current KAP period', () => {
    markEntitlementRequestPending('123456789')

    expect(hasPendingEntitlementRequest('123456789')).toBe(true)
    expect(localStorage.getItem(`opekepe-entreq-123456789-${KAP_PERIOD}`)).toBe('1')
  })

  it('does not leak the pending marker to a different AFM', () => {
    markEntitlementRequestPending('123456789')

    expect(hasPendingEntitlementRequest('987654321')).toBe(false)
  })
})

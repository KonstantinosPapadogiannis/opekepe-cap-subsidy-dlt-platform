import { describe, it, expect } from 'vitest'
import {
  fmtEUR,
  fmtNum,
  fmtHa,
  fmtDate,
  fmtDateLong,
  fmtDateTime,
  fmtId,
} from '../../../frontends/farmer-portal/src/lib/format'

// Pure el-GR formatting helpers shared by every farmer-portal page. These guard the
// Greek conventions (1.234,56 € · dd/mm/yyyy · comma decimals) and the graceful
// handling of edge inputs (zero, negative, invalid dates) that would otherwise
// surface as "NaN"/"Invalid Date" in the UI. Tested through the public API only.

describe('fmtEUR', () => {
  it('formats with dot thousands, comma decimals and the € sign', () => {
    expect(fmtEUR(1234.56)).toContain('1.234,56')
    expect(fmtEUR(1234.56)).toContain('€')
  })
  it('handles zero and negative amounts', () => {
    expect(fmtEUR(0)).toContain('0,00')
    expect(fmtEUR(-42.5)).toContain('42,50')
    expect(fmtEUR(-42.5)).toMatch(/-|−/) // some sign glyph
  })
})

describe('fmtNum', () => {
  it('groups thousands the Greek way', () => {
    expect(fmtNum(1000000)).toBe('1.000.000')
  })
})

describe('fmtHa', () => {
  it('always shows exactly one decimal + the ha unit', () => {
    expect(fmtHa(12.5)).toBe('12,5 ha')
    expect(fmtHa(3)).toBe('3,0 ha')
    expect(fmtHa(0)).toBe('0,0 ha')
  })
})

describe('date formatters', () => {
  it('fmtDate renders dd/mm/yyyy for a valid ISO date', () => {
    expect(fmtDate('2026-07-18')).toBe('18/07/2026')
  })
  it('fmtDate echoes the raw input for an invalid date instead of "Invalid Date"', () => {
    expect(fmtDate('not-a-date')).toBe('not-a-date')
  })
  it('fmtDateLong uses the spelled-out Greek month', () => {
    expect(fmtDateLong('2026-07-18')).toContain('2026')
    expect(fmtDateLong('2026-07-18')).toMatch(/[Ιι]ουλ/) // Ιουλίου
  })
  it('fmtDateTime includes a 24h time component', () => {
    const out = fmtDateTime('2026-07-18T14:30:00Z')
    expect(out).toContain('2026')
    expect(out).toMatch(/\d{2}:\d{2}/)
  })
})

describe('fmtId', () => {
  it('leaves short ids untouched', () => {
    expect(fmtId('APP-1')).toBe('APP-1')
  })
  it('truncates a 64-char tx id to first8…last8', () => {
    const id = 'a'.repeat(28) + 'MIDDLE' + 'b'.repeat(30)
    const out = fmtId(id)
    expect(out).toBe(`${id.slice(0, 8)}…${id.slice(-8)}`)
    expect(out).toContain('…')
  })
})

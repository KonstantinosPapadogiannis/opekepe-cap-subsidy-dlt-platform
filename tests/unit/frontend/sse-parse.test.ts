import { describe, it, expect } from 'vitest'
import { parseSSEChunk } from '../../../frontends/opekepe-portal/src/hooks/sseParse'

// Pure text/event-stream frame parser shared (identically, one copy per portal)
// by useLiveUpdates.ts in all 6 staff portals. Tested through the public API
// only, against this one portal's copy — the function has no portal-specific
// behavior. See internal/httpapi's sseEvents handler for the exact wire format
// this parses: `event: <name>\ndata: <payload>\n\n`.

describe('parseSSEChunk', () => {
  it('parses a single complete frame', () => {
    const { frames, buffer } = parseSSEChunk('', 'event: ENTITLEMENTS_ISSUED\ndata: {"a":1}\n\n')
    expect(frames).toEqual([{ event: 'ENTITLEMENTS_ISSUED', data: '{"a":1}' }])
    expect(buffer).toBe('')
  })

  it('parses multiple frames delivered in a single chunk', () => {
    const chunk =
      'event: A\ndata: 1\n\n' + 'event: B\ndata: 2\n\n' + 'event: C\ndata: 3\n\n'
    const { frames, buffer } = parseSSEChunk('', chunk)
    expect(frames).toEqual([
      { event: 'A', data: '1' },
      { event: 'B', data: '2' },
      { event: 'C', data: '3' },
    ])
    expect(buffer).toBe('')
  })

  it('reassembles a frame split across two chunk boundaries', () => {
    const first = parseSSEChunk('', 'event: PAYMENT_COM')
    expect(first.frames).toEqual([])
    expect(first.buffer).toBe('event: PAYMENT_COM')

    const second = parseSSEChunk(first.buffer, 'PLETED\ndata: {"ok":true}\n\n')
    expect(second.frames).toEqual([{ event: 'PAYMENT_COMPLETED', data: '{"ok":true}' }])
    expect(second.buffer).toBe('')
  })

  it('reassembles a frame split right at the blank-line terminator', () => {
    const first = parseSSEChunk('', 'event: X\ndata: y\n')
    expect(first.frames).toEqual([])

    const second = parseSSEChunk(first.buffer, '\n')
    expect(second.frames).toEqual([{ event: 'X', data: 'y' }])
    expect(second.buffer).toBe('')
  })

  it('ignores a keepalive comment line rather than emitting it as a frame', () => {
    const { frames, buffer } = parseSSEChunk('', ': keepalive\n\n')
    expect(frames).toEqual([])
    expect(buffer).toBe('')
  })

  it('ignores keepalives interleaved with real frames', () => {
    const chunk = ': keepalive\n\n' + 'event: REAL\ndata: x\n\n' + ': keepalive\n\n'
    const { frames } = parseSSEChunk('', chunk)
    expect(frames).toEqual([{ event: 'REAL', data: 'x' }])
  })
})

import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Timeline } from '../../../../frontends/farmer-portal/src/components/shared/Timeline'
import type { TimelineEvent } from '../../../../frontends/farmer-portal/src/types'

describe('Timeline', () => {
  it('shows the empty-state message when there are no events', () => {
    render(<Timeline events={[]} />)
    expect(screen.getByText('Δεν υπάρχουν καταχωρισμένες ενέργειες για την αίτηση.')).toBeInTheDocument()
  })

  it('renders the Greek label and org for a known event type', () => {
    const events: TimelineEvent[] = [
      { event: 'APPROVED', timestamp: '2026-07-01T10:00:00Z', txId: 'abcdef1234567890', org: 'opekepe' },
    ]
    render(<Timeline events={events} />)
    expect(screen.getByText('Έγκριση αίτησης')).toBeInTheDocument()
    expect(screen.getByText(/ΟΠΕΚΕΠΕ/)).toBeInTheDocument()
  })

  it('falls back to the raw event string for an unrecognized event type (never crashes)', () => {
    const events: TimelineEvent[] = [
      { event: 'SOME_NEW_LEDGER_EVENT', timestamp: '2026-07-01T10:00:00Z', txId: 'abcdef1234567890', org: 'opekepe' },
    ]
    render(<Timeline events={events} />)
    expect(screen.getByText('SOME_NEW_LEDGER_EVENT')).toBeInTheDocument()
  })

  it('falls back to a generic label when event is an empty string', () => {
    const events: TimelineEvent[] = [
      { event: '', timestamp: '2026-07-01T10:00:00Z', txId: 'abcdef1234567890', org: 'opekepe' },
    ]
    render(<Timeline events={events} />)
    expect(screen.getByText('Καταχώριση στο μητρώο')).toBeInTheDocument()
  })

  it('leaves short txIds untouched but shortens long ones to 8…8', () => {
    const shortId = 'shorttx1'
    const longId = 'a'.repeat(40)
    const events: TimelineEvent[] = [
      { event: 'SUBMITTED', timestamp: '2026-07-01T10:00:00Z', txId: shortId, org: 'opekepe' },
      { event: 'APPROVED', timestamp: '2026-07-01T10:05:00Z', txId: longId, org: 'opekepe' },
    ]
    render(<Timeline events={events} />)
    expect(screen.getByText(shortId)).toBeInTheDocument()
    expect(screen.getByText(`${longId.slice(0, 8)}…${longId.slice(-8)}`)).toBeInTheDocument()
    expect(screen.queryByText(longId)).toBeNull()
  })

  it('falls back to the raw org code when it has no Greek label mapping', () => {
    const events: TimelineEvent[] = [
      { event: 'SUBMITTED', timestamp: '2026-07-01T10:00:00Z', txId: 'abcdef1234567890', org: 'unknown-org' },
    ]
    render(<Timeline events={events} />)
    expect(screen.getByText(/unknown-org/)).toBeInTheDocument()
  })
})

import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import {
  ApplicationStatusBadge,
  EntitlementStatusBadge,
  PaymentStatusBadge,
} from '../../../../frontends/farmer-portal/src/components/shared/StatusBadge'
import type {
  ApplicationStatus,
  EntitlementRequestStatus,
  PaymentStatus,
} from '../../../../frontends/farmer-portal/src/types'

describe('ApplicationStatusBadge', () => {
  it('maps every known status to its Greek label', () => {
    const cases: [ApplicationStatus, string][] = [
      ['SUBMITTED', 'Υποβλήθηκε'],
      ['APPROVED', 'Εγκρίθηκε'],
      ['REJECTED', 'Απορρίφθηκε'],
      ['PAYMENT_COMPLETED', 'Πληρώθηκε'],
      ['CANCELLED', 'Ακυρώθηκε'],
    ]
    for (const [status, label] of cases) {
      const { unmount } = render(<ApplicationStatusBadge status={status} />)
      expect(screen.getByText(label)).toBeInTheDocument()
      unmount()
    }
  })

  it('falls back to rendering the raw status string for an unrecognized value (never crashes)', () => {
    render(<ApplicationStatusBadge status={'SOME_NEW_UNMAPPED_STATUS' as ApplicationStatus} />)
    expect(screen.getByText('SOME_NEW_UNMAPPED_STATUS')).toBeInTheDocument()
  })
})

describe('EntitlementStatusBadge', () => {
  it('maps a known status to its Greek label', () => {
    render(<EntitlementStatusBadge status="ISSUED" />)
    expect(screen.getByText('Εκδόθηκε')).toBeInTheDocument()
  })

  it('falls back to the raw status string for an unrecognized value', () => {
    render(<EntitlementStatusBadge status={'UNKNOWN_STATE' as EntitlementRequestStatus} />)
    expect(screen.getByText('UNKNOWN_STATE')).toBeInTheDocument()
  })
})

describe('PaymentStatusBadge', () => {
  it('maps every known payment status to its Greek label', () => {
    const cases: [PaymentStatus, string][] = [
      ['PENDING', 'Εκκρεμεί'],
      ['COMPLETED', 'Ολοκληρώθηκε'],
      ['FAILED', 'Απέτυχε'],
    ]
    for (const [status, label] of cases) {
      const { unmount } = render(<PaymentStatusBadge status={status} />)
      expect(screen.getByText(label)).toBeInTheDocument()
      unmount()
    }
  })
})

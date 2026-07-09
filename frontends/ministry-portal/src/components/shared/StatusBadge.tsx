import { Badge } from '../ui/Badge'
import type { ApplicationStatus, EntitlementRequestStatus, PaymentStatus } from '../../types'

type BadgeVariant = 'green' | 'yellow' | 'red' | 'blue' | 'teal' | 'purple' | 'orange' | 'gray'

const APPLICATION_STATUS_MAP: Record<ApplicationStatus, { label: string; variant: BadgeVariant }> = {
  SUBMITTED: { label: 'Υποβλήθηκε', variant: 'blue' },
  UNDER_VALIDATION: { label: 'Σε Επαλήθευση', variant: 'yellow' },
  ALL_VALIDATIONS_COMPLETE: { label: 'Επαληθεύτηκε', variant: 'teal' },
  ELIGIBILITY_ASSESSED: { label: 'Αξιολογήθηκε', variant: 'purple' },
  APPROVED: { label: 'Εγκρίθηκε', variant: 'green' },
  REJECTED: { label: 'Απορρίφθηκε', variant: 'red' },
  PAYMENT_ORDER_ISSUED: { label: 'Εντολή Πληρωμής', variant: 'orange' },
  PAYMENT_COMPLETED: { label: 'Πληρώθηκε', variant: 'green' },
  PAYMENT_FAILED: { label: 'Αποτυχία Πληρωμής', variant: 'red' },
  CANCELLED: { label: 'Ακυρώθηκε', variant: 'gray' },
}

const ENTITLEMENT_STATUS_MAP: Record<EntitlementRequestStatus, { label: string; variant: BadgeVariant }> = {
  SUBMITTED: { label: 'Υποβλήθηκε', variant: 'blue' },
  FARMER_VERIFIED: { label: 'Αγρότης Επαληθεύτηκε', variant: 'teal' },
  LAND_RECORDED: { label: 'Γη Καταγράφηκε', variant: 'yellow' },
  LAND_VERIFIED: { label: 'Γη Επαληθεύτηκε', variant: 'teal' },
  NATIONALLY_ALLOCATED: { label: 'Εθνικά Κατανεμήθηκε', variant: 'purple' },
  ISSUED: { label: 'Εκδόθηκε', variant: 'green' },
  REJECTED: { label: 'Απορρίφθηκε', variant: 'red' },
}

const PAYMENT_STATUS_MAP: Record<PaymentStatus, { label: string; variant: BadgeVariant }> = {
  PENDING: { label: 'Εκκρεμεί', variant: 'yellow' },
  COMPLETED: { label: 'Ολοκληρώθηκε', variant: 'green' },
  FAILED: { label: 'Απέτυχε', variant: 'red' },
}

interface ApplicationStatusBadgeProps {
  status: ApplicationStatus
  dot?: boolean
}

export function ApplicationStatusBadge({ status, dot = true }: ApplicationStatusBadgeProps) {
  const config = APPLICATION_STATUS_MAP[status] ?? { label: status, variant: 'gray' as BadgeVariant }
  return (
    <Badge variant={config.variant} dot={dot}>
      {config.label}
    </Badge>
  )
}

interface EntitlementStatusBadgeProps {
  status: EntitlementRequestStatus
  dot?: boolean
}

export function EntitlementStatusBadge({ status, dot = true }: EntitlementStatusBadgeProps) {
  const config = ENTITLEMENT_STATUS_MAP[status] ?? { label: status, variant: 'gray' as BadgeVariant }
  return (
    <Badge variant={config.variant} dot={dot}>
      {config.label}
    </Badge>
  )
}

interface PaymentStatusBadgeProps {
  status: PaymentStatus
  dot?: boolean
}

export function PaymentStatusBadge({ status, dot = true }: PaymentStatusBadgeProps) {
  const config = PAYMENT_STATUS_MAP[status] ?? { label: status, variant: 'gray' as BadgeVariant }
  return (
    <Badge variant={config.variant} dot={dot}>
      {config.label}
    </Badge>
  )
}

// Generic status label getter
export function getApplicationStatusLabel(status: ApplicationStatus): string {
  return APPLICATION_STATUS_MAP[status]?.label ?? status
}

import { Badge } from '../ui/Badge'
import type { ApplicationStatus, EntitlementRequestStatus, PaymentStatus } from '../../types'
import { APPLICATION_STATUS_MAP, ENTITLEMENT_STATUS_MAP, PAYMENT_STATUS_MAP, type BadgeVariant } from './statusLabels'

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

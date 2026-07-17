import type { ApplicationStatus, EntitlementRequestStatus, PaymentStatus } from '../../types'

export type BadgeVariant = 'green' | 'yellow' | 'red' | 'blue' | 'teal' | 'purple' | 'orange' | 'gray'

export const APPLICATION_STATUS_MAP: Record<ApplicationStatus, { label: string; variant: BadgeVariant }> = {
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

export const ENTITLEMENT_STATUS_MAP: Record<EntitlementRequestStatus, { label: string; variant: BadgeVariant }> = {
  SUBMITTED: { label: 'Υποβλήθηκε', variant: 'blue' },
  FARMER_VERIFIED: { label: 'Αγρότης Επαληθεύτηκε', variant: 'teal' },
  LAND_RECORDED: { label: 'Γη Καταγράφηκε', variant: 'yellow' },
  LAND_VERIFIED: { label: 'Γη Επαληθεύτηκε', variant: 'teal' },
  NATIONALLY_ALLOCATED: { label: 'Εθνικά Κατανεμήθηκε', variant: 'purple' },
  ISSUED: { label: 'Εκδόθηκε', variant: 'green' },
  REJECTED: { label: 'Απορρίφθηκε', variant: 'red' },
}

export const PAYMENT_STATUS_MAP: Record<PaymentStatus, { label: string; variant: BadgeVariant }> = {
  PENDING: { label: 'Εκκρεμεί', variant: 'yellow' },
  COMPLETED: { label: 'Ολοκληρώθηκε', variant: 'green' },
  FAILED: { label: 'Απέτυχε', variant: 'red' },
}

// Generic status label getter
export function getApplicationStatusLabel(status: ApplicationStatus): string {
  return APPLICATION_STATUS_MAP[status]?.label ?? status
}

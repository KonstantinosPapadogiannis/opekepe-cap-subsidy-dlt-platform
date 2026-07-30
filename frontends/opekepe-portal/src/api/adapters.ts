// ── ledger → portal-shape adapters ────────────────────────────────────────────
// SINGLE SOURCE OF TRUTH for translating raw chaincode JSON into the portal's
// view types. The chaincode stores its own field names/enums (fullName, active,
// registeredAt, submissionYear, totalDeclaredHa, requestedSchemes, PAYMENT_COMPLETE,
// totalCount…) and its rich queries return {key,value} rows, while history returns
// {txId,timestamp,value} snapshots. Every mapper fills safe defaults so no
// component ever hits an undefined .toFixed()/.slice()/.map()/.join().
//
// BOTH api/admin.ts (list views) AND api/farmer.ts (detail views) import from here
// — previously farmer.ts returned raw ledger objects, so FarmerDetail crashed on
// e.g. farmer.iban.slice() (the ledger farmer has no `iban`). Keep the two in sync
// by always going through these adapters.
import type {
  Farmer,
  SubsidyApplication,
  PaymentOrder,
  EntitlementSummary,
  TimelineEvent,
} from '../types'

// unwrap a rich-query {key,value} row (or pass a plain object through)
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function unwrap(v: any): any {
  return v && typeof v === 'object' && 'value' in v ? v.value : v
}

export function normalizeStatus(s: string | undefined): SubsidyApplication['status'] {
  if (s === 'PAYMENT_COMPLETE') return 'PAYMENT_COMPLETED'
  return (s ?? 'SUBMITTED') as SubsidyApplication['status']
}

// toLedgerStatus is the inverse of normalizeStatus: turn a portal/display status
// back into the exact chaincode status string before using it as a ?status= filter
// (the backend queries the raw ledger value, so PAYMENT_COMPLETED would match none).
export function toLedgerStatus(s: string): string {
  return s === 'PAYMENT_COMPLETED' ? 'PAYMENT_COMPLETE' : s
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapApplication(v: any): SubsidyApplication {
  const o = unwrap(v)
  return {
    applicationId: o?.applicationId ?? '',
    farmerId: o?.farmerId ?? '',
    farmerName: o?.farmerName ?? '',
    afm: o?.afm ?? o?.farmerId ?? '',
    subsidyYear: o?.subsidyYear ?? o?.submissionYear ?? 0,
    status: normalizeStatus(o?.status),
    submittedAt: o?.submittedAt ?? o?.updatedAt ?? '',
    updatedAt: o?.updatedAt ?? o?.submittedAt ?? '',
    totalDeclaredHectares: o?.totalDeclaredHectares ?? o?.totalDeclaredHa ?? 0,
    schemes: o?.schemes ?? o?.requestedSchemes ?? [],
    eligibleAmount: o?.eligibleAmount,
    penaltyPercent: o?.penaltyPercent,
    netAmount: o?.netAmount,
    penaltyAmount: o?.penaltyAmount,
    supplementAmount: o?.supplementAmount,
    schemeAmounts: o?.schemeAmounts,
  }
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapApplications(data: any): SubsidyApplication[] {
  return Array.isArray(data) ? data.map(mapApplication) : []
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapFarmer(v: any): Farmer {
  const o = unwrap(v)
  const full = String(o?.fullName ?? '').trim()
  const sp = full.indexOf(' ')
  return {
    farmerId: o?.farmerId ?? '',
    fabricId: o?.fabricId ?? '',
    afm: o?.afm ?? o?.farmerId ?? '',
    firstName: o?.firstName ?? (sp > 0 ? full.slice(0, sp) : full),
    lastName: o?.lastName ?? (sp > 0 ? full.slice(sp + 1) : ''),
    category: o?.category ?? 'PROFESSIONAL',
    email: o?.email ?? '',
    phone: o?.phone ?? '',
    iban: o?.iban ?? '',
    registrationDate: o?.registrationDate ?? o?.registeredAt ?? '',
    isActive: o?.isActive ?? o?.active ?? true,
  }
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapFarmers(data: any): Farmer[] {
  return Array.isArray(data) ? data.map(mapFarmer) : []
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapPaymentOrder(v: any): PaymentOrder {
  const o = unwrap(v)
  const status = o?.status as string | undefined
  return {
    applicationId: o?.applicationId ?? '',
    farmerId: o?.farmerId ?? '',
    farmerName: o?.farmerName ?? '',
    iban: o?.iban ?? '',
    amount: o?.netAmount ?? o?.eligibleAmount ?? 0,
    currency: 'EUR',
    issuedAt: o?.updatedAt ?? o?.submittedAt ?? '',
    paymentStatus: (status === 'PAYMENT_COMPLETE'
      ? 'COMPLETED'
      : status === 'PAYMENT_FAILED'
      ? 'FAILED'
      : 'PENDING') as PaymentOrder['paymentStatus'],
    executedAt: o?.executedAt,
    bankReference: o?.bankReference,
  }
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapPaymentOrders(data: any): PaymentOrder[] {
  return Array.isArray(data) ? data.map(mapPaymentOrder) : []
}

// mapEntitlements adapts the ENT_SUMMARY::{farmer}::{period} document. The ledger
// summary counts entitlements (1 per eligible ha in this model) and carries the
// aggregate value but NOT a per-entitlement value or a hectares field, so we derive
// them. Returns null for a missing/empty summary so the caller shows the empty state.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapEntitlements(v: any): EntitlementSummary | null {
  const o = unwrap(v)
  if (!o || typeof o !== 'object' || !o.farmerId) return null
  const totalCount = o.totalCount ?? 0
  const totalValue = o.totalValue ?? 0
  return {
    farmerId: o.farmerId ?? '',
    kapPeriod: o.kapPeriod ?? '',
    totalCount,
    totalHectares: o.totalHectares ?? totalCount, // 1 entitlement ≈ 1 eligible ha
    entitlementValue: o.entitlementValue ?? o.baseValue ?? (totalCount ? totalValue / totalCount : 0),
    totalValue,
    issuedAt: o.issuedAt ?? o.lastUpdated ?? '',
  }
}

// statusToEvent maps an application status snapshot to the nearest Timeline event
// key so the on-chain history renders with a proper label + icon (unknown values
// fall through to the status string, which the Timeline shows verbatim).
const statusToEvent: Record<string, string> = {
  SUBMITTED: 'APPLICATION_SUBMITTED',
  UNDER_VALIDATION: 'APPLICATION_SUBMITTED',
  VALIDATION_COMPLETE: 'ALL_VALIDATIONS_COMPLETE',
  ELIGIBILITY_ASSESSED: 'ELIGIBILITY_ASSESSED',
  APPROVED: 'APPLICATION_APPROVED',
  REJECTED: 'APPLICATION_REJECTED',
  PAYMENT_ORDERED: 'PAYMENT_ORDER_ISSUED',
  PAYMENT_COMPLETE: 'PAYMENT_COMPLETED',
  PAYMENT_FAILED: 'PAYMENT_FAILED',
}

// mapHistory adapts AuditContract:GetApplicationHistory — a list of
// {txId,timestamp,isDelete,value:{…app state…}} state snapshots — into the
// TimelineEvent shape the Timeline component renders.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mapHistory(data: any): TimelineEvent[] {
  if (!Array.isArray(data)) return []
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  return data.map((h: any) => {
    const o = h?.value && typeof h.value === 'object' ? h.value : h
    const status = o?.status as string | undefined
    return {
      // Ρητό event από το chaincode προηγείται του status: κάποιες εγγραφές ΔΕΝ
      // περιγράφονται από το status τους — η επεξεργασία της ΕΑΕ μένει SUBMITTED
      // (APPLICATION_UPDATED), και η σύμφωνη γνώμη του Υπουργείου έρχεται από άλλο
      // κλειδί που δεν έχει καν πεδίο status.
      event: h?.event ?? (status && statusToEvent[status]) ?? status ?? 'STATE_CHANGE',
      timestamp: h?.timestamp ?? o?.updatedAt ?? o?.submittedAt ?? '',
      txId: h?.txId ?? '',
      org: o?.updatedBy ?? o?.registeredBy ?? '',
    }
  })
}

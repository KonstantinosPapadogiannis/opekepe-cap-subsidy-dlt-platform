// Organization types
export type OrgId = 'opekepe' | 'aade' | 'regional' | 'ministry' | 'bank' | 'observer' | 'farmer'

// ── Intranet staff authentication (Model B — Managed/Gateway identity) ──
// Ο υπάλληλος συνδέεται στο εσωτερικό δίκτυο του οργανισμού. Το blockchain
// signing γίνεται server-side με την ταυτότητα MSP του οργανισμού (orgMsp).
export type StaffRole = 'ADMIN' | 'OFFICER' | 'SUPERVISOR' | 'AUDITOR'

export interface StaffUser {
  username: string
  displayName: string
  role: StaffRole
  orgId: OrgId
  /** MSP identity που χρησιμοποιεί το backend για endorsement εκ μέρους του υπαλλήλου */
  orgMsp: string
  department: string
  email: string
  /** Τελευταία σύνδεση (ISO) — γεμίζει κατά το login */
  lastLogin?: string
}

export interface StaffSession {
  user: StaffUser
  token: string
}

// Application statuses (from subsidy-chaincode)
export type ApplicationStatus =
  | 'SUBMITTED'
  | 'UNDER_VALIDATION'
  | 'ALL_VALIDATIONS_COMPLETE'
  | 'ELIGIBILITY_ASSESSED'
  | 'APPROVED'
  | 'REJECTED'
  | 'PAYMENT_ORDER_ISSUED'
  | 'PAYMENT_COMPLETED'
  | 'PAYMENT_FAILED'
  | 'CANCELLED'

// Entitlement request statuses
export type EntitlementRequestStatus =
  | 'SUBMITTED'
  | 'FARMER_VERIFIED'
  | 'LAND_RECORDED'
  | 'LAND_VERIFIED'
  | 'NATIONALLY_ALLOCATED'
  | 'ISSUED'
  | 'REJECTED'

// Farmer categories
export type FarmerCategory = 'PROFESSIONAL' | 'YOUNG'

// Payment statuses
export type PaymentStatus = 'PENDING' | 'COMPLETED' | 'FAILED'

// Land types
export type LandType = 'ARABLE' | 'PERMANENT_CROPS' | 'PASTURE' | 'FALLOW'

// Subsidy schemes
export type SubsidyScheme =
  | 'BISS'
  | 'CRISS'
  | 'ECO-SCHEME'
  | 'CIS-YOUNG-FARMER'
  | 'ORGANIC'

// Core domain types
export interface Farmer {
  farmerId: string
  fabricId: string
  afm: string
  firstName: string
  lastName: string
  category: FarmerCategory
  email: string
  phone: string
  iban: string
  registrationDate: string
  isActive: boolean
}

export interface Parcel {
  parcelId: string
  farmerId: string
  declaredHectares: number
  landType: LandType
  municipality: string
  coordinates?: { lat: number; lng: number }
  kapPeriod: string
}

export interface EntitlementSummary {
  farmerId: string
  kapPeriod: string
  totalCount: number
  totalHectares: number
  entitlementValue: number
  totalValue: number
  issuedAt: string
}

export interface EntitlementRequest {
  requestId: string
  farmerId: string
  farmerName: string
  afm: string
  kapPeriod: string
  status: EntitlementRequestStatus
  submittedAt: string
  updatedAt: string
  declaredHectares: number
}

export interface SubsidyApplication {
  applicationId: string
  farmerId: string
  farmerName: string
  afm: string
  subsidyYear: number
  status: ApplicationStatus
  submittedAt: string
  updatedAt: string
  totalDeclaredHectares: number
  schemes: SubsidyScheme[]
  eligibleAmount?: number // μικτή ΒΑΣΗ (BISS) προ ποινής — ΔΕΝ περιλαμβάνει συμπληρώματα
  penaltyPercent?: number
  netAmount?: number // τελικό πληρωτέο: βάση − ποινή + όλα τα συμπληρώματα καθεστώτων
  penaltyAmount?: number // αυθεντική μείωση ποινής σε ευρώ (όχι αφαίρεση μικτού−καθαρού)
  supplementAmount?: number // προσαύξηση νέου γεωργού + άθροισμα των λοιπών καθεστώτων
  schemeAmounts?: Record<string, number> // ανάλυση πληρωτέου ανά καθεστώς — αθροίζει στο netAmount
  parcels?: Parcel[]
}

export interface PaymentOrder {
  applicationId: string
  farmerId: string
  farmerName: string
  iban: string
  amount: number
  currency: string
  issuedAt: string
  paymentStatus: PaymentStatus
  executedAt?: string
  bankReference?: string
}

export interface ValidationRecord {
  validationType: 'TAX' | 'LAND' | 'LPIS'
  status: 'PENDING' | 'PASSED' | 'FAILED'
  validatedBy: string
  validatedAt: string
  notes?: string
}

export interface TimelineEvent {
  event: string
  timestamp: string
  txId: string
  org: string
}

export interface AdminOverview {
  totalFarmers: number
  totalApplications: number
  pendingEscalations: number
  totalPaidAmount: number
  applicationsByStatus: Record<ApplicationStatus, number>
}

export interface RegistrationRequest {
  id: string
  afm: string
  fullName: string
  email: string
  phone: string
  category: string
  birthYear: number
  status: string
  rejectionReason?: string
  degreeIpfsCid?: string // young-farmer diploma CID (IPFS/Kubo); present only when uploaded
  createdAt: string
  updatedAt: string
}

export interface NationalReserveStats {
  kapPeriod: string
  totalEntitlements: number
  availableEntitlements: number
  allocatedEntitlements: number
  utilizationPercent: number
}

// API response wrappers
export interface ApiResponse<T> {
  data: T
  error?: string
}

export interface PaginatedResponse<T> {
  items: T[]
  total: number
  page: number
  pageSize: number
}

// Form types
export interface SubsidyApplicationForm {
  farmerId: string
  subsidyYear: number
  schemes: SubsidyScheme[]
  parcels: {
    parcelId: string
    declaredHectares: number
    landType: LandType
    municipality: string
  }[]
}

export interface EntitlementRequestForm {
  farmerId: string
  kapPeriod: string
  declaredHectares: number
  parcelIds: string[]
}

// ── ΚΑΠ policy (on-chain EligibilityPolicy) ───────────────────────────────────
export interface PenaltyRule {
  maxDiffPercent: number
  penaltyFactor: number // -1 = exclusion
}

export interface PaymentScheme {
  name: string
  baseValuePerHectare?: number
  maxPaymentEuros?: number
  maxHectares?: number
}

export interface EligibilityPolicy {
  docType?: string
  version: string
  /** Περίοδος ΚΑΠ ΕΕ (π.χ. "2023-2027") — display label, δεν προϋπήρχε σε παλιότερες εκδόσεις policy. */
  kapPeriod?: string
  effectiveDate: string
  expiryDate: string
  eligibility: {
    minHectares: number
    maxHectares: number
    minAge: number
    allowedFarmerCategories: string[]
    exclusionCriteria?: string[]
    /** ΛΠ-08 — ανώτατη οφειλή που ΔΕΝ αποκλείει (€). Απόν = κανένα κατώφλι. */
    maxDebtEuros?: number
  }
  youngFarmerBonus: {
    bonusFactor: number
    maxHectares: number
    /** ΛΠ-09 — ανώτατη ηλικία για την κατηγορία ΝΕΟΣ ΓΕΩΡΓΟΣ. Απόν = προεπιλογή 40. */
    maxAge?: number
  }
  penaltyRules: PenaltyRule[]
  paymentSchemes: Record<string, PaymentScheme>
  entitlementRules: {
    baseValuePerHectare: number
    youngFarmerBonusFactor: number
    maxEntitlementsPerFarmer: number
  }
  escalation: {
    thresholdEuros: number
  }
  updatedBy?: string
  updatedAt?: string
  txId?: string
  /**
   * ΛΠ-10 — χρονική ισχύς, υπολογισμένη on-chain τη στιγμή της ανάγνωσης (GetTxTimestamp,
   * ποτέ ρολόι πελάτη). Όταν δεν είναι ACTIVE, τα chaincodes απορρίπτουν κάθε αξιολόγηση.
   * Απών σε παλιότερες εκδόσεις του policy-chaincode.
   */
  timeValidity?: 'ACTIVE' | 'NOT_YET_EFFECTIVE' | 'EXPIRED'
}

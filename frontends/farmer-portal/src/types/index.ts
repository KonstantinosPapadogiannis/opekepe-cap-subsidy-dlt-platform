// Organization types
export type OrgId = 'opekepe' | 'aade' | 'regional' | 'ministry' | 'bank' | 'observer' | 'farmer'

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

/** One verified parcel as returned by GET /api/farmer/parcels (on-chain PDC). */
export interface FarmerParcel {
  parcelId: string
  eligibleHa: number
  landCategory: string
  municipality: string
  coordinates: [number, number][]
  overlapDetected: boolean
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
  eligibleAmount?: number
  penaltyPercent?: number
  netAmount?: number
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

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

// Subsidy schemes — τα κλειδιά είναι policy-driven: αντλούνται από τα `paymentSchemes`
// της ενεργής EligibilityPolicy (on-chain), όχι από σταθερή λίστα. Ανοιχτό string ώστε
// νέα/τροποποιημένα καθεστώτα που ορίζει ο ΟΠΕΚΕΠΕ να δουλεύουν χωρίς αλλαγή κώδικα.
export type SubsidyScheme = string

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
  /**
   * Το txId της ΤΕΛΕΥΤΑΙΑΣ ενέργειας του αγρότη πάνω στην αίτηση. Στην πρώτη υποβολή
   * ταυτίζεται με το applicationId (το κλειδί ΕΙΝΑΙ το txId της υποβολής)· σε κάθε
   * επεξεργασία αλλάζει, ενώ το applicationId μένει σταθερό. Συμπληρώνεται μόνο από τα
   * self-custody mutations, ώστε η οθόνη επιβεβαίωσης να δείχνει τον κωδικό συναλλαγής
   * της ενέργειας που μόλις έγινε — όχι μιας παλαιότερης.
   */
  lastTxId?: string
  totalDeclaredHectares: number
  schemes: SubsidyScheme[]
  eligibleAmount?: number // μικτή ΒΑΣΗ (BISS) προ ποινής — ΔΕΝ περιλαμβάνει συμπληρώματα
  penaltyPercent?: number
  netAmount?: number // τελικό πληρωτέο: βάση − ποινή + όλα τα συμπληρώματα
  /**
   * Η μείωση ποινής σε ευρώ, όπως την υπολόγισε το chaincode. Είναι αυθεντικό πεδίο και
   * ΔΕΝ πρέπει να προκύπτει από αφαίρεση `eligibleAmount − netAmount`: από τη στιγμή που
   * τα καθεστώτα προσθέτουν ποσά, το netAmount μπορεί να είναι μεγαλύτερο του μικτού.
   */
  penaltyAmount?: number
  supplementAmount?: number // προσαύξηση νέου γεωργού + άθροισμα των λοιπών καθεστώτων
  /**
   * Ανάλυση του πληρωτέου ανά καθεστώς — αθροίζει ακριβώς στο `netAmount`. Κλειδί το
   * αναγνωριστικό του καθεστώτος («BISS», «ECO-ORGANIC», …), τιμή τα ευρώ που απέδωσε.
   */
  schemeAmounts?: Record<string, number>
  /**
   * ΛΠ-09 — τα εκτάρια που πράγματι μέτρησαν στον υπολογισμό, δηλαδή
   * min(δηλωθέντα, επαληθευμένα) μετά την ποινή και τα όρια της πολιτικής. Διαφέρει από
   * το `totalDeclaredHectares` όποτε υπήρξε περικοπή — και αυτή ακριβώς τη διαφορά
   * χρειάζεται ο αγρότης για να καταλάβει το ποσό του.
   */
  eligibleHectares?: number
  /**
   * Η έκταση που επιβεβαίωσε το ΛΠΙΣ. Όταν είναι ΜΕΓΑΛΥΤΕΡΗ από τα δηλωθέντα, ο αγρότης
   * υπο-δήλωσε: δεν επιβάλλεται ποινή (Καν. (ΕΕ) 640/2014 άρ. 19) αλλά πληρώνεται μόνο
   * για όσα δήλωσε — και πρέπει να το μάθει, γιατί αλλιώς βλέπει ένα μικρότερο ποσό
   * χωρίς εξήγηση.
   */
  validatedHectares?: number
  /** ΛΠ-09 — true όταν η έκταση κόπηκε στο ανώτατο όριο εκταρίων της ενεργής πολιτικής. */
  cappedByMaxHectares?: boolean
  /**
   * ΛΠ-04 — ο αγρότης είναι καταχωρημένος ως ΝΕΟΣ ΓΕΩΡΓΟΣ αλλά έχει πλέον ξεπεράσει το
   * ηλικιακό όριο της πολιτικής, οπότε η προσαύξηση δεν δόθηκε. Η αίτηση εγκρίνεται
   * κανονικά — χάνεται μόνο το επιπλέον ποσοστό.
   */
  youngFarmerAgeExceeded?: boolean
  rejectionCode?: string // λόγος απόρριψης (κωδικός), όταν status === REJECTED
  rejectionReason?: string // ανθρώπινη αιτία από το ApprovalDecision
  ineligibleSchemes?: SubsidyScheme[] // προγράμματα που αφαιρέθηκαν ως ασύμβατα με τα αγροτεμάχια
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

// ── Ενεργή πολιτική ΚΑΠ (on-chain EligibilityPolicy) ──────────────────────────
// Mirrors the shape the ΟΠΕΚΕΠΕ portal writes (opekepe-portal EligibilityPolicy).
// The farmer portal reads it read-only via GET /api/farmer/policy so every page
// that describes the policy reflects the version the ΟΠΕΚΕΠΕ currently activated.
export interface PenaltyRule {
  maxDiffPercent: number
  penaltyFactor: number // -1 = αποκλεισμός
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
   * ΛΠ-10 — χρονική ισχύς, υπολογισμένη on-chain τη στιγμή της ανάγνωσης (από το
   * GetTxTimestamp, ποτέ από το ρολόι του πελάτη). Απών σε παλιότερες εκδόσεις του
   * policy-chaincode, οπότε το «απών» δεν σημαίνει «άκυρη».
   */
  timeValidity?: 'ACTIVE' | 'NOT_YET_EFFECTIVE' | 'EXPIRED'
}

/**
 * ΛΠ-12 — από πού ήρθαν οι κανόνες που βλέπει ο αγρότης. Όταν το ledger δεν απαντά, το
 * portal δείχνει το ενσωματωμένο εφεδρικό αντίγραφο· χωρίς αυτή τη σήμανση ο αγρότης δεν
 * θα είχε τρόπο να ξεχωρίσει ένα παγωμένο αντίγραφο από την πραγματική ενεργή πολιτική.
 */
export interface PolicySource {
  /** true = ζωντανή ανάγνωση από το μητρώο· false = εφεδρικό αντίγραφο του portal. */
  isLive: boolean
}

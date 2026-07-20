import axios from 'axios'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { apiClient, MOCK_MODE } from './client'
import { wallet } from './wallet'
import { useAuthStore } from '../store/auth'
import type { SubsidyApplication, EntitlementSummary, Farmer, TimelineEvent, SubsidyApplicationForm, FarmerParcel, EligibilityPolicy } from '../types'
import { DEFAULT_CAP_POLICY } from './defaultPolicy'
import {
  MOCK_FARMERS,
  MOCK_APPLICATIONS,
  MOCK_ENTITLEMENTS,
  MOCK_TIMELINE,
} from './mockData'

export const KAP_PERIOD = '2023-2027'
export const SUBSIDY_YEAR = new Date().getFullYear()
const REGISTER_APPLICATION_FN = 'ApplicationContract:RegisterApplication'
const SUBMIT_ENTITLEMENT_FN = 'EntitlementRequestContract:SubmitEntitlementRequest'
const UPDATE_ENTITLEMENT_FN = 'EntitlementRequestContract:UpdateEntitlementRequest'

/** Submission window (campaign) for entitlement (per ΚΑΠ) or subsidy (per year). */
export interface Campaign {
  status: 'OPEN' | 'CLOSED'
  deadline: string
  kapPeriod?: string
  year?: number
}

/**
 * Resolve the farmer identity (cert + ΑΦΜ) needed to sign a self-custody tx. The
 * store only CACHES these (persisted); the wallet keystore is the source of truth.
 * After a device transfer / wallet import / cleared browser storage the wallet
 * still holds the identity but the cache is empty — rather than fail signing with
 * «Δεν είστε εγγεγραμμένος» for an enrolled, unlocked wallet, pull the cert back
 * from the wallet (it is public — no unlock needed) and re-hydrate the store.
 */
async function resolveWalletIdentity(): Promise<{ cert: string; afm: string }> {
  const st = useAuthStore.getState()
  if (st.cert && st.afm) return { cert: st.cert, afm: st.afm }
  try {
    const c = await wallet.getCert()
    const afm = st.afm ?? c.farmerId?.replace(/^farmer_/, '') ?? ''
    if (c?.cert && afm) {
      st.setCert(c.cert)
      if (!st.afm) st.setFarmer(afm, afm)
      return { cert: c.cert, afm }
    }
  } catch {
    /* extension asleep / no cert stored — fall through to the guard below */
  }
  throw new Error('Δεν είστε εγγεγραμμένος — ολοκληρώστε πρώτα την εγγραφή wallet.')
}

// ── Αίτηση δικαιωμάτων: τοπικό pending marker ─────────────────────────────────
// Το chaincode δέχεται ΜΙΑ αίτηση δικαιωμάτων ανά (αγρότη, περίοδο ΚΑΠ) και δεν
// εκθέτει (ακόμη) query για το ENT_REQ status. Μέχρι την έκδοση (ENT_SUMMARY) το
// portal θυμάται τοπικά ότι υποβλήθηκε αίτηση, ώστε ΕΑΕ/αίτηση δικαιωμάτων να
// δείχνουν «εξετάζεται» αντί να ξανα-προτρέπουν. Καθαρά παρουσιαστικό — ο
// σκληρός κανόνας (duplicate, ενεργά δικαιώματα) επιβάλλεται on-chain.
//
// Ο marker είναι scoped στο τρέχον `registeredAt` του αγρότη (όχι bare '1').
// Λόγος: σε dev/demo ένα ledger reset (network down --clean → seed-all) γεννάει
// νέο genesis block· το ίδιο ΑΦΜ ξαναγράφεται με ΝΕΟ registeredAt, αλλά το
// localStorage του browser επιζεί του reset. Ένα bare marker θα έδειχνε
// «εξετάζεται» για πάντα (φάντασμα) για αίτηση που ουσιαστικά δεν υπάρχει πια σε
// αυτό το chain. Συγκρίνοντας με το ΤΡΕΧΟΝ registeredAt, ο marker αυτο-ακυρώνεται
// μόλις ξαναφορτωθεί το προφίλ μετά το reset. Όταν το registeredAt δεν είναι
// ακόμη γνωστό (προφίλ σε φόρτωση) εμπιστευόμαστε το flag όπως πριν — προτιμότερο
// να δείξουμε «εξετάζεται» μια στιγμή παραπάνω παρά να επιτρέψουμε διπλή υποβολή.
const entReqKey = (afm: string) => `opekepe-entreq-${afm}-${KAP_PERIOD}`

export function hasPendingEntitlementRequest(afm: string | null, registeredAt?: string | null): boolean {
  if (!afm) return false
  try {
    const stored = localStorage.getItem(entReqKey(afm))
    if (!stored) return false
    if (!registeredAt) return true
    return stored === registeredAt
  } catch {
    return false
  }
}

export function markEntitlementRequestPending(afm: string, registeredAt?: string | null): void {
  try {
    localStorage.setItem(entReqKey(afm), registeredAt || '1')
  } catch {
    /* private mode — απλώς δεν θυμόμαστε */
  }
}

/** One declared parcel in an entitlement request (αίτηση δικαιωμάτων). */
export interface EntitlementParcelForm {
  parcelId: string
  hectares: number
  landUseCode: string
}
export interface EntitlementRequestForm {
  parcels: EntitlementParcelForm[]
}

// ── ledger → portal-shape adapters ────────────────────────────────────────────
// The chaincode stores its own field names/enums (e.g. `submissionYear`,
// `totalDeclaredHa`, `requestedSchemes`, `PAYMENT_COMPLETE`); the portal types were
// built around the mock model. These translate once, with safe defaults, so no
// component ever hits an undefined `.toFixed()` / `.map()` / `.join()`.

function normalizeStatus(s: string | undefined): SubsidyApplication['status'] {
  if (s === 'PAYMENT_COMPLETE') return 'PAYMENT_COMPLETED'
  if (s === 'PAYMENT_ORDERED') return 'PAYMENT_ORDER_ISSUED'
  if (s === 'VALIDATION_COMPLETE') return 'ALL_VALIDATIONS_COMPLETE'
  return (s ?? 'SUBMITTED') as SubsidyApplication['status']
}

// ── Ζωντανή ενημέρωση (live polling) ──────────────────────────────────────────
// Όσο μια αίτηση ή αίτηση δικαιωμάτων βρίσκεται σε μη-τελική κατάσταση, η
// αντίστοιχη σελίδα κάνει poll στο backend ώστε το UI να ενημερώνεται μόνο του
// (χωρίς manual refresh) όταν η κατάσταση αλλάξει server-side — validations,
// εθνική κατανομή, πληρωμή. Το polling σταματά αυτόματα μόλις φτάσει σε τελική
// κατάσταση, ακριβώς όπως το υπάρχον setInterval-polling στο Enrollment/Login.
const TERMINAL_APPLICATION_STATUSES: SubsidyApplication['status'][] = [
  'PAYMENT_COMPLETED',
  'PAYMENT_FAILED',
  'REJECTED',
  'CANCELLED',
]
function isTerminalApplicationStatus(status: SubsidyApplication['status']): boolean {
  return TERMINAL_APPLICATION_STATUSES.includes(status)
}
const LIVE_POLL_INTERVAL_MS = 5000

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapApplication(v: any): SubsidyApplication {
  const o = v && typeof v === 'object' && 'value' in v ? v.value : v // unwrap rich-query {key,value}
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
  }
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapApplications(data: any): SubsidyApplication[] {
  return Array.isArray(data) ? data.map(mapApplication) : []
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapFarmer(v: any): Farmer {
  const full = String(v?.fullName ?? '').trim()
  const sp = full.indexOf(' ')
  return {
    farmerId: v?.farmerId ?? '',
    fabricId: v?.fabricId ?? '',
    afm: v?.afm ?? v?.farmerId ?? '',
    firstName: v?.firstName ?? (sp > 0 ? full.slice(0, sp) : full),
    lastName: v?.lastName ?? (sp > 0 ? full.slice(sp + 1) : ''),
    category: v?.category ?? 'PROFESSIONAL',
    email: v?.email ?? '',
    phone: v?.phone ?? '',
    iban: v?.iban ?? '',
    registrationDate: v?.registrationDate ?? v?.registeredAt ?? '',
    isActive: v?.isActive ?? v?.active ?? true,
  }
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapEntitlements(v: any): EntitlementSummary | null {
  if (!v || typeof v !== 'object') return null
  const totalCount = v.totalCount ?? 0
  // The query returns a (zeroed) object even while an entitlement REQUEST is still
  // pending endorsement (ΑΑΔΕ/Περιφέρεια/ΛΠΙΣ/Υπουργείο). Treat "nothing issued yet"
  // as null so the page shows the not-issued state instead of rendering a zeroed —
  // and crash-prone (invalid issuedAt) — breakdown.
  if (totalCount <= 0) return null
  const totalValue = v.totalValue ?? 0
  return {
    farmerId: v.farmerId ?? '',
    kapPeriod: v.kapPeriod ?? KAP_PERIOD,
    totalCount,
    // The on-chain summary tracks counts + value, not hectares; one entitlement is
    // issued per eligible hectare (floor), so the count is the hectare proxy.
    totalHectares: v.totalHectares ?? totalCount,
    // No per-unit field on the summary — derive it from the aggregate value.
    entitlementValue: v.entitlementValue ?? (totalCount > 0 ? totalValue / totalCount : 0),
    totalValue,
    issuedAt: v.issuedAt ?? v.lastUpdated ?? '',
  }
}

/**
 * Submit an ΕΑΕ with FULL self-custody (Γ2): the OPEKEPE backend builds the
 * proposal with the farmer's FarmersMSP identity, the wallet extension decodes,
 * verifies and signs it (twice — proposal + transaction envelope), and the backend
 * only relays endorse/submit. The committed creator on-chain is the farmer.
 */
async function submitSelfCustody(form: SubsidyApplicationForm): Promise<SubsidyApplication> {
  const { cert, afm } = await resolveWalletIdentity()

  const application = {
    farmerId: afm,
    submissionYear: form.subsidyYear,
    kapPeriod: KAP_PERIOD,
    declaredParcels: form.parcels.map((p) => ({
      parcelId: p.parcelId,
      declaredHa: p.declaredHectares,
      eligibleSchemes: form.schemes,
    })),
    requestedSchemes: form.schemes,
  }

  // 1) prepare — server builds the unsigned proposal with the farmer identity.
  const { data: prep } = await apiClient.post('/api/farmer/applications/prepare', { afm, cert, application })
  // 2) sign the proposal in the wallet (verifies creator == self, fn, AFM).
  const sig1 = await wallet.signFabric(prep.signBytes, 'proposal', { afm, fn: REGISTER_APPLICATION_FN })
  // 3) endorse — server applies the signature and gathers endorsements.
  const { data: end } = await apiClient.post('/api/farmer/applications/endorse', {
    cert,
    proposalBytes: prep.proposalBytes,
    signature: sig1.signature,
  })
  // 4) sign the transaction envelope (verifies it matches the approved txId).
  const sig2 = await wallet.signFabric(end.signBytes, 'transaction', { txId: end.txId })
  // 5) submit — server sends to the orderer and confirms the commit.
  const { data: sub } = await apiClient.post('/api/farmer/applications/submit', {
    cert,
    txBytes: end.txBytes,
    signature: sig2.signature,
  })

  const totalHa = form.parcels.reduce((s, p) => s + p.declaredHectares, 0)
  return {
    applicationId: sub.txId,
    farmerId: afm,
    farmerName: '',
    afm,
    subsidyYear: form.subsidyYear,
    status: (sub.status as SubsidyApplication['status']) ?? 'SUBMITTED',
    submittedAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
    totalDeclaredHectares: totalHa,
    schemes: form.schemes,
  }
}

export function useFarmer(farmerId: string | null) {
  return useQuery<Farmer>({
    queryKey: ['farmer', farmerId],
    queryFn: async () => {
      if (MOCK_MODE || !farmerId) {
        const f = MOCK_FARMERS.find((x) => x.farmerId === farmerId)
        if (!f) throw new Error('Farmer not found')
        return f
      }
      const { data } = await apiClient.get(`/api/farmer/profile?afm=${encodeURIComponent(farmerId)}`)
      return mapFarmer(data)
    },
    enabled: !!farmerId,
  })
}

export function useApplications(farmerId: string | null) {
  return useQuery<SubsidyApplication[]>({
    queryKey: ['applications', farmerId],
    queryFn: async () => {
      if (MOCK_MODE || !farmerId) {
        return MOCK_APPLICATIONS.filter((a) => a.farmerId === farmerId)
      }
      const { data } = await apiClient.get(`/api/farmer/my-applications?afm=${encodeURIComponent(farmerId)}`)
      return mapApplications(data)
    },
    enabled: !!farmerId,
    // Όσο έστω μία αίτηση εκκρεμεί (μη-τελική κατάσταση), poll για αυτόματη
    // ενημέρωση της λίστας/πίνακα (Dashboard, Applications) χωρίς refresh.
    refetchInterval: (query) =>
      query.state.data?.some((a) => !isTerminalApplicationStatus(a.status))
        ? LIVE_POLL_INTERVAL_MS
        : false,
  })
}

export function useEntitlements(farmerId: string | null) {
  return useQuery<EntitlementSummary | null>({
    queryKey: ['entitlements', farmerId],
    queryFn: async () => {
      if (MOCK_MODE || !farmerId) {
        return MOCK_ENTITLEMENTS[farmerId ?? ''] ?? null
      }
      try {
        const { data } = await apiClient.get(`/api/farmer/entitlements?afm=${encodeURIComponent(farmerId)}`)
        return mapEntitlements(data)
      } catch (e) {
        // Το chaincode απαντά error όταν ΔΕΝ υπάρχει ENT_SUMMARY για τον αγρότη —
        // για το portal αυτό είναι έγκυρη κατάσταση «χωρίς δικαιώματα», όχι σφάλμα.
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const err = e as any
        const msg: string = err?.response?.data?.error ?? err?.message ?? ''
        if (err?.response?.status === 404 || /no entitlements found/i.test(msg)) return null
        throw e
      }
    },
    enabled: !!farmerId,
    // Δεν έχουν εκδοθεί ακόμη δικαιώματα αλλά υπάρχει pending αίτηση δικαιωμάτων →
    // poll μέχρι να εκδοθούν, ώστε να εμφανιστούν αυτόματα (Dashboard/Entitlements)
    // χωρίς ο χρήστης να χρειάζεται να πατήσει refresh.
    refetchInterval: (query) =>
      farmerId && query.state.data == null && hasPendingEntitlementRequest(farmerId)
        ? LIVE_POLL_INTERVAL_MS
        : false,
  })
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapParcels(data: any): FarmerParcel[] {
  if (!Array.isArray(data)) return []
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  return data.map((p: any): FarmerParcel => ({
    parcelId: p?.parcelId ?? '',
    eligibleHa: p?.eligibleHa ?? 0,
    landCategory: p?.landCategory ?? '',
    municipality: p?.municipality ?? '',
    coordinates: Array.isArray(p?.coordinates) ? p.coordinates : [],
    overlapDetected: p?.overlapDetected ?? false,
  }))
}

/**
 * The farmer's REAL parcels for a ΚΑΠ period — parcelId, εκτάρια, land category,
 * δήμος and GeoJSON geometry — read from the Regional PDC on-chain (via OPEKEPE's
 * gateway). Replaces the old synthetic placeholder so every farmer sees exactly
 * the parcels they hold. Returns [] until land verification has been recorded.
 */
export function useFarmerParcels(farmerId: string | null) {
  const qc = useQueryClient()
  return useQuery<FarmerParcel[]>({
    queryKey: ['parcels', farmerId],
    queryFn: async () => {
      if (MOCK_MODE || !farmerId) {
        const ha = MOCK_ENTITLEMENTS[farmerId ?? '']?.totalHectares ?? 0
        if (ha <= 0) return []
        return [
          { parcelId: 'GR_LA_1042_0071_001', eligibleHa: Math.round(ha * 0.55 * 10) / 10, landCategory: 'ARABLE_IRRIGATED', municipality: 'Δήμος Λαρισαίων', coordinates: [[22.41, 39.65], [22.44, 39.66], [22.46, 39.63], [22.43, 39.61], [22.40, 39.62]], overlapDetected: false },
          { parcelId: 'GR_LA_1179_0132_002', eligibleHa: Math.round(ha * 0.45 * 10) / 10, landCategory: 'ARABLE_RAINFED', municipality: 'Δήμος Τυρνάβου', coordinates: [[22.28, 39.74], [22.31, 39.75], [22.33, 39.72], [22.30, 39.70], [22.27, 39.71]], overlapDetected: false },
        ]
      }
      const { data } = await apiClient.get(`/api/farmer/parcels?afm=${encodeURIComponent(farmerId)}`)
      return mapParcels(data)
    },
    enabled: !!farmerId,
    // Ζωντανή ενημέρωση: τα επαληθευμένα αγροτεμάχια γράφονται από την Περιφέρεια ΜΟΝΟ
    // μετά το κλείσιμο της προθεσμίας. Όσο υπάρχει αίτηση (τοπικός marker Ή cache) και δεν
    // έχουν εμφανιστεί ακόμη, κάνε poll ώστε να εμφανιστούν αυτόματα — καλύπτει και το race
    // με την έκδοση δικαιωμάτων (τα δικαιώματα εκδίδονται λίγο μετά την καταγραφή γης).
    refetchInterval: (query) => {
      if (!farmerId || (query.state.data?.length ?? 0) > 0) return false
      const active = hasPendingEntitlementRequest(farmerId) || !!qc.getQueryData(['entitlement-request', farmerId])
      return active ? LIVE_POLL_INTERVAL_MS : false
    },
  })
}

export function useApplicationDetail(applicationId: string | null) {
  return useQuery<SubsidyApplication>({
    queryKey: ['application', applicationId],
    queryFn: async () => {
      if (MOCK_MODE || !applicationId) {
        const a = MOCK_APPLICATIONS.find((x) => x.applicationId === applicationId)
        if (!a) throw new Error('Application not found')
        return a
      }
      const { data } = await apiClient.get(`/api/farmer/application?id=${encodeURIComponent(applicationId)}`)
      return mapApplication(data)
    },
    enabled: !!applicationId,
    // Ζωντανή ενημέρωση της σελίδας ApplicationStatus όσο η αίτηση προχωράει στα
    // στάδια επαλήθευσης/πληρωμής — σταματά μόλις φτάσει σε τελική κατάσταση.
    refetchInterval: (query) =>
      query.state.data && !isTerminalApplicationStatus(query.state.data.status)
        ? LIVE_POLL_INTERVAL_MS
        : false,
  })
}

export function useApplicationHistory(applicationId: string | null) {
  const qc = useQueryClient()
  return useQuery<TimelineEvent[]>({
    queryKey: ['application-history', applicationId],
    queryFn: async () => {
      if (MOCK_MODE || !applicationId) {
        return MOCK_TIMELINE
      }
      const { data } = await apiClient.get(`/api/farmer/application-history?id=${encodeURIComponent(applicationId)}`)
      // Το backend επιστρέφει ωμό ledger history ({txId,timestamp,value:{status}}) —
      // το Timeline περιμένει TimelineEvent, οπότε βγάζουμε το status κάθε snapshot.
      if (!Array.isArray(data)) return []
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      return data.map((e: any): TimelineEvent => ({
        event: e?.event ?? normalizeStatus(e?.value?.status),
        timestamp: e?.timestamp ?? '',
        org: e?.org ?? '',
        txId: e?.txId ?? '',
      }))
    },
    enabled: !!applicationId,
    // Ακολουθεί την ίδια «ζωντανή» λογική με το sibling useApplicationDetail query
    // (ίδιο applicationId, ίδια σελίδα ApplicationStatus) — poll όσο η αίτηση δεν
    // έχει φτάσει σε τελική κατάσταση, ώστε νέα events στο ιστορικό να
    // εμφανίζονται αυτόματα.
    refetchInterval: () => {
      if (!applicationId) return false
      const app = qc.getQueryData<SubsidyApplication>(['application', applicationId])
      return app && !isTerminalApplicationStatus(app.status) ? LIVE_POLL_INTERVAL_MS : false
    },
  })
}

export function useSubmitApplication() {
  const qc = useQueryClient()
  return useMutation<SubsidyApplication, Error, SubsidyApplicationForm>({
    mutationFn: async (form) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 1200))
        const newApp: SubsidyApplication = {
          applicationId: `APP-2025-${Date.now()}`,
          farmerId: form.farmerId,
          farmerName: MOCK_FARMERS.find((f) => f.farmerId === form.farmerId)
            ? `${MOCK_FARMERS.find((f) => f.farmerId === form.farmerId)!.firstName} ${MOCK_FARMERS.find((f) => f.farmerId === form.farmerId)!.lastName}`
            : 'Αγρότης',
          afm: MOCK_FARMERS.find((f) => f.farmerId === form.farmerId)?.afm ?? '',
          subsidyYear: form.subsidyYear,
          status: 'SUBMITTED',
          submittedAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
          totalDeclaredHectares: form.parcels.reduce((s, p) => s + p.declaredHectares, 0),
          schemes: form.schemes,
        }
        return newApp
      }
      try {
        return await submitSelfCustody(form)
      } catch (e) {
        // On-chain guard: μία ενεργή ΕΑΕ ανά αγρότη ανά έτος (RegisterApplication).
        // Το πραγματικό μήνυμα του chaincode έρχεται στο response body ({"error": ...}),
        // όχι στο e.message (που για axios είναι το γενικό "Request failed with status
        // code 400") — πρέπει να διαβαστεί από εκεί για να πιάσει το pattern match.
        const msg = axios.isAxiosError(e)
          ? ((e.response?.data as { error?: string })?.error ?? e.message)
          : e instanceof Error
            ? e.message
            : String(e)
        if (/already claimed/i.test(msg)) {
          throw new Error(
            'Ένα ή περισσότερα αγροτεμάχια έχουν ήδη δηλωθεί σε άλλη αίτηση ΕΑΕ φέτος. Κάθε αγροτεμάχιο μπορεί να διεκδικηθεί μία φορά ανά έτος — αφαιρέστε το ή ακυρώστε την προηγούμενη αίτηση.',
            { cause: e },
          )
        }
        if (/no ΕΑΕ submission campaign|submission window|deadline .* has passed|is CLOSED/i.test(msg)) {
          throw new Error(
            `Η περίοδος υποβολής ΕΑΕ για το έτος ${form.subsidyYear} δεν είναι ανοιχτή. Θα ενημερωθείτε μόλις ανοίξει.`,
            { cause: e },
          )
        }
        if (/already has an active/i.test(msg)) {
          throw new Error(
            `Έχετε ήδη ενεργή Ενιαία Αίτηση Ενίσχυσης για το έτος ${form.subsidyYear}. Μπορείτε να υποβάλετε νέα μόνο αφού ακυρωθεί η προηγούμενη.`,
            { cause: e },
          )
        }
        throw new Error('Η υποβολή δεν ολοκληρώθηκε. Δοκιμάστε ξανά σε λίγο ή επικοινωνήστε με την υποστήριξη.', { cause: e })
      }
    },
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['applications', vars.farmerId] })
    },
  })
}

/**
 * Submit an αίτηση δικαιωμάτων (entitlement request) with FULL self-custody, the
 * same offline-signing dance as the ΕΑΕ: OPEKEPE builds the proposal with the
 * farmer's FarmersMSP identity, the wallet decodes/verifies/signs it twice, and
 * OPEKEPE only relays endorse/submit. The committed creator on-chain is the farmer.
 * Issuance is asynchronous (AADE/Regional/ΛΠΙΣ → Ministry allocation → dual-control
 * issuance); the farmer is notified of the outcome by email.
 */
async function submitEntitlementSelfCustody(form: EntitlementRequestForm): Promise<{ txId: string }> {
  const { cert, afm } = await resolveWalletIdentity()

  const request = {
    farmerId: afm,
    kapPeriod: KAP_PERIOD,
    declaredParcels: form.parcels.map((p) => ({
      parcelId: p.parcelId,
      hectares: p.hectares,
      landUseCode: p.landUseCode,
    })),
    documents: {},
  }

  // 1) prepare — server builds the unsigned proposal with the farmer identity.
  const { data: prep } = await apiClient.post('/api/farmer/entitlement-requests/prepare', { afm, cert, request })
  // 2) sign the proposal in the wallet (verifies creator == self, fn, AFM).
  const sig1 = await wallet.signFabric(prep.signBytes, 'proposal', { afm, fn: SUBMIT_ENTITLEMENT_FN })
  // 3) endorse — server applies the signature and gathers endorsements.
  const { data: end } = await apiClient.post('/api/farmer/entitlement-requests/endorse', {
    cert,
    proposalBytes: prep.proposalBytes,
    signature: sig1.signature,
  })
  // 4) sign the transaction envelope (verifies it matches the approved txId).
  const sig2 = await wallet.signFabric(end.signBytes, 'transaction', { txId: end.txId })
  // 5) submit — server sends to the orderer.
  const { data: sub } = await apiClient.post('/api/farmer/entitlement-requests/submit', {
    cert,
    txBytes: end.txBytes,
    signature: sig2.signature,
  })
  return { txId: sub.txId }
}

export function useSubmitEntitlementRequest() {
  const qc = useQueryClient()
  return useMutation<{ txId: string }, Error, EntitlementRequestForm>({
    mutationFn: async (form) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 1000))
        return { txId: `ENT-REQ-${Date.now()}` }
      }
      try {
        return await submitEntitlementSelfCustody(form)
      } catch (e) {
        // Ο on-chain duplicate guard (ENT_REQ::{afm}::{period} υπάρχει ήδη) σε
        // φιλικά ελληνικά + ενημέρωση του τοπικού marker ώστε το UI να δείχνει
        // πλέον την κατάσταση «εξετάζεται» και σε άλλη συσκευή/καθαρό browser.
        const msg = e instanceof Error ? e.message : String(e)
        if (/already exists/i.test(msg)) {
          const afm = useAuthStore.getState().afm
          if (afm) markEntitlementRequestPending(afm, qc.getQueryData<Farmer>(['farmer', afm])?.registrationDate)
          throw new Error(
            `Υπάρχει ήδη αίτηση δικαιωμάτων για την περίοδο ΚΑΠ ${KAP_PERIOD}. Τα δικαιώματα χορηγούνται μία φορά ανά περίοδο — θα ενημερωθείτε με email για την έκβαση.`,
            { cause: e },
          )
        }
        throw e
      }
    },
    onSuccess: () => {
      const afm = useAuthStore.getState().afm
      if (afm) markEntitlementRequestPending(afm, qc.getQueryData<Farmer>(['farmer', afm])?.registrationDate)
      qc.invalidateQueries({ queryKey: ['entitlements', afm] })
      qc.invalidateQueries({ queryKey: ['entitlement-request', afm] })
    },
  })
}

// ── Campaign (submission window) hooks ────────────────────────────────────────
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapCampaign(v: any): Campaign | null {
  if (!v || typeof v !== 'object' || !v.status) return null
  return { status: v.status, deadline: v.deadline ?? '', kapPeriod: v.kapPeriod, year: v.year }
}

/** Returns null when no campaign exists yet (chaincode 404) — the portal treats
 * that as "no open period" rather than an error. */
export function useEntitlementCampaign() {
  return useQuery<Campaign | null>({
    queryKey: ['entitlement-campaign', KAP_PERIOD],
    queryFn: async () => {
      if (MOCK_MODE) return { status: 'OPEN', deadline: new Date(Date.now() + 6 * 864e5).toISOString(), kapPeriod: KAP_PERIOD }
      try {
        const { data } = await apiClient.get(`/api/farmer/entitlement-campaign?period=${encodeURIComponent(KAP_PERIOD)}`)
        return mapCampaign(data)
      } catch {
        return null
      }
    },
    // Poll continuously (not only while OPEN): the window is operated by ΟΠΕΚΕΠΕ, so the
    // page must pick up BOTH transitions on its own — closed/absent → OPEN when the period
    // opens, and OPEN → closed when it closes — without the farmer having to refresh.
    refetchInterval: LIVE_POLL_INTERVAL_MS,
  })
}

export function useSubsidyCampaign(year: number = SUBSIDY_YEAR) {
  return useQuery<Campaign | null>({
    queryKey: ['subsidy-campaign', year],
    queryFn: async () => {
      if (MOCK_MODE) return { status: 'OPEN', deadline: new Date(Date.now() + 30 * 864e5).toISOString(), year }
      try {
        const { data } = await apiClient.get(`/api/farmer/subsidy-campaign?year=${year}`)
        return mapCampaign(data)
      } catch {
        return null
      }
    },
    // Poll continuously so the ΕΑΕ window status stays live in both directions — the
    // moment ΟΠΕΚΕΠΕ opens (or closes) the period, the farmer's page reflects it.
    refetchInterval: LIVE_POLL_INTERVAL_MS,
  })
}

/**
 * The active ΚΑΠ policy the ΟΠΕΚΕΠΕ set on-chain (read-only). Every farmer page that
 * describes the policy (τιμές, bonus νέων, όρια, ποινές) reads from here so a change
 * activated in the ΟΠΕΚΕΠΕ portal is reflected without redeploying the frontend.
 * Falls back to the baseline CAP-2026-v1 when nothing is seeded yet or the read fails,
 * so the informational pages always render — hence it never resolves to null.
 */
export function useActivePolicy() {
  return useQuery<EligibilityPolicy>({
    queryKey: ['active-policy'],
    queryFn: async () => {
      if (MOCK_MODE) return DEFAULT_CAP_POLICY
      try {
        const { data } = await apiClient.get('/api/farmer/policy')
        return data && typeof data === 'object' && data.version ? (data as EligibilityPolicy) : DEFAULT_CAP_POLICY
      } catch {
        // 404 = no active policy seeded yet — a valid state, fall back to the baseline.
        return DEFAULT_CAP_POLICY
      }
    },
    // Keep the policy live: the moment the ΟΠΕΚΕΠΕ activates a new version, the farmer's
    // pages pick it up on the next poll without a manual refresh.
    refetchInterval: LIVE_POLL_INTERVAL_MS,
    staleTime: LIVE_POLL_INTERVAL_MS,
  })
}

/** The farmer's current entitlement request (declared parcels) for prefill/editing,
 * or null when none exists yet for this period. */
export function useEntitlementRequestDetail(farmerId: string | null) {
  const qc = useQueryClient()
  return useQuery<EntitlementRequestForm | null>({
    queryKey: ['entitlement-request', farmerId],
    queryFn: async () => {
      if (MOCK_MODE || !farmerId) return null
      try {
        const { data } = await apiClient.get(`/api/farmer/entitlement-request?afm=${encodeURIComponent(farmerId)}&period=${encodeURIComponent(KAP_PERIOD)}`)
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const parcels = Array.isArray(data?.declaredParcels) ? data.declaredParcels.map((p: any) => ({
          parcelId: p?.parcelId ?? '',
          hectares: p?.hectares ?? 0,
          landUseCode: p?.landUseCode ?? 'AC',
        })) : []
        return { parcels }
      } catch {
        return null
      }
    },
    enabled: !!farmerId,
    // Ζωντανή ενημέρωση όσο η αίτηση εκκρεμεί (πριν εκδοθούν δικαιώματα): αντικατοπτρίζει
    // επεξεργασίες και μεταβάσεις κατάστασης χωρίς refresh. Σταματά μόλις εκδοθούν δικαιώματα.
    refetchInterval: () =>
      farmerId && hasPendingEntitlementRequest(farmerId) && !qc.getQueryData(['entitlements', farmerId])
        ? LIVE_POLL_INTERVAL_MS
        : false,
  })
}

/** Edit an existing entitlement request while the window is OPEN — same offline-signing
 * dance as submit, but targeting UpdateEntitlementRequest. */
async function updateEntitlementSelfCustody(form: EntitlementRequestForm): Promise<{ txId: string }> {
  const { cert, afm } = await resolveWalletIdentity()
  const request = {
    farmerId: afm,
    kapPeriod: KAP_PERIOD,
    declaredParcels: form.parcels.map((p) => ({ parcelId: p.parcelId, hectares: p.hectares, landUseCode: p.landUseCode })),
    documents: {},
  }
  const { data: prep } = await apiClient.post('/api/farmer/entitlement-requests/update/prepare', { afm, cert, request })
  const sig1 = await wallet.signFabric(prep.signBytes, 'proposal', { afm, fn: UPDATE_ENTITLEMENT_FN })
  const { data: end } = await apiClient.post('/api/farmer/entitlement-requests/endorse', {
    cert, proposalBytes: prep.proposalBytes, signature: sig1.signature,
  })
  const sig2 = await wallet.signFabric(end.signBytes, 'transaction', { txId: end.txId })
  const { data: sub } = await apiClient.post('/api/farmer/entitlement-requests/submit', {
    cert, txBytes: end.txBytes, signature: sig2.signature,
  })
  return { txId: sub.txId }
}

export function useUpdateEntitlementRequest() {
  const qc = useQueryClient()
  return useMutation<{ txId: string }, Error, EntitlementRequestForm>({
    mutationFn: async (form) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return { txId: `ENT-UPD-${Date.now()}` }
      }
      return await updateEntitlementSelfCustody(form)
    },
    onSuccess: () => {
      const afm = useAuthStore.getState().afm
      if (afm) qc.invalidateQueries({ queryKey: ['entitlement-request', afm] })
    },
  })
}

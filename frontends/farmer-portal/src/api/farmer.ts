import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { apiClient, MOCK_MODE } from './client'
import { wallet } from './wallet'
import { useAuthStore } from '../store/auth'
import type { SubsidyApplication, EntitlementSummary, Farmer, TimelineEvent, SubsidyApplicationForm } from '../types'
import {
  MOCK_FARMERS,
  MOCK_APPLICATIONS,
  MOCK_ENTITLEMENTS,
  MOCK_TIMELINE,
} from './mockData'

const KAP_PERIOD = '2023-2027'
const REGISTER_APPLICATION_FN = 'ApplicationContract:RegisterApplication'
const SUBMIT_ENTITLEMENT_FN = 'EntitlementRequestContract:SubmitEntitlementRequest'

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
  return (s ?? 'SUBMITTED') as SubsidyApplication['status']
}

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
  const { cert, afm } = useAuthStore.getState()
  if (!cert || !afm) {
    throw new Error('Δεν είστε εγγεγραμμένος — ολοκληρώστε πρώτα την εγγραφή wallet.')
  }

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
  })
}

export function useEntitlements(farmerId: string | null) {
  return useQuery<EntitlementSummary | null>({
    queryKey: ['entitlements', farmerId],
    queryFn: async () => {
      if (MOCK_MODE || !farmerId) {
        return MOCK_ENTITLEMENTS[farmerId ?? ''] ?? null
      }
      const { data } = await apiClient.get(`/api/farmer/entitlements?afm=${encodeURIComponent(farmerId)}`)
      return mapEntitlements(data)
    },
    enabled: !!farmerId,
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
  })
}

export function useApplicationHistory(applicationId: string | null) {
  return useQuery<TimelineEvent[]>({
    queryKey: ['application-history', applicationId],
    queryFn: async () => {
      if (MOCK_MODE || !applicationId) {
        return MOCK_TIMELINE
      }
      const { data } = await apiClient.get(`/api/farmer/application-history?id=${encodeURIComponent(applicationId)}`)
      return Array.isArray(data) ? data : []
    },
    enabled: !!applicationId,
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
      return submitSelfCustody(form)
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
  const { cert, afm } = useAuthStore.getState()
  if (!cert || !afm) {
    throw new Error('Δεν είστε εγγεγραμμένος — ολοκληρώστε πρώτα την εγγραφή wallet.')
  }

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
      return submitEntitlementSelfCustody(form)
    },
    onSuccess: () => {
      const afm = useAuthStore.getState().afm
      qc.invalidateQueries({ queryKey: ['entitlements', afm] })
    },
  })
}

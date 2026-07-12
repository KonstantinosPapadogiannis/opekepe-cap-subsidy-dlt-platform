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
      const { data } = await apiClient.get(`/api/farmers/${farmerId}`)
      return data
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
      const { data } = await apiClient.get(`/api/farmers/${farmerId}/applications`)
      return data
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
      const { data } = await apiClient.get(`/api/entitlements/${farmerId}`)
      return data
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
      const { data } = await apiClient.get(`/api/applications/${applicationId}`)
      return data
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
      const { data } = await apiClient.get(`/api/applications/${applicationId}/history`)
      return data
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

export function useSubmitEntitlementRequest() {
  const qc = useQueryClient()
  return useMutation<void, Error, { farmerId: string; kapPeriod: string; declaredHectares: number }>({
    mutationFn: async (form) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 1000))
        return
      }
      await apiClient.post('/api/entitlement-requests', form)
    },
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['entitlements', vars.farmerId] })
    },
  })
}

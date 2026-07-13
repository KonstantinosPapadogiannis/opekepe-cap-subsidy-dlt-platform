import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { apiClient, MOCK_MODE } from './client'
import type { SubsidyApplication, EntitlementSummary, Farmer, TimelineEvent, SubsidyApplicationForm } from '../types'
import {
  MOCK_FARMERS,
  MOCK_APPLICATIONS,
  MOCK_ENTITLEMENTS,
  MOCK_TIMELINE,
} from './mockData'
// Real-mode responses are raw chaincode JSON — map them to the portal shapes so
// detail views never touch an undefined field (e.g. the ledger farmer has no iban).
import { mapFarmer, mapApplication, mapApplications, mapEntitlements, mapHistory } from './adapters'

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
      const { data } = await apiClient.get(`/api/farmers/${farmerId}/applications`)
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
      const { data } = await apiClient.get(`/api/entitlements/${farmerId}`)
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
      const { data } = await apiClient.get(`/api/applications/${applicationId}`)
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
      const { data } = await apiClient.get(`/api/applications/${applicationId}/history`)
      return mapHistory(data)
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
      const { data } = await apiClient.post('/api/applications', form)
      return data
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

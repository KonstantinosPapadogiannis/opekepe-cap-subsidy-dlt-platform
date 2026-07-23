import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { apiClient } from './client'
import type { SubsidyApplication, EntitlementSummary, Farmer, TimelineEvent, SubsidyApplicationForm } from '../types'
// Real-mode responses are raw chaincode JSON — map them to the portal shapes so
// detail views never touch an undefined field (e.g. the ledger farmer has no iban).
import { mapFarmer, mapApplication, mapApplications, mapEntitlements, mapHistory } from './adapters'

export function useFarmer(farmerId: string | null) {
  return useQuery<Farmer>({
    queryKey: ['farmer', farmerId],
    queryFn: async () => {
      if (!farmerId) throw new Error('Farmer not found')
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
      if (!farmerId) return []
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
      if (!farmerId) return null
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
      if (!applicationId) throw new Error('Application not found')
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
      if (!applicationId) return []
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
      await apiClient.post('/api/entitlement-requests', form)
    },
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['entitlements', vars.farmerId] })
    },
  })
}

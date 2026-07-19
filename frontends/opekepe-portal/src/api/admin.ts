import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { apiClient, MOCK_MODE } from './client'
import type { Farmer, SubsidyApplication, PaymentOrder, EntitlementRequest, AdminOverview, NationalReserveStats, RegistrationRequest, EligibilityPolicy } from '../types'
import {
  MOCK_FARMERS,
  MOCK_APPLICATIONS,
  MOCK_PAYMENT_ORDERS,
  MOCK_ENTITLEMENT_REQUESTS,
  MOCK_ADMIN_OVERVIEW,
  MOCK_NATIONAL_RESERVE,
} from './mockData'
// ledger → portal-shape mappers live in one place (also used by api/farmer.ts).
import { mapFarmers, mapApplications, mapPaymentOrders, toLedgerStatus } from './adapters'

// buildOverview computes the dashboard stats from the ledger reads that EVERY org
// backend exposes (/api/farmers + /api/applications) — uniform across all portals
// and always a valid shape (applicationsByStatus is never undefined → no crash).
function buildOverview(farmers: Farmer[], apps: SubsidyApplication[]): AdminOverview {
  const byStatus: Record<string, number> = {}
  let totalPaidAmount = 0
  let pendingEscalations = 0
  for (const a of apps) {
    byStatus[a.status] = (byStatus[a.status] ?? 0) + 1
    if (a.status === 'PAYMENT_COMPLETED') totalPaidAmount += a.netAmount ?? a.eligibleAmount ?? 0
    if (a.status === 'ELIGIBILITY_ASSESSED') pendingEscalations += 1
  }
  return {
    totalFarmers: farmers.length,
    totalApplications: apps.length,
    pendingEscalations,
    totalPaidAmount,
    applicationsByStatus: byStatus as AdminOverview['applicationsByStatus'],
  }
}

export function useAdminOverview() {
  return useQuery<AdminOverview>({
    queryKey: ['admin-overview'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_ADMIN_OVERVIEW
      const [farmers, apps] = await Promise.all([
        apiClient.get('/api/farmers').then((r) => mapFarmers(r.data)).catch(() => [] as Farmer[]),
        apiClient
          .get('/api/applications', { params: { all: 'true' } })
          .then((r) => mapApplications(r.data))
          .catch(() => [] as SubsidyApplication[]),
      ])
      return buildOverview(farmers, apps)
    },
  })
}

export function useAllFarmers() {
  return useQuery<Farmer[]>({
    queryKey: ['all-farmers'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_FARMERS
      const { data } = await apiClient.get('/api/farmers')
      return mapFarmers(data)
    },
  })
}

export function useAllApplications(statusFilter?: string) {
  return useQuery<SubsidyApplication[]>({
    queryKey: ['all-applications', statusFilter],
    queryFn: async () => {
      if (MOCK_MODE) {
        if (statusFilter) return MOCK_APPLICATIONS.filter((a) => a.status === statusFilter)
        return MOCK_APPLICATIONS
      }
      const params = statusFilter ? { status: toLedgerStatus(statusFilter) } : { all: 'true' }
      const { data } = await apiClient.get('/api/applications', { params })
      return mapApplications(data)
    },
  })
}

export function useEscalations() {
  return useQuery<SubsidyApplication[]>({
    queryKey: ['escalations'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_APPLICATIONS.filter((a) => a.status === 'ELIGIBILITY_ASSESSED')
      const { data } = await apiClient.get('/api/applications', {
        params: { status: 'ELIGIBILITY_ASSESSED' },
      })
      return mapApplications(data)
    },
  })
}

export function usePaymentOrders() {
  return useQuery<PaymentOrder[]>({
    queryKey: ['payment-orders'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_PAYMENT_ORDERS
      const { data } = await apiClient.get('/api/payment-orders')
      return mapPaymentOrders(data)
    },
  })
}

export function useEntitlementRequests() {
  return useQuery<EntitlementRequest[]>({
    queryKey: ['entitlement-requests'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_ENTITLEMENT_REQUESTS
      const { data } = await apiClient.get('/api/entitlement-requests')
      return data
    },
  })
}

export function useNationalReserve() {
  return useQuery<NationalReserveStats>({
    queryKey: ['national-reserve'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_NATIONAL_RESERVE
      const { data } = await apiClient.get('/api/national-reserve')
      return data
    },
  })
}

// ── ΚΑΠ policy (on-chain EligibilityPolicy) ───────────────────────────────────
// The active policy is a read-only ledger query; changing it (UpdatePolicy) is a
// dual-controlled write — the backend submits it with AND(OpekepeMSP, MinistryMSP).

export function useActivePolicy() {
  return useQuery<EligibilityPolicy | null>({
    queryKey: ['active-policy'],
    queryFn: async () => {
      if (MOCK_MODE) return null
      try {
        const { data } = await apiClient.get('/api/policy')
        return data && typeof data === 'object' && data.version ? (data as EligibilityPolicy) : null
      } catch {
        // 404 = no active policy yet — a valid "not seeded" state, not an error.
        return null
      }
    },
  })
}

export function useUpdatePolicy() {
  const qc = useQueryClient()
  return useMutation<void, Error, EligibilityPolicy>({
    mutationFn: async (policy) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post('/api/admin/policy/update', policy)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['active-policy'] })
      qc.invalidateQueries({ queryKey: ['admin-overview'] })
    },
  })
}

export function useApproveApplication() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    mutationFn: async (applicationId) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post(`/api/applications/${applicationId}/approve`)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['all-applications'] })
      qc.invalidateQueries({ queryKey: ['escalations'] })
      qc.invalidateQueries({ queryKey: ['admin-overview'] })
    },
  })
}

export function useRejectApplication() {
  const qc = useQueryClient()
  return useMutation<void, Error, { applicationId: string; reason: string }>({
    mutationFn: async ({ applicationId, reason }) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post(`/api/applications/${applicationId}/reject`, { reason })
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['all-applications'] })
      qc.invalidateQueries({ queryKey: ['admin-overview'] })
    },
  })
}

export function useExecutePayment() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    mutationFn: async (applicationId) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 1200))
        return
      }
      await apiClient.post(`/api/payment-orders/${applicationId}/execute`)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['payment-orders'] })
    },
  })
}

export function useRegistrationRequests(status = 'pending_review') {
  return useQuery<RegistrationRequest[]>({
    queryKey: ['registration-requests', status],
    queryFn: async () => {
      if (MOCK_MODE) return []
      const { data } = await apiClient.get('/api/admin/registration-requests', { params: { status } })
      return data
    },
    refetchInterval: 30_000,
  })
}

export function usePendingRegistrationCount() {
  const { data } = useRegistrationRequests('pending_review')
  return data?.length ?? 0
}

export function useApproveRegistration() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    mutationFn: async (id) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 600))
        return
      }
      await apiClient.post(`/api/admin/registration-requests/${id}/approve`)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['registration-requests'] })
    },
  })
}

export function useRejectRegistration() {
  const qc = useQueryClient()
  return useMutation<void, Error, { id: string; reason: string }>({
    mutationFn: async ({ id, reason }) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 600))
        return
      }
      await apiClient.post(`/api/admin/registration-requests/${id}/reject`, { reason })
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['registration-requests'] })
    },
  })
}

// ── Campaigns (submission windows) ────────────────────────────────────────────
// The ΟΠΕΚΕΠΕ operates the submission windows: opening the entitlement window (per
// ΚΑΠ, dual-control with the Ministry on-chain) and the annual ΕΑΕ window, and —
// the hybrid deadline model's manual lever — closing a window once its deadline has
// passed (the same tx the auto-close cron submits; the chaincode refuses an early close).

export const KAP_PERIOD = '2023-2027'
export const CURRENT_YEAR = new Date().getFullYear()

export interface Campaign {
  status: 'OPEN' | 'CLOSED'
  deadline: string
  kapPeriod?: string
  year?: number
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapCampaign(v: any): Campaign | null {
  if (!v || typeof v !== 'object' || !v.status) return null
  return { status: v.status, deadline: v.deadline ?? '', kapPeriod: v.kapPeriod, year: v.year }
}

export function useEntitlementCampaign() {
  return useQuery<Campaign | null>({
    queryKey: ['ent-campaign', KAP_PERIOD],
    queryFn: async () => {
      if (MOCK_MODE) return { status: 'OPEN', deadline: new Date(Date.now() + 6 * 864e5).toISOString(), kapPeriod: KAP_PERIOD }
      try {
        const { data } = await apiClient.get(`/api/farmer/entitlement-campaign?period=${encodeURIComponent(KAP_PERIOD)}`)
        return mapCampaign(data)
      } catch {
        return null
      }
    },
  })
}

export function useSubsidyCampaign(year: number = CURRENT_YEAR) {
  return useQuery<Campaign | null>({
    queryKey: ['sub-campaign', year],
    queryFn: async () => {
      if (MOCK_MODE) return { status: 'OPEN', deadline: new Date(Date.now() + 30 * 864e5).toISOString(), year }
      try {
        const { data } = await apiClient.get(`/api/farmer/subsidy-campaign?year=${year}`)
        return mapCampaign(data)
      } catch {
        return null
      }
    },
  })
}

// Deadline is sent as a day-count from now; the backend resolves it to RFC3339.
export function useOpenEntitlementCampaign() {
  const qc = useQueryClient()
  return useMutation<void, Error, { days: number }>({
    mutationFn: async ({ days }) => {
      if (MOCK_MODE) { await new Promise((r) => setTimeout(r, 500)); return }
      await apiClient.post('/api/admin/campaign/entitlement/open', { kapPeriod: KAP_PERIOD, days })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['ent-campaign', KAP_PERIOD] }),
  })
}

export function useCloseEntitlementCampaign() {
  const qc = useQueryClient()
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      if (MOCK_MODE) { await new Promise((r) => setTimeout(r, 500)); return }
      await apiClient.post('/api/admin/campaign/entitlement/close', { kapPeriod: KAP_PERIOD })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['ent-campaign', KAP_PERIOD] }),
  })
}

export function useOpenSubsidyCampaign() {
  const qc = useQueryClient()
  return useMutation<void, Error, { year: number; days: number }>({
    mutationFn: async ({ year, days }) => {
      if (MOCK_MODE) { await new Promise((r) => setTimeout(r, 500)); return }
      await apiClient.post('/api/admin/campaign/subsidy/open', { year, days })
    },
    onSuccess: (_, v) => qc.invalidateQueries({ queryKey: ['sub-campaign', v.year] }),
  })
}

export function useCloseSubsidyCampaign() {
  const qc = useQueryClient()
  return useMutation<void, Error, { year: number }>({
    mutationFn: async ({ year }) => {
      if (MOCK_MODE) { await new Promise((r) => setTimeout(r, 500)); return }
      await apiClient.post('/api/admin/campaign/subsidy/close', { year })
    },
    onSuccess: (_, v) => qc.invalidateQueries({ queryKey: ['sub-campaign', v.year] }),
  })
}

// Force-close (governance override) — closes a window regardless of its deadline.
// Handy for manual/browser testing of the deferred flow without waiting out the clock.
export function useForceCloseEntitlementCampaign() {
  const qc = useQueryClient()
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      if (MOCK_MODE) { await new Promise((r) => setTimeout(r, 500)); return }
      await apiClient.post('/api/admin/campaign/entitlement/force-close', { kapPeriod: KAP_PERIOD })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['ent-campaign', KAP_PERIOD] }),
  })
}

export function useForceCloseSubsidyCampaign() {
  const qc = useQueryClient()
  return useMutation<void, Error, { year: number }>({
    mutationFn: async ({ year }) => {
      if (MOCK_MODE) { await new Promise((r) => setTimeout(r, 500)); return }
      await apiClient.post('/api/admin/campaign/subsidy/force-close', { year })
    },
    onSuccess: (_, v) => qc.invalidateQueries({ queryKey: ['sub-campaign', v.year] }),
  })
}

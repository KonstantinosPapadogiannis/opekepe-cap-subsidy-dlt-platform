import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { apiClient, MOCK_MODE } from './client'
import type { Farmer, SubsidyApplication, PaymentOrder, EntitlementRequest, AdminOverview, NationalReserveStats } from '../types'
import {
  MOCK_FARMERS,
  MOCK_APPLICATIONS,
  MOCK_PAYMENT_ORDERS,
  MOCK_ENTITLEMENT_REQUESTS,
  MOCK_ADMIN_OVERVIEW,
  MOCK_NATIONAL_RESERVE,
} from './mockData'

// ── ledger → portal-shape adapters ────────────────────────────────────────────
// The chaincode stores its own field names/enums (submissionYear, totalDeclaredHa,
// requestedSchemes, PAYMENT_COMPLETE) and rich queries return {key,value} rows.
// These translate to the portal types with safe defaults so no component hits an
// undefined .toFixed()/.map()/.join(). Shared with farmer-portal's approach.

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
function mapFarmers(data: any): Farmer[] {
  return Array.isArray(data) ? data.map(mapFarmer) : []
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mapPaymentOrder(v: any): PaymentOrder {
  const o = v && typeof v === 'object' && 'value' in v ? v.value : v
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
function mapPaymentOrders(data: any): PaymentOrder[] {
  return Array.isArray(data) ? data.map(mapPaymentOrder) : []
}

export function useAdminOverview() {
  return useQuery<AdminOverview>({
    queryKey: ['admin-overview'],
    queryFn: async () => {
      if (MOCK_MODE) return MOCK_ADMIN_OVERVIEW
      const { data } = await apiClient.get('/api/admin/overview')
      return data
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
      const params = statusFilter ? { status: statusFilter } : { all: 'true' }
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

export function useSeedPolicy() {
  const qc = useQueryClient()
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post('/api/admin/seed/policy')
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['admin-overview'] })
    },
  })
}

export function useSeedFarmer() {
  const qc = useQueryClient()
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post('/api/admin/seed/farmer')
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['all-farmers'] })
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

// ── ΑΑΔΕ tax verification (real ledger write) ─────────────────────────────────
// The Verify/Reject buttons on the entitlement-requests screen submit
// EntitlementVerificationContract:RecordFarmerVerification on-chain (via the AADE
// backend's On* hook), the same on-chain write a submitted request auto-triggers.
// Same shape as useApproveApplication/useRejectApplication.

export function useVerifyFarmerTax() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    mutationFn: async (requestId) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post(`/api/entitlement-requests/${requestId}/tax-verification/approve`)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['entitlement-requests'] })
    },
  })
}

export function useRejectFarmerTax() {
  const qc = useQueryClient()
  return useMutation<void, Error, { requestId: string; reason: string }>({
    mutationFn: async ({ requestId, reason }) => {
      if (MOCK_MODE) {
        await new Promise((r) => setTimeout(r, 800))
        return
      }
      await apiClient.post(`/api/entitlement-requests/${requestId}/tax-verification/reject`, { reason })
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['entitlement-requests'] })
    },
  })
}

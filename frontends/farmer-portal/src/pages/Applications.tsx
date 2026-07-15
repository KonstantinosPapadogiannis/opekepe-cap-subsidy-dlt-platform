import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { PlusCircle, Filter } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Table, type Column } from '../components/ui/Table'
import { ApplicationStatusBadge } from '../components/shared/StatusBadge'
import { useAuthStore } from '../store/auth'
import { useApplications } from '../api/farmer'
import type { SubsidyApplication, ApplicationStatus } from '../types'
import { PageSpinner } from '../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: '2-digit', year: 'numeric',
  }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

const STATUS_LABELS: Record<ApplicationStatus, string> = {
  SUBMITTED: 'Υποβλήθηκε',
  UNDER_VALIDATION: 'Σε Επαλήθευση',
  ALL_VALIDATIONS_COMPLETE: 'Επαληθεύτηκε',
  ELIGIBILITY_ASSESSED: 'Αξιολογήθηκε',
  APPROVED: 'Εγκρίθηκε',
  REJECTED: 'Απορρίφθηκε',
  PAYMENT_ORDER_ISSUED: 'Εντολή Πληρωμής',
  PAYMENT_COMPLETED: 'Πληρώθηκε',
  PAYMENT_FAILED: 'Αποτ. Πληρωμής',
  CANCELLED: 'Ακυρώθηκε',
}

const STATUS_GROUPS = [
  { label: 'Όλες', value: 'ALL' },
  { label: 'Σε Εξέλιξη', value: 'PENDING' },
  { label: 'Εγκεκριμένες', value: 'APPROVED' },
  { label: 'Πληρωμένες', value: 'PAID' },
  { label: 'Απορριφθείσες', value: 'REJECTED' },
]

function filterByGroup(apps: SubsidyApplication[], group: string): SubsidyApplication[] {
  if (group === 'ALL') return apps
  if (group === 'PENDING') return apps.filter((a) =>
    ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(a.status))
  if (group === 'APPROVED') return apps.filter((a) =>
    ['APPROVED', 'PAYMENT_ORDER_ISSUED'].includes(a.status))
  if (group === 'PAID') return apps.filter((a) => a.status === 'PAYMENT_COMPLETED')
  if (group === 'REJECTED') return apps.filter((a) =>
    ['REJECTED', 'CANCELLED', 'PAYMENT_FAILED'].includes(a.status))
  return apps
}

const COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Κωδικός Αίτησης',
    render: (r) => <span className="font-mono text-xs text-gray-600">{r.applicationId}</span>,
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => <span className="font-semibold text-gray-900">{r.subsidyYear}</span>,
  },
  {
    key: 'schemes',
    header: 'Καθεστώτα',
    render: (r) => (
      <div className="flex flex-wrap gap-1">
        {r.schemes.map((s) => (
          <span key={s} className="text-xs bg-green-50 text-green-700 px-1.5 py-0.5 rounded font-medium">
            {s}
          </span>
        ))}
      </div>
    ),
  },
  {
    key: 'totalDeclaredHectares',
    header: 'Ha',
    align: 'right',
    render: (r) => <span className="tabular-nums">{r.totalDeclaredHectares.toFixed(2)}</span>,
  },
  {
    key: 'netAmount',
    header: 'Ποσό (€)',
    align: 'right',
    render: (r) =>
      r.netAmount != null ? (
        <span className="font-semibold text-green-700 tabular-nums">{formatCurrency(r.netAmount)}</span>
      ) : (
        <span className="text-gray-400">—</span>
      ),
  },
  {
    key: 'submittedAt',
    header: 'Υποβολή',
    render: (r) => <span className="text-gray-500 tabular-nums">{formatDate(r.submittedAt)}</span>,
  },
  {
    key: 'status',
    header: 'Κατάσταση',
    render: (r) => <ApplicationStatusBadge status={r.status} />,
  },
]

export default function Applications() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const { data: applications, isLoading } = useApplications(farmerId ?? 'FARMER-001')
  const [activeGroup, setActiveGroup] = useState('ALL')

  if (isLoading) return (
    <OrgLayout orgId="farmer" pageTitle="Οι Αιτήσεις μου">
      <PageSpinner />
    </OrgLayout>
  )

  const all = applications ?? []
  const filtered = filterByGroup(all, activeGroup)

  const totalPaid = all
    .filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0)

  const pendingCount = all.filter((a) =>
    ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(a.status)
  ).length

  return (
    <OrgLayout orgId="farmer" pageTitle="Οι Αιτήσεις μου">
      <div className="space-y-6 max-w-5xl mx-auto">

        {/* Summary bar */}
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          {[
            { label: 'Συνολικές Αιτήσεις', value: all.length.toString() },
            { label: 'Σε Εξέλιξη', value: pendingCount.toString() },
            { label: 'Πληρωμένες', value: all.filter((a) => a.status === 'PAYMENT_COMPLETED').length.toString() },
            { label: 'Συνολικά Πληρωθέντα', value: new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(totalPaid) },
          ].map(({ label, value }) => (
            <div key={label} className="bg-white rounded-xl border border-gray-200 shadow-sm p-4">
              <p className="text-xs text-gray-500 font-medium">{label}</p>
              <p className="text-2xl font-bold mt-1 text-gray-900">{value}</p>
            </div>
          ))}
        </div>

        {/* Table card */}
        <Card
          header={
            <CardHeader
              title="Ιστορικό Αιτήσεων ΕΑΕ"
              subtitle={`${filtered.length} από ${all.length} αιτήσεις`}
              action={
                <Button
                  onClick={() => navigate('/apply')}
                  icon={<PlusCircle size={15} />}
                  orgColor="#33691E"
                  size="sm"
                >
                  Νέα αίτηση ενιαίας ενίσχυσης
                </Button>
              }
            />
          }
          padding="none"
        >
          {/* Filter tabs */}
          <div className="px-5 pt-3 pb-0 flex items-center gap-1 border-b border-gray-100">
            <Filter size={13} className="text-gray-400 mr-1 shrink-0" />
            {STATUS_GROUPS.map((g) => (
              <button
                key={g.value}
                onClick={() => setActiveGroup(g.value)}
                className={`px-3 py-2 text-xs font-medium rounded-t-lg border-b-2 transition-colors cursor-pointer ${
                  activeGroup === g.value
                    ? 'border-green-600 text-green-700 bg-green-50'
                    : 'border-transparent text-gray-500 hover:text-gray-700 hover:bg-gray-50'
                }`}
              >
                {g.label}
                <span className={`ml-1.5 text-xs px-1.5 py-0.5 rounded-full ${
                  activeGroup === g.value ? 'bg-green-600 text-white' : 'bg-gray-100 text-gray-500'
                }`}>
                  {filterByGroup(all, g.value).length}
                </span>
              </button>
            ))}
          </div>

          <Table
            columns={COLUMNS}
            rows={filtered}
            keyExtractor={(r) => r.applicationId}
            emptyMessage={`Δεν υπάρχουν αιτήσεις στην κατηγορία "${STATUS_GROUPS.find((g) => g.value === activeGroup)?.label}"`}
            loading={isLoading}
            onRowClick={(row) => navigate(`/applications/${row.applicationId}`)}
          />
        </Card>

        {/* Legend */}
        <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4">
          <p className="text-xs font-semibold text-gray-700 mb-3">Επεξήγηση Καταστάσεων</p>
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
            {(Object.keys(STATUS_LABELS) as ApplicationStatus[]).map((status) => (
              <div key={status} className="flex items-center gap-1.5">
                <ApplicationStatusBadge status={status} dot={false} />
              </div>
            ))}
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

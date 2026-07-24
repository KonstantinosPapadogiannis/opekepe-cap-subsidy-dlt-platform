import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Users,
  FileText,
  AlertTriangle,
  Euro,
} from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Table, TableContainer, type Column } from '../../components/ui/Table'
import { Select } from '../../components/ui/Input'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { PolicyCard } from './PolicyCard'
import {
  useAdminOverview,
  useAllApplications,
  useEscalations,
  usePendingRegistrationCount,
} from '../../api/admin'
import type { SubsidyApplication, ApplicationStatus } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'Όλες οι Καταστάσεις' },
  { value: 'SUBMITTED', label: 'Υποβλήθηκε' },
  { value: 'UNDER_VALIDATION', label: 'Σε Επαλήθευση' },
  { value: 'VALIDATION_COMPLETE', label: 'Επαληθεύτηκε' },
  { value: 'ELIGIBILITY_ASSESSED', label: 'Αξιολογήθηκε' },
  { value: 'APPROVED', label: 'Εγκρίθηκε' },
  { value: 'REJECTED', label: 'Απορρίφθηκε' },
  { value: 'PAYMENT_ORDERED', label: 'Εντολή Πληρωμής' },
  { value: 'PAYMENT_COMPLETED', label: 'Πληρώθηκε' },
]

const APP_COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Κωδικός',
    render: (r) => <span className="font-mono text-xs">{r.applicationId}</span>,
  },
  {
    key: 'farmerName',
    header: 'Αγρότης',
    render: (r) => (
      <div>
        <p className="font-medium text-gray-900 text-sm">{r.farmerName}</p>
        <p className="text-xs text-gray-400 font-mono">{r.afm}</p>
      </div>
    ),
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => <span className="font-semibold">{r.subsidyYear}</span>,
  },
  {
    key: 'totalDeclaredHectares',
    header: 'Ha',
    align: 'right',
    render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha`,
  },
  {
    key: 'netAmount',
    header: 'Ποσό',
    align: 'right',
    // Amounts read as neutral ledger figures; green is reserved for money that has
    // actually moved (payment ordered / completed) so the colour carries meaning.
    render: (r) => {
      if (r.netAmount == null) return <span className="text-gray-400">—</span>
      const moved = r.status === 'PAYMENT_ORDER_ISSUED' || r.status === 'PAYMENT_COMPLETED'
      return (
        <span className={`font-semibold tabular-nums ${moved ? 'text-green-700' : 'text-gray-900'}`}>
          {formatCurrency(r.netAmount)}
        </span>
      )
    },
  },
  {
    key: 'submittedAt',
    header: 'Υποβολή',
    render: (r) => <span className="text-xs">{formatDate(r.submittedAt)}</span>,
  },
  {
    key: 'status',
    header: 'Κατάσταση',
    render: (r) => <ApplicationStatusBadge status={r.status} />,
  },
]

export default function AdminDashboard() {
  const navigate = useNavigate()
  const [statusFilter, setStatusFilter] = useState('')

  const { data: overview, isLoading: overviewLoading } = useAdminOverview()
  const { data: applications, isLoading: appsLoading } = useAllApplications(statusFilter || undefined)
  const { data: escalations } = useEscalations()
  const pendingRegistrations = usePendingRegistrationCount()

  if (overviewLoading) return (
    <OrgLayout orgId="opekepe" pageTitle="Πίνακας Ελέγχου ΟΠΕΚΕΠΕ">
      <PageSpinner />
    </OrgLayout>
  )

  return (
    <OrgLayout orgId="opekepe" pageTitle="Πίνακας Ελέγχου ΟΠΕΚΕΠΕ">
      <div className="space-y-6 max-w-7xl mx-auto">
        {(escalations?.length ?? 0) > 0 && (
          <Alert variant="warning" title={`${escalations?.length} Εκκρεμείς Αποφάσεις Υπουργείου`}>
            Υπάρχουν αιτήσεις που αναμένουν έγκριση από το Υπουργείο Αγροτικής Ανάπτυξης.{' '}
            <button
              onClick={() => navigate('/admin/escalations')}
              className="font-semibold underline cursor-pointer"
            >
              Προβολή εκκρεμοτήτων
            </button>
          </Alert>
        )}

        {pendingRegistrations > 0 && (
          <Alert variant="warning" title={`${pendingRegistrations} Αιτήσεις Εγγραφής Αγροτών`}>
            Υπάρχουν αιτήσεις εγγραφής που αναμένουν έγκριση υπαλλήλου.{' '}
            <button
              onClick={() => navigate('/admin/registration-requests')}
              className="font-semibold underline cursor-pointer"
            >
              Προβολή αιτήσεων
            </button>
          </Alert>
        )}

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Συνολικοί Αγρότες"
            value={overview?.totalFarmers ?? 0}
            icon={<Users size={18} />}
            color="#2E7D32"
          />
          <Stat
            label="Συνολικές Αιτήσεις"
            value={overview?.totalApplications ?? 0}
            icon={<FileText size={18} />}
            color="#1565C0"
          />
          <Stat
            label="Εκκρεμείς Αποφάσεις"
            value={overview?.pendingEscalations ?? 0}
            icon={<AlertTriangle size={18} />}
            color="#E65100"
          />
          <Stat
            label="Συνολικές Πληρωμές"
            value={formatCurrency(overview?.totalPaidAmount ?? 0)}
            icon={<Euro size={18} />}
            color="#00695C"
          />
        </div>

        {/* Status overview */}
        <Card header={<CardHeader title="Κατανομή Αιτήσεων ανά Κατάσταση" />}>
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
            {overview && Object.entries(overview.applicationsByStatus)
              .filter(([, count]) => count > 0)
              .map(([status, count]) => (
                <button
                  key={status}
                  onClick={() => setStatusFilter(statusFilter === status ? '' : status)}
                  className={`text-center p-3 rounded-xl border-2 cursor-pointer transition-all ${
                    statusFilter === status
                      ? 'border-green-500 bg-green-50'
                      : 'border-gray-200 hover:border-gray-300 bg-white'
                  }`}
                >
                  <p className="text-2xl font-bold text-gray-900">{count}</p>
                  <div className="mt-1">
                    <ApplicationStatusBadge status={status as ApplicationStatus} dot={false} />
                  </div>
                </button>
              ))}
          </div>
        </Card>

        {/* ΚΑΠ policy — current active policy + change (UpdatePolicy) */}
        <PolicyCard />

        {/* Applications table */}
        <Card
          header={
            <CardHeader
              title="Αιτήσεις ΕΑΕ"
              subtitle={`${applications?.length ?? 0} αποτελέσματα`}
              action={
                <Select
                  value={statusFilter}
                  onChange={(e) => setStatusFilter(e.target.value)}
                  fullWidth={false}
                  className="w-48 text-xs"
                >
                  {STATUS_OPTIONS.map((o) => (
                    <option key={o.value} value={o.value}>{o.label}</option>
                  ))}
                </Select>
              }
            />
          }
          padding="none"
        >
          <TableContainer total={applications?.length} showing={applications?.length}>
            <Table
              columns={APP_COLUMNS}
              rows={applications ?? []}
              keyExtractor={(r) => r.applicationId}
              emptyMessage="Δεν βρέθηκαν αιτήσεις"
              loading={appsLoading}
              onRowClick={(row) => navigate(`/admin/farmers/${row.farmerId}`)}
            />
          </TableContainer>
        </Card>
      </div>
    </OrgLayout>
  )
}

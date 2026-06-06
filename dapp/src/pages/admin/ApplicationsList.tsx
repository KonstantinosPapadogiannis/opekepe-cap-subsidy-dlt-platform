import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { FileText, Euro, CheckCircle2, Clock } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Select } from '../../components/ui/Input'
import { Table, type Column } from '../../components/ui/Table'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useAllApplications } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}
function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

const STATUS_OPTIONS = [
  { value: '', label: 'Όλες οι Καταστάσεις' },
  { value: 'SUBMITTED', label: 'Υποβλήθηκε' },
  { value: 'UNDER_VALIDATION', label: 'Σε Επαλήθευση' },
  { value: 'ALL_VALIDATIONS_COMPLETE', label: 'Επαληθεύτηκε' },
  { value: 'ELIGIBILITY_ASSESSED', label: 'Αξιολογήθηκε' },
  { value: 'APPROVED', label: 'Εγκρίθηκε' },
  { value: 'REJECTED', label: 'Απορρίφθηκε' },
  { value: 'PAYMENT_ORDER_ISSUED', label: 'Εντολή Πληρωμής' },
  { value: 'PAYMENT_COMPLETED', label: 'Πληρώθηκε' },
]

const COLUMNS: Column<SubsidyApplication>[] = [
  { key: 'applicationId', header: 'Κωδικός', render: (r) => <span className="font-mono text-xs">{r.applicationId}</span> },
  {
    key: 'farmerName', header: 'Αγρότης',
    render: (r) => <div><p className="font-medium text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">{r.afm}</p></div>,
  },
  { key: 'subsidyYear', header: 'Έτος', render: (r) => <span className="font-semibold">{r.subsidyYear}</span> },
  {
    key: 'schemes', header: 'Καθεστώτα',
    render: (r) => <span className="text-xs text-gray-600">{r.schemes.join(', ')}</span>,
  },
  { key: 'totalDeclaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha` },
  {
    key: 'netAmount', header: 'Ποσό', align: 'right',
    render: (r) => r.netAmount != null
      ? <span className="font-semibold text-green-700">{formatCurrency(r.netAmount)}</span>
      : <span className="text-gray-400">—</span>,
  },
  { key: 'submittedAt', header: 'Υποβολή', render: (r) => <span className="text-xs">{formatDate(r.submittedAt)}</span> },
  { key: 'status', header: 'Κατάσταση', render: (r) => <ApplicationStatusBadge status={r.status} /> },
]

export default function ApplicationsList() {
  const navigate = useNavigate()
  const [statusFilter, setStatusFilter] = useState('')
  const { data: applications, isLoading } = useAllApplications(statusFilter || undefined)

  if (isLoading) return <OrgLayout orgId="opekepe" pageTitle="Αιτήσεις ΕΑΕ"><PageSpinner /></OrgLayout>

  const all = applications ?? []
  const paid = all.filter((a) => a.status === 'PAYMENT_COMPLETED')
  const totalPaid = paid.reduce((s, a) => s + (a.netAmount ?? 0), 0)
  const pending = all.filter((a) => ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(a.status))

  return (
    <OrgLayout orgId="opekepe" pageTitle="Αιτήσεις ΕΑΕ" breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/admin' }, { label: 'Αιτήσεις' }]}>
      <div className="space-y-6 max-w-7xl mx-auto">
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Συνολικές Αιτήσεις" value={all.length} icon={<FileText size={18} />} color="#1565C0" />
          <Stat label="Σε Εξέλιξη" value={pending.length} icon={<Clock size={18} />} color="#E65100" />
          <Stat label="Πληρωμένες" value={paid.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Συνολικά Εκταμιευθέντα" value={formatCurrency(totalPaid)} icon={<Euro size={18} />} color="#2E7D32" />
        </div>

        <Card
          header={
            <CardHeader
              title="Αιτήσεις Ενιαίας Ενίσχυσης (ΕΑΕ)"
              subtitle={`${all.length} αιτήσεις · Επιδοτικό έτος 2025`}
              action={
                <Select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} fullWidth={false} className="w-52 text-xs">
                  {STATUS_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                </Select>
              }
            />
          }
          padding="none"
        >
          <Table
            columns={COLUMNS}
            rows={all}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν βρέθηκαν αιτήσεις"
            loading={isLoading}
            onRowClick={(r) => navigate(`/admin/farmers/${r.farmerId}`)}
          />
        </Card>
      </div>
    </OrgLayout>
  )
}

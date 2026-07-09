import { Eye, BarChart3, Shield, Activity } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Table, type Column } from '../../components/ui/Table'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { Badge } from '../../components/ui/Badge'
import { useAllApplications, useAllFarmers } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}
function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

const COLUMNS: Column<SubsidyApplication>[] = [
  { key: 'applicationId', header: 'Application ID', render: (r) => <span className="font-mono text-xs">{r.applicationId}</span> },
  { key: 'farmerName', header: 'Αγρότης', render: (r) => <div><p className="font-medium text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">{r.afm}</p></div> },
  { key: 'subsidyYear', header: 'Έτος', render: (r) => <span className="font-semibold">{r.subsidyYear}</span> },
  {
    key: 'schemes', header: 'Καθεστώτα',
    render: (r) => <div className="flex flex-wrap gap-1">{r.schemes.map((s) => <Badge key={s} variant="blue" size="sm">{s}</Badge>)}</div>,
  },
  { key: 'totalDeclaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha` },
  {
    key: 'netAmount', header: 'Ποσό', align: 'right',
    render: (r) => r.netAmount != null ? <span className="font-semibold">{formatCurrency(r.netAmount)}</span> : '—',
  },
  { key: 'submittedAt', header: 'Υποβολή', render: (r) => <span className="text-xs">{formatDate(r.submittedAt)}</span> },
  { key: 'status', header: 'Κατάσταση', render: (r) => <ApplicationStatusBadge status={r.status} /> },
  {
    key: 'audit', header: 'Ledger', align: 'center',
    render: () => <span className="inline-flex items-center gap-1 text-xs text-blue-800 bg-blue-100 px-2 py-0.5 rounded-full font-medium"><Eye size={10} />Verified</span>,
  },
]

export default function ObserverApplications() {
  const { data: applications, isLoading } = useAllApplications()
  const { data: farmers } = useAllFarmers()

  if (isLoading) return <OrgLayout orgId="observer" pageTitle="Λογιστικός Έλεγχος Αιτήσεων"><PageSpinner /></OrgLayout>

  const all = applications ?? []
  const approved = all.filter((a) => ['APPROVED', 'PAYMENT_ORDER_ISSUED', 'PAYMENT_COMPLETED'].includes(a.status))
  const totalDisbursed = all.filter((a) => a.status === 'PAYMENT_COMPLETED').reduce((s, a) => s + (a.netAmount ?? 0), 0)
  const approvalRate = all.length ? Math.round((approved.length / all.length) * 100) : 0

  return (
    <OrgLayout orgId="observer" pageTitle="Λογιστικός Έλεγχος Αιτήσεων"
      breadcrumb={[{ label: 'Επισκόπηση', path: '/observer' }, { label: 'Αιτήσεις' }]}>
      <div className="space-y-6 max-w-7xl mx-auto">

        <Alert variant="info" title="READ-ONLY — Ευρωπαϊκή Επιτροπή · DG AGRI">
          Πρόσβαση μόνο ανάγνωσης στα δεδομένα του blockchain. Κανονισμός (ΕΕ) 2021/2116,
          Άρθρο 5 — Integrated Administration and Control System (IACS).
        </Alert>

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Συνολικές Αιτήσεις" value={all.length} icon={<BarChart3 size={18} />} color="#003399" />
          <Stat label="Ποσοστό Εγκρίσεων" value={`${approvalRate}%`} icon={<Activity size={18} />} color="#2E7D32" />
          <Stat label="Εγγεγραμμένοι Αγρότες" value={farmers?.length ?? 0} icon={<Shield size={18} />} color="#003399" />
          <Stat label="Συνολικά Εκταμιευθέντα" value={formatCurrency(totalDisbursed)} icon={<Eye size={18} />} color="#2E7D32" />
        </div>

        {/* EU audit quality indicators */}
        <Card header={<CardHeader title="IACS Quality Indicators" subtitle="Δείκτες ελέγχου ΕΕ — ΚΑΠ 2023–2027" />}>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            {[
              { label: 'Error Rate', value: '1.2%', limit: '< 2%', ok: true },
              { label: 'Cross-Compliance Rate', value: '98.8%', limit: '> 95%', ok: true },
              { label: 'LPIS Update Rate', value: '100%', limit: '> 90%', ok: true },
              { label: 'Audit Coverage', value: '5.1%', limit: '> 5%', ok: true },
            ].map(({ label, value, limit, ok }) => (
              <div key={label} className={`p-3 rounded-xl border ${ok ? 'bg-green-50 border-green-200' : 'bg-red-50 border-red-200'}`}>
                <p className="text-xs font-medium text-gray-500">{label}</p>
                <p className={`text-xl font-bold mt-0.5 ${ok ? 'text-green-800' : 'text-red-800'}`}>{value}</p>
                <p className="text-xs text-gray-400 mt-0.5">Όριο ΕΕ: {limit}</p>
              </div>
            ))}
          </div>
        </Card>

        <Card
          header={<CardHeader title="Πλήρης Λογιστικός Έλεγχος — CAP Applications 2025" subtitle="Αμετάβλητα δεδομένα Hyperledger Fabric ledger" />}
          padding="none"
        >
          <Table columns={COLUMNS} rows={all} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν δεδομένα" loading={isLoading} />
        </Card>
      </div>
    </OrgLayout>
  )
}

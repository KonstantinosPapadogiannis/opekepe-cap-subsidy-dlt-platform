import { Eye, BarChart3, Download, Activity, Shield, AlertTriangle } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { Badge } from '../../components/ui/Badge'
import { useAllApplications, useAllFarmers, useTransactions } from '../../api/admin'
import type { SubsidyApplication } from '../../types'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: '2-digit', year: 'numeric',
    hour: '2-digit', minute: '2-digit',
  }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

function truncateTx(txId: string) {
  return `${txId.slice(0, 10)}...${txId.slice(-6)}`
}

const APP_COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Application ID',
    render: (r) => <span className="font-mono text-xs">{r.applicationId}</span>,
  },
  {
    key: 'farmerName',
    header: 'Αγρότης',
    render: (r) => (
      <div>
        <p className="font-medium text-sm">{r.farmerName}</p>
        <p className="text-xs text-gray-400">{r.afm}</p>
      </div>
    ),
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => r.subsidyYear.toString(),
  },
  {
    key: 'schemes',
    header: 'Καθεστώτα',
    render: (r) => (
      <div className="flex flex-wrap gap-1">
        {r.schemes.map((s) => (
          <Badge key={s} variant="blue" size="sm">{s}</Badge>
        ))}
      </div>
    ),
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
    render: (r) => r.netAmount != null
      ? <span className="font-semibold">{formatCurrency(r.netAmount)}</span>
      : '—',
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
  {
    key: 'audit',
    header: 'Audit',
    align: 'center',
    render: () => (
      <span className="inline-flex items-center gap-1 text-xs text-blue-800 bg-blue-100 px-2 py-0.5 rounded-full">
        <Eye size={10} />
        Ledger
      </span>
    ),
  },
]

const ORG_LABEL: Record<string, string> = {
  opekepe: 'ΟΠΕΚΕΠΕ',
  aade: 'ΑΑΔΕ',
  regional: 'Περιφέρεια',
  ministry: 'ΥΠ.Α.Α.Τ.',
  bank: 'ΕΤΕ',
}

export default function ObserverPortal() {
  const { data: applications, isLoading: appsLoading } = useAllApplications()
  const { data: farmers } = useAllFarmers()
  const { data: transactions = [] } = useTransactions()

  const totalApps = applications?.length ?? 0
  const approvedApps = applications?.filter(a =>
    ['APPROVED', 'PAYMENT_ORDER_ISSUED', 'PAYMENT_COMPLETED'].includes(a.status)
  ).length ?? 0
  const approvalRate = totalApps > 0 ? Math.round((approvedApps / totalApps) * 100) : 0

  const totalDisbursed = applications
    ?.filter(a => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0) ?? 0

  return (
    <OrgLayout orgId="observer" pageTitle="Εποπτεία ΚΑΠ — Ε.Ε. Παρατηρητής">
      <div className="space-y-6 max-w-7xl mx-auto">
        {/* Read-only warning */}
        <Alert variant="info" title="Πύλη Μόνο Ανάγνωσης — Ευρωπαϊκή Επιτροπή">
          <p>
            Αυτή η πύλη παρέχει πρόσβαση <strong>μόνο ανάγνωσης</strong> στο blockchain ledger.
            Δεν είναι δυνατή οποιαδήποτε τροποποίηση δεδομένων. Όλες οι εγγραφές είναι
            αμετάβλητες και κρυπτογραφικά υπογεγραμμένες. Κανονισμός (ΕΕ) 2021/2116.
          </p>
        </Alert>

        {/* EU header strip */}
        <div
          className="rounded-xl p-4 flex items-center gap-4"
          style={{ background: 'linear-gradient(135deg, #003399, #1A237E)' }}
        >
          <div className="text-4xl select-none" aria-hidden="true">🇪🇺</div>
          <div className="text-white">
            <p className="font-bold text-lg">European Commission — CAP Audit Interface</p>
            <p className="text-white/70 text-sm">
              Integrated Administration and Control System (IACS) · Fund: EAGF/EAFRD
            </p>
          </div>
          <div className="ml-auto">
            <span
              className="text-xs font-bold px-3 py-1.5 rounded-full"
              style={{ backgroundColor: '#FFCC00', color: '#003399' }}
            >
              READ-ONLY
            </span>
          </div>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Συνολικές Αιτήσεις 2025"
            value={totalApps}
            icon={<BarChart3 size={18} />}
            color="#003399"
          />
          <Stat
            label="Ποσοστό Εγκρίσεων"
            value={`${approvalRate}%`}
            icon={<Activity size={18} />}
            color="#2E7D32"
          />
          <Stat
            label="Εγγεγραμμένοι Αγρότες"
            value={farmers?.length ?? 0}
            icon={<Eye size={18} />}
            color="#003399"
          />
          <Stat
            label="Συνολικά Εκταμιευθέντα"
            value={formatCurrency(totalDisbursed)}
            icon={<Shield size={18} />}
            color="#2E7D32"
          />
        </div>

        {/* Risk indicator */}
        <Card header={<CardHeader title="Δείκτες Ελέγχου ΕΕ" />}>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            {[
              {
                label: 'Ποσοστό Σφαλμάτων (Error Rate)',
                value: '1.2%',
                threshold: '2%',
                status: 'ok',
              },
              {
                label: 'Αιτήσεις σε Διαφωνία',
                value: '0',
                threshold: '—',
                status: 'ok',
              },
              {
                label: 'Εκκρεμείς Εκκαθαρίσεις',
                value: '1',
                threshold: '—',
                status: 'warn',
              },
            ].map(({ label, value, threshold, status }) => (
              <div
                key={label}
                className={`p-4 rounded-xl border ${
                  status === 'ok' ? 'bg-green-50 border-green-200' : 'bg-yellow-50 border-yellow-200'
                }`}
              >
                <div className="flex items-center justify-between mb-1">
                  <p className="text-xs font-medium text-gray-600">{label}</p>
                  {status === 'warn' && <AlertTriangle size={14} className="text-yellow-600" />}
                </div>
                <p className={`text-2xl font-bold ${status === 'ok' ? 'text-green-800' : 'text-yellow-800'}`}>
                  {value}
                </p>
                {threshold !== '—' && (
                  <p className="text-xs text-gray-400 mt-0.5">Όριο ΕΕ: {threshold}</p>
                )}
              </div>
            ))}
          </div>
        </Card>

        {/* All applications audit table */}
        <Card
          header={
            <CardHeader
              title="Πλήρης Λογιστικός Έλεγχος Αιτήσεων"
              subtitle="Πρόσβαση μόνο ανάγνωσης στο blockchain ledger"
              action={
                <Button
                  variant="secondary"
                  size="sm"
                  icon={<Download size={14} />}
                  onClick={() => alert('Εξαγωγή δεδομένων (Demo Mode)')}
                >
                  Εξαγωγή CSV
                </Button>
              }
            />
          }
          padding="none"
        >
          <Table
            columns={APP_COLUMNS}
            rows={applications ?? []}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν δεδομένα"
            loading={appsLoading}
          />
        </Card>

        {/* Blockchain transactions log */}
        <Card
          header={
            <CardHeader
              title="Blockchain Transaction Log"
              subtitle="Τελευταίες εγγραφές στο Hyperledger Fabric ledger"
            />
          }
        >
          <div className="overflow-x-auto">
            <table className="min-w-full text-xs">
              <thead>
                <tr className="border-b border-gray-200">
                  {['Block', 'Tx Hash', 'Γεγονός', 'Org', 'Timestamp'].map((h) => (
                    <th key={h} className="text-left px-3 py-2 font-semibold text-gray-500">{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {transactions.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-3 py-6 text-center text-gray-400">Καμία συναλλαγή στο ledger ακόμη.</td>
                  </tr>
                ) : [...transactions]
                  .sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime())
                  .slice(0, 8)
                  .map((event, i) => (
                  <tr key={event.txId + i} className="hover:bg-gray-50">
                    <td className="px-3 py-2 font-mono text-gray-500">{transactions.length - i}</td>
                    <td className="px-3 py-2 font-mono text-blue-700">
                      {truncateTx(event.txId)}
                    </td>
                    <td className="px-3 py-2 text-gray-700">{event.event}</td>
                    <td className="px-3 py-2">
                      <Badge variant="blue" size="sm">{ORG_LABEL[event.org] ?? event.org}</Badge>
                    </td>
                    <td className="px-3 py-2 text-gray-500">{formatDate(event.timestamp)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>

        {/* Export section */}
        <Card header={<CardHeader title="Εξαγωγή Δεδομένων ΕΕ" />}>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            {[
              { label: 'Αίτήσεις ΚΑΠ 2025 (CSV)', format: 'CSV', desc: 'Πλήρη στοιχεία αιτήσεων' },
              { label: 'Blockchain Audit Trail (JSON)', format: 'JSON', desc: 'Tx hashes & events' },
              { label: 'IACS Report (XML)', format: 'XML', desc: 'Μορφή IACS-EU για ΕΕ' },
            ].map(({ label, format, desc }) => (
              <div key={label} className="p-4 border border-gray-200 rounded-xl">
                <p className="font-semibold text-gray-800 text-sm">{label}</p>
                <p className="text-xs text-gray-500 mt-0.5 mb-3">{desc}</p>
                <Button
                  variant="secondary"
                  size="sm"
                  icon={<Download size={13} />}
                  onClick={() => alert(`Demo: Εξαγωγή ${format}`)}
                >
                  Λήψη {format}
                </Button>
              </div>
            ))}
          </div>
          <Alert variant="warning" className="mt-4">
            Τα δεδομένα αυτά αφορούν <strong>ακαδημαϊκό demo σύστημα</strong>.
            Δεν περιέχουν πραγματικά ευαίσθητα δεδομένα αγροτών.
          </Alert>
        </Card>
      </div>
    </OrgLayout>
  )
}

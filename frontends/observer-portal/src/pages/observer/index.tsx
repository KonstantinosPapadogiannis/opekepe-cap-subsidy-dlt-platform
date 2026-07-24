import { Eye, BarChart3, Download, Activity, Shield } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { Badge } from '../../components/ui/Badge'
import { EUFlag } from '../../components/shared/EUFlag'
import { useAllApplications, useAllFarmers, useTransactions } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { exportApplicationsCSV } from '../../lib/exporters'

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
    header: 'Δικαιούχος',
    render: (r) => (
      <div>
        <p className="font-medium text-sm">{r.farmerName}</p>
        <p className="text-xs text-gray-400 font-mono">{r.afm}</p>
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
      ? <span className="font-semibold tabular-nums">{formatCurrency(r.netAmount)}</span>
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
    header: 'Μητρώο',
    align: 'center',
    render: () => (
      <span className="inline-flex items-center gap-1 text-xs text-gray-600 bg-gray-100 px-2 py-0.5 rounded-full">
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

  const apps = applications ?? []
  const totalApps = apps.length
  const approvedApps = apps.filter((a) =>
    ['APPROVED', 'PAYMENT_ORDER_ISSUED', 'PAYMENT_COMPLETED'].includes(a.status),
  ).length
  const approvalRate = totalApps > 0 ? Math.round((approvedApps / totalApps) * 100) : 0

  const totalDisbursed = apps
    .filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0)

  // Real audit indicators derived from the live ledger (no hardcoded figures).
  const rejected = apps.filter((a) => a.status === 'REJECTED').length
  const errorRate = totalApps > 0 ? (rejected / totalApps) * 100 : 0
  const pendingClearances = apps.filter((a) => a.status === 'PAYMENT_ORDER_ISSUED').length

  const indicators = [
    { label: 'Ποσοστό Σφαλμάτων', value: `${errorRate.toFixed(1)}%`, sub: 'Όριο ΕΕ: 2,0%', ok: errorRate < 2 },
    { label: 'Αιτήσεις σε Διαφωνία', value: rejected.toString(), sub: 'Απορρίψεις υπό ένσταση', ok: rejected === 0 },
    { label: 'Εκκρεμείς Εκκαθαρίσεις', value: pendingClearances.toString(), sub: 'Εντολές προς εκτέλεση', ok: true },
  ]

  return (
    <OrgLayout orgId="observer" pageTitle="Εποπτεία ΚΑΠ — Ε.Ε. Παρατηρητής">
      <div className="space-y-6 max-w-7xl mx-auto">
        {/* EU institutional identification card */}
        <div className="rounded-xl border border-gray-200 bg-white p-4 flex items-center gap-4">
          <EUFlag className="w-12 h-8 rounded-[2px] shrink-0 shadow-sm ring-1 ring-black/5" />
          <div className="flex-1 min-w-0">
            <p className="font-semibold text-gray-900 text-[15px]">Ευρωπαϊκή Επιτροπή — Διεπαφή Ελέγχου ΚΑΠ</p>
            <p className="text-gray-500 text-xs mt-0.5">
              Ολοκληρωμένο Σύστημα Διαχείρισης &amp; Ελέγχου (IACS) · Ταμεία: ΕΓΤΕ/ΕΓΤΑΑ · Καν. (ΕΕ) 2021/2116
            </p>
          </div>
          <span
            className="text-[11px] font-bold px-3 py-1.5 rounded-full border whitespace-nowrap shrink-0"
            style={{ borderColor: '#003399', color: '#003399' }}
          >
            ΜΟΝΟ ΑΝΑΓΝΩΣΗ
          </span>
        </div>

        {/* Read-only notice */}
        <Alert variant="info" title="Πύλη Μόνο Ανάγνωσης — Ευρωπαϊκή Επιτροπή">
          <p>
            Αυτή η πύλη παρέχει πρόσβαση <strong>μόνο ανάγνωσης</strong> στο κατανεμημένο μητρώο
            (Hyperledger Fabric). Δεν είναι δυνατή οποιαδήποτε τροποποίηση δεδομένων· κάθε εγγραφή
            είναι αμετάβλητη και κρυπτογραφικά υπογεγραμμένη. Η πρόσβαση καταγράφεται.
          </p>
        </Alert>

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Συνολικές Αιτήσεις"
            value={totalApps}
            icon={<BarChart3 size={18} />}
            color="#003399"
          />
          <Stat
            label="Ποσοστό Εγκρίσεων"
            value={`${approvalRate}%`}
            icon={<Activity size={18} />}
            color="#003399"
          />
          <Stat
            label="Εγγεγραμμένοι Δικαιούχοι"
            value={farmers?.length ?? 0}
            icon={<Eye size={18} />}
            color="#003399"
          />
          <Stat
            label="Συνολικά Εκταμιευθέντα"
            value={formatCurrency(totalDisbursed)}
            icon={<Shield size={18} />}
            color="#003399"
          />
        </div>

        {/* Audit indicators — derived from live ledger data */}
        <Card header={<CardHeader title="Δείκτες Ελέγχου Ε.Ε." subtitle="Υπολογισμένοι από το ζωντανό μητρώο" />}>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            {indicators.map(({ label, value, sub, ok }) => (
              <div key={label} className="rounded-xl border border-gray-200 bg-white p-4">
                <div className="flex items-center justify-between">
                  <p className="text-xs font-medium text-gray-500">{label}</p>
                  <span
                    className="w-2 h-2 rounded-full shrink-0"
                    style={{ backgroundColor: ok ? '#15803D' : '#B45309' }}
                    aria-hidden="true"
                  />
                </div>
                <p className="text-2xl font-bold text-gray-900 mt-1 tabular-nums">{value}</p>
                <p className="text-xs text-gray-400 mt-0.5">{sub}</p>
              </div>
            ))}
          </div>
        </Card>

        {/* Full audit table */}
        <Card
          header={
            <CardHeader
              title="Πλήρης Λογιστικός Έλεγχος Αιτήσεων"
              subtitle="Πρόσβαση μόνο ανάγνωσης στο κατανεμημένο μητρώο"
              action={
                <Button
                  variant="secondary"
                  size="sm"
                  icon={<Download size={14} />}
                  disabled={totalApps === 0}
                  onClick={() => exportApplicationsCSV(apps)}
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
            rows={apps}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν δεδομένα"
            loading={appsLoading}
          />
        </Card>

        {/* Blockchain transaction log */}
        <Card
          header={
            <CardHeader
              title="Καταγραφή Συναλλαγών Μητρώου"
              subtitle="Τελευταίες εγγραφές στο Hyperledger Fabric (subsidychannel)"
            />
          }
        >
          <div className="overflow-x-auto">
            <table className="min-w-full text-xs">
              <thead>
                <tr className="border-b border-gray-200">
                  {['Block', 'Tx Hash', 'Γεγονός', 'Οργανισμός', 'Χρονοσήμανση'].map((h) => (
                    <th key={h} className="text-left px-3 py-2 font-semibold text-gray-500">{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {transactions.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-3 py-6 text-center text-gray-400">Καμία συναλλαγή στο μητρώο ακόμη.</td>
                  </tr>
                ) : [...transactions]
                  .sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime())
                  .slice(0, 8)
                  .map((event, i) => (
                  <tr key={event.txId + i} className="hover:bg-gray-50">
                    <td className="px-3 py-2 font-mono text-gray-500">{transactions.length - i}</td>
                    <td className="px-3 py-2 font-mono text-blue-800">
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
      </div>
    </OrgLayout>
  )
}

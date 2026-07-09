import { CheckCircle2, XCircle, TrendingUp, Euro } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Table, type Column } from '../../components/ui/Table'
import { PaymentStatusBadge } from '../../components/shared/StatusBadge'
import { Badge } from '../../components/ui/Badge'
import { usePaymentOrders } from '../../api/admin'
import type { PaymentOrder } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}
function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(iso))
}
function maskIBAN(iban: string) {
  return iban.length < 8 ? iban : `${iban.slice(0, 6)}${'*'.repeat(iban.length - 10)}${iban.slice(-4)}`
}

const EXTRA_HISTORY: PaymentOrder[] = [
  { applicationId: 'APP-2024-098', farmerId: 'FARMER-EXT-1', farmerName: 'Γεώργιος Παναγιωτόπουλος', iban: 'GR4601101250000000099800695', amount: 42800, currency: 'EUR', issuedAt: '2025-01-10T09:00:00Z', paymentStatus: 'COMPLETED', executedAt: '2025-01-11T10:15:00Z', bankReference: 'NBG-2025-PAY-00003' },
  { applicationId: 'APP-2024-085', farmerId: 'FARMER-EXT-2', farmerName: 'Κωνσταντίνος Βασιλάκης', iban: 'GR4601101250000000088500695', amount: 31200, currency: 'EUR', issuedAt: '2025-01-08T14:00:00Z', paymentStatus: 'COMPLETED', executedAt: '2025-01-09T11:00:00Z', bankReference: 'NBG-2025-PAY-00004' },
  { applicationId: 'APP-2024-072', farmerId: 'FARMER-EXT-3', farmerName: 'Σπύρος Καραγιάννης', iban: 'GR4601101250000000072200695', amount: 8900, currency: 'EUR', issuedAt: '2025-01-05T10:00:00Z', paymentStatus: 'FAILED', executedAt: undefined, bankReference: undefined },
]

const COLUMNS: Column<PaymentOrder>[] = [
  { key: 'bankReference', header: 'Αρ. Αναφοράς', render: (r) => r.bankReference ? <span className="font-mono text-xs text-blue-700">{r.bankReference}</span> : <span className="text-gray-400 text-xs">—</span> },
  { key: 'applicationId', header: 'ΕΑΕ', render: (r) => <span className="font-mono text-xs text-gray-500">{r.applicationId}</span> },
  { key: 'farmerName', header: 'Δικαιούχος', render: (r) => <div><p className="font-medium text-sm">{r.farmerName}</p><p className="font-mono text-xs text-gray-400">{maskIBAN(r.iban)}</p></div> },
  { key: 'amount', header: 'Ποσό', align: 'right', render: (r) => <span className="font-bold text-gray-900">{formatCurrency(r.amount)}</span> },
  { key: 'issuedAt', header: 'Εντολή', render: (r) => <span className="text-xs">{formatDate(r.issuedAt)}</span> },
  { key: 'executedAt', header: 'Εκτέλεση', render: (r) => r.executedAt ? <span className="text-xs text-green-700">{formatDate(r.executedAt)}</span> : <span className="text-gray-400 text-xs">—</span> },
  { key: 'paymentStatus', header: 'Αποτέλεσμα', render: (r) => <PaymentStatusBadge status={r.paymentStatus} /> },
  {
    key: 'method', header: 'Μέθοδος', align: 'center',
    render: () => <Badge variant="blue" size="sm">SEPA CT</Badge>,
  },
]

export default function BankHistory() {
  const { data: orders, isLoading } = usePaymentOrders()

  if (isLoading) return <OrgLayout orgId="bank" pageTitle="Ιστορικό Πληρωμών"><PageSpinner /></OrgLayout>

  const allHistory = [...(orders ?? []), ...EXTRA_HISTORY]
  const completed = allHistory.filter((o) => o.paymentStatus === 'COMPLETED')
  const failed = allHistory.filter((o) => o.paymentStatus === 'FAILED')
  const totalCompleted = completed.reduce((s, o) => s + o.amount, 0)

  return (
    <OrgLayout orgId="bank" pageTitle="Ιστορικό Πληρωμών ΚΑΠ"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/bank' }, { label: 'Ιστορικό' }]}>
      <div className="space-y-6 max-w-7xl mx-auto">

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Ολοκληρωμένες" value={completed.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Συνολικό Εκταμιευθέν" value={formatCurrency(totalCompleted)} icon={<Euro size={18} />} color="#2E7D32" />
          <Stat label="Αποτυχημένες" value={failed.length} icon={<XCircle size={18} />} color="#C62828" />
          <Stat label="Μέση Πληρωμή" value={completed.length ? formatCurrency(totalCompleted / completed.length) : '—'} icon={<TrendingUp size={18} />} color="#0D47A1" />
        </div>

        <Alert variant="info" title="Ιστορικό Εκτέλεσης Πληρωμών — Εθνική Τράπεζα">
          Κάθε εκτελεσμένη πληρωμή αποστέλλεται μέσω SEPA Credit Transfer και η επιβεβαίωση
          καταχωρείται από το BankMSP στο Hyperledger Fabric blockchain (RecordPaymentExecution).
        </Alert>

        <Card header={<CardHeader title="Αρχείο Πληρωμών ΚΑΠ" subtitle={`${allHistory.length} συναλλαγές · ${formatCurrency(totalCompleted)} εκταμιεύτηκαν`} />} padding="none">
          <Table columns={COLUMNS} rows={allHistory} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχει ιστορικό πληρωμών" loading={isLoading} />
        </Card>

        <Card header={<CardHeader title="Σύνοψη Εκκαθάρισης" />}>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-sm">
            {[
              { label: 'TARGET2 Συμμόρφωση', value: 'Ναι', color: 'text-green-700' },
              { label: 'Πιστοποίηση PCI DSS', value: 'Level 1', color: 'text-green-700' },
              { label: 'Τελευταία Εκκαθάριση', value: '15/04/2025 14:30', color: 'text-gray-700' },
            ].map(({ label, value, color }) => (
              <div key={label} className="p-3 bg-blue-50 rounded-xl border border-blue-100">
                <p className="text-xs text-blue-400 uppercase tracking-wide font-medium">{label}</p>
                <p className={`font-bold mt-1 ${color}`}>{value}</p>
              </div>
            ))}
          </div>
        </Card>
      </div>
    </OrgLayout>
  )
}

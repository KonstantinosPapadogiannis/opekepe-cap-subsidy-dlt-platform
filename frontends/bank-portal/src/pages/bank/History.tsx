import { CheckCircle2, XCircle, TrendingUp, Euro } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Table, type Column } from '../../components/ui/Table'
import { PaymentStatusBadge } from '../../components/shared/StatusBadge'
import { Badge } from '../../components/ui/Badge'
import {
  formatCurrency,
  formatDateOnly,
  formatTimeOnly,
  maskIBAN,
  shortRef,
} from '../../components/shared/paymentFormat'
import { usePaymentOrders } from '../../api/admin'
import type { PaymentOrder } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function DateCell({ iso, tone }: { iso?: string; tone?: 'success' }) {
  if (!iso) return <span className="text-gray-400 text-xs">—</span>
  return (
    <div className="whitespace-nowrap leading-tight">
      <p className={tone === 'success' ? 'text-xs text-green-700' : 'text-xs text-gray-700'}>{formatDateOnly(iso)}</p>
      <p className="text-[11px] text-gray-400">{formatTimeOnly(iso)}</p>
    </div>
  )
}

const COLUMNS: Column<PaymentOrder>[] = [
  { key: 'bankReference', header: 'Αρ. Αναφοράς', width: '1%', render: (r) => r.bankReference ? <span className="font-mono text-xs text-blue-700 whitespace-nowrap">{r.bankReference}</span> : <span className="text-gray-400 text-xs">—</span> },
  { key: 'applicationId', header: 'ΕΑΕ', width: '1%', render: (r) => <span className="font-mono text-xs text-gray-500 whitespace-nowrap" title={r.applicationId}>{shortRef(r.applicationId)}</span> },
  { key: 'farmerName', header: 'Δικαιούχος', render: (r) => <div className="min-w-0"><p className="font-medium text-sm truncate">{r.farmerName}</p><p className="font-mono text-xs text-gray-400 truncate">{maskIBAN(r.iban)}</p></div> },
  { key: 'amount', header: 'Ποσό', align: 'right', width: '1%', render: (r) => <span className="font-bold text-gray-900 tabular-nums whitespace-nowrap">{formatCurrency(r.amount)}</span> },
  { key: 'issuedAt', header: 'Εντολή', width: '1%', render: (r) => <DateCell iso={r.issuedAt} /> },
  { key: 'executedAt', header: 'Εκτέλεση', width: '1%', render: (r) => <DateCell iso={r.executedAt} tone="success" /> },
  { key: 'paymentStatus', header: 'Αποτέλεσμα', width: '1%', render: (r) => <PaymentStatusBadge status={r.paymentStatus} /> },
  {
    key: 'method', header: 'Μέθοδος', align: 'center', width: '1%',
    render: () => <Badge variant="blue" size="sm">SEPA CT</Badge>,
  },
]

export default function BankHistory() {
  const { data: orders, isLoading } = usePaymentOrders()

  if (isLoading) return <OrgLayout orgId="bank" pageTitle="Ιστορικό Πληρωμών"><PageSpinner /></OrgLayout>

  // Πιο πρόσφατη εντολή πάνω-πάνω, όπως και στους υπόλοιπους πίνακες της τράπεζας.
  const allHistory = [...(orders ?? [])]
    .sort((a, b) => new Date(b.issuedAt).getTime() - new Date(a.issuedAt).getTime())
  const completed = allHistory.filter((o) => o.paymentStatus === 'COMPLETED')
  const failed = allHistory.filter((o) => o.paymentStatus === 'FAILED')
  const pending = allHistory.filter((o) => o.paymentStatus === 'PENDING')
  const totalCompleted = completed.reduce((s, o) => s + o.amount, 0)

  // Τελευταία εκκαθάριση = η πιο πρόσφατη εκτέλεση που έχει καταγραφεί on-chain.
  const lastExecutedAt = completed
    .map((o) => o.executedAt)
    .filter((d): d is string => !!d)
    .sort()
    .at(-1)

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
              {
                label: 'Τελευταία Εκκαθάριση',
                value: lastExecutedAt ? `${formatDateOnly(lastExecutedAt)} ${formatTimeOnly(lastExecutedAt)}` : '—',
                color: 'text-gray-700',
              },
              {
                label: 'Εντολές σε Εκκρεμότητα',
                value: String(pending.length),
                color: pending.length > 0 ? 'text-orange-700' : 'text-green-700',
              },
              {
                label: 'Σύνολο Εντολών ΟΠΕΚΕΠΕ',
                value: String(allHistory.length),
                color: 'text-gray-700',
              },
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

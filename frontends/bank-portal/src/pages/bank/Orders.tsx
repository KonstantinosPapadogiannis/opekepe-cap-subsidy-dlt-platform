import { useMemo, useState } from 'react'
import { CreditCard, Clock, Play, Euro } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { PaymentStatusBadge } from '../../components/shared/StatusBadge'
import { PaymentOrderDialog } from '../../components/shared/PaymentOrderDialog'
import {
  formatCurrency,
  formatDateOnly,
  formatTimeOnly,
  maskIBAN,
  shortRef,
} from '../../components/shared/paymentFormat'
import { usePaymentOrders, useExecutePayment } from '../../api/admin'
import type { PaymentOrder } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

export default function BankOrders() {
  const { data: orders, isLoading } = usePaymentOrders()
  const executeMutation = useExecutePayment()
  const [selected, setSelected] = useState<PaymentOrder | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const showToast = (type: 'success' | 'error', msg: string) => { setToast({ type, msg }); setTimeout(() => setToast(null), 3500) }

  // Πιο πρόσφατη εντολή πάντα πρώτη. Το πλήθος τους είναι αυτό που δείχνει ο
  // μετρητής δίπλα στο «Εντολές Πληρωμής» του μενού.
  const pending = useMemo(
    () =>
      (orders ?? [])
        .filter((o) => o.paymentStatus === 'PENDING')
        .slice()
        .sort((a, b) => new Date(b.issuedAt).getTime() - new Date(a.issuedAt).getTime()),
    [orders],
  )
  const totalPending = pending.reduce((s, o) => s + o.amount, 0)

  const handleExecute = async () => {
    const order = selected
    if (!order) return
    setSelected(null)
    try {
      await executeMutation.mutateAsync(order.applicationId)
      showToast('success', `Πληρωμή ${formatCurrency(order.amount)} → ${order.farmerName} εκτελέστηκε επιτυχώς. BIC: ETHNGRAA`)
    } catch {
      showToast('error', 'Σφάλμα κατά την εκτέλεση της πληρωμής.')
    }
  }

  const COLUMNS: Column<PaymentOrder>[] = [
    {
      key: 'applicationId',
      header: 'Αναφορά ΕΑΕ',
      width: '1%',
      render: (r) => (
        <span className="font-mono text-xs text-gray-500 whitespace-nowrap" title={r.applicationId}>
          {shortRef(r.applicationId)}
        </span>
      ),
    },
    {
      key: 'farmerName',
      header: 'Δικαιούχος',
      render: (r) => (
        <div className="min-w-0">
          <p className="font-semibold text-sm truncate">{r.farmerName}</p>
          <p className="font-mono text-xs text-gray-400 truncate">{maskIBAN(r.iban)}</p>
        </div>
      ),
    },
    {
      key: 'amount',
      header: 'Ποσό',
      align: 'right',
      width: '1%',
      render: (r) => (
        <span className="font-bold text-gray-900 tabular-nums whitespace-nowrap">{formatCurrency(r.amount)}</span>
      ),
    },
    {
      key: 'issuedAt',
      header: 'Εκδόθηκε',
      width: '1%',
      render: (r) => (
        <div className="whitespace-nowrap leading-tight">
          <p className="text-xs text-gray-700">{formatDateOnly(r.issuedAt)}</p>
          <p className="text-[11px] text-gray-400">{formatTimeOnly(r.issuedAt)}</p>
        </div>
      ),
    },
    {
      key: 'paymentStatus',
      header: 'Κατάσταση',
      width: '1%',
      render: (r) => <PaymentStatusBadge status={r.paymentStatus} />,
    },
    {
      key: 'actions',
      header: 'Ενέργεια',
      align: 'right',
      width: '1%',
      // Κολλημένη δεξιά: το κουμπί μένει ορατό ακόμα κι αν ο πίνακας χρειαστεί
      // οριζόντια κύλιση σε στενή οθόνη.
      headerClassName: 'sticky right-0 bg-gray-50 border-l border-gray-200',
      cellClassName: 'sticky right-0 bg-white border-l border-gray-100',
      render: (r) =>
        r.paymentStatus === 'PENDING' ? (
          <Button
            size="sm"
            orgColor="#0D47A1"
            icon={<Play size={12} />}
            onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          >
            Εκτέλεση
          </Button>
        ) : (
          <span className="text-gray-300 text-xs">—</span>
        ),
    },
  ]

  if (isLoading) return <OrgLayout orgId="bank" pageTitle="Εντολές Πληρωμής"><PageSpinner /></OrgLayout>

  return (
    <OrgLayout orgId="bank" pageTitle="Εντολές Πληρωμής ΚΑΠ"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/bank' }, { label: 'Εντολές Πληρωμής' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς Εντολές" value={pending.length} icon={<Clock size={18} />} color="#0D47A1" />
          <Stat label="Σύνολο Εκκρεμών" value={formatCurrency(totalPending)} icon={<Euro size={18} />} color="#E65100" />
          <Stat label="Συνολικές Εντολές" value={(orders ?? []).length} icon={<CreditCard size={18} />} color="#0D47A1" />
        </div>

        {pending.length > 0 && (
          <div className="bg-orange-50 border border-orange-200 rounded-xl p-4 flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-3 min-w-0">
              <div className="w-10 h-10 rounded-full bg-orange-100 flex items-center justify-center shrink-0">
                <CreditCard size={20} className="text-orange-700" />
              </div>
              <div className="min-w-0">
                <p className="font-semibold text-orange-900">
                  {pending.length === 1
                    ? '1 εκκρεμής εντολή πληρωμής SEPA'
                    : `${pending.length} εκκρεμείς εντολές πληρωμής SEPA`}
                </p>
                <p className="text-sm text-orange-700">Σύνολο: <strong>{formatCurrency(totalPending)}</strong> · Μέθοδος: SEPA Credit Transfer · D+1</p>
              </div>
            </div>
            <Button size="sm" orgColor="#0D47A1" icon={<Play size={14} />}
              loading={executeMutation.isPending} onClick={() => pending[0] && setSelected(pending[0])}>
              Εκτέλεση Επόμενης
            </Button>
          </div>
        )}

        <Alert variant="info" title="Σύστημα Εκτέλεσης Πληρωμών ΚΑΠ — Εθνική Τράπεζα">
          Οι εντολές πληρωμής εκδίδονται από τον ΟΠΕΚΕΠΕ και εκτελούνται μέσω SEPA Credit Transfer
          (BIC: ETHNGRAA). Κάθε εκτέλεση καταχωρείται στο blockchain με endorsement BankMSP.
        </Alert>

        <Card header={<CardHeader title="Εκκρεμείς Εντολές Πληρωμής" subtitle={`${pending.length} αναμένουν εκτέλεση · πιο πρόσφατη πρώτη`} />} padding="none">
          <Table columns={COLUMNS} rows={pending} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς εντολές" loading={isLoading} />
        </Card>

        <Card header={<CardHeader title="Τεχνικά Στοιχεία Εκτέλεσης" />}>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {[
              { label: 'Μέθοδος Πληρωμής', value: 'SEPA Credit Transfer' },
              { label: 'BIC Τράπεζας', value: 'ETHNGRAA' },
              { label: 'Χρόνος Εκκαθάρισης', value: 'D+1 Εργάσιμη Ημέρα' },
              { label: 'Νόμισμα', value: 'EUR (€)' },
              { label: 'Endorsement Policy', value: 'BankMSP.peer' },
              { label: 'Chaincode', value: 'subsidy-chaincode' },
            ].map(({ label, value }) => (
              <div key={label} className="p-3 bg-blue-50 rounded-xl border border-blue-100">
                <p className="text-xs text-blue-400 font-medium uppercase tracking-wide">{label}</p>
                <p className="font-semibold text-blue-900 mt-1 text-sm">{value}</p>
              </div>
            ))}
          </div>
        </Card>
      </div>

      <PaymentOrderDialog
        order={selected}
        onClose={() => setSelected(null)}
        onConfirm={handleExecute}
        loading={executeMutation.isPending}
      />
    </OrgLayout>
  )
}

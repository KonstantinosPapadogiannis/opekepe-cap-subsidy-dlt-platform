import { useState } from 'react'
import { CreditCard, Clock, Play, CheckCircle2, Euro } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { Modal } from '../../components/ui/Modal'
import { PaymentStatusBadge } from '../../components/shared/StatusBadge'
import { usePaymentOrders, useExecutePayment } from '../../api/admin'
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

export default function BankOrders() {
  const { data: orders, isLoading } = usePaymentOrders()
  const executeMutation = useExecutePayment()
  const [selected, setSelected] = useState<PaymentOrder | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const showToast = (type: 'success' | 'error', msg: string) => { setToast({ type, msg }); setTimeout(() => setToast(null), 3500) }

  const pending = (orders ?? []).filter((o) => o.paymentStatus === 'PENDING')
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
    { key: 'applicationId', header: 'Αναφορά ΕΑΕ', render: (r) => <span className="font-mono text-xs">{r.applicationId}</span> },
    { key: 'farmerName', header: 'Δικαιούχος', render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="font-mono text-xs text-gray-400">{maskIBAN(r.iban)}</p></div> },
    { key: 'amount', header: 'Ποσό', align: 'right', render: (r) => <span className="font-bold text-gray-900">{formatCurrency(r.amount)}</span> },
    { key: 'currency', header: 'Νόμισμα', align: 'center', render: (r) => <span className="text-xs font-medium">{r.currency}</span> },
    { key: 'issuedAt', header: 'Εκδόθηκε', render: (r) => <span className="text-xs">{formatDate(r.issuedAt)}</span> },
    { key: 'paymentStatus', header: 'Κατάσταση', render: (r) => <PaymentStatusBadge status={r.paymentStatus} /> },
    {
      key: 'actions', header: 'Ενέργεια', align: 'center',
      render: (r) => r.paymentStatus === 'PENDING' ? (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          className="inline-flex items-center gap-1 text-blue-700 hover:text-blue-900 text-xs font-bold cursor-pointer">
          <Play size={11} /> Εκτέλεση
        </button>
      ) : <span className="text-gray-300 text-xs">—</span>,
    },
  ]

  if (isLoading) return <OrgLayout orgId="bank" pageTitle="Εντολές Πληρωμής"><PageSpinner /></OrgLayout>

  return (
    <OrgLayout orgId="bank" pageTitle="Εντολές Πληρωμής ΚΑΠ"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/bank' }, { label: 'Εντολές Πληρωμής' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς Εντολές" value={pending.length} icon={<Clock size={18} />} color="#0D47A1" />
          <Stat label="Σύνολο Εκκρεμών" value={formatCurrency(totalPending)} icon={<Euro size={18} />} color="#E65100" />
          <Stat label="Συνολικές Εντολές" value={(orders ?? []).length} icon={<CreditCard size={18} />} color="#0D47A1" />
        </div>

        {pending.length > 0 && (
          <div className="bg-orange-50 border border-orange-200 rounded-xl p-4 flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 rounded-full bg-orange-100 flex items-center justify-center">
                <CreditCard size={20} className="text-orange-700" />
              </div>
              <div>
                <p className="font-semibold text-orange-900">{pending.length} Εκκρεμείς Εντολές Πληρωμής SEPA</p>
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

        <Card header={<CardHeader title="Εκκρεμείς Εντολές Πληρωμής" subtitle={`${pending.length} αναμένουν εκτέλεση`} />} padding="none">
          <Table columns={COLUMNS} rows={pending} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς εντολές" loading={isLoading} />
        </Card>

        <Card header={<CardHeader title="Τεχνικά Στοιχεία Εκτέλεσης" />}>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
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

      <Modal open={!!selected} onClose={() => setSelected(null)} title="Εκτέλεση Εντολής Πληρωμής SEPA"
        footer={<>
          <Button variant="secondary" onClick={() => setSelected(null)}>Ακύρωση</Button>
          <Button orgColor="#0D47A1" icon={<CheckCircle2 size={14} />} onClick={handleExecute} loading={executeMutation.isPending}>
            Εκτέλεση Πληρωμής
          </Button>
        </>}>
        {selected && (
          <div className="space-y-4">
            <div className="bg-blue-50 rounded-xl p-4 border border-blue-100 space-y-3">
              <p className="text-sm font-bold text-blue-900">Στοιχεία Εντολής</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div><p className="text-xs text-gray-400">Δικαιούχος</p><p className="font-semibold">{selected.farmerName}</p></div>
                <div><p className="text-xs text-gray-400">IBAN</p><p className="font-mono text-sm">{maskIBAN(selected.iban)}</p></div>
                <div><p className="text-xs text-gray-400">Ποσό</p><p className="font-bold text-blue-800 text-xl">{formatCurrency(selected.amount)}</p></div>
                <div><p className="text-xs text-gray-400">Νόμισμα</p><p className="font-semibold">{selected.currency}</p></div>
                <div className="col-span-2"><p className="text-xs text-gray-400">Αναφορά</p><p className="font-mono text-xs">{selected.applicationId} · BIC: ETHNGRAA</p></div>
              </div>
            </div>
            <Alert variant="warning">Η εκτέλεση είναι <strong>μη αναστρέψιμη</strong>. Βεβαιωθείτε για την ορθότητα των στοιχείων IBAN.</Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

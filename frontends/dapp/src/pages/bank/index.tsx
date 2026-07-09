import { useState } from 'react'
import { CreditCard, CheckCircle2, Clock, Euro, TrendingUp, Play } from 'lucide-react'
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

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: '2-digit', year: 'numeric',
    hour: '2-digit', minute: '2-digit',
  }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

function maskIBAN(iban: string) {
  if (iban.length < 8) return iban
  return `${iban.slice(0, 6)}${'*'.repeat(iban.length - 10)}${iban.slice(-4)}`
}

export default function BankPortal() {
  const { data: orders, isLoading } = usePaymentOrders()
  const executeMutation = useExecutePayment()
  const [selectedOrder, setSelectedOrder] = useState<PaymentOrder | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const pendingOrders = orders?.filter((o) => o.paymentStatus === 'PENDING') ?? []
  const completedOrders = orders?.filter((o) => o.paymentStatus === 'COMPLETED') ?? []
  const totalProcessed = completedOrders.reduce((s, o) => s + o.amount, 0)
  const totalPending = pendingOrders.reduce((s, o) => s + o.amount, 0)

  const showToast = (type: 'success' | 'error', msg: string) => {
    setToast({ type, msg })
    setTimeout(() => setToast(null), 3500)
  }

  const handleExecute = async () => {
    const order = selectedOrder
    if (!order) return
    setSelectedOrder(null)
    try {
      await executeMutation.mutateAsync(order.applicationId)
      showToast(
        'success',
        `Η πληρωμή ${formatCurrency(order.amount)} στον ${order.farmerName} εκτελέστηκε επιτυχώς.`
      )
    } catch {
      showToast('error', 'Σφάλμα κατά την εκτέλεση της πληρωμής.')
    }
  }

  const COLUMNS: Column<PaymentOrder>[] = [
    {
      key: 'applicationId',
      header: 'Κωδικός Αίτησης',
      render: (r) => <span className="font-mono text-xs">{r.applicationId}</span>,
    },
    {
      key: 'farmerName',
      header: 'Αγρότης',
      render: (r) => (
        <div>
          <p className="font-medium text-sm">{r.farmerName}</p>
          <p className="text-xs text-gray-400 font-mono">{maskIBAN(r.iban)}</p>
        </div>
      ),
    },
    {
      key: 'amount',
      header: 'Ποσό',
      align: 'right',
      render: (r) => (
        <span className="font-bold text-gray-900 text-sm">{formatCurrency(r.amount)}</span>
      ),
    },
    {
      key: 'currency',
      header: 'Νόμισμα',
      align: 'center',
      render: (r) => <span className="text-xs font-medium text-gray-500">{r.currency}</span>,
    },
    {
      key: 'issuedAt',
      header: 'Εκδόθηκε',
      render: (r) => <span className="text-xs">{formatDate(r.issuedAt)}</span>,
    },
    {
      key: 'executedAt',
      header: 'Εκτελέστηκε',
      render: (r) => r.executedAt
        ? <span className="text-xs text-green-700">{formatDate(r.executedAt)}</span>
        : <span className="text-xs text-gray-400">—</span>,
    },
    {
      key: 'bankReference',
      header: 'Αναφορά',
      render: (r) => r.bankReference
        ? <span className="font-mono text-xs text-gray-600">{r.bankReference}</span>
        : <span className="text-gray-400 text-xs">—</span>,
    },
    {
      key: 'paymentStatus',
      header: 'Κατάσταση',
      render: (r) => <PaymentStatusBadge status={r.paymentStatus} />,
    },
    {
      key: 'actions',
      header: 'Ενέργεια',
      align: 'center',
      render: (r) =>
        r.paymentStatus === 'PENDING' ? (
          <button
            onClick={(e) => { e.stopPropagation(); setSelectedOrder(r) }}
            className="inline-flex items-center gap-1 text-blue-700 hover:text-blue-900 text-xs font-semibold cursor-pointer"
          >
            <Play size={12} />
            Εκτέλεση
          </button>
        ) : (
          <span className="text-gray-300 text-xs">—</span>
        ),
    },
  ]

  return (
    <OrgLayout orgId="bank" pageTitle="Πίνακας Εντολών Πληρωμής ΚΑΠ">
      <div className="space-y-6 max-w-7xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Εκκρεμείς Εντολές"
            value={pendingOrders.length}
            icon={<Clock size={18} />}
            color="#0D47A1"
          />
          <Stat
            label="Σύνολο Εκκρεμών"
            value={formatCurrency(totalPending)}
            icon={<Euro size={18} />}
            color="#E65100"
          />
          <Stat
            label="Ολοκληρωμένες"
            value={completedOrders.length}
            icon={<CheckCircle2 size={18} />}
            color="#2E7D32"
          />
          <Stat
            label="Επεξεργασμένο Σύνολο"
            value={formatCurrency(totalProcessed)}
            icon={<TrendingUp size={18} />}
            color="#2E7D32"
          />
        </div>

        {/* Info */}
        <Alert variant="info" title="Σύστημα Εκτέλεσης Πληρωμών ΚΑΠ — ΕΤΕ">
          Η Εθνική Τράπεζα της Ελλάδος εκτελεί τις εντολές πληρωμής που εκδίδονται από το
          ΟΠΕΚΕΠΕ. Κάθε εντολή πληρωμής φέρει ψηφιακή υπογραφή και καταχωρείται στο blockchain.
        </Alert>

        {/* Pending orders highlight */}
        {pendingOrders.length > 0 && (
          <Card>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-full bg-orange-100 flex items-center justify-center">
                  <CreditCard size={20} className="text-orange-700" />
                </div>
                <div>
                  <p className="font-semibold text-gray-900">
                    {pendingOrders.length} Εκκρεμείς Εντολές
                  </p>
                  <p className="text-sm text-gray-500">
                    Σύνολο: <strong className="text-orange-700">{formatCurrency(totalPending)}</strong>
                  </p>
                </div>
              </div>
              <Button
                size="sm"
                orgColor="#0D47A1"
                icon={<Play size={14} />}
                loading={executeMutation.isPending}
                onClick={() => {
                  if (pendingOrders[0]) setSelectedOrder(pendingOrders[0])
                }}
              >
                Εκτέλεση Επόμενης
              </Button>
            </div>
          </Card>
        )}

        {/* All payment orders */}
        <Card
          header={
            <CardHeader
              title="Εντολές Πληρωμής ΚΑΠ"
              subtitle={`${orders?.length ?? 0} συνολικά`}
            />
          }
          padding="none"
        >
          <Table
            columns={COLUMNS}
            rows={orders ?? []}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εντολές πληρωμής"
            loading={isLoading}
          />
        </Card>

        {/* Processing info */}
        <Card header={<CardHeader title="Στοιχεία Επεξεργασίας" />}>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-sm">
            <div className="p-3 bg-blue-50 rounded-xl border border-blue-100">
              <p className="text-xs text-blue-500 font-medium uppercase tracking-wide">
                Μέθοδος Πληρωμής
              </p>
              <p className="font-semibold text-blue-900 mt-1">SEPA Credit Transfer</p>
            </div>
            <div className="p-3 bg-blue-50 rounded-xl border border-blue-100">
              <p className="text-xs text-blue-500 font-medium uppercase tracking-wide">
                Χρόνος Εκτέλεσης
              </p>
              <p className="font-semibold text-blue-900 mt-1">D+1 Εργάσιμη</p>
            </div>
            <div className="p-3 bg-blue-50 rounded-xl border border-blue-100">
              <p className="text-xs text-blue-500 font-medium uppercase tracking-wide">
                Τράπεζα Εκτέλεσης
              </p>
              <p className="font-semibold text-blue-900 mt-1">Εθνική Τράπεζα (BIC: ETHNGRAA)</p>
            </div>
          </div>
        </Card>
      </div>

      {/* Execute modal */}
      <Modal
        open={!!selectedOrder}
        onClose={() => setSelectedOrder(null)}
        title="Εκτέλεση Εντολής Πληρωμής"
        footer={
          <>
            <Button variant="secondary" onClick={() => setSelectedOrder(null)}>Ακύρωση</Button>
            <Button
              orgColor="#0D47A1"
              icon={<CheckCircle2 size={14} />}
              onClick={handleExecute}
              loading={executeMutation.isPending}
            >
              Εκτέλεση Πληρωμής
            </Button>
          </>
        }
      >
        {selectedOrder && (
          <div className="space-y-4">
            <div className="bg-blue-50 rounded-xl p-4 border border-blue-100 space-y-3">
              <p className="text-sm font-semibold text-blue-900">Στοιχεία Πληρωμής</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <p className="text-xs text-gray-400">Αγρότης</p>
                  <p className="font-medium">{selectedOrder.farmerName}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">IBAN</p>
                  <p className="font-mono text-sm">{maskIBAN(selectedOrder.iban)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">Ποσό</p>
                  <p className="font-bold text-blue-800 text-lg">{formatCurrency(selectedOrder.amount)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">Νόμισμα</p>
                  <p className="font-medium">{selectedOrder.currency}</p>
                </div>
              </div>
            </div>
            <Alert variant="warning">
              Η εκτέλεση της πληρωμής είναι <strong>μη αναστρέψιμη</strong>. Βεβαιωθείτε ότι
              τα στοιχεία IBAN είναι σωστά.
            </Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

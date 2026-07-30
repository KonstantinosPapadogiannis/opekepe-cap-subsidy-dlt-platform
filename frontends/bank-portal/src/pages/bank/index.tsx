import { useMemo, useState } from 'react'
import { CreditCard, CheckCircle2, Clock, Euro, TrendingUp, Play } from 'lucide-react'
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

const byIssuedDesc = (a: PaymentOrder, b: PaymentOrder) =>
  new Date(b.issuedAt).getTime() - new Date(a.issuedAt).getTime()

export default function BankPortal() {
  const { data: orders, isLoading } = usePaymentOrders()
  const executeMutation = useExecutePayment()
  const [selectedOrder, setSelectedOrder] = useState<PaymentOrder | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  // Εκκρεμείς πρώτες και μέσα σε κάθε ομάδα η πιο πρόσφατη πάνω-πάνω.
  const { pendingOrders, completedOrders, sortedOrders } = useMemo(() => {
    const all = orders ?? []
    const pending = all.filter((o) => o.paymentStatus === 'PENDING').slice().sort(byIssuedDesc)
    const rest = all.filter((o) => o.paymentStatus !== 'PENDING').slice().sort(byIssuedDesc)
    return {
      pendingOrders: pending,
      completedOrders: all.filter((o) => o.paymentStatus === 'COMPLETED'),
      sortedOrders: [...pending, ...rest],
    }
  }, [orders])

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
          <p className="font-medium text-sm truncate">{r.farmerName}</p>
          <p className="text-xs text-gray-400 font-mono truncate">{maskIBAN(r.iban)}</p>
        </div>
      ),
    },
    {
      key: 'amount',
      header: 'Ποσό',
      align: 'right',
      width: '1%',
      render: (r) => (
        <span className="font-bold text-gray-900 text-sm tabular-nums whitespace-nowrap">
          {formatCurrency(r.amount)}
        </span>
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
      key: 'executedAt',
      header: 'Εκτέλεση',
      width: '1%',
      render: (r) =>
        r.executedAt ? (
          <div className="whitespace-nowrap leading-tight">
            <p className="text-xs text-green-700">{formatDateOnly(r.executedAt)}</p>
            <p className="text-[11px] text-gray-400 font-mono">{r.bankReference ?? formatTimeOnly(r.executedAt)}</p>
          </div>
        ) : (
          <span className="text-xs text-gray-300">—</span>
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
      // Κολλημένη δεξιά, ώστε το κουμπί εκτέλεσης να μη φεύγει ποτέ εκτός οθόνης.
      headerClassName: 'sticky right-0 bg-gray-50 border-l border-gray-200',
      cellClassName: 'sticky right-0 bg-white border-l border-gray-100',
      render: (r) =>
        r.paymentStatus === 'PENDING' ? (
          <Button
            size="sm"
            orgColor="#0D47A1"
            icon={<Play size={12} />}
            onClick={(e) => { e.stopPropagation(); setSelectedOrder(r) }}
          >
            Εκτέλεση
          </Button>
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
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-10 h-10 rounded-full bg-orange-100 flex items-center justify-center shrink-0">
                  <CreditCard size={20} className="text-orange-700" />
                </div>
                <div className="min-w-0">
                  <p className="font-semibold text-gray-900">
                    {pendingOrders.length === 1
                      ? '1 εκκρεμής εντολή'
                      : `${pendingOrders.length} εκκρεμείς εντολές`}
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
              subtitle={`${orders?.length ?? 0} συνολικά · εκκρεμείς πρώτες`}
            />
          }
          padding="none"
        >
          <Table
            columns={COLUMNS}
            rows={sortedOrders}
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

      <PaymentOrderDialog
        order={selectedOrder}
        onClose={() => setSelectedOrder(null)}
        onConfirm={handleExecute}
        loading={executeMutation.isPending}
      />
    </OrgLayout>
  )
}

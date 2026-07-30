import { useState } from 'react'
import { Database, CheckCircle2, XCircle, BarChart3, Clipboard, TrendingUp } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { Modal } from '../../components/ui/Modal'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useEscalations, useNationalReserve, useAllApplications, useApproveApplication, useRejectApplication, useMinistryDecisions, useAllFarmers } from '../../api/admin'
import type { SubsidyApplication } from '../../types'

// axios errors carry the backend {"error": msg} body — surface it, else a fallback.
function errMsg(e: unknown, fallback: string): string {
  const r = (e as { response?: { data?: { error?: string } } })?.response
  return r?.data?.error ?? fallback
}

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}
function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}
/**
 * Το πραγματικό πληρωτέο — αυτό που έκρινε την κλιμάκωση. Το `eligibleAmount` είναι μόνο η
 * μικτή βάση προ ποινής, χωρίς προσαύξηση νέου γεωργού και χωρίς τις συμπληρωματικές
 * ενισχύσεις των καθεστώτων.
 */
function payableAmount(a: SubsidyApplication): number {
  return a.netAmount ?? a.eligibleAmount ?? 0
}

const ESCALATION_COLUMNS: Column<SubsidyApplication>[] = [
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
        <p className="text-xs text-gray-400 font-mono">{r.afm}</p>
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
    header: 'Πληρωτέο',
    align: 'right',
    render: (r) => payableAmount(r) > 0
      ? <span className="font-semibold text-purple-700">{formatCurrency(payableAmount(r))}</span>
      : '—',
  },
  {
    key: 'submittedAt',
    header: 'Υποβολή',
    render: (r) => formatDate(r.submittedAt),
  },
  {
    key: 'status',
    header: 'Κατάσταση',
    render: (r) => <ApplicationStatusBadge status={r.status} />,
  },
]

/** Ο κωδικός αίτησης είναι 64-ψήφιο hash — δείχνουμε τα άκρα του. */
function shortId(id: string) {
  return id.length > 16 ? `${id.slice(0, 8)}…${id.slice(-6)}` : id
}

export default function MinistryPortal() {
  const { data: escalations, isLoading: escLoading } = useEscalations()
  const { data: reserve } = useNationalReserve()
  const { data: allApps } = useAllApplications()
  const { data: decisions } = useMinistryDecisions()
  const { data: farmers } = useAllFarmers()
  const approve = useApproveApplication()
  const reject = useRejectApplication()
  const [selectedEsc, setSelectedEsc] = useState<SubsidyApplication | null>(null)
  const [reason, setReason] = useState('')
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const approvedCount = allApps?.filter(a => ['APPROVED', 'PAYMENT_ORDER_ISSUED', 'PAYMENT_COMPLETED'].includes(a.status)).length ?? 0
  const totalApps = allApps?.length ?? 0
  const busy = approve.isPending || reject.isPending

  // Οι 4 πιο πρόσφατες γνωμοδοτήσεις του Υπουργείου, όπως τις έχει καταγράψει το
  // κατάστιχο (το backend τις επιστρέφει ήδη με τη νεότερη πρώτη).
  const recentDecisions = (decisions ?? []).slice(0, 4)
  const nameOf = (farmerId: string) => {
    const f = farmers?.find((x) => x.afm === farmerId || x.farmerId === farmerId)
    return f ? `${f.firstName} ${f.lastName}`.trim() : farmerId
  }

  const showToast = (type: 'success' | 'error', msg: string) => {
    setToast({ type, msg })
    setTimeout(() => setToast(null), 4500)
  }

  const closeModal = () => { setSelectedEsc(null); setReason('') }

  // Phase-1: record the Ministry's consent on-chain (RecordMinistryDecision as
  // MinistryMSP). OPEKEPE then finalises (phase-2), gated on this record.
  const handleApprove = async () => {
    if (!selectedEsc) return
    const id = selectedEsc.applicationId
    try {
      await approve.mutateAsync(id)
      closeModal()
      showToast('success', `Καταγράφηκε η σύμφωνη γνώμη του Υπουργείου για ${id}. Εκκρεμεί οριστικοποίηση από ΟΠΕΚΕΠΕ.`)
    } catch (e) {
      showToast('error', errMsg(e, `Αποτυχία καταγραφής απόφασης για ${id}.`))
    }
  }

  const handleReject = async () => {
    if (!selectedEsc) return
    const id = selectedEsc.applicationId
    try {
      await reject.mutateAsync({ applicationId: id, reason: reason.trim() || 'Απόρριψη από Υπουργείο' })
      closeModal()
      showToast('success', `Καταγράφηκε η απορριπτική γνώμη του Υπουργείου για ${id}.`)
    } catch (e) {
      showToast('error', errMsg(e, `Αποτυχία καταγραφής απόφασης για ${id}.`))
    }
  }

  return (
    <OrgLayout orgId="ministry" pageTitle="Πίνακας Ελέγχου Υπουργείου">
      <div className="space-y-6 max-w-7xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Εκκρεμείς Αποφάσεις"
            value={escalations?.length ?? 0}
            icon={<Clipboard size={18} />}
            color="#4A148C"
          />
          <Stat
            label="Εγκρίσεις Τρέχουσας Περιόδου"
            value={approvedCount}
            icon={<CheckCircle2 size={18} />}
            color="#2E7D32"
          />
          <Stat
            label="Ποσοστό Έγκρισης"
            value={totalApps > 0 ? `${Math.round((approvedCount / totalApps) * 100)}%` : '0%'}
            icon={<BarChart3 size={18} />}
            color="#4A148C"
          />
          <Stat
            label="Εθνικό Αποθεματικό"
            value={reserve?.availableEntitlements ?? 0}
            icon={<Database size={18} />}
            color="#00695C"
          />
        </div>

        {/* National reserve */}
        {reserve && (
          <Card header={<CardHeader title="Εθνικό Αποθεματικό Δικαιωμάτων" subtitle={`Περίοδος ΚΑΠ: ${reserve.kapPeriod}`} />}>
            <div className="space-y-3">
              <div className="flex justify-between text-sm">
                <span className="text-gray-600">
                  Κατανεμήθηκαν: <strong>{reserve.allocatedEntitlements}</strong>
                </span>
                <span className="text-gray-600">
                  Διαθέσιμα: <strong className="text-green-700">{reserve.availableEntitlements}</strong>
                </span>
                <span className="text-gray-600">
                  Σύνολο: <strong>{reserve.totalEntitlements}</strong>
                </span>
              </div>
              <div className="h-4 bg-gray-200 rounded-full overflow-hidden">
                <div
                  className="h-full rounded-full transition-all"
                  style={{
                    width: `${reserve.utilizationPercent}%`,
                    background: 'linear-gradient(to right, #4A148C, #7B1FA2)',
                  }}
                />
              </div>
              <div className="flex items-center gap-2">
                <TrendingUp size={14} className="text-purple-700" />
                <p className="text-sm text-gray-600">
                  Χρήση Αποθεματικού: <strong className="text-purple-700">{reserve.utilizationPercent}%</strong>
                </p>
              </div>
            </div>
          </Card>
        )}

        {/* Escalation queue */}
        <Card
          header={
            <CardHeader
              title="Ουρά Εκκρεμοτήτων — Αποφάσεις Υπουργείου"
              subtitle="Αιτήσεις υψηλής αξίας που απαιτούν Υπουργική έγκριση"
            />
          }
          padding="none"
        >
          <Table
            columns={[
              ...ESCALATION_COLUMNS,
              {
                key: 'actions',
                header: 'Ενέργεια',
                align: 'center',
                render: (r) => (
                  <button
                    onClick={(e) => { e.stopPropagation(); setSelectedEsc(r) }}
                    className="text-purple-700 hover:text-purple-900 text-xs font-semibold cursor-pointer"
                  >
                    Απόφαση
                  </button>
                ),
              },
            ]}
            rows={escalations ?? []}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς αποφάσεις"
            loading={escLoading}
          />
        </Card>

        {/* Recent decisions */}
        <Card header={<CardHeader title="Πρόσφατες Αποφάσεις" subtitle="Γνωμοδοτήσεις καταγεγραμμένες στο κατάστιχο" />}>
          {recentDecisions.length === 0 ? (
            <p className="text-sm text-gray-500 m-0">
              Δεν έχει καταγραφεί ακόμη καμία απόφαση του Υπουργείου.
            </p>
          ) : (
            <div className="space-y-2">
              {recentDecisions.map((d) => {
                const isApproved = d.decision === 'APPROVED'
                return (
                  <div
                    key={d.applicationId}
                    className="flex items-center justify-between p-3 bg-gray-50 rounded-xl border border-gray-200"
                  >
                    <div className="flex items-center gap-3">
                      <div className={`w-8 h-8 rounded-full flex items-center justify-center ${
                        isApproved ? 'bg-green-100' : 'bg-red-100'
                      }`}>
                        {isApproved
                          ? <CheckCircle2 size={15} className="text-green-700" />
                          : <XCircle size={15} className="text-red-600" />}
                      </div>
                      <div>
                        <p className="text-sm font-medium text-gray-900">{nameOf(d.farmerId)}</p>
                        <p className="text-xs text-gray-400 font-mono" title={d.applicationId}>
                          {shortId(d.applicationId)}
                        </p>
                      </div>
                    </div>
                    <div className="text-right">
                      <p className={`text-sm font-bold ${isApproved ? 'text-green-700' : 'text-red-600'}`}>
                        {isApproved ? formatCurrency(d.amount) : 'ΑΠΟΡΡΙΦΘΗΚΕ'}
                      </p>
                      <p className="text-xs text-gray-400">{formatDate(d.decidedAt)}</p>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </Card>
      </div>

      {/* Decision modal */}
      <Modal
        open={!!selectedEsc}
        onClose={closeModal}
        title="Υπουργική Απόφαση ΕΑΕ"
        footer={
          <>
            <Button variant="danger" icon={<XCircle size={14} />}
              loading={reject.isPending} disabled={busy} onClick={handleReject}>
              Απόρριψη
            </Button>
            <Button orgColor="#4A148C" icon={<CheckCircle2 size={14} />}
              loading={approve.isPending} disabled={busy} onClick={handleApprove}>
              Έγκριση
            </Button>
          </>
        }
      >
        {selectedEsc && (
          <div className="space-y-4">
            <div className="bg-purple-50 rounded-xl p-4 border border-purple-100 space-y-2">
              <p className="text-sm font-semibold text-purple-900">{selectedEsc.applicationId}</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <p className="text-xs text-gray-400">Αγρότης</p>
                  <p className="font-medium">{selectedEsc.farmerName}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">Ποσό προς γνωμοδότηση</p>
                  <p className="font-bold text-purple-800">
                    {payableAmount(selectedEsc) ? formatCurrency(payableAmount(selectedEsc)) : '—'}
                  </p>
                  {(selectedEsc.supplementAmount ?? 0) > 0 && (
                    <p className="text-[11px] text-gray-400">
                      βάση {formatCurrency(selectedEsc.eligibleAmount ?? 0)} + προγράμματα{' '}
                      {formatCurrency(selectedEsc.supplementAmount ?? 0)}
                    </p>
                  )}
                </div>
                <div>
                  <p className="text-xs text-gray-400">Ha</p>
                  <p className="font-medium">{selectedEsc.totalDeclaredHectares.toFixed(2)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">Καθεστώτα</p>
                  <p className="font-medium text-xs">{selectedEsc.schemes.join(', ')}</p>
                </div>
              </div>
            </div>

            <div>
              <label className="text-xs font-medium text-gray-500 mb-1 block">Αιτιολογία (για απόρριψη)</label>
              <textarea
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                rows={2}
                placeholder="Προαιρετικό σχόλιο για την απόρριψη — ο τυπικός κωδικός παράγεται on-chain."
                className="w-full text-sm border border-gray-300 rounded-lg px-3 py-2 focus:outline-none focus:ring-2 focus:ring-purple-200"
              />
            </div>

            <Alert variant="warning">
              Η γνώμη του Υπουργείου καταγράφεται αμετάβλητα στο blockchain (RecordMinistryDecision,
              MinistryMSP). Στη συνέχεια ο ΟΠΕΚΕΠΕ οριστικοποιεί την απόφαση με διπλή υπογραφή
              AND(OpekepeMSP, MinistryMSP), ενεργοποιώντας την εντολή πληρωμής μέσω ΕΤΕ.
            </Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

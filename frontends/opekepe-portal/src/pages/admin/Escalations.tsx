import { useState } from 'react'
import { AlertTriangle, CheckCircle2, XCircle, Clock } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { Modal } from '../../components/ui/Modal'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useEscalations, useApproveApplication, useRejectApplication, useEscalationStatus } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}
function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}
function truncateId(id: string): string {
  if (id.length <= 16) return id
  return `${id.slice(0, 8)}…${id.slice(-8)}`
}
function errMsg(e: unknown, fallback: string): string {
  const r = (e as { response?: { data?: { error?: string } } })?.response
  return r?.data?.error ?? fallback
}

/**
 * Το ποσό πάνω στο οποίο αποφασίζει ο υπάλληλος — και ακριβώς αυτό που έκρινε την
 * κλιμάκωση. Το `eligibleAmount` είναι η μικτή ΒΑΣΗ προ ποινής: δεν περιλαμβάνει την
 * προσαύξηση νέου γεωργού ούτε τις συμπληρωματικές ενισχύσεις των καθεστώτων, οπότε ως
 * κύριος αριθμός θα εμφανιζόταν αίτηση 103.300 € σαν 100.800 €.
 */
function payableAmount(a: SubsidyApplication): number {
  return a.netAmount ?? a.eligibleAmount ?? 0
}

/** Ανάλυση πληρωτέου ανά καθεστώς, φθίνουσα με τη βασική ενίσχυση πρώτη. */
function breakdownOf(a: SubsidyApplication): [string, number][] {
  return Object.entries(a.schemeAmounts ?? {})
    .filter(([, amount]) => amount > 0)
    .sort((x, y) => (x[0] === 'BISS' ? -1 : y[0] === 'BISS' ? 1 : y[1] - x[1]))
}

export default function Escalations() {
  const { data: escalations, isLoading } = useEscalations()
  const approve = useApproveApplication()
  const reject = useRejectApplication()
  const [selected, setSelected] = useState<SubsidyApplication | null>(null)
  const [mode, setMode] = useState<'review' | 'reject'>('review')
  const [rejectReason, setRejectReason] = useState('')
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)
  const { data: escStatus } = useEscalationStatus(selected?.applicationId)
  const awaitingMinistry = !!escStatus?.requiresEscalation && !escStatus.ministryDecision

  const showToast = (type: 'success' | 'error', msg: string) => {
    setToast({ type, msg })
    setTimeout(() => setToast(null), 3500)
  }

  const closeModal = () => {
    setSelected(null)
    setMode('review')
    setRejectReason('')
  }

  const handleApprove = async () => {
    if (!selected) return
    const id = selected.applicationId
    try {
      await approve.mutateAsync(id)
      closeModal()
      showToast('success', `Η αίτηση ${id} εγκρίθηκε και καταχωρήθηκε στο blockchain.`)
    } catch (e) {
      showToast('error', errMsg(e, `Αποτυχία έγκρισης της αίτησης ${id}.`))
    }
  }

  const handleReject = async () => {
    if (!selected) return
    if (!rejectReason.trim()) return
    const id = selected.applicationId
    try {
      await reject.mutateAsync({ applicationId: id, reason: rejectReason.trim() })
      closeModal()
      showToast('success', `Η αίτηση ${id} απορρίφθηκε.`)
    } catch (e) {
      showToast('error', errMsg(e, `Αποτυχία απόρριψης της αίτησης ${id}.`))
    }
  }

  const COLUMNS: Column<SubsidyApplication>[] = [
    {
      key: 'applicationId', header: 'Κωδικός Αίτησης', width: '14%',
      render: (r) => <span className="font-mono text-xs" title={r.applicationId}>{truncateId(r.applicationId)}</span>,
    },
    {
      key: 'farmerName', header: 'Αγρότης', width: '20%',
      render: (r) => <div><p className="font-semibold text-sm truncate">{r.farmerName}</p><p className="text-xs text-gray-400">{r.afm}</p></div>,
    },
    { key: 'totalDeclaredHectares', header: 'Ha', align: 'right', width: '9%', render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha` },
    {
      key: 'netAmount', header: 'Προς έγκριση', align: 'right', width: '15%',
      render: (r) => {
        const payable = payableAmount(r)
        if (!payable) return '—'
        const supplements = r.supplementAmount ?? 0
        return (
          <div>
            <span className="font-bold text-green-700">{formatCurrency(payable)}</span>
            {supplements > 0 && (
              <p className="text-[11px] text-gray-400">
                βάση {formatCurrency(r.eligibleAmount ?? 0)} + προγράμματα {formatCurrency(supplements)}
              </p>
            )}
          </div>
        )
      },
    },
    { key: 'submittedAt', header: 'Υποβολή', width: '13%', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', width: '17%', render: (r) => <ApplicationStatusBadge status={r.status} /> },
    {
      key: 'action', header: 'Ενέργεια', align: 'center', width: '12%',
      render: (r) => (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r); setMode('review') }}
          className="text-green-700 hover:text-green-900 text-xs font-semibold cursor-pointer whitespace-nowrap">
          Επεξεργασία
        </button>
      ),
    },
  ]

  if (isLoading) return <OrgLayout orgId="opekepe" pageTitle="Εκκρεμότητες"><PageSpinner /></OrgLayout>

  const list = escalations ?? []
  const totalValue = list.reduce((s, a) => s + payableAmount(a), 0)
  const busy = approve.isPending || reject.isPending

  return (
    <OrgLayout orgId="opekepe" pageTitle="Εκκρεμότητες — Αποφάσεις ΟΠΕΚΕΠΕ"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/admin' }, { label: 'Εκκρεμότητες' }]}>
      <div className="space-y-6 max-w-5xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς Αποφάσεις" value={list.length} icon={<AlertTriangle size={18} />} color="#E65100" />
          <Stat label="Συνολικό Ποσό Εκκρεμοτήτων" value={formatCurrency(totalValue)} icon={<Clock size={18} />} color="#4A148C" />
          <Stat label="Μέσο Ποσό ανά Αίτηση" value={list.length ? formatCurrency(totalValue / list.length) : '—'} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
        </div>

        <Alert variant="warning" title="Εκκρεμείς Αποφάσεις ΟΠΕΚΕΠΕ">
          Οι αιτήσεις που εμφανίζονται εδώ έχουν αξιολογηθεί και αναμένουν την τελική απόφαση
          ΟΠΕΚΕΠΕ για έγκριση ή απόρριψη. Αποφάσεις υψηλής αξίας απαιτούν συνυπογραφή Υπουργείου.
        </Alert>

        <Card header={<CardHeader title="Ουρά Εκκρεμοτήτων" subtitle={`${list.length} αιτήσεις αναμένουν απόφαση`} />} padding="none">
          <Table columns={COLUMNS} rows={list} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς αποφάσεις" loading={isLoading} />
        </Card>
      </div>

      <Modal open={!!selected} onClose={closeModal} title={mode === 'reject' ? 'Απόρριψη Αίτησης' : 'Απόφαση ΟΠΕΚΕΠΕ'}
        footer={mode === 'reject' ? (
          <>
            <Button variant="secondary" onClick={() => setMode('review')} disabled={busy}>Πίσω</Button>
            <Button variant="danger" icon={<XCircle size={14} />} loading={reject.isPending}
              disabled={!rejectReason.trim()} onClick={handleReject}>
              Οριστική Απόρριψη
            </Button>
          </>
        ) : (
          <>
            <Button variant="danger" icon={<XCircle size={14} />} disabled={busy || awaitingMinistry} onClick={() => setMode('reject')}>Απόρριψη</Button>
            <Button orgColor="#2E7D32" icon={<CheckCircle2 size={14} />} disabled={awaitingMinistry} loading={approve.isPending} onClick={handleApprove}>Έγκριση</Button>
          </>
        )}>
        {selected && (
          <div className="space-y-4">
            <div className="bg-green-50 rounded-xl p-4 border border-green-100 space-y-2">
              <p className="font-semibold text-green-900 text-sm">{selected.applicationId}</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div><p className="text-xs text-gray-400">Αγρότης</p><p className="font-medium">{selected.farmerName}</p></div>
                <div><p className="text-xs text-gray-400">Ποσό προς έγκριση</p><p className="font-bold text-green-700">{payableAmount(selected) ? formatCurrency(payableAmount(selected)) : '—'}</p></div>
                <div><p className="text-xs text-gray-400">Ha</p><p className="font-medium">{selected.totalDeclaredHectares.toFixed(2)}</p></div>
                <div><p className="text-xs text-gray-400">Καθεστώτα</p><p className="font-medium text-xs">{selected.schemes.join(', ')}</p></div>
              </div>
            </div>

            {/* Ανάλυση του πληρωτέου ανά καθεστώς — ο υπάλληλος βλέπει από τι συντίθεται
                το ποσό που καλείται να εγκρίνει, όχι μόνο το τελικό σύνολο. */}
            {breakdownOf(selected).length > 0 && (
              <div className="rounded-xl border border-gray-200 divide-y divide-gray-100">
                <p className="px-4 py-2 text-xs font-semibold text-gray-500">Ανάλυση ποσού ανά καθεστώς</p>
                {breakdownOf(selected).map(([scheme, amount]) => (
                  <div key={scheme} className="flex items-center justify-between gap-3 px-4 py-2 text-sm">
                    <span className="font-mono text-xs text-gray-600">{scheme}</span>
                    <span className="font-semibold text-gray-900">{formatCurrency(amount)}</span>
                  </div>
                ))}
                <div className="flex items-center justify-between gap-3 bg-gray-50 px-4 py-2 text-sm">
                  <span className="font-semibold text-gray-700">Σύνολο</span>
                  <span className="font-bold text-green-700">{formatCurrency(payableAmount(selected))}</span>
                </div>
                {(selected.penaltyAmount ?? 0) > 0 && (
                  <p className="px-4 py-2 text-xs text-gray-500">
                    Έχει ήδη αφαιρεθεί ποινή υπερ-δήλωσης {selected.penaltyPercent ?? 0}% (−
                    {formatCurrency(selected.penaltyAmount ?? 0)}) από τη βασική ενίσχυση.
                  </p>
                )}
              </div>
            )}

            {awaitingMinistry && (
              <Alert variant="warning" title="Εκκρεμεί γνώμη Υπουργείου">
                Η αίτηση απαιτεί συνυπογραφή Υπουργείου λόγω ύψους ποσού. Το ΟΠΕΚΕΠΕ δεν μπορεί να
                οριστικοποιήσει απόφαση πριν το Υπουργείο καταγράψει τη δική του γνώμη.
              </Alert>
            )}
            {escStatus?.requiresEscalation && escStatus.ministryDecision && (
              <Alert variant={escStatus.ministryDecision.decision === 'APPROVED' ? 'success' : 'error'}
                title={`Το Υπουργείο ${escStatus.ministryDecision.decision === 'APPROVED' ? 'ενέκρινε' : 'απέρριψε'} στις ${formatDate(escStatus.ministryDecision.decidedAt)}`}>
                Η οριστική απόφαση ΟΠΕΚΕΠΕ πρέπει να συμφωνεί με τη γνώμη του Υπουργείου.
              </Alert>
            )}

            {mode === 'reject' ? (
              <div>
                <label htmlFor="reject-reason" className="text-sm font-medium text-gray-700">
                  Αιτιολογία απόρριψης <span className="text-red-500">*</span>
                </label>
                <textarea
                  id="reject-reason"
                  value={rejectReason}
                  onChange={(e) => setRejectReason(e.target.value)}
                  rows={3}
                  placeholder="Καταγράψτε τον λόγο απόρριψης (καταχωρείται στο blockchain)…"
                  className="mt-1 block w-full rounded-lg border border-gray-300 bg-white p-3 text-sm text-gray-900 placeholder-gray-400 focus:outline-none focus:border-red-400 focus:ring-2 focus:ring-red-200"
                />
              </div>
            ) : (
              <Alert variant="info">Η απόφαση καταχωρείται αμετάβλητα στο Hyperledger Fabric blockchain με την ταυτότητα OpekepeMSP.</Alert>
            )}
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

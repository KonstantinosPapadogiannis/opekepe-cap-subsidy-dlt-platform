import { useState } from 'react'
import { CheckCircle2, XCircle, AlertTriangle, Clock } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { Modal } from '../../components/ui/Modal'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useEscalations, useApproveApplication, useRejectApplication } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

// axios errors carry the backend {"error": msg} body — surface it, else a fallback.
function errMsg(e: unknown, fallback: string): string {
  const r = (e as { response?: { data?: { error?: string } } })?.response
  return r?.data?.error ?? fallback
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}
function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

/**
 * Το ποσό που έκρινε την κλιμάκωση και πάνω στο οποίο γνωμοδοτεί το Υπουργείο. Το
 * `eligibleAmount` είναι η μικτή ΒΑΣΗ προ ποινής — χωρίς την προσαύξηση νέου γεωργού και
 * χωρίς τις συμπληρωματικές ενισχύσεις των καθεστώτων, δηλαδή μικρότερο από το πραγματικό.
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

export default function MinistryApprovals() {
  const { data: escalations, isLoading } = useEscalations()
  const approve = useApproveApplication()
  const reject = useRejectApplication()
  const [selected, setSelected] = useState<SubsidyApplication | null>(null)
  const [reason, setReason] = useState('')
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const showToast = (type: 'success' | 'error', msg: string) => { setToast({ type, msg }); setTimeout(() => setToast(null), 4500) }

  const closeModal = () => { setSelected(null); setReason('') }
  const busy = approve.isPending || reject.isPending

  // Phase-1: record the Ministry's consent on-chain (RecordMinistryDecision as
  // MinistryMSP). OPEKEPE then finalises (phase-2), gated on this record.
  const handleApprove = async () => {
    if (!selected) return
    const id = selected.applicationId
    try {
      await approve.mutateAsync(id)
      closeModal()
      showToast('success', `Καταγράφηκε η σύμφωνη γνώμη του Υπουργείου για ${id}. Εκκρεμεί οριστικοποίηση από ΟΠΕΚΕΠΕ.`)
    } catch (e) {
      showToast('error', errMsg(e, `Αποτυχία καταγραφής απόφασης για ${id}.`))
    }
  }

  const handleReject = async () => {
    if (!selected) return
    const id = selected.applicationId
    try {
      await reject.mutateAsync({ applicationId: id, reason: reason.trim() || 'Απόρριψη από Υπουργείο' })
      closeModal()
      showToast('success', `Καταγράφηκε η απορριπτική γνώμη του Υπουργείου για ${id}.`)
    } catch (e) {
      showToast('error', errMsg(e, `Αποτυχία καταγραφής απόφασης για ${id}.`))
    }
  }

  const list = escalations ?? []
  const totalValue = list.reduce((s, a) => s + payableAmount(a), 0)

  const COLUMNS: Column<SubsidyApplication>[] = [
    { key: 'applicationId', header: 'Κωδικός Αίτησης', render: (r) => <span className="font-mono text-xs">{r.applicationId}</span> },
    {
      key: 'farmerName', header: 'Αγρότης',
      render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">ΑΦΜ: {r.afm}</p></div>,
    },
    { key: 'totalDeclaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha` },
    {
      key: 'netAmount', header: 'Ποσό προς γνωμοδότηση', align: 'right',
      render: (r) => {
        const payable = payableAmount(r)
        if (!payable) return '—'
        const supplements = r.supplementAmount ?? 0
        return (
          <div>
            <span className="font-bold text-purple-700">{formatCurrency(payable)}</span>
            {supplements > 0 && (
              <p className="text-[11px] text-gray-400">
                βάση {formatCurrency(r.eligibleAmount ?? 0)} + προγράμματα {formatCurrency(supplements)}
              </p>
            )}
          </div>
        )
      },
    },
    { key: 'submittedAt', header: 'Υποβλήθηκε', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', render: (r) => <ApplicationStatusBadge status={r.status} /> },
    {
      key: 'action', header: 'Ενέργεια', align: 'center',
      render: (r) => (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          className="text-purple-700 hover:text-purple-900 text-xs font-bold cursor-pointer">
          Υπουργική Απόφαση
        </button>
      ),
    },
  ]

  if (isLoading) return <OrgLayout orgId="ministry" pageTitle="Εγκρίσεις"><PageSpinner /></OrgLayout>

  return (
    <OrgLayout orgId="ministry" pageTitle="Εγκρίσεις — Αιτήσεις Υψηλής Αξίας"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/ministry' }, { label: 'Εγκρίσεις' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-3 gap-4">
          <Stat label="Αναμένουν Απόφαση" value={list.length} icon={<Clock size={18} />} color="#4A148C" />
          <Stat label="Συνολική Αξία Εκκρεμοτήτων" value={formatCurrency(totalValue)} icon={<AlertTriangle size={18} />} color="#E65100" />
          <Stat label="Μέση Αξία ανά Αίτηση" value={list.length ? formatCurrency(totalValue / list.length) : '—'} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
        </div>

        <Alert variant="warning" title="Ουρά Υπουργικών Αποφάσεων">
          Οι αιτήσεις αυτές υπερβαίνουν το όριο αυτόματης έγκρισης ΟΠΕΚΕΠΕ και απαιτούν
          <strong> συνυπογραφή AND(OpekepeMSP, MinistryMSP)</strong> για την καταχώρηση
          στο blockchain. Κάθε απόφαση είναι αμετάκλητη.
        </Alert>

        <Card
          header={<CardHeader title="Εκκρεμείς Υπουργικές Εγκρίσεις" subtitle={`${list.length} αιτήσεις αναμένουν απόφαση Υπουργείου`} />}
          padding="none"
        >
          <Table columns={COLUMNS} rows={list} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς αιτήσεις" loading={isLoading} />
        </Card>
      </div>

      <Modal open={!!selected} onClose={closeModal} title="Υπουργική Απόφαση ΚΑΠ"
        size="lg"
        footer={<>
          <Button variant="danger" icon={<XCircle size={14} />}
            loading={reject.isPending} disabled={busy}
            onClick={handleReject}>
            Απόρριψη
          </Button>
          <Button orgColor="#4A148C" icon={<CheckCircle2 size={14} />}
            loading={approve.isPending} disabled={busy}
            onClick={handleApprove}>
            Έγκριση
          </Button>
        </>}>
        {selected && (
          <div className="space-y-4">
            <div className="bg-purple-50 rounded-xl p-4 border border-purple-100">
              <p className="text-sm font-bold text-purple-900 mb-3">{selected.applicationId}</p>
              <div className="grid grid-cols-2 gap-3 text-sm">
                <div><p className="text-xs text-gray-400">Αγρότης</p><p className="font-semibold">{selected.farmerName}</p></div>
                <div><p className="text-xs text-gray-400">ΑΦΜ</p><p className="font-mono">{selected.afm}</p></div>
                <div><p className="text-xs text-gray-400">Ποσό προς γνωμοδότηση</p><p className="font-bold text-purple-800 text-lg">{payableAmount(selected) ? formatCurrency(payableAmount(selected)) : '—'}</p></div>
                <div><p className="text-xs text-gray-400">Εκτάρια</p><p className="font-semibold">{selected.totalDeclaredHectares.toFixed(2)} ha</p></div>
                <div className="col-span-2"><p className="text-xs text-gray-400">Καθεστώτα ΚΑΠ</p><p className="font-medium">{selected.schemes.join(', ')}</p></div>
              </div>
            </div>

            {/* Από τι συντίθεται το ποσό: η γνώμη του Υπουργείου δίνεται πάνω στο πραγματικό
                πληρωτέο, όχι στη βασική ενίσχυση μόνο. */}
            {breakdownOf(selected).length > 0 && (
              <div className="rounded-xl border border-gray-200 divide-y divide-gray-100">
                <p className="px-4 py-2 text-xs font-semibold text-gray-500">Ανάλυση ποσού ανά καθεστώς ΚΑΠ</p>
                {breakdownOf(selected).map(([scheme, amount]) => (
                  <div key={scheme} className="flex items-center justify-between gap-3 px-4 py-2 text-sm">
                    <span className="font-mono text-xs text-gray-600">{scheme}</span>
                    <span className="font-semibold text-gray-900">{formatCurrency(amount)}</span>
                  </div>
                ))}
                <div className="flex items-center justify-between gap-3 bg-gray-50 px-4 py-2 text-sm">
                  <span className="font-semibold text-gray-700">Σύνολο</span>
                  <span className="font-bold text-purple-800">{formatCurrency(payableAmount(selected))}</span>
                </div>
                {(selected.penaltyAmount ?? 0) > 0 && (
                  <p className="px-4 py-2 text-xs text-gray-500">
                    Έχει ήδη αφαιρεθεί ποινή υπερ-δήλωσης {selected.penaltyPercent ?? 0}% (−
                    {formatCurrency(selected.penaltyAmount ?? 0)}) από τη βασική ενίσχυση.
                  </p>
                )}
              </div>
            )}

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
              <strong>Ένδειξη Escalation:</strong> Το ποσό υπερβαίνει το αυτόματο όριο έγκρισης ΟΠΕΚΕΠΕ.
              Η γνώμη του Υπουργείου καταγράφεται αμετάβλητα στο Hyperledger Fabric (RecordMinistryDecision,
              υπογραφή MinistryMSP). Η οριστικοποίηση (status → APPROVED/REJECTED) γίνεται στη συνέχεια από
              τον ΟΠΕΚΕΠΕ με διπλή υπογραφή AND(OpekepeMSP, MinistryMSP).
            </Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

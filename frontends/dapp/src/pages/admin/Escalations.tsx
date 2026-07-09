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
import { useEscalations } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}
function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

export default function Escalations() {
  const { data: escalations, isLoading } = useEscalations()
  const [selected, setSelected] = useState<SubsidyApplication | null>(null)
  const [toast, setToast] = useState<string | null>(null)

  const showToast = (msg: string) => { setToast(msg); setTimeout(() => setToast(null), 3000) }

  const COLUMNS: Column<SubsidyApplication>[] = [
    { key: 'applicationId', header: 'Κωδικός Αίτησης', render: (r) => <span className="font-mono text-xs">{r.applicationId}</span> },
    {
      key: 'farmerName', header: 'Αγρότης',
      render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">{r.afm}</p></div>,
    },
    { key: 'totalDeclaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha` },
    {
      key: 'eligibleAmount', header: 'Επιλέξιμο', align: 'right',
      render: (r) => r.eligibleAmount ? <span className="font-bold text-green-700">{formatCurrency(r.eligibleAmount)}</span> : '—',
    },
    { key: 'submittedAt', header: 'Υποβολή', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', render: (r) => <ApplicationStatusBadge status={r.status} /> },
    {
      key: 'action', header: 'Ενέργεια', align: 'center',
      render: (r) => (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          className="text-green-700 hover:text-green-900 text-xs font-semibold cursor-pointer">
          Επεξεργασία
        </button>
      ),
    },
  ]

  if (isLoading) return <OrgLayout orgId="opekepe" pageTitle="Εκκρεμότητες"><PageSpinner /></OrgLayout>

  const list = escalations ?? []
  const totalValue = list.reduce((s, a) => s + (a.eligibleAmount ?? 0), 0)

  return (
    <OrgLayout orgId="opekepe" pageTitle="Εκκρεμότητες — Αποφάσεις ΟΠΕΚΕΠΕ"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/admin' }, { label: 'Εκκρεμότητες' }]}>
      <div className="space-y-6 max-w-5xl mx-auto">
        {toast && <Alert variant="success" onClose={() => setToast(null)}>{toast}</Alert>}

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

      <Modal open={!!selected} onClose={() => setSelected(null)} title="Απόφαση ΟΠΕΚΕΠΕ"
        footer={<>
          <Button variant="danger" icon={<XCircle size={14} />} onClick={() => { setSelected(null); showToast(`Η αίτηση ${selected?.applicationId} απορρίφθηκε.`) }}>Απόρριψη</Button>
          <Button orgColor="#2E7D32" icon={<CheckCircle2 size={14} />} onClick={() => { setSelected(null); showToast(`Η αίτηση ${selected?.applicationId} εγκρίθηκε.`) }}>Έγκριση</Button>
        </>}>
        {selected && (
          <div className="space-y-4">
            <div className="bg-green-50 rounded-xl p-4 border border-green-100 space-y-2">
              <p className="font-semibold text-green-900 text-sm">{selected.applicationId}</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div><p className="text-xs text-gray-400">Αγρότης</p><p className="font-medium">{selected.farmerName}</p></div>
                <div><p className="text-xs text-gray-400">Επιλέξιμο Ποσό</p><p className="font-bold text-green-700">{selected.eligibleAmount ? formatCurrency(selected.eligibleAmount) : '—'}</p></div>
                <div><p className="text-xs text-gray-400">Ha</p><p className="font-medium">{selected.totalDeclaredHectares.toFixed(2)}</p></div>
                <div><p className="text-xs text-gray-400">Καθεστώτα</p><p className="font-medium text-xs">{selected.schemes.join(', ')}</p></div>
              </div>
            </div>
            <Alert variant="info">Η απόφαση καταχωρείται αμετάβλητα στο Hyperledger Fabric blockchain.</Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

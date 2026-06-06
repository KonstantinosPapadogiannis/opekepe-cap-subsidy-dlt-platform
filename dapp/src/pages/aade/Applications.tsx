import { useState } from 'react'
import { FileCheck, CheckCircle2, AlertCircle } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { Modal } from '../../components/ui/Modal'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useAllApplications } from '../../api/admin'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

export default function AADEApplications() {
  const { data: applications, isLoading } = useAllApplications()
  const [selected, setSelected] = useState<SubsidyApplication | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const showToast = (type: 'success' | 'error', msg: string) => { setToast({ type, msg }); setTimeout(() => setToast(null), 3500) }

  const forVerification = (applications ?? []).filter((a) => ['SUBMITTED', 'UNDER_VALIDATION'].includes(a.status))
  const verified = (applications ?? []).filter((a) => !['SUBMITTED', 'UNDER_VALIDATION'].includes(a.status))

  const COLUMNS: Column<SubsidyApplication>[] = [
    { key: 'applicationId', header: 'Κωδικός ΕΑΕ', render: (r) => <span className="font-mono text-xs">{r.applicationId}</span> },
    {
      key: 'farmerName', header: 'Αγρότης',
      render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">ΑΦΜ: {r.afm}</p></div>,
    },
    { key: 'subsidyYear', header: 'Έτος', render: (r) => <span className="font-semibold">{r.subsidyYear}</span> },
    { key: 'totalDeclaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha` },
    { key: 'submittedAt', header: 'Υποβολή', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', render: (r) => <ApplicationStatusBadge status={r.status} /> },
    {
      key: 'actions', header: 'Ενέργεια', align: 'center',
      render: (r) => ['SUBMITTED', 'UNDER_VALIDATION'].includes(r.status) ? (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          className="text-blue-600 hover:text-blue-800 text-xs font-semibold cursor-pointer">
          Φορολογική Επαλ.
        </button>
      ) : <span className="text-gray-300 text-xs">Ολοκληρώθηκε</span>,
    },
  ]

  if (isLoading) return <OrgLayout orgId="aade" pageTitle="Επαλήθευση ΕΑΕ"><PageSpinner /></OrgLayout>

  return (
    <OrgLayout orgId="aade" pageTitle="Φορολογική Επαλήθευση ΕΑΕ"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/aade' }, { label: 'Επαλήθευση ΕΑΕ' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς ΕΑΕ" value={forVerification.length} icon={<FileCheck size={18} />} color="#1565C0" />
          <Stat label="Επαληθευμένες ΕΑΕ" value={verified.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Συνολικές ΕΑΕ" value={(applications ?? []).length} icon={<AlertCircle size={18} />} color="#1565C0" />
        </div>

        <Alert variant="info" title="Φορολογική Επαλήθευση ΕΑΕ — ΑΑΔΕ">
          Κάθε ΕΑΕ ελέγχεται ως προς τη φορολογική συμμόρφωση του αγρότη: ενημερότητα,
          δήλωση αγροτικών εισοδημάτων Ε3 και αντιστοιχία δηλωθέντων εκταρίων.
        </Alert>

        <Card header={<CardHeader title="ΕΑΕ — Φορολογικές Επαληθεύσεις" subtitle={`${forVerification.length} εκκρεμείς · ${verified.length} ολοκληρωμένες`} />} padding="none">
          <Table columns={COLUMNS} rows={applications ?? []} keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν αιτήσεις" loading={isLoading} />
        </Card>
      </div>

      <Modal open={!!selected} onClose={() => setSelected(null)} title="Φορολογική Επαλήθευση ΕΑΕ"
        footer={<>
          <Button variant="secondary" onClick={() => setSelected(null)}>Ακύρωση</Button>
          <Button orgColor="#1565C0" icon={<CheckCircle2 size={14} />}
            onClick={() => { setSelected(null); showToast('success', `ΕΑΕ ${selected?.applicationId} επαληθεύτηκε φορολογικά.`) }}>
            Επαλήθευση
          </Button>
        </>}>
        {selected && (
          <div className="space-y-3">
            <div className="bg-blue-50 rounded-xl p-4 border border-blue-100 grid grid-cols-2 gap-2 text-sm">
              <div><p className="text-xs text-gray-400">ΕΑΕ</p><p className="font-mono text-xs font-semibold">{selected.applicationId}</p></div>
              <div><p className="text-xs text-gray-400">Αγρότης</p><p className="font-semibold">{selected.farmerName}</p></div>
              <div><p className="text-xs text-gray-400">ΑΦΜ</p><p className="font-mono">{selected.afm}</p></div>
              <div><p className="text-xs text-gray-400">Ha</p><p className="font-medium">{selected.totalDeclaredHectares.toFixed(2)}</p></div>
            </div>
            <Alert variant="info">Επαλήθευση βάσει δηλώσεων φορολογικού έτους 2024.</Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

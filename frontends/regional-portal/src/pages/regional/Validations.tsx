import { useState } from 'react'
import { CheckCircle2, XCircle, MapPin } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Modal } from '../../components/ui/Modal'
import { EntitlementStatusBadge } from '../../components/shared/StatusBadge'
import { Table, type Column } from '../../components/ui/Table'
import { useEntitlementRequests } from '../../api/admin'
import type { EntitlementRequest } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

export default function RegionalValidations() {
  const { data: requests, isLoading } = useEntitlementRequests()
  const [selected, setSelected] = useState<EntitlementRequest | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const showToast = (type: 'success' | 'error', msg: string) => { setToast({ type, msg }); setTimeout(() => setToast(null), 3500) }

  const list = requests ?? []
  const pending = list.filter((r) => ['SUBMITTED', 'FARMER_VERIFIED'].includes(r.status))
  const done = list.filter((r) => !['SUBMITTED', 'FARMER_VERIFIED'].includes(r.status))

  const COLUMNS: Column<EntitlementRequest>[] = [
    { key: 'requestId', header: 'Αίτηση', render: (r) => <span className="font-mono text-xs">{r.requestId}</span> },
    { key: 'farmerName', header: 'Αγρότης', render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">ΑΦΜ: {r.afm}</p></div> },
    { key: 'kapPeriod', header: 'ΚΑΠ', render: (r) => r.kapPeriod },
    { key: 'declaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.declaredHectares.toFixed(2)} ha` },
    { key: 'submittedAt', header: 'Υποβολή', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', render: (r) => <EntitlementStatusBadge status={r.status} /> },
    {
      key: 'actions', header: 'Ενέργεια', align: 'center',
      render: (r) => ['SUBMITTED', 'FARMER_VERIFIED'].includes(r.status) ? (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          className="text-teal-700 hover:text-teal-900 text-xs font-semibold cursor-pointer">Επαλήθευση Γης</button>
      ) : <span className="text-gray-300 text-xs">Ολοκληρώθηκε</span>,
    },
  ]

  if (isLoading) return <OrgLayout orgId="regional" pageTitle="Επαληθεύσεις Αγροτεμαχίων"><PageSpinner /></OrgLayout>

  return (
    <OrgLayout orgId="regional" pageTitle="Επαληθεύσεις Αγροτεμαχίων"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/regional' }, { label: 'Επαληθεύσεις' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς" value={pending.length} icon={<MapPin size={18} />} color="#00695C" />
          <Stat label="Επαληθευμένες" value={done.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Σύνολο Ha" value={`${list.reduce((s, r) => s + r.declaredHectares, 0).toFixed(1)} ha`} icon={<MapPin size={18} />} color="#00695C" />
        </div>

        <Alert variant="info" title="Διαδικασία Επαλήθευσης Αγροτεμαχίων">
          Η Περιφερειακή Υπηρεσία Γης επαληθεύει τα δηλωθέντα αγροτεμάχια μέσω φωτοανάλυσης
          και διασταύρωσης με τα αρχεία Κτηματολογίου και ΛΠΙΣ. Τα αποτελέσματα καταχωρούνται στο blockchain.
        </Alert>

        <Card header={<CardHeader title="Επαληθεύσεις Αγροτεμαχίων" subtitle={`${pending.length} εκκρεμείς · ${done.length} ολοκληρωμένες`} />} padding="none">
          <Table columns={COLUMNS} rows={list} keyExtractor={(r) => r.requestId} emptyMessage="Δεν υπάρχουν επαληθεύσεις" loading={isLoading} />
        </Card>
      </div>

      <Modal open={!!selected} onClose={() => setSelected(null)} title="Επαλήθευση Αγροτεμαχίων ΛΠΙΣ"
        footer={<>
          <Button variant="danger" icon={<XCircle size={14} />} onClick={() => { setSelected(null); showToast('error', `Απόρριψη: ${selected?.farmerName}`) }}>Απόρριψη</Button>
          <Button orgColor="#00695C" icon={<CheckCircle2 size={14} />} onClick={() => { setSelected(null); showToast('success', `Επαλήθευση γης: ${selected?.farmerName}`) }}>Επαλήθευση</Button>
        </>}>
        {selected && (
          <div className="space-y-3">
            <div className="bg-teal-50 rounded-xl p-4 border border-teal-100 grid grid-cols-2 gap-2 text-sm">
              <div><p className="text-xs text-gray-400">Αγρότης</p><p className="font-semibold">{selected.farmerName}</p></div>
              <div><p className="text-xs text-gray-400">ΑΦΜ</p><p className="font-mono">{selected.afm}</p></div>
              <div><p className="text-xs text-gray-400">Δηλωθέντα Ha</p><p className="font-semibold">{selected.declaredHectares.toFixed(2)} ha</p></div>
              <div><p className="text-xs text-gray-400">Περίοδος ΚΑΠ</p><p className="font-medium">{selected.kapPeriod}</p></div>
            </div>
            <Alert variant="warning">Η επαλήθευση γίνεται μέσω ΛΠΙΣ και περιφερειακών αρχείων γης.</Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

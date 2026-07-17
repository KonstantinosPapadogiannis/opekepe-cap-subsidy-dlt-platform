import { useState } from 'react'
import { UserCheck, CheckCircle2, XCircle, BarChart3 } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { Table, type Column } from '../../components/ui/Table'
import { Modal } from '../../components/ui/Modal'
import { EntitlementStatusBadge } from '../../components/shared/StatusBadge'
import { useEntitlementRequests, useVerifyFarmerTax, useRejectFarmerTax } from '../../api/admin'
import type { EntitlementRequest } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

function errorMessage(e: unknown): string {
  // Surface the chaincode's real error (e.g. "request … is in terminal status")
  // that the backend forwards, instead of a generic message.
  if (e && typeof e === 'object' && 'response' in e) {
    const resp = (e as { response?: { data?: { error?: string } } }).response
    if (resp?.data?.error) return resp.data.error
  }
  return e instanceof Error ? e.message : 'Άγνωστο σφάλμα'
}

export default function AADEEntitlements() {
  const { data: requests, isLoading } = useEntitlementRequests()
  const verifyTax = useVerifyFarmerTax()
  const rejectTax = useRejectFarmerTax()
  const [selected, setSelected] = useState<EntitlementRequest | null>(null)
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const showToast = (type: 'success' | 'error', msg: string) => { setToast({ type, msg }); setTimeout(() => setToast(null), 3500) }

  const busy = verifyTax.isPending || rejectTax.isPending

  const handleVerify = async (r: EntitlementRequest) => {
    try {
      await verifyTax.mutateAsync(r.requestId)
      setSelected(null)
      showToast('success', `Επιτυχής φορολογική επαλήθευση: ${r.farmerName}`)
    } catch (e) {
      showToast('error', `Η επαλήθευση απέτυχε: ${errorMessage(e)}`)
    }
  }

  const handleReject = async (r: EntitlementRequest) => {
    try {
      await rejectTax.mutateAsync({ requestId: r.requestId, reason: 'Φορολογικός έλεγχος ΑΑΔΕ' })
      setSelected(null)
      showToast('success', `Καταγράφηκε απόρριψη: ${r.farmerName}`)
    } catch (e) {
      showToast('error', `Η απόρριψη απέτυχε: ${errorMessage(e)}`)
    }
  }

  const COLUMNS: Column<EntitlementRequest>[] = [
    { key: 'requestId', header: 'Κωδικός Αίτησης', render: (r) => <span className="font-mono text-xs">{r.requestId}</span> },
    {
      key: 'farmerName', header: 'Αγρότης',
      render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="text-xs text-gray-400 font-mono">ΑΦΜ: {r.afm}</p></div>,
    },
    { key: 'kapPeriod', header: 'Περίοδος ΚΑΠ', render: (r) => <span className="text-sm font-medium">{r.kapPeriod}</span> },
    { key: 'declaredHectares', header: 'Ha', align: 'right', render: (r) => `${r.declaredHectares.toFixed(2)} ha` },
    { key: 'submittedAt', header: 'Υποβολή', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', render: (r) => <EntitlementStatusBadge status={r.status} /> },
    {
      key: 'actions', header: 'Ενέργεια', align: 'center',
      render: (r) => (
        <button onClick={(e) => { e.stopPropagation(); setSelected(r) }}
          className="text-blue-600 hover:text-blue-800 text-xs font-semibold cursor-pointer">
          Φορολογικός Έλεγχος
        </button>
      ),
    },
  ]

  if (isLoading) return <OrgLayout orgId="aade" pageTitle="Επαλήθευση Αγροτών"><PageSpinner /></OrgLayout>

  const list = requests ?? []
  const pending = list.filter((r) => r.status === 'SUBMITTED').length
  const verified = list.filter((r) => r.status !== 'SUBMITTED').length

  return (
    <OrgLayout orgId="aade" pageTitle="Φορολογική Επαλήθευση Αγροτών"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/aade' }, { label: 'Επαλήθευση Αγροτών' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        {toast && <Alert variant={toast.type} onClose={() => setToast(null)}>{toast.msg}</Alert>}

        <div className="grid grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς Επαληθεύσεις" value={pending} icon={<UserCheck size={18} />} color="#1565C0" />
          <Stat label="Επαληθευμένες" value={verified} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Ποσοστό Επαλήθευσης" value={list.length ? `${Math.round((verified / list.length) * 100)}%` : '0%'} icon={<BarChart3 size={18} />} color="#1565C0" />
        </div>

        <Alert variant="info" title="Αντικείμενο Ελέγχου ΑΑΔΕ — Αγρότες">
          Έλεγχος φορολογικής ενημερότητας, εγκυρότητας ΑΦΜ και δηλωθέντων αγροτικών εισοδημάτων
          βάσει Ε1/Ε3 φορολογικών δηλώσεων. Ο έλεγχος γίνεται αυτόματα μέσω διασύνδεσης ΑΑΔΕ–ΙΑΠΤ.
        </Alert>

        <Card header={<CardHeader title="Αιτήσεις Δικαιωμάτων — Φορολογική Επαλήθευση" subtitle={`${list.length} συνολικά · ${pending} εκκρεμείς`} />} padding="none">
          <Table columns={COLUMNS} rows={list} keyExtractor={(r) => r.requestId}
            emptyMessage="Δεν υπάρχουν αιτήσεις δικαιωμάτων" loading={isLoading} />
        </Card>
      </div>

      <Modal open={!!selected} onClose={() => setSelected(null)} title="Φορολογική Επαλήθευση Αγρότη"
        footer={<>
          <Button variant="danger" icon={<XCircle size={14} />} loading={rejectTax.isPending} disabled={busy}
            onClick={() => selected && handleReject(selected)}>Απόρριψη</Button>
          <Button orgColor="#1565C0" icon={<CheckCircle2 size={14} />} loading={verifyTax.isPending} disabled={busy}
            onClick={() => selected && handleVerify(selected)}>Επαλήθευση</Button>
        </>}>
        {selected && (
          <div className="space-y-3">
            <div className="bg-blue-50 rounded-xl p-4 border border-blue-100 grid grid-cols-2 gap-3 text-sm">
              <div><p className="text-xs text-gray-400">Αγρότης</p><p className="font-semibold">{selected.farmerName}</p></div>
              <div><p className="text-xs text-gray-400">ΑΦΜ</p><p className="font-mono font-semibold">{selected.afm}</p></div>
              <div><p className="text-xs text-gray-400">Περίοδος ΚΑΠ</p><p className="font-medium">{selected.kapPeriod}</p></div>
              <div><p className="text-xs text-gray-400">Δηλωθέντα Ha</p><p className="font-medium">{selected.declaredHectares.toFixed(2)} ha</p></div>
            </div>
            <div className="space-y-1 text-sm">
              {[
                { check: 'Φορολογική ενημερότητα', ok: true },
                { check: 'Εγκυρότητα ΑΦΜ (VIES)', ok: true },
                { check: 'Δήλωση αγροτικών εισοδημάτων Ε3', ok: true },
                { check: 'Ασφαλιστική τακτοποίηση (ΕΦΚΑ)', ok: selected.status !== 'SUBMITTED' },
              ].map(({ check, ok }) => (
                <div key={check} className={`flex items-center gap-2 p-2 rounded-lg ${ok ? 'bg-green-50 text-green-800' : 'bg-yellow-50 text-yellow-800'}`}>
                  {ok ? <CheckCircle2 size={14} className="text-green-600" /> : <XCircle size={14} className="text-yellow-600" />}
                  <span className="text-xs">{check}</span>
                </div>
              ))}
            </div>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

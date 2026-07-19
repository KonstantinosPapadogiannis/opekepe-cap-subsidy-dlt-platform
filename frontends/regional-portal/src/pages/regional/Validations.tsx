import { CheckCircle2, MapPin } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { EntitlementStatusBadge } from '../../components/shared/StatusBadge'
import { Table, type Column } from '../../components/ui/Table'
import { useEntitlementRequests } from '../../api/admin'
import type { EntitlementRequest } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

// Read-only monitoring view. The land verification runs AUTOMATICALLY once the
// submission deadline closes (the Region's backend records the measured area from
// its own Land DB for every submitted request — no manual per-request action).
export default function RegionalValidations() {
  const { data: requests, isLoading } = useEntitlementRequests()

  const list = requests ?? []
  const pending = list.filter((r) => ['SUBMITTED', 'FARMER_VERIFIED'].includes(r.status))
  const done = list.filter((r) => !['SUBMITTED', 'FARMER_VERIFIED'].includes(r.status))

  const COLUMNS: Column<EntitlementRequest>[] = [
    { key: 'requestId', header: 'Αίτηση', render: (r) => <span className="font-mono text-xs">{r.requestId}</span> },
    { key: 'farmerName', header: 'Αγρότης', render: (r) => <div><p className="font-semibold text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">ΑΦΜ: {r.afm}</p></div> },
    { key: 'kapPeriod', header: 'ΚΑΠ', render: (r) => r.kapPeriod },
    { key: 'declaredHectares', header: 'Δηλωθέντα Ha', align: 'right', render: (r) => `${r.declaredHectares.toFixed(2)} ha` },
    { key: 'submittedAt', header: 'Υποβολή', render: (r) => formatDate(r.submittedAt) },
    { key: 'status', header: 'Κατάσταση', render: (r) => <EntitlementStatusBadge status={r.status} /> },
  ]

  if (isLoading) return <OrgLayout orgId="regional" pageTitle="Επαληθεύσεις Αγροτεμαχίων"><PageSpinner /></OrgLayout>

  return (
    <OrgLayout orgId="regional" pageTitle="Επαληθεύσεις Αγροτεμαχίων"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/regional' }, { label: 'Επαληθεύσεις' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">
        <div className="grid grid-cols-3 gap-4">
          <Stat label="Εκκρεμείς" value={pending.length} icon={<MapPin size={18} />} color="#00695C" />
          <Stat label="Επαληθευμένες" value={done.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Σύνολο Ha" value={`${list.reduce((s, r) => s + r.declaredHectares, 0).toFixed(1)} ha`} icon={<MapPin size={18} />} color="#00695C" />
        </div>

        <Alert variant="info" title="Αυτόματη Επαλήθευση Αγροτεμαχίων">
          Η επαλήθευση γης εκτελείται <strong>αυτόματα μόλις κλείσει η προθεσμία υποβολής</strong>: για κάθε
          υποβεβλημένη αίτηση, η Περιφέρεια καταγράφει τα μετρημένα εκτάρια από το δικό της μητρώο γης και ο
          ΟΠΕΚΕΠΕ διασταυρώνει με το ΛΠΙΣ. Δεν απαιτείται χειροκίνητη ενέργεια ανά αίτηση.
        </Alert>

        <Card header={<CardHeader title="Επαληθεύσεις Αγροτεμαχίων" subtitle={`${pending.length} εκκρεμείς · ${done.length} ολοκληρωμένες`} />} padding="none">
          <Table columns={COLUMNS} rows={list} keyExtractor={(r) => r.requestId} emptyMessage="Δεν υπάρχουν επαληθεύσεις" loading={isLoading} />
        </Card>
      </div>
    </OrgLayout>
  )
}

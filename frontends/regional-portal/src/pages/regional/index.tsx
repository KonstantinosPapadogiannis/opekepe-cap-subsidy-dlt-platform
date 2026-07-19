import { useState } from 'react'
import { MapPin, CheckCircle2, Ruler, ChevronDown, ChevronUp, Map } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { EntitlementStatusBadge } from '../../components/shared/StatusBadge'
import { useEntitlementRequests } from '../../api/admin'
import type { EntitlementRequest } from '../../types'

// EU LPIS land-use code → Greek label (matches the farmer-portal declaration form).
const LAND_USE_LABELS: Record<string, string> = {
  AC: 'Αρόσιμη γη',
  PC: 'Μόνιμες καλλιέργειες',
  PG: 'Μόνιμοι βοσκότοποι',
}

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

interface ExpandableRequestProps {
  request: EntitlementRequest
}

function ExpandableRequest({ request }: ExpandableRequestProps) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div className="border border-gray-200 rounded-xl overflow-hidden">
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full flex items-center justify-between px-4 py-3 bg-white hover:bg-gray-50 transition-colors cursor-pointer"
      >
        <div className="flex items-center gap-4 min-w-0">
          <div className="w-8 h-8 rounded-full bg-teal-100 flex items-center justify-center shrink-0">
            <MapPin size={15} className="text-teal-700" />
          </div>
          <div className="text-left min-w-0">
            <p className="font-semibold text-sm text-gray-900">{request.farmerName}</p>
            <p className="text-xs text-gray-400">
              ΑΦΜ: {request.afm} · {request.declaredHectares.toFixed(2)} ha · {formatDate(request.submittedAt)}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-3 shrink-0">
          <EntitlementStatusBadge status={request.status} />
          {expanded ? <ChevronUp size={15} className="text-gray-400" /> : <ChevronDown size={15} className="text-gray-400" />}
        </div>
      </button>

      {expanded && (
        <div className="border-t border-gray-100 bg-gray-50 p-4 space-y-4">
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-sm">
            <div>
              <p className="text-xs text-gray-400">Αίτηση</p>
              <p className="font-mono text-xs font-medium">{request.requestId}</p>
            </div>
            <div>
              <p className="text-xs text-gray-400">Περίοδος ΚΑΠ</p>
              <p className="font-medium">{request.kapPeriod}</p>
            </div>
            <div>
              <p className="text-xs text-gray-400">Δηλωθέντα Ha</p>
              <p className="font-medium">{request.declaredHectares.toFixed(2)} ha</p>
            </div>
            <div>
              <p className="text-xs text-gray-400">Τεμάχια</p>
              <p className="font-medium">{request.declaredParcels?.length ?? 0}</p>
            </div>
          </div>

          {/* Δηλωθέντα αγροτεμάχια — τα ΠΡΑΓΜΑΤΙΚΑ στοιχεία που δήλωσε ο αγρότης στην αίτηση */}
          <div>
            <p className="text-xs font-semibold text-gray-600 mb-2 uppercase tracking-wide">
              Δηλωθέντα Αγροτεμάχια
            </p>
            {request.declaredParcels && request.declaredParcels.length > 0 ? (
              <div className="space-y-2">
                {request.declaredParcels.map((parcel) => (
                  <div
                    key={parcel.parcelId}
                    className="flex items-center justify-between bg-white rounded-lg p-3 border border-gray-200 text-sm"
                  >
                    <div className="flex items-center gap-3">
                      <div className="w-7 h-7 rounded bg-teal-50 flex items-center justify-center">
                        <Map size={13} className="text-teal-600" />
                      </div>
                      <div>
                        <p className="font-mono text-xs font-medium text-gray-800">{parcel.parcelId}</p>
                        <p className="text-xs text-gray-500">{LAND_USE_LABELS[parcel.landUseCode] ?? parcel.landUseCode}</p>
                      </div>
                    </div>
                    <div className="text-right">
                      <p className="font-semibold text-sm text-gray-900">{parcel.hectares.toFixed(2)} ha</p>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-xs text-gray-400">Δεν υπάρχουν δηλωθέντα αγροτεμάχια.</p>
            )}
          </div>

          {/* Status note — verification runs automatically once the deadline closes */}
          {request.status === 'SUBMITTED' || request.status === 'FARMER_VERIFIED' ? (
            <div className="flex items-start gap-2 rounded-lg bg-teal-50 border border-teal-100 p-3">
              <Ruler size={14} className="text-teal-600 mt-0.5 shrink-0" />
              <span className="text-xs text-gray-600">
                Η μέτρηση γης θα καταγραφεί <strong>αυτόματα μόλις κλείσει η προθεσμία υποβολής</strong> από
                το δικό μας μητρώο γης (ENT_VERIFY::LAND_REGIONAL) — καμία χειροκίνητη ενέργεια.
              </span>
            </div>
          ) : (
            <p className="text-xs text-gray-500">
              Η αίτηση βρίσκεται σε στάδιο: <strong>{request.status}</strong>
            </p>
          )}
        </div>
      )}
    </div>
  )
}

export default function RegionalPortal() {
  const { data: requests, isLoading } = useEntitlementRequests()

  const pendingCount = requests?.filter(r =>
    ['SUBMITTED', 'FARMER_VERIFIED'].includes(r.status)
  ).length ?? 0

  const verifiedCount = requests?.filter(r =>
    ['LAND_VERIFIED', 'NATIONALLY_ALLOCATED', 'ISSUED'].includes(r.status)
  ).length ?? 0

  const totalHa = requests?.reduce((s, r) => s + r.declaredHectares, 0) ?? 0

  return (
    <OrgLayout orgId="regional" pageTitle="Πίνακας Ελέγχου Περιφέρειας">
      <div className="space-y-6 max-w-5xl mx-auto">
        {/* Stats */}
        <div className="grid grid-cols-3 gap-4">
          <Stat
            label="Εκκρεμείς Επαληθεύσεις"
            value={pendingCount}
            icon={<MapPin size={18} />}
            color="#00695C"
          />
          <Stat
            label="Επαληθευμένα"
            value={verifiedCount}
            icon={<CheckCircle2 size={18} />}
            color="#2E7D32"
          />
          <Stat
            label="Σύνολο Εκταρίων"
            value={`${totalHa.toFixed(1)} ha`}
            icon={<Map size={18} />}
            color="#00695C"
          />
        </div>

        <Alert variant="info" title="Αρμοδιότητα Περιφέρειας">
          Η Περιφερειακή Υπηρεσία Γης επαληθεύει τα δηλωθέντα αγροτεμάχια μέσω φυσικής αυτοψίας και
          διασταύρωσης με το Σύστημα Αναγνώρισης Αγροτεμαχίων (LPIS/ΓΕΠ). Η καταγραφή γίνεται
          <strong> αυτόματα μόλις κλείσει η προθεσμία υποβολής</strong> για κάθε υποβεβλημένη αίτηση.
        </Alert>

        {/* Expandable list */}
        <Card header={<CardHeader title="Αιτήσεις Επαλήθευσης Γης" subtitle={`${requests?.length ?? 0} αιτήσεις`} />}>
          {isLoading ? (
            <div className="text-center py-8 text-gray-400">Φόρτωση...</div>
          ) : requests && requests.length > 0 ? (
            <div className="space-y-2">
              {requests.map((r) => (
                <ExpandableRequest key={r.requestId} request={r} />
              ))}
            </div>
          ) : (
            <p className="text-center text-gray-400 text-sm py-8">
              Δεν υπάρχουν εκκρεμείς αιτήσεις
            </p>
          )}
        </Card>
      </div>
    </OrgLayout>
  )
}

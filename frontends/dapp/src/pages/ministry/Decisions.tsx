import { CheckCircle2, XCircle, Clipboard, TrendingUp } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Badge } from '../../components/ui/Badge'
import { useAllApplications } from '../../api/admin'
import { PageSpinner } from '../../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}
function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: 'long', year: 'numeric' }).format(new Date(iso))
}

const MINISTRY_DECISIONS = [
  { id: 'MIN-DEC-2025-0041', applicationId: 'APP-2024-098', farmer: 'Γεώργιος Παναγιωτόπουλος', afm: '112233445', amount: 42800, decision: 'ΕΓΚΡΙΣΗ', date: '2025-03-10T11:00:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 4102/2025' },
  { id: 'MIN-DEC-2025-0039', applicationId: 'APP-2024-091', farmer: 'Αντώνης Μυλωνάς', afm: '223344556', amount: 0, decision: 'ΑΠΟΡΡΙΨΗ', date: '2025-03-08T14:30:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 4089/2025' },
  { id: 'MIN-DEC-2025-0035', applicationId: 'APP-2024-085', farmer: 'Κωνσταντίνος Βασιλάκης', afm: '334455667', amount: 31200, decision: 'ΕΓΚΡΙΣΗ', date: '2025-03-05T09:15:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 4061/2025' },
  { id: 'MIN-DEC-2025-0031', applicationId: 'APP-2024-079', farmer: 'Ευαγγελία Γεωργίου', afm: '445566778', amount: 15600, decision: 'ΕΓΚΡΙΣΗ', date: '2025-03-02T16:00:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 4032/2025' },
  { id: 'MIN-DEC-2025-0028', applicationId: 'APP-2024-072', farmer: 'Σπύρος Καραγιάννης', afm: '556677889', amount: 0, decision: 'ΑΠΟΡΡΙΨΗ', date: '2025-02-28T10:45:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 4009/2025' },
  { id: 'MIN-DEC-2025-0024', applicationId: 'APP-2024-068', farmer: 'Δήμητρα Παπαντωνίου', afm: '667788990', amount: 58400, decision: 'ΕΓΚΡΙΣΗ', date: '2025-02-24T13:20:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 3987/2025' },
  { id: 'MIN-DEC-2024-0198', applicationId: 'APP-2024-041', farmer: 'Νικόλαος Ζαχαρόπουλος', afm: '778899001', amount: 27900, decision: 'ΕΓΚΡΙΣΗ', date: '2024-11-15T08:30:00Z', minister: 'Λ. Αυγενάκης', ref: 'Αρ. Πρωτ. 3801/2024' },
]

export default function MinistryDecisions() {
  const { isLoading } = useAllApplications()

  if (isLoading) return <OrgLayout orgId="ministry" pageTitle="Αποφάσεις"><PageSpinner /></OrgLayout>

  const approved = MINISTRY_DECISIONS.filter((d) => d.decision === 'ΕΓΚΡΙΣΗ')
  const rejected = MINISTRY_DECISIONS.filter((d) => d.decision === 'ΑΠΟΡΡΙΨΗ')
  const totalApproved = approved.reduce((s, d) => s + d.amount, 0)

  return (
    <OrgLayout orgId="ministry" pageTitle="Ιστορικό Αποφάσεων Υπουργείου"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/ministry' }, { label: 'Αποφάσεις' }]}>
      <div className="space-y-6 max-w-5xl mx-auto">

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Συνολικές Αποφάσεις" value={MINISTRY_DECISIONS.length} icon={<Clipboard size={18} />} color="#4A148C" />
          <Stat label="Εγκρίσεις" value={approved.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Απορρίψεις" value={rejected.length} icon={<XCircle size={18} />} color="#C62828" />
          <Stat label="Εγκριθέν Σύνολο" value={formatCurrency(totalApproved)} icon={<TrendingUp size={18} />} color="#2E7D32" />
        </div>

        <Alert variant="info" title="Υπουργικές Αποφάσεις ΚΑΠ — Αρχείο">
          Κάθε απόφαση συνοδεύεται από Αριθμό Πρωτοκόλλου, υπογραφή Υπουργού και
          καταχωρείται αμετάβλητα στο Hyperledger Fabric blockchain με
          endorsement AND(OpekepeMSP, MinistryMSP).
        </Alert>

        {/* Decision list */}
        <Card header={<CardHeader title="Μητρώο Υπουργικών Αποφάσεων" subtitle="Αποφάσεις escalation ΚΑΠ 2024–2025" />}>
          <div className="space-y-3">
            {MINISTRY_DECISIONS.map((d) => (
              <div key={d.id}
                className={`flex items-start gap-4 p-4 rounded-xl border ${
                  d.decision === 'ΕΓΚΡΙΣΗ' ? 'bg-green-50 border-green-200' : 'bg-red-50 border-red-200'
                }`}>
                <div className={`w-10 h-10 rounded-full flex items-center justify-center shrink-0 ${
                  d.decision === 'ΕΓΚΡΙΣΗ' ? 'bg-green-100' : 'bg-red-100'
                }`}>
                  {d.decision === 'ΕΓΚΡΙΣΗ'
                    ? <CheckCircle2 size={20} className="text-green-700" />
                    : <XCircle size={20} className="text-red-600" />}
                </div>
                <div className="flex-1 min-w-0">
                  <div className="flex flex-wrap items-center gap-2 mb-1">
                    <p className="font-bold text-sm text-gray-900">{d.farmer}</p>
                    <Badge variant={d.decision === 'ΕΓΚΡΙΣΗ' ? 'green' : 'red'}>{d.decision}</Badge>
                    <span className="font-mono text-xs text-gray-400">{d.applicationId}</span>
                  </div>
                  <p className="text-xs text-gray-500">
                    ΑΦΜ: {d.afm} · {d.ref}
                  </p>
                  <p className="text-xs text-gray-400 mt-0.5">
                    Υπογραφή: <strong>{d.minister}</strong> · {formatDate(d.date)}
                  </p>
                  <p className="font-mono text-xs text-gray-400 mt-0.5">
                    Blockchain ID: <span className="text-purple-700">{d.id}</span>
                  </p>
                </div>
                <div className="text-right shrink-0">
                  {d.decision === 'ΕΓΚΡΙΣΗ' ? (
                    <p className="font-bold text-green-700">{formatCurrency(d.amount)}</p>
                  ) : (
                    <p className="font-bold text-red-600">ΑΠΟΡΡΙΦΘΗΚΕ</p>
                  )}
                </div>
              </div>
            ))}
          </div>
        </Card>
      </div>
    </OrgLayout>
  )
}

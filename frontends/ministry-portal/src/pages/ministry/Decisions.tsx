import { CheckCircle2, XCircle, Clipboard, TrendingUp } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Badge } from '../../components/ui/Badge'
import { useMinistryDecisions, useAllFarmers } from '../../api/admin'
import { PageSpinner } from '../../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}
function formatDateTime(iso: string) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit',
  }).format(d)
}
/** Ο κωδικός αίτησης είναι ένα 64-ψήφιο hash — δείχνουμε τα άκρα του. */
function shortId(id: string) {
  return id.length > 16 ? `${id.slice(0, 8)}…${id.slice(-6)}` : id
}

export default function MinistryDecisions() {
  const { data: decisions, isLoading } = useMinistryDecisions()
  const { data: farmers } = useAllFarmers()

  if (isLoading) return <OrgLayout orgId="ministry" pageTitle="Αποφάσεις"><PageSpinner /></OrgLayout>

  // ΑΦΜ → ονοματεπώνυμο από το μητρώο αγροτών· αν λείπει, μένει το ΑΦΜ.
  const nameOf = (farmerId: string) => {
    const f = farmers?.find((x) => x.afm === farmerId || x.farmerId === farmerId)
    return f ? `${f.firstName} ${f.lastName}`.trim() : farmerId
  }

  const rows = decisions ?? []
  const approved = rows.filter((d) => d.decision === 'APPROVED')
  const rejected = rows.filter((d) => d.decision === 'REJECTED')
  const totalApproved = approved.reduce((s, d) => s + d.amount, 0)

  return (
    <OrgLayout orgId="ministry" pageTitle="Ιστορικό Αποφάσεων Υπουργείου"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/ministry' }, { label: 'Αποφάσεις' }]}>
      <div className="space-y-6 max-w-5xl mx-auto">

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Συνολικές Αποφάσεις" value={rows.length} icon={<Clipboard size={18} />} color="#4A148C" />
          <Stat label="Εγκρίσεις" value={approved.length} icon={<CheckCircle2 size={18} />} color="#2E7D32" />
          <Stat label="Απορρίψεις" value={rejected.length} icon={<XCircle size={18} />} color="#C62828" />
          <Stat label="Εγκριθέν Σύνολο" value={formatCurrency(totalApproved)} icon={<TrendingUp size={18} />} color="#2E7D32" />
        </div>

        <Alert variant="info" title="Υπουργικές Αποφάσεις ΚΑΠ — Αρχείο">
          Κάθε γνωμοδότηση του Υπουργείου καταγράφεται αμετάβλητα στο Hyperledger Fabric
          (RecordMinistryDecision, MinistryMSP) και η οριστικοποίηση από τον ΟΠΕΚΕΠΕ απαιτεί
          endorsement AND(OpekepeMSP, MinistryMSP). Το αρχείο περιέχει μόνο τις αιτήσεις που
          κλιμακώθηκαν λόγω ύψους ενίσχυσης.
        </Alert>

        <Card header={<CardHeader title="Μητρώο Υπουργικών Αποφάσεων"
          subtitle={rows.length > 0 ? `${rows.length} καταγεγραμμένες αποφάσεις στο κατάστιχο` : undefined} />}>
          {rows.length === 0 ? (
            <p className="text-sm text-gray-500 m-0">
              Δεν έχει καταγραφεί ακόμη καμία απόφαση του Υπουργείου. Οι αποφάσεις εμφανίζονται εδώ
              μόλις γνωμοδοτήσετε για μια κλιμακωμένη αίτηση στον Πίνακα Ελέγχου.
            </p>
          ) : (
            <div className="space-y-3">
              {rows.map((d) => {
                const isApproved = d.decision === 'APPROVED'
                return (
                  <div key={d.applicationId}
                    className={`flex items-start gap-4 p-4 rounded-xl border ${
                      isApproved ? 'bg-green-50 border-green-200' : 'bg-red-50 border-red-200'
                    }`}>
                    <div className={`w-10 h-10 rounded-full flex items-center justify-center shrink-0 ${
                      isApproved ? 'bg-green-100' : 'bg-red-100'
                    }`}>
                      {isApproved
                        ? <CheckCircle2 size={20} className="text-green-700" />
                        : <XCircle size={20} className="text-red-600" />}
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="flex flex-wrap items-center gap-2 mb-1">
                        <p className="font-bold text-sm text-gray-900">{nameOf(d.farmerId)}</p>
                        <Badge variant={isApproved ? 'green' : 'red'}>
                          {isApproved ? 'ΕΓΚΡΙΣΗ' : 'ΑΠΟΡΡΙΨΗ'}
                        </Badge>
                        <span className="font-mono text-xs text-gray-400" title={d.applicationId}>
                          {shortId(d.applicationId)}
                        </span>
                      </div>
                      <p className="text-xs text-gray-500">
                        ΑΦΜ: {d.farmerId} · Έτος ΕΑΕ {d.submissionYear} · Περίοδος ΚΑΠ {d.kapPeriod}
                      </p>
                      <p className="text-xs text-gray-400 mt-0.5">
                        Υπογραφή: <strong>{d.endorser}</strong> · {formatDateTime(d.decidedAt)}
                      </p>
                      <p className="font-mono text-xs text-gray-400 mt-0.5">
                        Κλειδί κατάστιχου:{' '}
                        <span className="text-purple-700">MINISTRY_DECISION::{shortId(d.applicationId)}</span>
                      </p>
                    </div>
                    <div className="text-right shrink-0">
                      {isApproved ? (
                        <>
                          <p className="font-bold text-green-700 m-0">{formatCurrency(d.amount)}</p>
                          <p className="text-xs text-gray-400 m-0 mt-0.5">ποσό γνωμοδότησης</p>
                        </>
                      ) : (
                        <p className="font-bold text-red-600 m-0">ΑΠΟΡΡΙΦΘΗΚΕ</p>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </Card>
      </div>
    </OrgLayout>
  )
}

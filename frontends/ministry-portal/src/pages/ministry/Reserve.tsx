import { Database, TrendingUp, Award, BarChart3 } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { useNationalReserve, useEntitlementRequests } from '../../api/admin'
import { PageSpinner } from '../../components/ui/Spinner'

function formatHa(n: number) {
  return `${new Intl.NumberFormat('el-GR', { maximumFractionDigits: 1 }).format(n)} ha`
}

// Οι κατηγορίες που αναγνωρίζει το κατάστιχο. Το χρώμα είναι μόνο σήμανση — τα
// νούμερα δίπλα του βγαίνουν αποκλειστικά από τις πραγματικές αιτήσεις.
const CATEGORY_LABELS: { key: string; label: string; color: string }[] = [
  { key: 'YOUNG', label: 'Νέοι Γεωργοί', color: '#2E7D32' },
  { key: 'PROFESSIONAL', label: 'Επαγγελματίες Γεωργοί', color: '#1565C0' },
  { key: '', label: 'Χωρίς δηλωμένη κατηγορία', color: '#78909C' },
]

export default function MinistryReserve() {
  const { data: reserve, isLoading } = useNationalReserve()
  const { data: requests } = useEntitlementRequests()

  if (isLoading) return <OrgLayout orgId="ministry" pageTitle="Εθνικό Αποθεματικό"><PageSpinner /></OrgLayout>

  const r = reserve!
  const availablePct = r ? Math.round((r.availableEntitlements / r.totalEntitlements) * 100) : 0

  // Πραγματική κατανομή: ομαδοποίηση των αιτήσεων χορήγησης ανά δηλωμένη κατηγορία.
  const byCategory = CATEGORY_LABELS.map((c) => {
    const rows = (requests ?? []).filter((q) => (q.farmerCategory ?? '') === c.key)
    const ha = rows.reduce((s, q) => s + (q.declaredHectares ?? 0), 0)
    return { ...c, count: rows.length, ha }
  }).filter((c) => c.count > 0)

  return (
    <OrgLayout orgId="ministry" pageTitle="Εθνικό Αποθεματικό Δικαιωμάτων"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/ministry' }, { label: 'Εθνικό Αποθεματικό' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Συνολικά Δικαιώματα" value={r?.totalEntitlements ?? 0} icon={<Database size={18} />} color="#4A148C" />
          <Stat label="Κατανεμήθηκαν" value={r?.allocatedEntitlements ?? 0} icon={<Award size={18} />} color="#1565C0" />
          <Stat label="Διαθέσιμα" value={r?.availableEntitlements ?? 0} icon={<TrendingUp size={18} />} color="#2E7D32" />
          <Stat label="Χρήση" value={`${r?.utilizationPercent ?? 0}%`} icon={<BarChart3 size={18} />} color="#4A148C" />
        </div>

        {/* Main progress */}
        <Card header={<CardHeader title="Κατάσταση Εθνικού Αποθεματικού" subtitle={`ΚΑΠ Περίοδος ${r?.kapPeriod}`} />}>
          <div className="space-y-4">
            <div className="flex justify-between text-sm font-medium">
              <span className="text-gray-600">Κατανεμήθηκαν: <strong className="text-purple-800">{r?.allocatedEntitlements}</strong></span>
              <span className="text-gray-600">Διαθέσιμα: <strong className="text-green-700">{r?.availableEntitlements}</strong></span>
              <span className="text-gray-600">Σύνολο: <strong>{r?.totalEntitlements}</strong></span>
            </div>
            <div className="h-5 bg-gray-100 rounded-full overflow-hidden border border-gray-200">
              <div className="h-full rounded-full transition-all flex items-center justify-end pr-2"
                style={{ width: `${r?.utilizationPercent ?? 0}%`, background: 'linear-gradient(to right, #4A148C, #7B1FA2)' }}>
                <span className="text-white text-xs font-bold">{r?.utilizationPercent}%</span>
              </div>
            </div>
            <div className="grid grid-cols-3 gap-3 text-center text-sm">
              <div className="bg-purple-50 rounded-xl p-3 border border-purple-100">
                <p className="text-2xl font-bold text-purple-800">{r?.allocatedEntitlements}</p>
                <p className="text-xs text-purple-600 mt-0.5">Κατανεμήθηκαν</p>
              </div>
              <div className="bg-green-50 rounded-xl p-3 border border-green-100">
                <p className="text-2xl font-bold text-green-700">{r?.availableEntitlements}</p>
                <p className="text-xs text-green-600 mt-0.5">Διαθέσιμα</p>
              </div>
              <div className="bg-blue-50 rounded-xl p-3 border border-blue-100">
                <p className="text-2xl font-bold text-blue-800">{availablePct}%</p>
                <p className="text-xs text-blue-600 mt-0.5">Υπόλοιπο</p>
              </div>
            </div>
          </div>
        </Card>

        {/* Category breakdown — από τις πραγματικές αιτήσεις χορήγησης */}
        <Card header={<CardHeader title="Αιτήσεις Χορήγησης ανά Κατηγορία Αγρότη"
          subtitle="Ομαδοποίηση των αιτήσεων που έχουν υποβληθεί στο κατάστιχο" />}>
          {byCategory.length === 0 ? (
            <p className="text-sm text-gray-500 m-0">
              Δεν έχει υποβληθεί ακόμη αίτηση χορήγησης δικαιωμάτων για την τρέχουσα περίοδο ΚΑΠ.
            </p>
          ) : (
            <div className="space-y-3">
              {byCategory.map(({ key, label, color, count, ha }) => (
                <div key={key || 'unknown'} className="flex items-center gap-4 p-3 rounded-xl border border-gray-100 bg-gray-50">
                  <div className="w-2 h-10 rounded-full shrink-0" style={{ backgroundColor: color }} />
                  <div className="flex-1 min-w-0">
                    <p className="text-sm font-semibold text-gray-800">{label}</p>
                    <p className="text-xs text-gray-400 mt-0.5">
                      {count} {count === 1 ? 'αίτηση χορήγησης' : 'αιτήσεις χορήγησης'}
                    </p>
                  </div>
                  <div className="text-right shrink-0">
                    <p className="text-sm font-bold" style={{ color }}>{formatHa(ha)}</p>
                    <p className="text-xs text-gray-400">δηλωμένη έκταση</p>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Alert variant="info" title="Διαχείριση Εθνικού Αποθεματικού — ΥΠ.Α.Α.Τ.">
          Το Εθνικό Αποθεματικό Δικαιωμάτων διαχειρίζεται αποκλειστικά από το Υπουργείο
          Αγροτικής Ανάπτυξης & Τροφίμων. Κάθε κατανομή εγκρίνεται με AND(OpekepeMSP, MinistryMSP)
          endorsement και καταχωρείται αμετάβλητα στο blockchain.
        </Alert>
      </div>
    </OrgLayout>
  )
}

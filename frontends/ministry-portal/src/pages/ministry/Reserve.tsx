import { Database, TrendingUp, Award, BarChart3 } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { useNationalReserve } from '../../api/admin'
import { PageSpinner } from '../../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

const REGIONAL_BREAKDOWN = [
  { region: 'Κεντρική Μακεδονία', allocated: 128, available: 42, total: 170 },
  { region: 'Θεσσαλία', allocated: 115, available: 35, total: 150 },
  { region: 'Πελοπόννησος', allocated: 94, available: 26, total: 120 },
  { region: 'Ήπειρος', allocated: 72, available: 28, total: 100 },
  { region: 'Κρήτη', allocated: 88, available: 22, total: 110 },
  { region: 'Δυτική Ελλάδα', allocated: 67, available: 33, total: 100 },
  { region: 'Στερεά Ελλάδα', allocated: 61, available: 39, total: 100 },
  { region: 'Λοιπές Περιφέρειες', allocated: 141, available: 9, total: 150 },
]

const CATEGORY_BREAKDOWN = [
  { category: 'Νέοι Αγρότες (< 40 ετών)', count: 186, value: 450, bonus: '+25%', color: '#2E7D32' },
  { category: 'Επαγγελματίες Αγρότες', count: 380, value: 400, bonus: '—', color: '#1565C0' },
  { category: 'Νεοεισερχόμενοι (1η φορά)', count: 94, value: 420, bonus: '+10%', color: '#6A1B9A' },
  { category: 'Μικρής Γεωργίας (< 10 ha)', count: 106, value: 380, bonus: '—', color: '#E65100' },
]

export default function MinistryReserve() {
  const { data: reserve, isLoading } = useNationalReserve()

  if (isLoading) return <OrgLayout orgId="ministry" pageTitle="Εθνικό Αποθεματικό"><PageSpinner /></OrgLayout>

  const r = reserve!
  const availablePct = r ? Math.round((r.availableEntitlements / r.totalEntitlements) * 100) : 0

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

        {/* Category breakdown */}
        <Card header={<CardHeader title="Κατανομή ανά Κατηγορία Αγρότη" subtitle="Αξία δικαιώματος & bonus ανά κατηγορία" />}>
          <div className="space-y-3">
            {CATEGORY_BREAKDOWN.map(({ category, count, value, bonus, color }) => (
              <div key={category} className="flex items-center gap-4 p-3 rounded-xl border border-gray-100 bg-gray-50">
                <div className="w-2 h-10 rounded-full shrink-0" style={{ backgroundColor: color }} />
                <div className="flex-1 min-w-0">
                  <p className="text-sm font-semibold text-gray-800">{category}</p>
                  <p className="text-xs text-gray-400 mt-0.5">{count} δικαιώματα κατανεμήθηκαν</p>
                </div>
                <div className="text-right shrink-0">
                  <p className="text-sm font-bold" style={{ color }}>{formatCurrency(value)}</p>
                  <p className="text-xs text-gray-400">ανά δικαίωμα</p>
                </div>
                <div className={`text-xs font-bold px-2 py-1 rounded-full shrink-0 ${bonus !== '—' ? 'bg-green-100 text-green-800' : 'bg-gray-100 text-gray-500'}`}>
                  {bonus}
                </div>
              </div>
            ))}
          </div>
        </Card>

        {/* Regional breakdown */}
        <Card header={<CardHeader title="Κατανομή ανά Περιφέρεια" subtitle="Κατανομή Εθνικού Αποθεματικού στις Αποκεντρωμένες Διοικήσεις" />}>
          <div className="space-y-2">
            {REGIONAL_BREAKDOWN.map(({ region, allocated, available, total }) => {
              const pct = Math.round((allocated / total) * 100)
              return (
                <div key={region} className="space-y-1">
                  <div className="flex justify-between text-xs text-gray-600">
                    <span className="font-medium">{region}</span>
                    <span>{allocated}/{total} δικαιώματα ({pct}%)</span>
                  </div>
                  <div className="h-2.5 bg-gray-100 rounded-full overflow-hidden">
                    <div className="h-full rounded-full" style={{ width: `${pct}%`, backgroundColor: '#4A148C' }} />
                  </div>
                  <p className="text-xs text-green-600">Διαθέσιμα: {available}</p>
                </div>
              )
            })}
          </div>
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

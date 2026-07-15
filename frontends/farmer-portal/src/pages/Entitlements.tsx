import { useNavigate } from 'react-router-dom'
import { Award, Wheat, TrendingUp, Calendar, PlusCircle, Info } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import { useEntitlements, useFarmer } from '../api/farmer'
import { PageSpinner } from '../components/ui/Spinner'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

function formatDate(iso: string) {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return '—'
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: 'long', year: 'numeric' }).format(d)
}

export default function Entitlements() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? 'FARMER-001'
  const { data: entitlements, isLoading } = useEntitlements(effectiveFarmerId)
  const { data: farmer } = useFarmer(effectiveFarmerId)

  if (isLoading) return (
    <OrgLayout orgId="farmer" pageTitle="Τα Δικαιώματά μου">
      <PageSpinner />
    </OrgLayout>
  )

  if (!entitlements) return (
    <OrgLayout orgId="farmer" pageTitle="Τα Δικαιώματά μου">
      <div className="max-w-4xl mx-auto">
        <Card
          header={
            <CardHeader
              title="Δικαιώματα Ενιαίας Ενίσχυσης"
              subtitle="ΚΑΠ Περίοδος 2023–2027"
              action={
                <Button onClick={() => navigate('/entitlements/request')} icon={<PlusCircle size={15} />} orgColor="#33691E" size="sm">
                  Νέα αίτηση δικαιωμάτων
                </Button>
              }
            />
          }
        >
          <div className="py-12 text-center">
            <div className="w-14 h-14 mx-auto rounded-full bg-gray-100 flex items-center justify-center mb-4">
              <Award size={26} className="text-gray-400" />
            </div>
            <p className="text-gray-700 font-medium">Δεν υπάρχουν δικαιώματα</p>
            <p className="text-sm text-gray-400 mt-1 max-w-md mx-auto">
              Δεν έχουν εκδοθεί δικαιώματα ΚΑΠ για τον λογαριασμό σας ακόμα. Υποβάλετε
              Αίτηση Δικαιωμάτων (κουμπί πάνω δεξιά) για να αποκτήσετε δικαιώματα.
            </p>
          </div>
        </Card>
      </div>
    </OrgLayout>
  )

  // Simulate individual entitlements breakdown based on summary
  const perEntitlementValue = entitlements.entitlementValue
  const ha = entitlements.totalHectares
  const haPerEntitlement = ha / entitlements.totalCount

  const schemeBreakdown = [
    { scheme: 'BISS', label: 'Βασική Εισοδηματική Στήριξη', count: Math.round(entitlements.totalCount * 0.6), value: perEntitlementValue, color: '#2E7D32' },
    { scheme: 'CRISS', label: 'Αναδιανεμητική Ενίσχυση', count: Math.round(entitlements.totalCount * 0.25), value: perEntitlementValue * 1.15, color: '#1565C0' },
    { scheme: 'ECO', label: 'Οικολογικό Πρόγραμμα', count: Math.round(entitlements.totalCount * 0.15), value: perEntitlementValue * 0.8, color: '#00695C' },
  ]

  const isYoung = farmer?.category === 'YOUNG'

  return (
    <OrgLayout orgId="farmer" pageTitle="Τα Δικαιώματά μου">
      <div className="space-y-6 max-w-4xl mx-auto">

        {/* Summary stats */}
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          {[
            {
              label: 'Αριθμός Δικαιωμάτων',
              value: entitlements.totalCount.toString(),
              icon: <Award size={18} />,
              color: '#33691E',
            },
            {
              label: 'Συνολικά Εκτάρια',
              value: `${entitlements.totalHectares.toFixed(2)} ha`,
              icon: <Wheat size={18} />,
              color: '#33691E',
            },
            {
              label: 'Αξία / Δικαίωμα',
              value: formatCurrency(perEntitlementValue),
              icon: <TrendingUp size={18} />,
              color: '#1565C0',
            },
            {
              label: 'Συνολική Αξία',
              value: formatCurrency(entitlements.totalValue),
              icon: <Award size={18} />,
              color: '#2E7D32',
            },
          ].map(({ label, value, icon, color }) => (
            <div key={label} className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 flex items-start gap-3">
              <div className="w-9 h-9 rounded-lg flex items-center justify-center shrink-0" style={{ backgroundColor: `${color}18`, color }}>
                {icon}
              </div>
              <div className="min-w-0">
                <p className="text-xs text-gray-500 leading-tight">{label}</p>
                <p className="text-lg font-bold text-gray-900 mt-0.5 truncate">{value}</p>
              </div>
            </div>
          ))}
        </div>

        {/* Young farmer bonus */}
        {isYoung && (
          <Alert variant="success" title="Bonus Νέου Αγρότη — Ενεργό">
            Ως νέος αγρότης (κάτω των 40 ετών), λαμβάνετε επιπλέον <strong>+25%</strong> στα δικαιώματα ΚΑΠ βάσει του καθεστώτος CIS-YOUNG-FARMER.
          </Alert>
        )}

        {/* KAP Period card */}
        <Card header={<CardHeader title="Στοιχεία Δικαιωμάτων ΚΑΠ" subtitle={`Περίοδος: ${entitlements.kapPeriod}`} />}>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
            <div className="space-y-3">
              {[
                { label: 'ΑΦΜ', value: farmer?.afm ?? effectiveFarmerId },
                { label: 'Κατηγορία', value: isYoung ? 'Νέος Αγρότης (< 40 ετών)' : 'Επαγγελματίας Αγρότης' },
                { label: 'ΚΑΠ Περίοδος', value: entitlements.kapPeriod },
                { label: 'Ημ/νία Έκδοσης', value: formatDate(entitlements.issuedAt) },
              ].map(({ label, value }) => (
                <div key={label} className="flex justify-between py-2 border-b border-gray-100 last:border-0">
                  <span className="text-sm text-gray-500">{label}</span>
                  <span className="text-sm font-semibold text-gray-900">{value}</span>
                </div>
              ))}
            </div>

            {/* Visual breakdown */}
            <div className="bg-gray-50 rounded-xl p-4 border border-gray-200">
              <p className="text-sm font-semibold text-gray-700 mb-3">Εκτάρια ανά Δικαίωμα</p>
              <div className="space-y-2">
                <div className="flex justify-between text-xs text-gray-500 mb-1">
                  <span>Μέσος όρος ha/δικαίωμα</span>
                  <span className="font-semibold text-gray-700">{haPerEntitlement.toFixed(3)} ha</span>
                </div>
                {/* Visual bar */}
                <div className="h-3 bg-gray-200 rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full"
                    style={{ width: `${Math.min(100, (ha / 100) * 100)}%`, backgroundColor: '#33691E' }}
                  />
                </div>
                <p className="text-xs text-gray-400">
                  {entitlements.totalHectares.toFixed(2)} ha / {entitlements.totalCount} δικαιώματα
                </p>
              </div>

              <div className="mt-4 pt-4 border-t border-gray-200">
                <p className="text-sm font-semibold text-gray-700 mb-2">Συνολική Αξία Χαρτοφυλακίου</p>
                <p className="text-2xl font-bold text-green-700">{formatCurrency(entitlements.totalValue)}</p>
                <p className="text-xs text-gray-400 mt-0.5">
                  Βάση υπολογισμού ΕΑΕ {new Date().getFullYear()}
                </p>
              </div>
            </div>
          </div>
        </Card>

        {/* Scheme breakdown */}
        <Card header={<CardHeader title="Κατανομή ανά Καθεστώς ΚΑΠ" subtitle="Εκτίμηση βάσει τρέχουσας πολιτικής ΚΑΠ 2023–2027" />}>
          <div className="space-y-3">
            {schemeBreakdown.map(({ scheme, label, count, value, color }) => (
              <div key={scheme} className="flex items-center gap-4 p-3 rounded-xl border border-gray-100 bg-gray-50">
                <div
                  className="w-10 h-10 rounded-lg flex items-center justify-center text-xs font-bold text-white shrink-0"
                  style={{ backgroundColor: color }}
                >
                  {scheme}
                </div>
                <div className="flex-1 min-w-0">
                  <p className="text-sm font-semibold text-gray-800">{label}</p>
                  <p className="text-xs text-gray-500 mt-0.5">{count} δικαιώματα</p>
                </div>
                <div className="text-right shrink-0">
                  <p className="text-sm font-bold" style={{ color }}>{formatCurrency(value)}</p>
                  <p className="text-xs text-gray-400">ανά δικαίωμα</p>
                </div>
              </div>
            ))}
          </div>

          <div className="mt-4 p-3 bg-blue-50 rounded-xl border border-blue-100 flex gap-2">
            <Info size={14} className="text-blue-600 shrink-0 mt-0.5" />
            <p className="text-xs text-blue-700">
              Η κατανομή ανά καθεστώς είναι ενδεικτική. Το ακριβές ποσό υπολογίζεται κατά την αξιολόγηση κάθε ΕΑΕ βάσει της ενεργής πολιτικής ΚΑΠ.
            </p>
          </div>
        </Card>

        {/* History */}
        <Card header={<CardHeader title="Ιστορικό Εκδόσεων" subtitle="Δικαιώματα ανά ΚΑΠ περίοδο" />}>
          <div className="relative pl-8">
            <div className="absolute left-3 top-0 bottom-0 w-0.5 bg-gray-200" />
            {[
              {
                period: entitlements.kapPeriod,
                label: 'Τρέχουσα Περίοδος',
                count: entitlements.totalCount,
                value: entitlements.totalValue,
                date: entitlements.issuedAt,
                active: true,
              },
              {
                period: '2014-2022',
                label: 'Προηγούμενη Περίοδος',
                count: Math.round(entitlements.totalCount * 0.9),
                value: entitlements.totalValue * 0.85,
                date: '2015-02-01T00:00:00Z',
                active: false,
              },
            ].map(({ period, label, count, value, date, active }) => (
              <div key={period} className="relative pb-6 last:pb-0">
                <div className={`absolute left-[-1.25rem] top-1 w-3 h-3 rounded-full border-2 border-white ${active ? 'bg-green-600' : 'bg-gray-300'}`} />
                <div className={`rounded-xl border p-4 ${active ? 'border-green-200 bg-green-50' : 'border-gray-200 bg-white'}`}>
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <div className="flex items-center gap-2">
                        <p className="text-sm font-bold text-gray-900">ΚΑΠ {period}</p>
                        {active && (
                          <span className="text-xs bg-green-600 text-white px-2 py-0.5 rounded-full font-medium">
                            Ενεργή
                          </span>
                        )}
                      </div>
                      <p className="text-xs text-gray-500 mt-0.5">{label}</p>
                    </div>
                    <div className="text-right shrink-0">
                      <p className="text-sm font-bold text-gray-900">{count} δικ.</p>
                      <p className="text-xs text-green-700 font-medium">{formatCurrency(value)}</p>
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 mt-2 text-xs text-gray-400">
                    <Calendar size={11} />
                    <span>Εκδόθηκαν: {formatDate(date)}</span>
                  </div>
                </div>
              </div>
            ))}
          </div>
        </Card>
      </div>
    </OrgLayout>
  )
}

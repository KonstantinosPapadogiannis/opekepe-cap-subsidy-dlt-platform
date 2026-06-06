import { useNavigate } from 'react-router-dom'
import { Shield, ArrowRight, Layers, Lock, Globe } from 'lucide-react'
import { OrgLogo } from '../components/logos/OrgLogo'
import { ORG_CONFIGS } from '../theme/orgs'
import type { OrgId } from '../types'

const ORG_ORDER: OrgId[] = ['farmer', 'opekepe', 'aade', 'regional', 'ministry', 'bank', 'observer']

function formatCurrency(amount: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(amount)
}

export default function Landing() {
  const navigate = useNavigate()

  return (
    <div className="min-h-screen flex flex-col bg-gray-50">
      {/* Hero */}
      <header
        className="relative overflow-hidden"
        style={{
          background: 'linear-gradient(135deg, #1B5E20 0%, #2E7D32 40%, #1A237E 100%)',
        }}
      >
        {/* EU stars decorative */}
        <div className="absolute inset-0 opacity-5 pointer-events-none select-none" aria-hidden="true">
          {Array.from({ length: 20 }, (_, i) => (
            <span
              key={i}
              className="absolute text-yellow-300 text-2xl"
              style={{
                left: `${(i * 31) % 100}%`,
                top: `${(i * 47) % 100}%`,
                opacity: 0.3 + (i % 5) * 0.14,
              }}
            >
              ★
            </span>
          ))}
        </div>

        <div className="relative max-w-6xl mx-auto px-6 py-20 text-center">
          {/* Emblem area */}
          <div className="flex justify-center items-center gap-6 mb-8">
            <div className="w-20 h-20 rounded-full bg-white/10 flex items-center justify-center">
              <OrgLogo orgId="opekepe" size="lg" />
            </div>
            <div className="h-16 w-px bg-white/20" />
            <div className="text-left">
              <p className="text-white/60 text-xs uppercase tracking-widest font-medium">
                Ελληνική Δημοκρατία
              </p>
              <p className="text-white/60 text-xs">
                Υπουργείο Αγροτικής Ανάπτυξης & Τροφίμων
              </p>
            </div>
          </div>

          <h1 className="text-4xl sm:text-5xl font-bold text-white mb-4 leading-tight">
            Σύστημα Διαχείρισης<br />
            <span className="text-green-300">Επιδοτήσεων ΚΑΠ</span>
          </h1>
          <p className="text-lg text-white/70 max-w-2xl mx-auto mb-3">
            Hyperledger Fabric Blockchain — Ασφαλής & Διαφανής Διαχείριση
            Αγροτικών Ενισχύσεων
          </p>
          <p className="text-sm text-white/50 mb-10">
            Κοινή Αγροτική Πολιτική (ΚΑΠ) 2023–2027 · Καν. (ΕΕ) 2021/2116
          </p>

          {/* Feature pills */}
          <div className="flex flex-wrap justify-center gap-3 mb-6">
            {[
              { icon: <Shield size={14} />, text: 'Αμετάβλητο Blockchain Ledger' },
              { icon: <Lock size={14} />, text: 'X.509 Ψηφιακές Υπογραφές' },
              { icon: <Layers size={14} />, text: 'SmartBFT Ordering Service' },
              { icon: <Globe size={14} />, text: '6 Οργανισμοί · 1 Channel' },
            ].map(({ icon, text }) => (
              <span
                key={text}
                className="inline-flex items-center gap-1.5 bg-white/10 text-white/80 text-xs font-medium px-3 py-1.5 rounded-full border border-white/20"
              >
                {icon}
                {text}
              </span>
            ))}
          </div>

          {/* Stats bar */}
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 max-w-2xl mx-auto mt-10">
            {[
              { label: 'Αγρότες', value: '7' },
              { label: 'Αιτήσεις 2025', value: '7' },
              { label: 'Συνολικές Ενισχύσεις', value: formatCurrency(104040) },
              { label: 'Chaincode Contracts', value: '6' },
            ].map(({ label, value }) => (
              <div key={label} className="bg-white/10 rounded-xl px-3 py-3 border border-white/10">
                <p className="text-xl font-bold text-white">{value}</p>
                <p className="text-xs text-white/60 mt-0.5">{label}</p>
              </div>
            ))}
          </div>
        </div>
      </header>

      {/* Portal Grid */}
      <main className="flex-1 max-w-6xl mx-auto px-6 py-12 w-full">
        <div className="text-center mb-10">
          <h2 className="text-2xl font-bold text-gray-900 mb-2">Επιλέξτε Πύλη Οργανισμού</h2>
          <p className="text-gray-500 text-sm">
            Κάθε οργανισμός έχει διαφορετικά δικαιώματα πρόσβασης στο blockchain
          </p>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-5">
          {ORG_ORDER.map((orgId) => {
            const cfg = ORG_CONFIGS[orgId]
            return (
              <div
                key={orgId}
                className="bg-white rounded-2xl border border-gray-200 shadow-sm hover:shadow-md transition-all duration-200 overflow-hidden group cursor-pointer flex flex-col h-full"
                onClick={() => navigate(cfg.route)}
              >
                {/* Top color bar */}
                <div
                  className="h-1.5 w-full"
                  style={{ backgroundColor: cfg.primary }}
                />

                <div className="p-5 flex-1 flex flex-col">
                  {/* Logo + name row */}
                  <div className="flex items-center gap-3 mb-4">
                    <div
                      className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0"
                      style={{ backgroundColor: cfg.light }}
                    >
                      <OrgLogo orgId={orgId} size="sm" />
                    </div>
                    <div className="min-w-0">
                      <p
                        className="font-bold text-sm leading-tight"
                        style={{ color: cfg.primary }}
                      >
                        {cfg.nameShort}
                      </p>
                      <p className="text-xs text-gray-400 truncate">{cfg.nameEn}</p>
                    </div>
                  </div>

                  {/* Full Greek name */}
                  <p className="text-xs text-gray-600 mb-2 leading-snug line-clamp-2">
                    {cfg.nameGr}
                  </p>

                  {/* Description */}
                  <p className="text-xs text-gray-400 mb-5 leading-snug">
                    {cfg.description}
                  </p>

                  {/* CTA */}
                  <button
                    className="w-full flex items-center justify-center gap-2 py-2 rounded-lg text-sm font-semibold text-white transition-all group-hover:gap-3 cursor-pointer mt-auto"
                    style={{ backgroundColor: cfg.primary }}
                    tabIndex={-1}
                    aria-hidden="true"
                  >
                    Είσοδος
                    <ArrowRight size={14} />
                  </button>
                </div>
              </div>
            )
          })}
        </div>

        {/* Info section */}
        <div className="mt-12 grid grid-cols-1 md:grid-cols-3 gap-6">
          {[
            {
              icon: <Shield size={24} className="text-green-600" />,
              title: 'Ασφάλεια Blockchain',
              desc: 'Κάθε συναλλαγή υπογράφεται ψηφιακά με X.509 πιστοποιητικά και αποθηκεύεται αμετάβλητα στο Hyperledger Fabric ledger.',
            },
            {
              icon: <Layers size={24} className="text-blue-600" />,
              title: 'Πολλαπλοί Οργανισμοί',
              desc: 'ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρεια, ΥΠ.Α.Α.Τ., ΕΤΕ και Ευρωπαϊκή Επιτροπή συμμετέχουν στο ίδιο blockchain channel.',
            },
            {
              icon: <Globe size={24} className="text-purple-600" />,
              title: 'Διαφάνεια ΚΑΠ',
              desc: 'Πλήρης ιχνηλασιμότητα κάθε επιδότησης — από υποβολή αίτησης έως πληρωμή — σε πραγματικό χρόνο.',
            },
          ].map(({ icon, title, desc }) => (
            <div key={title} className="bg-white rounded-xl border border-gray-200 p-5 shadow-sm">
              <div className="w-10 h-10 rounded-lg bg-gray-50 flex items-center justify-center mb-3">
                {icon}
              </div>
              <h3 className="font-semibold text-gray-900 mb-2 text-sm">{title}</h3>
              <p className="text-xs text-gray-500 leading-relaxed">{desc}</p>
            </div>
          ))}
        </div>
      </main>

      {/* Footer */}
      <footer
        className="border-t border-gray-200 py-6 px-6"
        style={{ background: 'linear-gradient(to right, #1B5E2008, #1A237E08)' }}
      >
        <div className="max-w-6xl mx-auto flex flex-col sm:flex-row items-center justify-between gap-4">
          <div className="flex items-center gap-4">
            {/* EAFRD emblem placeholder */}
            <div className="flex items-center gap-2">
              <div className="w-8 h-8 rounded bg-blue-800 flex items-center justify-center">
                <span className="text-yellow-300 text-xs font-bold">ΕΕ</span>
              </div>
              <div>
                <p className="text-xs font-semibold text-gray-700">
                  Ευρωπαϊκό Γεωργικό Ταμείο Εγγυήσεων
                </p>
                <p className="text-xs text-gray-400">ΕΓΤΕ / EAGF · ΚΑΠ 2023–2027</p>
              </div>
            </div>
          </div>
          <div className="text-center sm:text-right">
            <p className="text-xs text-gray-400">
              Ακαδημαϊκό Project · Hyperledger Fabric 3.0.0
            </p>
            <p className="text-xs text-gray-300 mt-0.5">
              SmartBFT · CouchDB · PDC · IPFS
            </p>
          </div>
        </div>
      </footer>
    </div>
  )
}

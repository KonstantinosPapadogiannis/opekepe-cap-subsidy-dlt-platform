import { useNavigate } from 'react-router-dom'
import {
  FileText,
  Award,
  BarChart3,
  Clock,
  CheckCircle2,
  ChevronRight,
  Phone,
  Mail,
  Globe,
  AlertTriangle,
} from 'lucide-react'
import { useAuthStore } from '../store/auth'

const DEADLINE_DATE = '15 Μαΐου 2025'
const SUBSIDY_YEAR = 2025

export default function Landing() {
  const navigate = useNavigate()
  const { isEnrolled } = useAuthStore()

  const handleLogin = () => {
    if (isEnrolled) {
      navigate('/dashboard')
    } else {
      navigate('/enroll')
    }
  }

  return (
    <div className="min-h-screen flex flex-col bg-white">

      {/* Top government bar */}
      <div className="bg-[#1B5E20] text-white text-xs py-1.5 px-4">
        <div className="max-w-6xl mx-auto flex items-center justify-between">
          <div className="flex items-center gap-3">
            {/* Greek flag mini */}
            <div className="flex flex-col gap-0.5 shrink-0">
              {['#0D5EAF', '#FFFFFF', '#0D5EAF', '#FFFFFF', '#0D5EAF', '#FFFFFF', '#0D5EAF', '#FFFFFF', '#0D5EAF'].map((c, i) => (
                <div key={i} className="h-px w-5" style={{ backgroundColor: c }} />
              ))}
            </div>
            <span className="font-semibold tracking-wide">Ελληνική Δημοκρατία</span>
            <span className="text-white/40 hidden sm:inline">|</span>
            <span className="text-white/70 hidden sm:inline">Υπουργείο Αγροτικής Ανάπτυξης & Τροφίμων</span>
          </div>
          <div className="flex items-center gap-4 text-white/70">
            <span className="hidden md:inline">Επίσημη ιστοσελίδα: <strong className="text-white">opekepe.gr</strong></span>
          </div>
        </div>
      </div>

      {/* Header */}
      <header className="bg-white border-b border-gray-200 shadow-sm">
        <div className="max-w-6xl mx-auto px-6 py-4 flex items-center justify-between">
          <div className="flex items-center gap-4">
            {/* OPEKEPE SVG logo */}
            <div className="w-14 h-14 shrink-0">
              <svg viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg">
                <circle cx="32" cy="32" r="30" fill="#2E7D32" />
                <circle cx="32" cy="32" r="26" fill="none" stroke="#81C784" strokeWidth="1.5" />
                <line x1="32" y1="48" x2="32" y2="20" stroke="#A5D6A7" strokeWidth="2" />
                <ellipse cx="32" cy="20" rx="4" ry="6" fill="#C8E6C9" transform="rotate(-15 32 20)" />
                <ellipse cx="27" cy="26" rx="3.5" ry="5.5" fill="#C8E6C9" transform="rotate(-35 27 26)" />
                <ellipse cx="37" cy="26" rx="3.5" ry="5.5" fill="#C8E6C9" transform="rotate(35 37 26)" />
                <ellipse cx="25" cy="33" rx="3" ry="5" fill="#A5D6A7" transform="rotate(-40 25 33)" />
                <ellipse cx="39" cy="33" rx="3" ry="5" fill="#A5D6A7" transform="rotate(40 39 33)" />
                <path d="M24 46 Q28 42 32 46 Q36 42 40 46" stroke="#81C784" strokeWidth="1.5" fill="none" strokeLinecap="round" />
              </svg>
            </div>
            <div>
              <p className="text-[#2E7D32] font-bold text-lg leading-tight tracking-tight">ΟΠΕΚΕΠΕ</p>
              <p className="text-gray-500 text-xs leading-tight">Οργανισμός Πληρωμών & Ελέγχου Κοινοτικών Ενισχύσεων</p>
              <p className="text-gray-400 text-xs">Ενιαία Αίτηση Ενίσχυσης — ΚΑΠ 2023–2027</p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <button
              onClick={() => navigate('/enroll')}
              className="hidden sm:block text-sm text-[#2E7D32] font-medium border border-[#2E7D32] rounded-lg px-4 py-2 hover:bg-green-50 transition-colors cursor-pointer"
            >
              Εγγραφή
            </button>
            <button
              onClick={handleLogin}
              className="text-sm font-semibold bg-[#2E7D32] text-white rounded-lg px-5 py-2.5 hover:bg-[#1B5E20] transition-colors cursor-pointer flex items-center gap-2"
            >
              Είσοδος
              <ChevronRight size={15} />
            </button>
          </div>
        </div>
      </header>

      {/* Deadline alert */}
      <div className="bg-amber-50 border-b border-amber-200">
        <div className="max-w-6xl mx-auto px-6 py-2.5 flex items-center gap-2.5">
          <AlertTriangle size={15} className="text-amber-600 shrink-0" />
          <p className="text-sm text-amber-800">
            <strong>Προσοχή:</strong> Η προθεσμία υποβολής ΕΑΕ {SUBSIDY_YEAR} λήγει στις{' '}
            <strong>{DEADLINE_DATE}</strong>. Εκπρόθεσμες υποβολές υπόκεινται σε μειώσεις.
          </p>
        </div>
      </div>

      {/* Hero */}
      <section
        className="relative overflow-hidden"
        style={{ background: 'linear-gradient(160deg, #1B5E20 0%, #2E7D32 50%, #33691E 100%)' }}
      >
        {/* Subtle field pattern */}
        <div className="absolute inset-0 opacity-[0.04] pointer-events-none" aria-hidden="true"
          style={{
            backgroundImage: 'repeating-linear-gradient(0deg, transparent, transparent 39px, #fff 39px, #fff 40px), repeating-linear-gradient(90deg, transparent, transparent 39px, #fff 39px, #fff 40px)',
          }}
        />

        <div className="relative max-w-6xl mx-auto px-6 py-16 sm:py-20">
          <div className="max-w-3xl">
            <div className="inline-flex items-center gap-2 bg-white/10 text-green-200 text-xs font-medium px-3 py-1.5 rounded-full border border-white/20 mb-6">
              <CheckCircle2 size={13} />
              Ψηφιακή Υπηρεσία ΟΠΕΚΕΠΕ — Hyperledger Fabric Blockchain
            </div>

            <h1 className="text-3xl sm:text-4xl lg:text-5xl font-bold text-white leading-tight mb-4">
              Ενιαία Αίτηση<br />
              <span className="text-green-300">Ενίσχυσης {SUBSIDY_YEAR}</span>
            </h1>
            <p className="text-lg text-white/75 mb-3 leading-relaxed">
              Υποβολή, παρακολούθηση και διαχείριση αιτήσεων ΚΑΠ για αγρότες.
              Ασφαλής ψηφιακή πλατφόρμα με πλήρη διαφάνεια μέσω blockchain.
            </p>
            <p className="text-sm text-white/50 mb-8">
              Καν. (ΕΕ) 2021/2116 · Καν. (ΕΕ) 2021/2115 · ΚΑΠ 2023–2027
            </p>

            <div className="flex flex-wrap gap-3">
              <button
                onClick={handleLogin}
                className="inline-flex items-center gap-2 bg-white text-[#1B5E20] font-bold px-6 py-3 rounded-xl text-base hover:bg-green-50 transition-colors cursor-pointer shadow-lg"
              >
                {isEnrolled ? 'Πίνακας Αγρότη' : 'Είσοδος στην Πύλη'}
                <ChevronRight size={18} />
              </button>
              {!isEnrolled && (
                <button
                  onClick={() => navigate('/enroll')}
                  className="inline-flex items-center gap-2 bg-white/10 text-white font-semibold px-6 py-3 rounded-xl text-base hover:bg-white/20 transition-colors cursor-pointer border border-white/30"
                >
                  Εγγραφή Νέου Χρήστη
                </button>
              )}
            </div>
          </div>

          {/* Stats */}
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 mt-12 max-w-2xl">
            {[
              { label: 'Εγγεγραμμένοι αγρότες', value: '850.000+' },
              { label: 'Αιτήσεις ΕΑΕ 2024', value: '714.000' },
              { label: 'Καθεστώτα ΚΑΠ', value: '5' },
              { label: 'Ετήσιες ενισχύσεις', value: '≈ €2,1 δισ.' },
            ].map(({ label, value }) => (
              <div key={label} className="bg-white/10 rounded-xl p-3 border border-white/15">
                <p className="text-xl font-bold text-white">{value}</p>
                <p className="text-xs text-white/55 mt-0.5 leading-snug">{label}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Services */}
      <section className="py-14 px-6 bg-gray-50">
        <div className="max-w-6xl mx-auto">
          <div className="text-center mb-10">
            <h2 className="text-2xl font-bold text-gray-900 mb-2">Τι μπορείτε να κάνετε</h2>
            <p className="text-gray-500 text-sm">Πλήρης ψηφιακή εξυπηρέτηση για κάθε ανάγκη αγρότη ΚΑΠ</p>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-6">
            {[
              {
                icon: <FileText size={28} className="text-green-700" />,
                title: 'Υποβολή ΕΑΕ',
                desc: 'Συμπλήρωση και ηλεκτρονική υποβολή Ενιαίας Αίτησης Ενίσχυσης για όλα τα καθεστώτα ΚΑΠ (BISS, CRISS, Eco-Scheme, Νέοι Αγρότες, Βιολογική Γεωργία).',
                badge: 'Έτος ' + SUBSIDY_YEAR,
                badgeColor: 'bg-green-100 text-green-800',
              },
              {
                icon: <BarChart3 size={28} className="text-blue-700" />,
                title: 'Παρακολούθηση Αίτησης',
                desc: 'Πραγματικού χρόνου ενημέρωση για κάθε στάδιο επεξεργασίας — φορολογική επαλήθευση, έλεγχος αγροτεμαχίων, αξιολόγηση επιλεξιμότητας και πληρωμή.',
                badge: 'Real-time',
                badgeColor: 'bg-blue-100 text-blue-800',
              },
              {
                icon: <Award size={28} className="text-purple-700" />,
                title: 'Δικαιώματα ΚΑΠ',
                desc: 'Προβολή του συνόλου δικαιωμάτων Ενιαίας Ενίσχυσης, ιστορικού εκδόσεων ανά ΚΑΠ περίοδο και αξίας ανά μονάδα δικαιώματος.',
                badge: 'ΚΑΠ 2023–2027',
                badgeColor: 'bg-purple-100 text-purple-800',
              },
            ].map(({ icon, title, desc, badge, badgeColor }) => (
              <div key={title} className="bg-white rounded-2xl border border-gray-200 shadow-sm p-6 flex flex-col">
                <div className="w-12 h-12 rounded-xl bg-gray-50 flex items-center justify-center mb-4 border border-gray-100">
                  {icon}
                </div>
                <div className="flex items-center gap-2 mb-3">
                  <h3 className="font-bold text-gray-900 text-base">{title}</h3>
                  <span className={`text-xs font-semibold px-2 py-0.5 rounded-full ${badgeColor}`}>{badge}</span>
                </div>
                <p className="text-sm text-gray-500 leading-relaxed flex-1">{desc}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* How it works */}
      <section className="py-14 px-6 bg-white">
        <div className="max-w-6xl mx-auto">
          <div className="text-center mb-10">
            <h2 className="text-2xl font-bold text-gray-900 mb-2">Πώς λειτουργεί</h2>
            <p className="text-gray-500 text-sm">Τέσσερα βήματα για την ολοκλήρωση της αίτησής σας</p>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-5">
            {[
              {
                step: '01',
                title: 'Εγγραφή & Πιστοποίηση',
                desc: 'Δημιουργία ψηφιακής ταυτότητας με X.509 πιστοποιητικό μέσω ΟΠΕΚΕΠΕ Wallet.',
                color: '#2E7D32',
              },
              {
                step: '02',
                title: 'Δήλωση Αγροτεμαχίων',
                desc: 'Καταχώρηση αγροτεμαχίων, εκταρίων και επιλογή καθεστώτων ενίσχυσης ΚΑΠ.',
                color: '#1565C0',
              },
              {
                step: '03',
                title: 'Επεξεργασία & Επαλήθευση',
                desc: 'Αυτόματη επαλήθευση από ΑΑΔΕ, Περιφέρεια και ΛΠΙΣ μέσω blockchain.',
                color: '#6A1B9A',
              },
              {
                step: '04',
                title: 'Έγκριση & Πληρωμή',
                desc: 'Μετά την έγκριση, η ενίσχυση κατατίθεται απευθείας στον τραπεζικό σας λογαριασμό.',
                color: '#E65100',
              },
            ].map(({ step, title, desc, color }) => (
              <div key={step} className="relative">
                <div className="flex flex-col h-full bg-gray-50 rounded-2xl border border-gray-200 p-5">
                  <span
                    className="text-3xl font-black mb-3 leading-none"
                    style={{ color: `${color}25` }}
                  >
                    {step}
                  </span>
                  <h3 className="font-bold text-gray-900 text-sm mb-2" style={{ color }}>
                    {title}
                  </h3>
                  <p className="text-xs text-gray-500 leading-relaxed">{desc}</p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Deadline & CTA */}
      <section
        className="py-12 px-6"
        style={{ background: 'linear-gradient(135deg, #1B5E20, #2E7D32)' }}
      >
        <div className="max-w-4xl mx-auto text-center">
          <div className="inline-flex items-center gap-2 bg-white/10 text-green-200 text-sm font-medium px-4 py-2 rounded-full border border-white/20 mb-5">
            <Clock size={15} />
            Προθεσμία: {DEADLINE_DATE}
          </div>
          <h2 className="text-2xl sm:text-3xl font-bold text-white mb-3">
            Υποβάλτε την ΕΑΕ {SUBSIDY_YEAR} σήμερα
          </h2>
          <p className="text-white/70 mb-7 text-sm">
            Χρησιμοποιήστε την ψηφιακή πύλη για γρήγορη και ασφαλή υποβολή, χωρίς μετάβαση σε υπηρεσία.
          </p>
          <button
            onClick={handleLogin}
            className="inline-flex items-center gap-2 bg-white text-[#1B5E20] font-bold px-8 py-3.5 rounded-xl text-base hover:bg-green-50 transition-colors cursor-pointer shadow-lg"
          >
            {isEnrolled ? 'Μεταβείτε στον Πίνακά μου' : 'Ξεκινήστε τώρα'}
            <ChevronRight size={18} />
          </button>
        </div>
      </section>

      {/* Contact & Info */}
      <section className="py-10 px-6 bg-gray-50 border-t border-gray-200">
        <div className="max-w-6xl mx-auto grid grid-cols-1 md:grid-cols-3 gap-8">
          <div>
            <h3 className="font-bold text-gray-800 text-sm mb-3">Επικοινωνία ΟΠΕΚΕΠΕ</h3>
            <ul className="space-y-2">
              {[
                { icon: <Phone size={13} />, text: '210 527 1300 (Κεντρικό)' },
                { icon: <Phone size={13} />, text: '1500 (Γραμμή Αγρότη)' },
                { icon: <Mail size={13} />, text: 'info@opekepe.gr' },
                { icon: <Globe size={13} />, text: 'www.opekepe.gr' },
              ].map(({ icon, text }) => (
                <li key={text} className="flex items-center gap-2 text-xs text-gray-500">
                  <span className="text-gray-400">{icon}</span>
                  {text}
                </li>
              ))}
            </ul>
          </div>

          <div>
            <h3 className="font-bold text-gray-800 text-sm mb-3">Χρήσιμες Συνδέσεις</h3>
            <ul className="space-y-2 text-xs text-gray-500">
              {[
                'Οδηγός Υποβολής ΕΑΕ 2025',
                'Χάρτης ΛΠΙΣ (Αγροτεμάχια)',
                'Εγκύκλιοι ΚΑΠ 2023–2027',
                'Δελτία Τύπου',
                'Νομοθεσία & Κανονισμοί',
              ].map((item) => (
                <li key={item} className="flex items-center gap-1.5">
                  <ChevronRight size={11} className="text-green-600 shrink-0" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>

          <div>
            <h3 className="font-bold text-gray-800 text-sm mb-3">Παράρτημα Ασφάλειας</h3>
            <div className="space-y-2">
              {[
                { label: 'Κρυπτογράφηση', value: 'TLS 1.3 + ECDSA P-256' },
                { label: 'Αυθεντικοποίηση', value: 'X.509 / Fabric CA' },
                { label: 'Αποθήκευση', value: 'Hyperledger Fabric Ledger' },
                { label: 'Εποπτεία', value: 'EU Observer Node' },
              ].map(({ label, value }) => (
                <div key={label} className="flex justify-between text-xs">
                  <span className="text-gray-400">{label}:</span>
                  <span className="text-gray-600 font-medium">{value}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      </section>

      {/* Footer */}
      <footer className="bg-[#1B5E20] text-white py-6 px-6">
        <div className="max-w-6xl mx-auto flex flex-col sm:flex-row items-center justify-between gap-4">
          <div className="flex items-center gap-4">
            {/* EU flag colors */}
            <div className="w-10 h-7 rounded bg-[#003399] flex items-center justify-center border border-white/20">
              <span className="text-[#FFCC00] text-xs leading-none">★★★<br />★★★<br />★★★</span>
            </div>
            <div>
              <p className="text-xs font-semibold">Ευρωπαϊκό Γεωργικό Ταμείο Εγγυήσεων (ΕΓΤΕ)</p>
              <p className="text-xs text-white/55">Συγχρηματοδοτείται από την Ευρωπαϊκή Ένωση · ΚΑΠ 2023–2027</p>
            </div>
          </div>
          <div className="text-right">
            <p className="text-xs text-white/70">
              © {new Date().getFullYear()} ΟΠΕΚΕΠΕ · Ολοκληρωμένο Σύστημα ΕΑΕ
            </p>
            <p className="text-xs text-white/40 mt-0.5">
              Blockchain: Hyperledger Fabric 3.0 · SmartBFT · CouchDB
            </p>
          </div>
        </div>
      </footer>
    </div>
  )
}

import { ShieldCheck, Lock, KeyRound, Server, ExternalLink } from 'lucide-react'
import { BrandLockup } from './Brand'
import { EUFlag } from './EUFlag'

const YEAR = new Date().getFullYear()

const SERVICE_LINKS = [
  'Οδηγός συμπλήρωσης ΕΑΕ',
  'Συχνές ερωτήσεις',
  'Δικαιώματα ενίσχυσης',
  'Εγκύκλιοι και αποφάσεις',
  'Κατάσταση συστήματος',
]

const LEGAL_LINKS = [
  'Όροι χρήσης',
  'Πολιτική απορρήτου (ΓΚΠΔ)',
  'Δήλωση προσβασιμότητας',
  'Πολιτική cookies',
]

// Σήμανση ασφάλειας/τεχνολογίας — τι εγγυάται η υποδομή, σε απλά λόγια.
const TRUST = [
  { icon: Server, label: 'Ιδιωτικό δίκτυο Hyperledger Fabric' },
  { icon: KeyRound, label: 'Ψηφιακή υπογραφή X.509' },
  { icon: Lock, label: 'Κρυπτογράφηση TLS 1.3' },
  { icon: ShieldCheck, label: 'Συμμόρφωση ΓΚΠΔ 2016/679' },
]

function LinkList({ title, links }: { title: string; links: string[] }) {
  return (
    <nav aria-label={title}>
      <h2 className="m-0 text-xs font-semibold uppercase tracking-wider text-ink-faint">{title}</h2>
      <ul className="m-0 mt-3 list-none space-y-2 p-0">
        {links.map((label) => (
          <li key={label}>
            <a href="#" className="text-sm text-ink-muted transition-colors hover:text-ink">
              {label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}

/** Μπάντα συγχρηματοδότησης ΕΕ — υποχρεωτική σε κάθε δράση της ΚΑΠ. */
function EUBand() {
  return (
    <div className="flex flex-col gap-4 rounded-2xl border border-[var(--border)] bg-white/[0.02] p-5 sm:flex-row sm:items-center">
      <EUFlag className="h-12 w-auto shrink-0 rounded-[3px] shadow-[0_2px_10px_rgba(0,0,0,0.4)]" />
      <div>
        <p className="m-0 text-sm font-semibold text-ink">
          Με τη συγχρηματοδότηση της Ευρωπαϊκής Ένωσης
        </p>
        <p className="m-0 mt-1 text-xs leading-relaxed text-ink-muted">
          Ευρωπαϊκό Γεωργικό Ταμείο Εγγυήσεων (ΕΓΤΕ) και Ευρωπαϊκό Γεωργικό Ταμείο Αγροτικής
          Ανάπτυξης (ΕΓΤΑΑ). Στρατηγικό Σχέδιο ΚΑΠ 2023–2027 — Καν. (ΕΕ) 2021/2115 και 2021/2116.
        </p>
      </div>
    </div>
  )
}

/** Πλήρες footer για δημόσιες σελίδες (Landing). */
export function SiteFooter() {
  return (
    <footer className="relative z-10 border-t border-[var(--border)] bg-[#060912]">
      <div className="mx-auto max-w-6xl px-5 py-12 md:px-8">
        <div className="grid gap-10 lg:grid-cols-[1.4fr_1fr_1fr_1fr]">
          <div>
            <BrandLockup />
            <p className="mt-4 max-w-xs text-sm leading-relaxed text-ink-muted">
              Οργανισμός Πληρωμών και Ελέγχου Κοινοτικών Ενισχύσεων Προσανατολισμού και Εγγυήσεων.
              Νομικό Πρόσωπο Ιδιωτικού Δικαίου, εποπτευόμενο από το Υπουργείο Αγροτικής Ανάπτυξης και
              Τροφίμων.
            </p>
            <address className="mt-4 space-y-0.5 text-sm not-italic text-ink-muted">
              <p className="m-0">Δομοκού 5, 104 45 Αθήνα</p>
              <p className="m-0">Τηλεφωνικό κέντρο: 210 527 1300</p>
              <p className="m-0">Γραμμή Αγρότη: 1500</p>
              <p className="m-0">
                <a href="mailto:info@opekepe.gr" className="text-brand-bright hover:underline">
                  info@opekepe.gr
                </a>
              </p>
            </address>
          </div>

          <LinkList title="Η υπηρεσία" links={SERVICE_LINKS} />
          <LinkList title="Νομικά" links={LEGAL_LINKS} />

          <div>
            <h2 className="m-0 text-xs font-semibold uppercase tracking-wider text-ink-faint">
              Θεσμικό πλαίσιο
            </h2>
            <ul className="m-0 mt-3 list-none space-y-2 p-0 text-sm text-ink-muted">
              <li>Υπουργείο Αγροτικής Ανάπτυξης και Τροφίμων</li>
              <li>Κοινή Αγροτική Πολιτική 2023–2027</li>
              <li>Καν. (ΕΕ) 2021/2115 και 2021/2116</li>
              <li>
                <a
                  href="https://www.opekepe.gr"
                  className="inline-flex items-center gap-1 text-brand-bright hover:underline"
                >
                  www.opekepe.gr <ExternalLink size={12} />
                </a>
              </li>
            </ul>
          </div>
        </div>

        {/* Σήμανση ασφάλειας */}
        <div className="mt-10 flex flex-wrap gap-x-6 gap-y-3 border-t border-[var(--border)] pt-6">
          {TRUST.map(({ icon: Icon, label }) => (
            <span key={label} className="inline-flex items-center gap-2 text-xs text-ink-muted">
              <Icon size={15} className="text-brand" />
              {label}
            </span>
          ))}
        </div>

        <div className="mt-6">
          <EUBand />
        </div>

        <div className="mt-8 flex flex-col items-start justify-between gap-3 border-t border-[var(--border)] pt-6 text-xs text-ink-faint sm:flex-row sm:items-center">
          <p className="m-0">
            © {YEAR} ΟΠΕΚΕΠΕ · Ελληνική Δημοκρατία · Με την επιφύλαξη παντός δικαιώματος
          </p>
          <p className="m-0 font-mono">Πύλη Αγρότη v3.0 · Hyperledger Fabric</p>
        </div>
      </div>
    </footer>
  )
}

/** Λεπτό footer για τη συνδεδεμένη περιοχή (μέσα στο DApp). */
export function AppFooter() {
  return (
    <footer className="border-t border-[var(--border)] bg-[#070B14]/60 backdrop-blur-sm">
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-4 px-4 py-5 md:flex-row md:items-center md:justify-between md:px-6">
        <div className="flex items-center gap-3">
          <EUFlag className="h-7 w-auto shrink-0 rounded-[2px]" />
          <p className="m-0 max-w-md text-xs leading-snug text-ink-muted">
            Με τη συγχρηματοδότηση της Ευρωπαϊκής Ένωσης · Κοινή Αγροτική Πολιτική 2023–2027
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-ink-faint">
          <a href="#" className="hover:text-ink-muted">Όροι χρήσης</a>
          <a href="#" className="hover:text-ink-muted">Απόρρητο (ΓΚΠΔ)</a>
          <a href="#" className="hover:text-ink-muted">Προσβασιμότητα</a>
          <span className="font-mono">© {YEAR} ΟΠΕΚΕΠΕ</span>
        </div>
      </div>
    </footer>
  )
}

import { Link } from 'react-router-dom'
import { ShieldCheck, Lock, KeyRound, Server, ExternalLink } from 'lucide-react'
import { BrandLockup } from './Brand'
import { EUFlag } from './EUFlag'

const YEAR = new Date().getFullYear()

const SERVICE_LINKS = [
  { label: 'Οδηγός συμπλήρωσης αίτησης ενιαίας ενίσχυσης', path: '/help/guide' },
  { label: 'Συχνές ερωτήσεις', path: '/help/faq' },
  { label: 'Δικαιώματα ενίσχυσης', path: '/help/entitlements' },
  { label: 'Εγκύκλιοι και αποφάσεις', path: '/help/circulars' },
  { label: 'Κατάσταση συστήματος', path: '/help/status' },
]

const LEGAL_LINKS = [
  { label: 'Όροι χρήσης', path: '/legal/terms' },
  { label: 'Πολιτική απορρήτου (ΓΚΠΔ)', path: '/legal/privacy' },
  { label: 'Δήλωση προσβασιμότητας', path: '/legal/accessibility' },
  { label: 'Πολιτική cookies', path: '/legal/cookies' },
]

// Σήμανση ασφάλειας/τεχνολογίας — τι εγγυάται η υποδομή, σε απλά λόγια.
const TRUST = [
  { icon: Server, label: 'Ιδιωτικό δίκτυο Hyperledger Fabric' },
  { icon: KeyRound, label: 'Ψηφιακή υπογραφή X.509' },
  { icon: Lock, label: 'Κρυπτογράφηση TLS 1.3' },
  { icon: ShieldCheck, label: 'Συμμόρφωση ΓΚΠΔ 2016/679' },
]

function LinkList({ title, links }: { title: string; links: { label: string; path: string }[] }) {
  return (
    <nav aria-label={title}>
      <h2 className="m-0 text-xs font-semibold uppercase tracking-wider text-ink-faint">{title}</h2>
      <ul className="m-0 mt-3 list-none space-y-2 p-0">
        {links.map(({ label, path }) => (
          <li key={label}>
            <Link to={path} className="text-sm text-ink-muted transition-colors hover:text-ink">
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  )
}

/** Πλήρες footer για δημόσιες σελίδες (Landing). Συμπαγές, τεσσάρων στηλών. */
export function SiteFooter() {
  return (
    <footer className="relative z-10 border-t border-[var(--border)] bg-[#060912]">
      <div className="mx-auto max-w-6xl px-5 py-9 md:px-8">
        <div className="grid gap-8 md:grid-cols-2 lg:grid-cols-[1.5fr_1fr_1fr_1fr]">
          <div>
            <BrandLockup />
            <p className="mt-3 max-w-xs text-sm leading-relaxed text-ink-muted">
              Οργανισμός Πληρωμών και Ελέγχου Κοινοτικών Ενισχύσεων. ΝΠΙΔ εποπτευόμενο από το
              Υπουργείο Αγροτικής Ανάπτυξης και Τροφίμων.
            </p>
            <address className="mt-3 text-sm not-italic leading-relaxed text-ink-muted">
              Δομοκού 5, 104 45 Αθήνα · Τηλ. 210 527 1300 · Γραμμή Αγρότη 1500 ·{' '}
              <a href="mailto:info@opekepe.gr" className="text-brand-bright hover:underline">
                info@opekepe.gr
              </a>
            </address>
          </div>

          <LinkList title="Η υπηρεσία" links={SERVICE_LINKS} />
          <LinkList title="Νομικά" links={LEGAL_LINKS} />

          <div>
            <h2 className="m-0 text-xs font-semibold uppercase tracking-wider text-ink-faint">
              Θεσμικό πλαίσιο
            </h2>
            <ul className="m-0 mt-3 list-none space-y-2 p-0 text-sm text-ink-muted">
              <li>Υπ. Αγροτικής Ανάπτυξης και Τροφίμων</li>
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

        {/* Συγχρηματοδότηση ΕΕ + σήμανση ασφάλειας σε μία γραμμή */}
        <div className="mt-8 flex flex-col gap-5 border-t border-[var(--border)] pt-6 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex items-center gap-3">
            <EUFlag className="h-9 w-auto shrink-0 rounded-[2px]" />
            <p className="m-0 max-w-md text-xs leading-snug text-ink-muted">
              <span className="font-semibold text-ink">Με τη συγχρηματοδότηση της Ευρωπαϊκής Ένωσης</span>{' '}
              · ΕΓΤΕ και ΕΓΤΑΑ · Στρατηγικό Σχέδιο ΚΑΠ 2023–2027.
            </p>
          </div>
          <div className="flex flex-wrap gap-x-5 gap-y-2">
            {TRUST.map(({ icon: Icon, label }) => (
              <span key={label} className="inline-flex items-center gap-1.5 text-xs text-ink-muted">
                <Icon size={14} className="text-brand" />
                {label}
              </span>
            ))}
          </div>
        </div>

        <div className="mt-6 flex flex-col items-start justify-between gap-2 border-t border-[var(--border)] pt-5 text-xs text-ink-faint sm:flex-row sm:items-center">
          <p className="m-0">© {YEAR} ΟΠΕΚΕΠΕ · Ελληνική Δημοκρατία · Με την επιφύλαξη παντός δικαιώματος</p>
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
          <Link to="/legal/terms" className="hover:text-ink-muted">Όροι χρήσης</Link>
          <Link to="/legal/privacy" className="hover:text-ink-muted">Απόρρητο (ΓΚΠΔ)</Link>
          <Link to="/legal/accessibility" className="hover:text-ink-muted">Προσβασιμότητα</Link>
          <span className="font-mono">© {YEAR} ΟΠΕΚΕΠΕ</span>
        </div>
      </div>
    </footer>
  )
}

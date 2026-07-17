import { BookOpen, Wallet, FileText, PenTool, ShieldCheck, Link2, Sprout, AlertTriangle, ExternalLink } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { Alert } from '../components/ui/Alert'

const STEPS = [
  {
    icon: Wallet,
    title: 'Ταυτοποίηση με Taxisnet',
    text: 'Συνδέεστε με τους προσωπικούς σας κωδικούς Taxisnet. Η πλατφόρμα επιβεβαιώνει το ΑΦΜ σας απευθείας από την ΑΑΔΕ — δεν χρειάζεται να το πληκτρολογήσετε.',
  },
  {
    icon: ShieldCheck,
    title: 'Έκδοση ψηφιακής ταυτότητας',
    text: 'Στην πρώτη σας αίτηση, η επέκταση ΟΠΕΚΕΠΕ Wallet δημιουργεί ένα ζεύγος κρυπτογραφικών κλειδιών μέσα στη συσκευή σας και λαμβάνει ψηφιακό πιστοποιητικό X.509 από τη FarmersMSP.',
  },
  {
    icon: FileText,
    title: 'Δήλωση αγροτεμαχίων & καθεστώτων',
    text: 'Καταχωρείτε τα αγροτεμάχια, τις καλλιέργειες/χρήσεις γης και τα καθεστώτα ενίσχυσης που αφορούν τη γεωργική σας εκμετάλλευση για το τρέχον έτος.',
  },
  {
    icon: PenTool,
    title: 'Ψηφιακή υπογραφή',
    text: 'Υπογράφετε την αίτηση με το δικό σας ιδιωτικό κλειδί. Το κλειδί παραμένει στη συσκευή σας — ούτε ο ΟΠΕΚΕΠΕ, ούτε κανένας άλλος οργανισμός του δικτύου έχει ποτέ πρόσβαση σε αυτό.',
  },
  {
    icon: Sprout,
    title: 'Διοικητικοί & διασταυρωτικοί έλεγχοι',
    text: 'ΑΑΔΕ, Περιφέρειες και ΟΠΕΚΕΠΕ επαληθεύουν αυτόματα εκτάσεις, ιδιοκτησιακό καθεστώς και επιλεξιμότητα βάσει των στοιχείων που ήδη τηρούν.',
  },
  {
    icon: Link2,
    title: 'Καταγραφή στο μητρώο',
    text: 'Κάθε στάδιο της αίτησης αποκτά μοναδικό κωδικό συναλλαγής στο κατανεμημένο μητρώο. Μπορείτε να τον βλέπετε ανά πάσα στιγμή από «Οι αιτήσεις μου».',
  },
]

export default function GuideEAE() {
  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Οδηγός συμπλήρωσης αίτησης ενιαίας ενίσχυσης"
      breadcrumb={[{ label: 'Αρχική', path: '/' }, { label: 'Οδηγός ΕΑΕ' }]}
    >
      <div className="space-y-8">
        <PageHero
          icon={BookOpen}
          eyebrow="Η υπηρεσία"
          title="Οδηγός συμπλήρωσης αίτησης ενιαίας ενίσχυσης"
          lede="Η Ενιαία Αίτηση Ενίσχυσης (ΕΑΕ) είναι το βασικό διοικητικό εργαλείο του Ολοκληρωμένου Συστήματος Διαχείρισης και Ελέγχου (ΟΣΔΕ), μέσω του οποίου κάθε ενεργός γεωργός διεκδικεί τις άμεσες ενισχύσεις και τα μέτρα αγροτικής ανάπτυξης του Στρατηγικού Σχεδίου ΚΑΠ 2023–2027."
          tone="emerald"
        />

        <div className="glass rounded-2xl p-6 md:p-8">
          <h2 className="text-lg font-bold text-ink">Τι είναι η ΕΑΕ</h2>
          <p className="mt-2 max-w-3xl text-sm leading-relaxed text-ink-muted">
            Η ΕΑΕ υποβάλλεται μία φορά τον χρόνο και αποτελεί την επίσημη δήλωση των αγροτεμαχίων,
            των καλλιεργειών και των καθεστώτων ενίσχυσης μιας γεωργικής εκμετάλλευσης. Στηρίζεται
            στον{' '}
            <a
              href="https://eur-lex.europa.eu/legal-content/EL/TXT/?uri=CELEX:32021R2115"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-brand-bright hover:underline"
            >
              Καν. (ΕΕ) 2021/2115 <ExternalLink size={11} />
            </a>{' '}
            για τα στρατηγικά σχέδια της Κοινής Γεωργικής Πολιτικής και στον{' '}
            <a
              href="https://eur-lex.europa.eu/legal-content/EL/TXT/?uri=CELEX:32021R2116"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-brand-bright hover:underline"
            >
              Καν. (ΕΕ) 2021/2116 <ExternalLink size={11} />
            </a>{' '}
            για τη χρηματοδότηση, διαχείριση και παρακολούθησή της. Δικαίωμα υποβολής έχει κάθε
            «ενεργός γεωργός» — φυσικό ή νομικό πρόσωπο που ασκεί γεωργική δραστηριότητα σε
            εκτάσεις που νόμιμα κατέχει ή διαχειρίζεται.
          </p>
        </div>

        <div>
          <h2 className="text-lg font-bold text-ink">Τα 6 βήματα στην πλατφόρμα</h2>
          <p className="mt-1 text-sm text-ink-muted">
            Έτσι ακριβώς κινείται η αίτησή σας μέσα στο δίκτυο, από τη σύνδεση έως την καταγραφή.
          </p>
          <div className="mt-5 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {STEPS.map((s, i) => {
              const Icon = s.icon
              return (
                <div key={s.title} className="glass relative rounded-2xl p-5">
                  <span className="absolute right-4 top-4 font-mono text-sm font-bold text-ink-faint">
                    0{i + 1}
                  </span>
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-brand/25 bg-brand/10 text-brand">
                    <Icon size={18} />
                  </span>
                  <h3 className="mt-4 text-base font-bold text-ink">{s.title}</h3>
                  <p className="mt-1 text-sm leading-relaxed text-ink-muted">{s.text}</p>
                </div>
              )
            })}
          </div>
        </div>

        <div className="glass rounded-2xl p-6 md:p-8">
          <h2 className="text-lg font-bold text-ink">Προθεσμίες και διορθώσεις</h2>
          <p className="mt-2 max-w-3xl text-sm leading-relaxed text-ink-muted">
            Η ακριβής προθεσμία υποβολής ανακοινώνεται κάθε χρόνο με εγκύκλιο του ΟΠΕΚΕΠΕ και
            συνήθως τοποθετείται τον Μάιο, με δυνατότητα εκπρόθεσμης υποβολής και αναλογική μείωση
            έως τα τέλη Ιουνίου. Διορθώσεις σε ήδη υποβληθείσα αίτηση επιτρέπονται εντός ξεχωριστής
            προθεσμίας που ανακοινώνεται μεταγενέστερα. Οι επίκαιρες ημερομηνίες δημοσιεύονται στην
            ενότητα{' '}
            <a href="/help/circulars" className="text-brand-bright hover:underline">
              «Εγκύκλιοι και αποφάσεις»
            </a>{' '}
            και στην επίσημη ιστοσελίδα{' '}
            <a
              href="https://www.opekepe.gr"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-brand-bright hover:underline"
            >
              www.opekepe.gr <ExternalLink size={11} />
            </a>
            .
          </p>
        </div>

        <Alert variant="warning" title="Συνηθισμένα λάθη προς αποφυγή">
          <ul className="m-0 list-disc space-y-1 pl-4">
            <li>Δήλωση αγροτεμαχίων με λανθασμένα όρια ή εμβαδόν.</li>
            <li>Εκπρόθεσμη υποβολή χωρίς αίτημα παράτασης.</li>
            <li>Απώλεια πρόσβασης στη συσκευή όπου είναι εγκατεστημένο το πορτοφόλι υπογραφής.</li>
            <li>Μη επικαιροποιημένα στοιχεία τραπεζικού λογαριασμού (IBAN) ή επικοινωνίας.</li>
          </ul>
        </Alert>

        <div className="flex items-start gap-3 rounded-2xl border border-[var(--border)] bg-white/[0.02] p-5">
          <AlertTriangle size={16} className="mt-0.5 shrink-0 text-ink-faint" />
          <p className="m-0 text-xs leading-relaxed text-ink-faint">
            Ο παρών οδηγός έχει ενημερωτικό χαρακτήρα και συνοψίζει τη γενική διαδικασία. Για τη
            φετινή, δεσμευτική προθεσμία και τυχόν ειδικές οδηγίες, ανατρέξτε πάντα στην τρέχουσα
            εγκύκλιο του ΟΠΕΚΕΠΕ.
          </p>
        </div>
      </div>
    </OrgLayout>
  )
}

import { Accessibility as AccessibilityIcon, Eye, MousePointerClick, Brain, ShieldHalf, ExternalLink } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { LegalSection, LegalList } from '../components/content/LegalSection'
import { Alert } from '../components/ui/Alert'

const LAST_UPDATED = '17 Ιουλίου 2026'

const PRINCIPLES = [
  { icon: Eye, title: 'Αντιληπτικότητα', text: 'Το περιεχόμενο παρουσιάζεται με επαρκή αντίθεση χρωμάτων και δεν στηρίζεται μόνο στο χρώμα για τη μετάδοση πληροφορίας.' },
  { icon: MousePointerClick, title: 'Λειτουργικότητα', text: 'Όλες οι λειτουργίες είναι προσβάσιμες με πληκτρολόγιο, με ορατή ένδειξη εστίασης σε κάθε διαδραστικό στοιχείο.' },
  { icon: Brain, title: 'Κατανοησιμότητα', text: 'Σταθερή πλοήγηση, σαφείς ετικέτες και μηνύματα σφάλματος σε απλή γλώσσα σε κάθε φόρμα.' },
  { icon: ShieldHalf, title: 'Στιβαρότητα', text: 'Σημασιολογικά στοιχεία HTML και aria-labels ώστε το περιεχόμενο να ερμηνεύεται σωστά από τεχνολογίες υποβοήθησης.' },
]

export default function AccessibilityStatement() {
  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Δήλωση προσβασιμότητας"
      breadcrumb={[{ label: 'Αρχική', path: '/' }, { label: 'Δήλωση προσβασιμότητας' }]}
    >
      <div className="space-y-8">
        <PageHero
          icon={AccessibilityIcon}
          eyebrow="Νομικά"
          title="Δήλωση προσβασιμότητας"
          lede="Η Πύλη Αγρότη επιδιώκει να είναι προσβάσιμη σε κάθε χρήστη, ανεξαρτήτως ικανότητας ή τεχνολογίας πρόσβασης, σύμφωνα με τον Ν. 4727/2020 και το πρότυπο WCAG 2.1."
          tone="violet"
          meta={`Ημερομηνία κατάρτισης: ${LAST_UPDATED}`}
        />

        <div className="glass rounded-2xl p-6 md:p-10">
          <div className="space-y-7">
            <LegalSection n={1} title="Δέσμευση για προσβασιμότητα">
              <p>
                Ο ΟΠΕΚΕΠΕ δεσμεύεται να καθιστά την Πύλη Αγρότη προσβάσιμη, σύμφωνα με τον{' '}
                <strong>Ν. 4727/2020</strong> (ΦΕΚ Α΄184/23.09.2020), με τον οποίο ενσωματώθηκε στην
                ελληνική έννομη τάξη η Οδηγία (ΕΕ) 2016/2102 για την προσβασιμότητα των ιστότοπων
                και των εφαρμογών για φορητές συσκευές του δημόσιου τομέα. Στόχος μας είναι η
                συμμόρφωση με το πρότυπο <strong>WCAG 2.1, επίπεδο AA</strong>.
              </p>
            </LegalSection>

            <LegalSection n={2} title="Κατάσταση συμμόρφωσης">
              <p>
                Η παρούσα πλατφόρμα βρίσκεται σε <strong>μερική συμμόρφωση</strong> με το πρότυπο
                WCAG 2.1 επίπεδο AA. Ορισμένα τμήματα περιγράφονται στην ενότητα «Γνωστοί
                περιορισμοί» παρακάτω. Εργαζόμαστε συστηματικά για την πλήρη συμμόρφωση.
              </p>
            </LegalSection>

            <LegalSection n={3} title="Οι τέσσερις αρχές προσβασιμότητας">
              <p>Η σχεδίαση της υπηρεσίας ακολουθεί τις τέσσερις θεμελιώδεις αρχές του άρθρου 39:</p>
              <div className="mt-3 grid gap-3 sm:grid-cols-2">
                {PRINCIPLES.map((p) => (
                  <div key={p.title} className="rounded-xl border border-[var(--border)] bg-white/[0.02] p-4">
                    <div className="flex items-center gap-2">
                      <p.icon size={15} className="text-violet" />
                      <span className="text-sm font-semibold text-ink">{p.title}</span>
                    </div>
                    <p className="mt-1.5 text-xs leading-relaxed text-ink-muted">{p.text}</p>
                  </div>
                ))}
              </div>
            </LegalSection>

            <LegalSection n={4} title="Μέτρα προσβασιμότητας που εφαρμόζουμε ήδη">
              <LegalList
                items={[
                  <>Ορατή ένδειξη εστίασης (focus-visible) σε κάθε κουμπί, σύνδεσμο και πεδίο φόρμας, για πλοήγηση με πληκτρολόγιο.</>,
                  <>Σεβασμός στη ρύθμιση μειωμένης κίνησης του συστήματός σας (prefers-reduced-motion) — τα εφέ κίνησης απενεργοποιούνται αυτόματα όταν την έχετε ενεργή.</>,
                  <>Περιγραφικές ετικέτες (aria-label) σε εικονίδια και κουμπιά χωρίς ορατό κείμενο.</>,
                  <>Σημασιολογική δομή HTML (επικεφαλίδες, λίστες, ορόσημα) για σωστή ερμηνεία από αναγνώστες οθόνης.</>,
                  <>Στόχος αντίθεσης χρωμάτων τουλάχιστον 4,5:1 για κείμενο βασικού μεγέθους.</>,
                ]}
              />
            </LegalSection>

            <LegalSection n={5} title="Γνωστοί περιορισμοί">
              <p>
                Ορισμένα σύνθετα στοιχεία (π.χ. αναλυτικά γραφήματα ή πίνακες με μεγάλο όγκο
                δεδομένων) ενδέχεται να μην διαθέτουν ακόμη πλήρη εναλλακτική περιγραφή για
                αναγνώστες οθόνης. Βελτιώνουμε συνεχώς αυτά τα σημεία με βάση τα σχόλια των χρηστών.
              </p>
            </LegalSection>

            <LegalSection n={6} title="Εναλλακτικοί τρόποι εξυπηρέτησης">
              <p>
                Εάν αντιμετωπίζετε δυσκολία πρόσβασης σε κάποιο σημείο της υπηρεσίας, μπορείτε να
                απευθυνθείτε στη Γραμμή Αγρότη <strong>1500</strong>, στο τηλέφωνο{' '}
                <strong>210 527 1300</strong> ή στο{' '}
                <a href="mailto:info@opekepe.gr">info@opekepe.gr</a> για εξυπηρέτηση με άλλο μέσο.
              </p>
            </LegalSection>

            <LegalSection n={7} title="Υποβολή παρατηρήσεων">
              <p>
                Σύμφωνα με το άρθρο 45 του Ν. 4727/2020, μπορείτε να μας ενημερώσετε για τυχόν
                έλλειψη συμμόρφωσης ή να ζητήσετε πληροφορίες που λείπουν, στα στοιχεία επικοινωνίας
                της ενότητας 6. Απαντάμε εντός εύλογου χρονικού διαστήματος. Σε περίπτωση μη
                ικανοποιητικής απάντησης, έχετε δικαίωμα να απευθυνθείτε στον{' '}
                <a
                  href="https://www.synigoros.gr"
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1"
                >
                  Συνήγορο του Πολίτη <ExternalLink size={11} />
                </a>
                , τον φορέα παρακολούθησης της εφαρμογής του Ν. 4727/2020 στον δημόσιο τομέα.
              </p>
            </LegalSection>
          </div>
        </div>

        <Alert variant="info" title="Επανεξέταση δήλωσης">
          Η παρούσα δήλωση επανεξετάζεται σε ετήσια βάση ή όποτε πραγματοποιούνται ουσιώδεις
          αλλαγές στην πλατφόρμα.
        </Alert>
      </div>
    </OrgLayout>
  )
}

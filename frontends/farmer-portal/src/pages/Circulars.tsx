import { ScrollText, ExternalLink, CalendarClock, GitBranch, Users, FileCheck } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { Badge } from '../components/ui/Badge'

const REFERENCE_SOURCES = [
  {
    title: 'Εγκύκλιος 38671/11.06.2025',
    subtitle: 'Οδηγίες υποβολής Ενιαίας Αίτησης Ενίσχυσης έτους 2025',
    href: 'https://www.opekepe.gr/opekepe-organisation-gr/opekepe-e-services-gr/efarmoges-ypostiriksis-synallagon-me-ton-politi/eniaia-aitisi-enisxysis-2023-2027',
    tag: 'Ενδεικτικό παράδειγμα',
  },
  {
    title: 'Στρατηγικό Σχέδιο ΚΑΠ 2023–2027',
    subtitle: 'Υπουργείο Αγροτικής Ανάπτυξης και Τροφίμων — εγκεκριμένο κείμενο & εφαρμοστικές αποφάσεις',
    href: 'https://www.minagric.gr/for-farmer-2/stratigiko-sxedio-kap2023-2027',
    tag: 'Θεσμικό κείμενο',
  },
  {
    title: 'Ενιαία Αίτηση Ενίσχυσης — επίσημη σελίδα ΟΠΕΚΕΠΕ',
    subtitle: 'Τρέχουσες εγκύκλιοι, εγχειρίδια χρήσης και ανακοινώσεις ανά έτος',
    href: 'https://www.opekepe.gr',
    tag: 'Επίσημη πηγή',
  },
  {
    title: 'ΕΑΕ στο gov.gr',
    subtitle: 'Επίσημη περιγραφή της υπηρεσίας και οδηγίες πρόσβασης',
    href: 'https://www.gov.gr/upourgeia/upourgeio-agrotikes-anaptuxes-kai-trophimon/organismos-pleromon-kai-elegkhou-koinotikon-eniskhuseon-prosanatolismou-kai-eggueseon-opekepe/eae',
    tag: 'Επίσημη πηγή',
  },
]

const GOVERNANCE_FACTS = [
  {
    icon: Users,
    title: 'Πολιτική έγκρισης ανά έξυπνο συμβόλαιο',
    text: 'Κάθε chaincode του δικτύου φέρει δική του πολιτική έγκρισης (endorsement policy): ορίζει ρητά ποιοι οργανισμοί πρέπει να συναινέσουν πριν μια συναλλαγή θεωρηθεί έγκυρη και καταγραφεί.',
  },
  {
    icon: GitBranch,
    title: 'Αλλαγές διαμόρφωσης με συλλογική έγκριση',
    text: 'Οποιαδήποτε μεταβολή στη διαμόρφωση του καναλιού — π.χ. προσθήκη οργανισμού — απαιτεί έγκριση από τα υφιστάμενα μέλη πριν εφαρμοστεί.',
  },
  {
    icon: FileCheck,
    title: 'Ιχνηλάσιμη έκδοση κώδικα',
    text: 'Κάθε ενημέρωση της επιχειρησιακής λογικής (chaincode) φέρει αριθμό έκδοσης· ποιος κανόνας ίσχυε τη στιγμή μιας συναλλαγής παραμένει πάντα ελέγξιμο.',
  },
]

export default function Circulars() {
  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Εγκύκλιοι και αποφάσεις"
      breadcrumb={[{ label: 'Αρχική', path: '/' }, { label: 'Εγκύκλιοι και αποφάσεις' }]}
    >
      <div className="space-y-8">
        <PageHero
          icon={ScrollText}
          eyebrow="Η υπηρεσία"
          title="Εγκύκλιοι και αποφάσεις"
          lede="Οι εγκύκλιοι και οι εφαρμοστικές αποφάσεις εξειδικεύουν κάθε χρόνο τη νομοθεσία της ΚΑΠ σε πρακτικές οδηγίες: προθεσμίες, δικαιολογητικά και ειδικές περιπτώσεις. Εδώ θα βρείτε τις επίσημες πηγές αναφοράς."
          tone="chain"
        />

        <div>
          <h2 className="text-lg font-bold text-ink">Επίσημες πηγές αναφοράς</h2>
          <p className="mt-1 max-w-3xl text-sm text-ink-muted">
            Ο ΟΠΕΚΕΠΕ δημοσιεύει νέα εγκύκλιο για την ΕΑΕ κάθε έτος. Παρακάτω δίνουμε ένα πρόσφατο
            παράδειγμα και τους επίσημους προορισμούς όπου δημοσιεύεται πάντα η τρέχουσα εγκύκλιος.
          </p>
          <div className="mt-4 grid gap-3">
            {REFERENCE_SOURCES.map((s) => (
              <a
                key={s.title}
                href={s.href}
                target="_blank"
                rel="noreferrer"
                className="glass group flex items-center justify-between gap-4 rounded-2xl p-5 transition-all duration-200 [transition-timing-function:var(--ease-out-quart)] hover:-translate-y-0.5 hover:border-[var(--border-strong)]"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <span className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-chain/25 bg-chain/10 text-chain">
                    <CalendarClock size={16} />
                  </span>
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="m-0 text-sm font-bold text-ink">{s.title}</p>
                      <Badge variant={s.tag === 'Ενδεικτικό παράδειγμα' ? 'yellow' : 'blue'} size="sm">
                        {s.tag}
                      </Badge>
                    </div>
                    <p className="m-0 mt-0.5 text-xs text-ink-muted">{s.subtitle}</p>
                  </div>
                </div>
                <ExternalLink size={15} className="shrink-0 text-ink-faint group-hover:text-ink-muted" />
              </a>
            ))}
          </div>
        </div>

        <div>
          <h2 className="text-lg font-bold text-ink">Πώς καταγράφονται αποφάσεις σε αυτό το δίκτυο</h2>
          <p className="mt-1 max-w-3xl text-sm text-ink-muted">
            Πέρα από τις διοικητικές εγκυκλίους, το ίδιο το δίκτυο Hyperledger Fabric έχει δικό του
            μηχανισμό διακυβέρνησης για κάθε τεχνική απόφαση που επηρεάζει την επεξεργασία των
            αιτήσεών σας.
          </p>
          <div className="mt-4 grid gap-4 md:grid-cols-3">
            {GOVERNANCE_FACTS.map((f) => {
              const Icon = f.icon
              return (
                <div key={f.title} className="glass rounded-2xl p-5">
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-chain/25 bg-chain/10 text-chain">
                    <Icon size={18} />
                  </span>
                  <h3 className="mt-4 text-base font-bold text-ink">{f.title}</h3>
                  <p className="mt-1 text-sm leading-relaxed text-ink-muted">{f.text}</p>
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

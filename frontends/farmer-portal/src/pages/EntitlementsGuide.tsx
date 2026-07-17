import { useNavigate } from 'react-router-dom'
import { Scale, Coins, Landmark, Sprout, Users2, ArrowRight, Link2 } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { Stat } from '../components/ui/Stat'
import { useAuthStore } from '../store/auth'

const PILLARS = [
  {
    icon: Coins,
    label: 'Πυλώνας Ι — Άμεσες ενισχύσεις',
    value: '≈8,70 δισ. €',
    accent: 'emerald' as const,
    text: 'Χρηματοδοτείται από το Ευρωπαϊκό Γεωργικό Ταμείο Εγγυήσεων (ΕΓΤΕ). Περιλαμβάνει τη βασική ενίσχυση εισοδήματος, την αναδιανεμητική ενίσχυση, τα οικολογικά σχήματα και τις συνδεδεμένες ενισχύσεις.',
  },
  {
    icon: Landmark,
    label: 'Πυλώνας ΙΙ — Αγροτική ανάπτυξη',
    value: '≈3,64 δισ. €',
    accent: 'chain' as const,
    text: 'Χρηματοδοτείται από το Ευρωπαϊκό Γεωργικό Ταμείο Αγροτικής Ανάπτυξης (ΕΓΤΑΑ). Καλύπτει γεωργοπεριβαλλοντικά μέτρα, εξισωτική αποζημίωση και επενδυτική στήριξη.',
  },
]

const ENTITLEMENT_FACTS = [
  {
    icon: Scale,
    title: '1 δικαίωμα = 1 επιλέξιμο εκτάριο',
    text: 'Ο αριθμός δικαιωμάτων που κατέχετε καθορίζει το ανώτατο εμβαδόν για το οποίο μπορείτε να λάβετε τη βασική ενίσχυση εισοδήματος για βιωσιμότητα.',
  },
  {
    icon: Sprout,
    title: 'Ενεργοποιούνται κάθε χρόνο',
    text: 'Ένα δικαίωμα δεν πληρώνεται μόνο του — ενεργοποιείται όταν το συνδυάσετε με ισάριθμο επιλέξιμο εκτάριο στην Ενιαία Αίτηση Ενίσχυσης του έτους.',
  },
  {
    icon: Users2,
    title: 'Μεταβιβάζονται μεταξύ γεωργών',
    text: 'Μπορούν να μεταβιβαστούν, να εκμισθωθούν ή να κληρονομηθούν, εντός των ορίων και της διαδικασίας που προβλέπει το Στρατηγικό Σχέδιο ΚΑΠ.',
  },
]

export default function EntitlementsGuide() {
  const navigate = useNavigate()
  const { sessionActive } = useAuthStore()

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Δικαιώματα ενίσχυσης"
      breadcrumb={[{ label: 'Αρχική', path: '/' }, { label: 'Δικαιώματα ενίσχυσης' }]}
    >
      <div className="space-y-8">
        <PageHero
          icon={Scale}
          eyebrow="Η υπηρεσία"
          title="Δικαιώματα ενίσχυσης"
          lede="Τα δικαιώματα ενίσχυσης είναι ο πυρήνας της βασικής ενίσχυσης εισοδήματος στο πλαίσιο του Στρατηγικού Σχεδίου ΚΑΠ 2023–2027. Εδώ εξηγούμε τι είναι, πώς προκύπτουν και πώς εμφανίζονται στον λογαριασμό σας."
          tone="violet"
        />

        <div>
          <h2 className="text-lg font-bold text-ink">Δύο πυλώνες χρηματοδότησης</h2>
          <p className="mt-1 max-w-3xl text-sm text-ink-muted">
            Το ελληνικό Στρατηγικό Σχέδιο ΚΑΠ 2023–2027 εγκρίθηκε από την Ευρωπαϊκή Επιτροπή στις
            21.11.2022 με συνολικό προϋπολογισμό περίπου 13,4 δισ. €, κατανεμημένο σε δύο πυλώνες.
          </p>
          <div className="mt-4 grid gap-4 md:grid-cols-2">
            {PILLARS.map((p) => (
              <Stat key={p.label} label={p.label} value={p.value} icon={<p.icon size={18} />} accent={p.accent} size="lg" />
            ))}
          </div>
          <p className="mt-4 max-w-3xl text-xs leading-relaxed text-ink-faint">
            Πηγή: εγκεκριμένο Στρατηγικό Σχέδιο ΚΑΠ 2023–2027 της Ελλάδας, Υπουργείο Αγροτικής
            Ανάπτυξης και Τροφίμων· Καν. (ΕΕ) 2021/2115.
          </p>
        </div>

        <div>
          <h2 className="text-lg font-bold text-ink">Τι είναι ένα «δικαίωμα ενίσχυσης»</h2>
          <div className="mt-4 grid gap-4 md:grid-cols-3">
            {ENTITLEMENT_FACTS.map((f) => {
              const Icon = f.icon
              return (
                <div key={f.title} className="glass rounded-2xl p-5">
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-violet/25 bg-violet/10 text-violet">
                    <Icon size={18} />
                  </span>
                  <h3 className="mt-4 text-base font-bold text-ink">{f.title}</h3>
                  <p className="mt-1 text-sm leading-relaxed text-ink-muted">{f.text}</p>
                </div>
              )
            })}
          </div>
        </div>

        <div className="glass rounded-2xl p-6 md:p-8">
          <h2 className="text-lg font-bold text-ink">Πρόσθετες ενισχύσεις που συνδέονται με τα δικαιώματά σας</h2>
          <ul className="mt-3 max-w-3xl list-none space-y-2.5 text-sm leading-relaxed text-ink-muted">
            <li className="flex gap-2.5">
              <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-brand" aria-hidden="true" />
              <span>
                <strong className="font-semibold text-ink">Ενίσχυση νέων γεωργών</strong> — συμπληρωματικά
                70 €/εκτάριο, για έως 5 έτη, σε γεωργούς έως 40 ετών που εγκαθίστανται για πρώτη
                φορά.
              </span>
            </li>
            <li className="flex gap-2.5">
              <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-brand" aria-hidden="true" />
              <span>
                <strong className="font-semibold text-ink">Οικολογικά σχήματα (eco-schemes)</strong> —
                προαιρετική πρόσθετη ενίσχυση για πρακτικές όπως ανθεκτικές ποικιλίες, περιοχές
                οικολογικής εστίασης και βελτιωμένη φυτοκάλυψη.
              </span>
            </li>
            <li className="flex gap-2.5">
              <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-brand" aria-hidden="true" />
              <span>
                <strong className="font-semibold text-ink">Συνδεδεμένη στήριξη</strong> — στοχευμένη
                ενίσχυση για συγκεκριμένους τομείς και καλλιέργειες που αντιμετωπίζουν δυσκολίες
                βιωσιμότητας.
              </span>
            </li>
          </ul>
        </div>

        <div className="glass-strong relative overflow-hidden rounded-2xl p-6 md:p-8">
          <div className="flex flex-col items-start gap-5 md:flex-row md:items-center md:justify-between">
            <div className="flex items-start gap-3">
              <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-chain/25 bg-chain/10 text-chain">
                <Link2 size={18} />
              </span>
              <div>
                <h3 className="text-base font-bold text-ink">Τα δικαιώματά σας σε αυτή την πλατφόρμα</h3>
                <p className="mt-1 max-w-xl text-sm leading-relaxed text-ink-muted">
                  Η οθόνη «Τα δικαιώματά μου» δείχνει το τρέχον απόθεμα δικαιωμάτων σας. Όταν ζητάτε
                  εκχώρηση δικαιωμάτων προς ή από άλλον παραγωγό, η μεταβίβαση χρειάζεται την
                  ψηφιακή υπογραφή και των δύο πλευρών πριν καταγραφεί οριστικά στο μητρώο — καμία
                  μεταβίβαση δεν μπορεί να γίνει μονομερώς.
                </p>
              </div>
            </div>
            <button
              onClick={() => navigate(sessionActive ? '/entitlements' : '/')}
              className="inline-flex shrink-0 items-center gap-2 rounded-xl bg-brand px-5 py-3 text-sm font-bold text-[#04150E] transition-all hover:bg-brand-bright"
            >
              {sessionActive ? 'Τα δικαιώματά μου' : 'Είσοδος στην πλατφόρμα'}
              <ArrowRight size={16} />
            </button>
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

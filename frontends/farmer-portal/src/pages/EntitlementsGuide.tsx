import { useNavigate } from 'react-router-dom'
import { Scale, Coins, Landmark, Sprout, Users2, ArrowRight, Link2, ScrollText, ShieldCheck, Ruler, UserRound, Layers } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { Stat } from '../components/ui/Stat'
import { Badge } from '../components/ui/Badge'
import { PolicyStatusNotice } from '../components/shared/PolicyStatusNotice'
import { useAuthStore } from '../store/auth'
import { useActivePolicy } from '../api/farmer'
import { fmtDate, fmtHa, fmtNum } from '../lib/format'
import { schemeMeta } from '../lib/schemeEstimate'
import type { SchemeMeta } from '../lib/schemeEstimate'

/** Ακέραια ευρώ (χωρίς δεκαδικά) — π.χ. 210 € · 100.000 €. */
const fmtEUR0 = (n: number) =>
  new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
/** Κλάσμα → ποσοστό: 0,25 → 25%. */
const fmtPct = (f: number) => `${Math.round(f * 100)}%`

/** Σύντομη περιγραφή καθεστώτος από τις τιμές που πράγματι πληρώνουν (βλ. schemeMeta). */
function schemeMetaLabel(m: SchemeMeta): string {
  const parts: string[] = []
  if (m.perHectare) parts.push(`${fmtEUR0(m.perHectare)}/εκτάριο`)
  if (m.bonusPercent) parts.push(`+${m.bonusPercent}%`)
  if (m.maxHectares) parts.push(`έως ${fmtNum(m.maxHectares)} ha`)
  if (m.maxPaymentEuros) parts.push(`ανώτατο ${fmtEUR0(m.maxPaymentEuros)}`)
  return parts.join(' · ')
}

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
  const { data: policy } = useActivePolicy()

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

        {/* Ενεργή πολιτική ΚΑΠ — διαβάζεται ζωντανά από το ledger (ό,τι όρισαν ΟΠΕΚΕΠΕ &
            Υπουργείο). Οι τιμές ΔΕΝ είναι hardcoded: μια αλλαγή έκδοσης στο portal του
            ΟΠΕΚΕΠΕ εμφανίζεται εδώ αυτόματα στο επόμενο poll. */}
        {policy && (
          <div className="glass-strong rounded-2xl p-6 md:p-8">
            <div className="flex flex-wrap items-center gap-3">
              <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-brand/25 bg-brand/10 text-brand">
                <ScrollText size={18} />
              </span>
              <div className="min-w-0">
                <h2 className="text-lg font-bold text-ink">Ενεργή πολιτική ΚΑΠ</h2>
                <p className="mt-0.5 text-sm text-ink-muted">
                  Οι τρέχοντες κανόνες επιλεξιμότητας και αξίας δικαιωμάτων, όπως ισχύουν αυτή τη
                  στιγμή στο μητρώο.
                </p>
              </div>
              <span className="ml-auto shrink-0">
                {/* Το χρώμα της ετικέτας ακολουθεί την πραγματική κατάσταση: πράσινο μόνο
                    όταν οι κανόνες ήρθαν ζωντανά από το μητρώο ΚΑΙ είναι σε ισχύ. */}
                <Badge
                  variant={
                    policy.timeValidity && policy.timeValidity !== 'ACTIVE'
                      ? 'red'
                      : policy.isLive === false
                        ? 'yellow'
                        : 'green'
                  }
                  dot
                >
                  Έκδοση {policy.version}
                </Badge>
              </span>
            </div>

            <p className="mt-3 text-xs text-ink-faint">
              Ισχύς: {fmtDate(policy.effectiveDate)} — {fmtDate(policy.expiryDate)}
              {policy.updatedAt ? ` · Τελευταία ενημέρωση ${fmtDate(policy.updatedAt)}` : ''}
            </p>

            <PolicyStatusNotice policy={policy} className="mt-4" />

            <div className="mt-5 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <Stat
                label="Βασική αξία ανά εκτάριο"
                value={fmtEUR0(policy.entitlementRules.baseValuePerHectare)}
                icon={<Coins size={18} />}
                accent="chain"
                size="sm"
              />
              <Stat
                label="Προσαύξηση νέων γεωργών"
                value={fmtPct(policy.entitlementRules.youngFarmerBonusFactor)}
                icon={<Sprout size={18} />}
                accent="emerald"
                size="sm"
              />
              <Stat
                label="Μέγ. δικαιώματα ανά αγρότη"
                value={fmtNum(policy.entitlementRules.maxEntitlementsPerFarmer)}
                icon={<Scale size={18} />}
                accent="violet"
                size="sm"
              />
              <Stat
                label="Ελάχιστη επιλέξιμη έκταση"
                value={fmtHa(policy.eligibility.minHectares)}
                icon={<Ruler size={18} />}
                accent="emerald"
                size="sm"
              />
              <Stat
                label="Ελάχιστη ηλικία"
                value={`${fmtNum(policy.eligibility.minAge)} ετών`}
                icon={<UserRound size={18} />}
                accent="chain"
                size="sm"
              />
              <Stat
                label="Όριο κλιμάκωσης (έγκριση Υπουργείου)"
                value={fmtEUR0(policy.escalation.thresholdEuros)}
                icon={<Landmark size={18} />}
                accent="amber"
                size="sm"
              />
            </div>

            <div className="mt-6">
              <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-ink-muted">
                Κλίμακα ποινών (διαφορά δηλωθείσας — επαληθευμένης έκτασης)
              </p>
              <div className="flex flex-wrap gap-2">
                {policy.penaltyRules.map((r, i) => (
                  <span
                    key={i}
                    className="rounded-lg border border-[var(--border)] bg-white/[0.03] px-2.5 py-1 text-xs text-ink-muted"
                  >
                    ≤ {fmtPct(r.maxDiffPercent)} →{' '}
                    {r.penaltyFactor === -1 ? (
                      <span className="font-semibold text-rose">αποκλεισμός</span>
                    ) : r.penaltyFactor === 0 ? (
                      <span className="font-semibold text-brand">καμία</span>
                    ) : (
                      <span className="font-semibold text-amber">−{fmtPct(r.penaltyFactor)}</span>
                    )}
                  </span>
                ))}
              </div>
            </div>

            {Object.keys(policy.paymentSchemes ?? {}).length > 0 && (
              <div className="mt-6">
                <p className="mb-2 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-ink-muted">
                  <Layers size={13} /> Καθεστώτα ενίσχυσης ({fmtNum(Object.keys(policy.paymentSchemes).length)})
                </p>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  {Object.entries(policy.paymentSchemes).map(([key, ps]) => (
                    <div
                      key={key}
                      className="flex min-w-0 items-start justify-between gap-3 rounded-xl border border-[var(--border)] bg-white/[0.02] px-3 py-2"
                    >
                      <div className="min-w-0">
                        <p className="m-0 truncate text-sm font-semibold text-ink">{ps.name || key}</p>
                        {schemeMetaLabel(schemeMeta(key, ps, policy)) && (
                          <p className="m-0 mt-0.5 text-xs text-ink-muted">
                            {schemeMetaLabel(schemeMeta(key, ps, policy))}
                          </p>
                        )}
                      </div>
                      <span className="shrink-0 rounded-md border border-[var(--border)] bg-white/[0.03] px-1.5 py-0.5 font-mono text-[11px] text-ink-faint">
                        {key}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            <p className="mt-5 flex items-center gap-2 text-xs text-ink-faint">
              <ShieldCheck size={14} className="shrink-0 text-chain" />
              Οι τιμές διαβάζονται ζωντανά από το blockchain — κάθε αλλαγή που συνυπογράφουν ΟΠΕΚΕΠΕ
              και Υπουργείο εμφανίζεται εδώ αυτόματα, χωρίς ενημέρωση της εφαρμογής.
            </p>
          </div>
        )}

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

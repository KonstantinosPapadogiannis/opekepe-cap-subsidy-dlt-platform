import { useNavigate } from 'react-router-dom'
import { MapPin, Sprout, Award, Plus, Coins, Wallet, Clock, FileText, ShieldCheck, Pencil, CalendarClock, XCircle, Info } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { Stat } from '../components/ui/Stat'
import { VerificationBadge } from '../components/web3/Verification'
import { useAuthStore } from '../store/auth'
import { useEntitlements, useFarmer, useFarmerParcels, useEntitlementCampaign, useEntitlementRequestDetail, useActivePolicy, KAP_PERIOD } from '../api/farmer'
import { PageSpinner } from '../components/ui/Spinner'
import { useSessionBlocked } from '../components/shared/describeSessionBlocker'
import { PolicyStatusNotice } from '../components/shared/PolicyStatusNotice'
import { fmtDateLong, fmtDeadline, fmtEUR, fmtHa, fmtHaExact, fmtNum } from '../lib/format'
import { rejectionMessage } from '../lib/rejection'
import { entitlementAreaNote } from '../lib/entitlementArea'

const BREADCRUMB = [
  { label: 'Επισκόπηση', path: '/dashboard' },
  { label: 'Τα δικαιώματά μου' },
]

const LAND_USE_LABELS: Record<string, string> = { AC: 'Αρόσιμη γη', PC: 'Μόνιμες καλλιέργειες', PG: 'Μόνιμοι βοσκότοποι' }

/** Κωδικοί κατηγορίας γης (ΛΠΙΣ/Περιφέρεια) → ανθρώπινη ελληνική ετικέτα. */
const LAND_CATEGORY_LABELS: Record<string, string> = {
  ARABLE_RAINFED: 'Αροτραία ξηρική',
  ARABLE_IRRIGATED: 'Αροτραία αρδευόμενη',
  PERMANENT_CROP: 'Μόνιμη καλλιέργεια',
  PASTURE: 'Βοσκότοπος',
}
function landCategoryLabel(code: string): string {
  return LAND_CATEGORY_LABELS[code] ?? (code ? code.replace(/_/g, ' ').toLowerCase() : 'Καλλιεργήσιμη έκταση')
}

/** Κανονικοποιεί τις πραγματικές GeoJSON [lon,lat] κορυφές στο 0–100 viewBox
 *  (bounding-box fit, με flip του lat ώστε ο βορράς να δείχνει πάνω). */
function normalizePolygon(coords: [number, number][]): string {
  if (!Array.isArray(coords) || coords.length < 3) return ''
  const lons = coords.map((c) => c[0])
  const lats = coords.map((c) => c[1])
  const minX = Math.min(...lons), maxX = Math.max(...lons)
  const minY = Math.min(...lats), maxY = Math.max(...lats)
  const w = maxX - minX || 1
  const h = maxY - minY || 1
  const pad = 16
  return coords
    .map(([lon, lat]) => {
      const x = pad + ((lon - minX) / w) * (100 - 2 * pad)
      const y = pad + ((maxY - lat) / h) * (100 - 2 * pad) // βορράς πάνω
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
}

/** «Χάρτης» αγροτεμαχίου από ΠΡΑΓΜΑΤΙΚΕΣ συντεταγμένες. Στο hover το πολύγωνο
 *  περιστρέφεται/μεγεθύνεται απαλά (μόνο transform → compositor thread). */
function ParcelMap({ coordinates }: { coordinates: [number, number][] }) {
  const pts = normalizePolygon(coordinates)
  return (
    <div className="grid-pattern relative h-24 overflow-hidden rounded-xl border border-[var(--border)] bg-white/[0.02]">
      <svg
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        className="absolute inset-0 h-full w-full origin-center transition-transform duration-500 ease-out will-change-transform group-hover:scale-110 group-hover:rotate-[6deg] motion-reduce:transform-none motion-reduce:transition-none"
      >
        {pts ? (
          <polygon
            points={pts}
            fill="rgba(16,185,129,0.14)"
            stroke="#34D399"
            strokeWidth="1.2"
            vectorEffect="non-scaling-stroke"
          />
        ) : (
          <circle cx="50" cy="50" r="4" fill="#34D399" opacity="0.5" />
        )}
      </svg>
      <span className="absolute right-2 top-2">
        <MapPin size={14} className="text-brand" />
      </span>
    </div>
  )
}

export default function Entitlements() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? 'FARMER-001'
  const { data: entitlements, isLoading } = useEntitlements(effectiveFarmerId)
  const { data: farmer } = useFarmer(effectiveFarmerId)
  const { data: parcels = [], isLoading: parcelsLoading } = useFarmerParcels(effectiveFarmerId)
  const { data: campaign, isLoading: campLoading } = useEntitlementCampaign()
  const { data: existingReq, isLoading: reqLoading } = useEntitlementRequestDetail(effectiveFarmerId)
  const { data: policy } = useActivePolicy()
  const blocked = useSessionBlocked()

  // Ένα spinner υπόσχεται ότι κάτι έρχεται. Όταν λείπει η απόδειξη ταυτότητας
  // (κλειδωμένο/παλιό wallet) ΤΙΠΟΤΑ δεν έρχεται: κάθε ανάγνωση θα παίρνει 401 όσο
  // κι αν περιμένει ο αγρότης. Εκεί περνάμε στο κανονικό περιεχόμενο, όπου το
  // SessionBlockedNotice του κελύφους εξηγεί τι φταίει και τι να κάνει — αντί για
  // το ατέρμονο «Φόρτωση δεδομένων…» που δεν έλεγε ποτέ τίποτα.
  if (!blocked && (isLoading || campLoading || reqLoading))
    return (
      <OrgLayout orgId="farmer" pageTitle="Τα δικαιώματά μου">
        <PageSpinner />
      </OrgLayout>
    )

  if (!entitlements) {
    // Server truth: υπάρχει υποβεβλημένη αίτηση; είναι ακόμη ανοιχτό το παράθυρο;
    const hasRequest = !!existingReq && existingReq.parcels.length > 0
    const windowOpen = campaign?.status === 'OPEN'
    const rejected = existingReq?.status === 'REJECTED'
    const excluded = existingReq?.excluded === true // πλήρης αποκλεισμός → 0 δικαιώματα
    // ΛΠ-09 — ο αποκλεισμός έχει πλέον ΔΥΟ αιτίες. Κενό exclusionCode σημαίνει κατανομή
    // προγενέστερη του πεδίου, οπότε η αιτία είναι η υπερ-δήλωση (η μόνη που υπήρχε).
    const belowMinArea = excluded && existingReq?.exclusionCode === 'AREA_BELOW_MINIMUM'
    const overDeclared = excluded && !belowMinArea
    // Ξεχωριστό κλιμάκιο ποινής: 100% μείωση (π.χ. απόκλιση 20–50%) χωρίς να φτάνει στο
    // κατώφλι πλήρους αποκλεισμού του policy — ίδιο αποτέλεσμα (0 δικαιώματα), status
    // COMPLETED κανονικά. Χωρίς αυτό το κλαδί η αίτηση έμενε μόνιμα «pending» (η
    // `excluded` σημαία παραμένει false), αφού το allocatedCount:0 παραλείπεται από το
    // JSON (omitempty) και δεν υπάρχει άλλο τερματικό σήμα στο UI.
    const fullyPenalized = !excluded && (existingReq?.penaltyFraction ?? 0) >= 1
    const noEntitlements = excluded || fullyPenalized
    const editable = hasRequest && windowOpen && !rejected && !noEntitlements // επεξεργασία όσο η προθεσμία ανοιχτή
    const pending = hasRequest && !windowOpen && !rejected && !noEntitlements // προθεσμία έκλεισε → υπό έλεγχο
    const failed = rejected || noEntitlements // αρνητικό τελικό αποτέλεσμα
    const rejectionMsg = rejectionMessage(existingReq?.rejectionCode, existingReq?.rejectionReason)
    const overDeclMsg = `Δηλώσατε ${fmtHa(existingReq?.declaredHa ?? 0)} ενώ επιβεβαιώθηκαν ${fmtHa(existingReq?.officialHa ?? 0)} από το ΛΠΙΣ (απόκλιση ${Math.round((existingReq?.hectareDiffPct ?? 0) * 100)}%). Λόγω της υπερβολικής υπερ-δήλωσης η αίτηση αποκλείστηκε — δεν χορηγήθηκαν δικαιώματα (Καν. (ΕΕ) 640/2014, άρ. 19).`
    const fullyPenalizedMsg = `Δηλώσατε ${fmtHa(existingReq?.declaredHa ?? 0)} ενώ επιβεβαιώθηκαν ${fmtHa(existingReq?.officialHa ?? 0)} από το ΛΠΙΣ (απόκλιση ${Math.round((existingReq?.hectareDiffPct ?? 0) * 100)}%). Η απόκλιση αυτή επιφέρει ποινή 100% επί των δικαιωμάτων (Καν. (ΕΕ) 640/2014, άρ. 19) — δεν χορηγήθηκαν δικαιώματα για την περίοδο ΚΑΠ, αν και η αίτηση δεν αποκλείστηκε πλήρως.`
    // ΛΠ-09 — πολύ μικρή έκταση. Καμία σχέση με υπερ-δήλωση: ο αγρότης δήλωσε σωστά,
    // απλώς η επιλέξιμη έκτασή του δεν φτάνει το κατώφλι της πολιτικής.
    const minHa = policy?.eligibility.minHectares
    const belowMinAreaMsg = `Η επιλέξιμη έκτασή σας (${fmtHa(Math.min(existingReq?.declaredHa ?? 0, existingReq?.officialHa ?? 0))}) είναι μικρότερη από την ελάχιστη${minHa ? ` των ${fmtHa(minHa)}` : ''} που ορίζει η ενεργή πολιτική ΚΑΠ${policy?.version ? ` ${policy.version}` : ''} για τη χορήγηση δικαιωμάτων. Δεν πρόκειται για ποινή: δεν υπήρξε απόκλιση στη δήλωσή σας.`

    // Τίτλος και κείμενο της έκβασης, σε ένα σημείο: οι αιτίες μιας αρνητικής έκβασης
    // είναι πλέον τέσσερις και μια φωλιασμένη αλυσίδα ternary στο JSX γινόταν αδιάβαστη.
    let outcomeTitle = 'Δεν έχουν εκδοθεί δικαιώματα ακόμη'
    let outcomeText =
      'Τα δικαιώματα ενίσχυσης χορηγούνται μία φορά ανά περίοδο ΚΑΠ, με βάση τις επιλέξιμες εκτάσεις σας — και είναι απαραίτητα για τη Βασική Εισοδηματική Στήριξη (BISS) της Ενιαίας Αίτησης Ενίσχυσης.'
    if (rejected) {
      outcomeTitle = 'Η αίτηση δικαιωμάτων σας απορρίφθηκε'
      outcomeText = rejectionMsg
    } else if (belowMinArea) {
      outcomeTitle = 'Δεν χορηγήθηκαν δικαιώματα (έκταση κάτω από το ελάχιστο)'
      outcomeText = belowMinAreaMsg
    } else if (overDeclared) {
      outcomeTitle = 'Δεν χορηγήθηκαν δικαιώματα (υπέρβαση δηλωθέντων)'
      outcomeText = overDeclMsg
    } else if (fullyPenalized) {
      outcomeTitle = 'Δεν χορηγήθηκαν δικαιώματα (ποινή 100%)'
      outcomeText = fullyPenalizedMsg
    } else if (editable) {
      outcomeTitle = 'Η αίτηση δικαιωμάτων υποβλήθηκε'
      outcomeText =
        'Όσο η προθεσμία είναι ανοιχτή μπορείτε να προσθέσετε, να αφαιρέσετε ή να τροποποιήσετε τα αγροτεμάχια. Μόλις κλείσει η προθεσμία ξεκινούν οι έλεγχοι (ΑΑΔΕ, Περιφέρεια, ΛΠΙΣ).'
    } else if (pending) {
      outcomeTitle = 'Η αίτηση δικαιωμάτων σας εξετάζεται'
      outcomeText =
        'Η προθεσμία έκλεισε και η αίτησή σας βρίσκεται στους διασταυρωτικούς ελέγχους. Μόλις εκδοθούν τα δικαιώματα, θα εμφανιστούν εδώ και θα ενημερωθείτε με email.'
    }
    // Τα 3 στάδια μέχρι την πρώτη ενίσχυση — για να ξέρει ο αγρότης πού βρίσκεται.
    const steps = [
      {
        icon: FileText,
        title: 'Αίτηση χορήγησης δικαιωμάτων',
        text: 'Δηλώνετε τα επιλέξιμα αγροτεμάχιά σας και υπογράφετε ψηφιακά.',
      },
      {
        icon: ShieldCheck,
        title: 'Έλεγχοι & εθνική κατανομή',
        text: 'ΑΑΔΕ, Περιφέρεια και ΛΠΙΣ επαληθεύουν · το Υπουργείο κατανέμει.',
      },
      {
        icon: Sprout,
        title: 'Έκδοση & ενεργοποίηση με αίτηση ενιαίας ενίσχυσης',
        text: 'Τα δικαιώματα εκδίδονται και ενεργοποιούνται κάθε έτος με την αίτησή σας.',
      },
    ]
    return (
      <OrgLayout orgId="farmer" pageTitle="Τα δικαιώματά μου" breadcrumb={BREADCRUMB}>
        <div className="mx-auto max-w-3xl space-y-6">
          <div>
            <p className="m-0 text-sm text-ink-muted">Περίοδος ΚΑΠ {policy?.kapPeriod || KAP_PERIOD}</p>
            <h1 className="m-0 mt-1 text-2xl font-bold tracking-tight text-ink">Τα δικαιώματά μου</h1>
          </div>

          {/* ΛΠ-12/ΛΠ-10 — η σελίδα δείχνει νούμερα της πολιτικής (αξία δικαιώματος,
              προσαύξηση, όρια εκταρίων). Αν αυτά δεν ήρθαν από το μητρώο ή η πολιτική
              είναι εκτός ισχύος, ο αγρότης πρέπει να το ξέρει ΕΔΩ — αλλιώς διαβάζει
              ποσά που δεν θα εφαρμοστούν. */}
          <PolicyStatusNotice policy={policy} />

          <Card>
            <div className="flex items-start gap-4">
              <span
                className={
                  'grid h-12 w-12 shrink-0 place-items-center rounded-xl border ' +
                  (failed
                    ? 'border-rose/30 bg-rose/10 text-rose'
                    : editable
                      ? 'border-chain/25 bg-chain/10 text-chain'
                      : pending
                        ? 'border-amber/30 bg-amber/10 text-amber'
                        : 'border-brand/25 bg-brand/10 text-brand')
                }
              >
                {failed ? (
                  <XCircle size={22} />
                ) : editable ? (
                  <FileText size={22} />
                ) : pending ? (
                  <Clock size={22} />
                ) : (
                  <Award size={22} />
                )}
              </span>
              <div className="min-w-0 flex-1">
                <h2 className="m-0 text-lg font-bold text-ink">{outcomeTitle}</h2>
                <p className="mt-2 text-sm leading-relaxed text-ink-muted">{outcomeText}</p>

                {/* Deadline banner όσο το παράθυρο είναι ανοιχτό */}
                {editable && campaign?.deadline && (
                  <p className="mt-2 inline-flex items-center gap-1.5 rounded-lg border border-amber/25 bg-amber/[0.07] px-2.5 py-1 text-xs font-semibold text-amber">
                    <CalendarClock size={13} /> Προθεσμία επεξεργασίας: {fmtDeadline(campaign.deadline)}
                  </p>
                )}

                {/* Τι δήλωσε ο αγρότης (επεξεργάσιμη ή υπό έλεγχο) */}
                {(editable || pending || rejected || fullyPenalized) && existingReq && existingReq.parcels.length > 0 && (
                  <div className="mt-4 rounded-xl border border-[var(--border)] bg-white/[0.02] p-3">
                    <p className="m-0 mb-2 text-xs font-semibold uppercase tracking-wide text-ink-muted">
                      Δηλωθέντα αγροτεμάχια ({fmtNum(existingReq.parcels.length)})
                    </p>
                    <ul className="m-0 list-none space-y-1.5 p-0">
                      {existingReq.parcels.map((p, i) => (
                        <li key={`${p.parcelId}-${i}`} className="flex items-center justify-between gap-3 text-sm">
                          <span className="truncate font-mono text-xs text-ink">
                            {p.parcelId} · {LAND_USE_LABELS[p.landUseCode] ?? p.landUseCode}
                          </span>
                          <span className="shrink-0 font-semibold text-ink">{fmtHa(p.hectares)}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                <div className="mt-4 flex flex-wrap gap-3">
                  {editable && (
                    <Button onClick={() => navigate('/entitlements/request')} icon={<Pencil size={16} />}>
                      Επεξεργασία αίτησης
                    </Button>
                  )}
                  {!hasRequest && windowOpen && (
                    // Η ετικέτα δεν χωράει σε οθόνη 375px (iPhone SE): το κουμπί έχει
                    // whitespace-nowrap και σταθερό ύψος, οπότε κόβεται δεξιά μέσα στην
                    // κάρτα. Κάτω από τα 640px γίνεται πλήρους πλάτους και επιτρέπεται
                    // δεύτερη γραμμή· από εκεί και πάνω μένει ακριβώς όπως ήταν.
                    <Button
                      onClick={() => navigate('/entitlements/request')}
                      icon={<Plus size={16} strokeWidth={2.6} />}
                      className="max-sm:h-auto max-sm:min-h-11 max-sm:w-full max-sm:whitespace-normal max-sm:py-2.5"
                    >
                      Αίτηση χορήγησης δικαιωμάτων
                    </Button>
                  )}
                  {!hasRequest && !windowOpen && (
                    <span className="inline-flex items-center gap-1.5 text-sm text-ink-muted">
                      <CalendarClock size={15} /> Δεν υπάρχει ανοιχτή περίοδος υποβολής αυτή τη στιγμή.
                    </span>
                  )}
                </div>
              </div>
            </div>
          </Card>

          <div className="grid gap-5 sm:grid-cols-3">
            {steps.map((s, i) => {
              const Icon = s.icon
              return (
                <div key={s.title} className="glass relative rounded-2xl p-5">
                  <span className="absolute right-4 top-4 font-mono text-sm font-bold text-ink-faint">
                    0{i + 1}
                  </span>
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-chain/25 bg-chain/10 text-chain">
                    <Icon size={18} />
                  </span>
                  <h3 className="mt-4 text-sm font-bold text-ink">{s.title}</h3>
                  <p className="mt-1 text-xs leading-relaxed text-ink-muted">{s.text}</p>
                </div>
              )
            })}
          </div>
        </div>
      </OrgLayout>
    )
  }

  const isYoung = farmer?.category === 'YOUNG'
  const youngBonusPct = Math.round((policy?.entitlementRules.youngFarmerBonusFactor ?? 0.25) * 100)

  // Επιλέξιμη έκταση όπως την επαλήθευσε η Περιφέρεια — άλλο μέγεθος από την
  // «έκταση δικαιωμάτων» του πλακιδίου, γι' αυτό εξηγείται ρητά παρακάτω.
  const parcelsHa = parcels.reduce((sum, p) => sum + (p.eligibleHa ?? 0), 0)
  const areaNote = entitlementAreaNote({
    entitlementHa: entitlements.totalHectares,
    parcelsHa,
    totalCount: entitlements.totalCount,
    declaredHa: existingReq?.declaredHa,
    officialHa: existingReq?.officialHa,
    penaltyFraction: existingReq?.penaltyFraction,
    maxEntitlements: policy?.entitlementRules.maxEntitlementsPerFarmer,
    cappedByMaxHectares: existingReq?.cappedByMaxHectares,
    maxHectares: policy?.eligibility.maxHectares,
    isYoung,
  })

  return (
    <OrgLayout orgId="farmer" pageTitle="Τα δικαιώματά μου" breadcrumb={BREADCRUMB}>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="m-0 text-2xl font-bold tracking-tight text-ink">Τα δικαιώματά μου</h1>
            <p className="m-0 mt-1 text-sm text-ink-muted">
              Δικαιώματα ενίσχυσης και αγροτεμάχια — περίοδος ΚΑΠ {entitlements.kapPeriod}.
            </p>
          </div>
          <Button
            variant="secondary"
            onClick={() => navigate('/entitlements/request')}
            icon={<Plus size={16} strokeWidth={2.6} />}
          >
            Αίτηση δικαιωμάτων
          </Button>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          <Stat label="Δικαιώματα" value={fmtNum(entitlements.totalCount)} icon={<Award size={17} />} accent="violet" size="sm" />
          <Stat
            label="Έκταση δικαιωμάτων"
            value={fmtHa(entitlements.totalHectares)}
            hint="1 δικαίωμα = 1 εκτάριο"
            icon={<Sprout size={17} />}
            accent="emerald"
            size="sm"
          />
          <Stat label="Μοναδιαία αξία" value={fmtEUR(entitlements.entitlementValue)} icon={<Coins size={17} />} accent="chain" size="sm" />
          <Stat label="Συνολική αξία" value={fmtEUR(entitlements.totalValue)} icon={<Wallet size={17} />} accent="emerald" size="sm" />
        </div>

        {/* Γιατί η έκταση των δικαιωμάτων δεν συμπίπτει με την έκταση της γης —
            χορήγηση σε ακέραια δικαιώματα, υποδήλωση, ποινή, πλαφόν ή προσαύξηση ΝΓ. */}
        {areaNote && (
          <div className="glass flex items-start gap-3 rounded-2xl p-4">
            <span
              className={`mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border ${
                areaNote.tone === 'success'
                  ? 'border-brand/25 bg-brand/10 text-brand'
                  : 'border-chain/25 bg-chain/10 text-chain'
              }`}
            >
              <Info size={16} />
            </span>
            <div className="min-w-0">
              <p className="m-0 text-sm font-semibold text-ink">{areaNote.title}</p>
              <ul className="m-0 mt-1.5 list-none space-y-1 p-0">
                {areaNote.reasons.map((r) => (
                  <li key={r} className="flex gap-2 text-xs leading-relaxed text-ink-muted">
                    <span aria-hidden="true" className="text-ink-faint">
                      •
                    </span>
                    <span>{r}</span>
                  </li>
                ))}
              </ul>
              <p className="m-0 mt-2 text-xs leading-relaxed text-ink-faint">{areaNote.footer}</p>
            </div>
          </div>
        )}

        {/* ΛΠ-04 — Η ΚΑΤΗΓΟΡΙΑ ΔΕΝ ΛΗΓΕΙ, Η ΠΡΟΣΑΥΞΗΣΗ ΛΗΓΕΙ.
            Ο αγρότης παραμένει «νέος γεωργός» στο μητρώο για πάντα. Μέχρι τώρα αυτή η
            κάρτα του υποσχόταν προσαύξηση ΚΑΙ όταν δεν του είχε δοθεί: έβλεπε «+25%»
            και λιγότερα δικαιώματα από όσα περίμενε, χωρίς πουθενά να λέγεται γιατί.
            Η υπόσχεση και η πραγματικότητα πρέπει να συμφωνούν. */}
        {isYoung && existingReq?.youngFarmerAgeExceeded && (
          <Alert variant="warning" title="Δεν εφαρμόστηκε η προσαύξηση νέου γεωργού">
            Έχετε συμπληρώσει το ανώτατο όριο ηλικίας
            {policy?.youngFarmerBonus.maxAge ? ` των ${policy.youngFarmerBonus.maxAge} ετών` : ''} που
            ορίζει η ενεργή πολιτική ΚΑΠ{policy?.version ? ` ${policy.version}` : ''} για την κατηγορία
            του νέου γεωργού, οπότε η προσαύξηση <strong>{youngBonusPct}%</strong> δεν προστέθηκε στα
            δικαιώματά σας. Τα <strong>βασικά δικαιώματα ανά εκτάριο χορηγήθηκαν κανονικά</strong> — η
            αίτησή σας δεν απορρίφθηκε και δεν επιβλήθηκε καμία ποινή.
          </Alert>
        )}

        {isYoung && !existingReq?.youngFarmerAgeExceeded && (
          <Alert variant="success" title="Συμπληρωματική στήριξη νέων γεωργών">
            Ως νέος γεωργός λαμβάνετε προσαύξηση <strong>{youngBonusPct}%</strong> στη μοναδιαία αξία των
            δικαιωμάτων σας.
            {/* ΛΠ-02 — όταν η βάση της προσαύξησης κόπηκε στο πλαφόν, το σκέτο «+25%»
                είναι παραπλανητικό: ο αγρότης πολλαπλασιάζει το ποσοστό επί ΟΛΗ την
                έκτασή του και περιμένει περισσότερα. Το όριο λέγεται εδώ, μέσα στην
                ίδια υπόσχεση, όχι σε ξεχωριστό μήνυμα που μπορεί να προσπεραστεί. */}
            {existingReq?.cappedBonusByMaxHectares && policy?.youngFarmerBonus.maxHectares ? (
              <>
                {' '}Η προσαύξηση υπολογίστηκε στα πρώτα{' '}
                <strong>{fmtHa(policy.youngFarmerBonus.maxHectares)}</strong> εκτάρια — το ανώτατο όριο
                που ορίζει η ενεργή πολιτική ΚΑΠ — και όχι σε ολόκληρη την έκτασή σας. Το ίδιο όριο
                ισχύει και στην Ενιαία Αίτηση Ενίσχυσης.
              </>
            ) : null}
          </Alert>
        )}

        {(existingReq?.penaltyFraction ?? 0) > 0 && !existingReq?.excluded && (
          <Alert variant="warning" title="Εφαρμόστηκε μείωση λόγω υπερ-δήλωσης">
            Δηλώσατε {fmtHa(existingReq?.declaredHa ?? 0)} ενώ επιβεβαιώθηκαν {fmtHa(existingReq?.officialHa ?? 0)}{' '}
            από το ΛΠΙΣ (απόκλιση {Math.round((existingReq?.hectareDiffPct ?? 0) * 100)}%). Τα δικαιώματά σας
            υπολογίστηκαν με μείωση <strong>{Math.round((existingReq?.penaltyFraction ?? 0) * 100)}%</strong>{' '}
            (Καν. (ΕΕ) 640/2014, άρ. 19).
          </Alert>
        )}

        {/* Parcels — πραγματικά αγροτεμάχια του αγρότη (on-chain PDC · κτηματολόγιο Περιφέρειας) */}
        <div>
          <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="m-0 text-lg font-bold text-ink">Αγροτεμάχια</h2>
            {parcels.length > 0 && (
              <span className="text-xs text-ink-muted">
                {fmtNum(parcels.length)} {parcels.length === 1 ? 'επαληθευμένο τεμάχιο' : 'επαληθευμένα τεμάχια'}
                {parcelsHa > 0 && (
                  <>
                    {' · '}
                    <strong className="font-semibold text-ink">{fmtHaExact(parcelsHa)}</strong> επιλέξιμη έκταση
                  </>
                )}
              </span>
            )}
          </div>

          {parcelsLoading ? (
            <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {[0, 1, 2].map((i) => (
                <div key={i} className="animate-pulse rounded-2xl border border-[var(--border)] bg-white/[0.02] p-4">
                  <div className="h-24 rounded-xl bg-white/[0.04]" />
                  <div className="mt-4 h-4 w-2/3 rounded bg-white/[0.05]" />
                  <div className="mt-2 h-3 w-1/2 rounded bg-white/[0.04]" />
                </div>
              ))}
            </div>
          ) : parcels.length === 0 ? (
            <Card>
              <p className="m-0 text-sm leading-relaxed text-ink-muted">
                Τα επαληθευμένα αγροτεμάχιά σας θα εμφανιστούν εδώ μόλις η Περιφέρεια ολοκληρώσει τον
                έλεγχο γης (ΛΠΙΣ).
              </p>
            </Card>
          ) : (
            <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {parcels.map((p) => (
                <div key={p.parcelId} className="[perspective:1200px]">
                  <div className="group relative overflow-hidden rounded-2xl border border-[var(--border)] bg-white/[0.03] p-4 backdrop-blur-sm transition-[transform,box-shadow,border-color,background-color] duration-300 ease-out [transform-style:preserve-3d] will-change-transform hover:border-brand/40 hover:bg-white/[0.06] hover:shadow-[0_22px_45px_-14px_rgba(16,185,129,0.35)] hover:[transform:translateY(-6px)_rotateX(5deg)_rotateY(-7deg)] motion-reduce:transform-none motion-reduce:transition-none">
                    {/* γυάλινη ανταύγεια που περνά διαγώνια στο hover */}
                    <span className="pointer-events-none absolute inset-0 z-10 -translate-x-full bg-gradient-to-r from-transparent via-white/12 to-transparent transition-transform duration-700 ease-out group-hover:translate-x-full motion-reduce:hidden" />
                    {/* απαλό emerald glow ring στο hover */}
                    <span className="pointer-events-none absolute inset-0 rounded-2xl opacity-0 ring-1 ring-inset ring-brand/30 transition-opacity duration-300 group-hover:opacity-100" />

                    <ParcelMap coordinates={p.coordinates} />

                    <div className="mt-4 flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <p className="m-0 truncate text-sm font-bold text-ink">{p.municipality || 'Αγροτεμάχιο'}</p>
                        <p className="m-0 mt-0.5 text-xs text-ink-muted">{landCategoryLabel(p.landCategory)}</p>
                      </div>
                      <Badge variant="green">{fmtHa(p.eligibleHa)}</Badge>
                    </div>

                    <dl className="mt-3 space-y-1.5 border-t border-[var(--border)] pt-3 text-xs">
                      <div className="flex items-center justify-between gap-2">
                        <dt className="text-ink-muted">ΑΤΑΚ</dt>
                        <dd className="m-0 truncate font-mono text-ink" title={p.parcelId}>{p.parcelId}</dd>
                      </div>
                    </dl>

                    <div className="mt-3">
                      <VerificationBadge label="Επαληθευμένο τεμάχιο" tone="emerald" />
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Issuance history — μόνο ό,τι υπάρχει στο κατάστιχο. Προηγούμενες
            περίοδοι ΚΑΠ δεν έχουν καταχωρηθεί σε αυτό το δίκτυο, οπότε δεν
            εμφανίζεται καμία γραμμή γι' αυτές. */}
        <Card header={<CardHeader title="Ιστορικό εκδόσεων δικαιωμάτων" />} padding="none">
          <ul className="m-0 list-none p-0">
            {[
              {
                period: entitlements.kapPeriod,
                count: entitlements.totalCount,
                value: entitlements.totalValue,
                date: entitlements.issuedAt,
                active: true,
              },
            ].map((row) => (
              <li
                key={row.period}
                className="flex flex-wrap items-center justify-between gap-4 border-b border-[var(--border)] px-5 py-4 last:border-b-0"
              >
                <div>
                  <p className="m-0 flex items-center gap-2 text-sm font-semibold text-ink">
                    Περίοδος ΚΑΠ {row.period}
                    {row.active && <Badge variant="green">Τρέχουσα</Badge>}
                  </p>
                  <p className="m-0 mt-0.5 text-xs text-ink-muted">Εκδόθηκαν: {fmtDateLong(row.date)}</p>
                </div>
                <div className="text-right">
                  <p className="m-0 font-mono text-sm font-bold text-ink">{fmtNum(row.count)} δικαιώματα</p>
                  <p className="m-0 mt-0.5 font-mono text-xs text-ink-muted">{fmtEUR(row.value)}</p>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </OrgLayout>
  )
}

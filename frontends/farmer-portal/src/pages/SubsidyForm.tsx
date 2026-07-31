import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Check, ArrowRight, ArrowLeft, Trash2, Sprout, Clock } from 'lucide-react'
import { clsx } from 'clsx'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input, Select } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { PageSpinner } from '../components/ui/Spinner'
import { BlockchainRecord } from '../components/web3/Verification'
import { PolicyStatusNotice } from '../components/shared/PolicyStatusNotice'
import { useAuthStore } from '../store/auth'
import {
  useFarmer,
  useEntitlements,
  useSubmitApplication,
  useUpdateApplication,
  useActiveApplication,
  useSubsidyCampaign,
  useActivePolicy,
  useFarmerParcels,
  hasPendingEntitlementRequest,
  KAP_PERIOD,
} from '../api/farmer'
import type { SubsidyScheme, LandType, SubsidyApplicationForm } from '../types'
import { fmtDeadline, fmtEUR, fmtHa, fmtNum } from '../lib/format'
import { estimateBaseAmount, estimateSchemeAmount, estimateYoungFarmerBonus, schemeMeta } from '../lib/schemeEstimate'
import type { SchemeMeta } from '../lib/schemeEstimate'

const SUBSIDY_YEAR = new Date().getFullYear()

/** Σύντομη περιγραφή καθεστώτος από τις τιμές που πράγματι πληρώνουν (βλ. schemeMeta). */
function schemeDescription(m: SchemeMeta): string {
  const parts: string[] = []
  if (m.perHectare) parts.push(`${fmtNum(m.perHectare)} €/εκτάριο`)
  if (m.bonusPercent) parts.push(`+${m.bonusPercent}% προσαύξηση`)
  if (m.maxHectares) parts.push(`έως ${fmtNum(m.maxHectares)} ha`)
  if (m.maxPaymentEuros) parts.push(`ανώτατο ${fmtNum(m.maxPaymentEuros)} €`)
  return parts.join(' · ') || 'Καθεστώς ενίσχυσης ΚΑΠ'
}

const LAND_TYPES: { value: LandType; label: string }[] = [
  { value: 'ARABLE', label: 'Αρόσιμη γη' },
  { value: 'PERMANENT_CROPS', label: 'Μόνιμες καλλιέργειες' },
  { value: 'PASTURE', label: 'Βοσκότοπος' },
  { value: 'FALLOW', label: 'Αγρανάπαυση' },
]

/**
 * Κατηγορία γης του ΛΠΙΣ (όπως την επέστρεψε η Περιφέρεια) → επιλογή της φόρμας.
 * Ο δήμος και η κατηγορία γης είναι ΕΠΙΣΗΜΑ στοιχεία του μητρώου, όχι κάτι που
 * πληκτρολογεί ο αγρότης· μόλις ο ΑΤΑΚ αναγνωριστεί, συμπληρώνονται αυτόματα και
 * κλειδώνουν, ώστε η δήλωση να μη μπορεί να αποκλίνει από το επίσημο αρχείο.
 */
function landTypeFromCategory(category: string): LandType | null {
  const c = category.toUpperCase()
  if (c.startsWith('PASTURE') || c.startsWith('GRASS') || c === 'PG') return 'PASTURE'
  if (c.startsWith('PERMANENT') || c === 'PC') return 'PERMANENT_CROPS'
  if (c.startsWith('FALLOW') || c === 'FA') return 'FALLOW'
  if (c.startsWith('ARABLE') || c === 'AC') return 'ARABLE'
  return null
}

interface ParcelForm {
  parcelId: string
  declaredHectares: string
  landType: LandType
  municipality: string
}
const emptyParcel = (): ParcelForm => ({ parcelId: '', declaredHectares: '', landType: 'ARABLE', municipality: '' })

interface FieldError {
  id: string
  message: string
}

function ErrorSummary({ errors }: { errors: FieldError[] }) {
  if (errors.length === 0) return null
  return (
    <div
      id="error-summary"
      role="alert"
      tabIndex={-1}
      className="rounded-2xl border border-rose/30 bg-rose/[0.07] p-4 backdrop-blur-sm"
    >
      <h2 className="m-0 text-sm font-bold text-ink">Υπάρχει πρόβλημα με την αίτηση</h2>
      <ul className="m-0 mt-2 list-none space-y-1 p-0">
        {errors.map((e) => (
          <li key={e.id}>
            <a href={`#${e.id}`} className="text-sm font-semibold text-rose underline">
              {e.message}
            </a>
          </li>
        ))}
      </ul>
    </div>
  )
}

function SummaryRow({ label, value, onChange }: { label: string; value: React.ReactNode; onChange?: () => void }) {
  return (
    <div className="flex items-start justify-between gap-4 border-b border-[var(--border)] py-3 last:border-b-0">
      <div className="min-w-0">
        <dt className="text-xs text-ink-muted">{label}</dt>
        <dd className="m-0 mt-0.5 text-sm text-ink">{value}</dd>
      </div>
      {onChange && (
        <button onClick={onChange} className="shrink-0 cursor-pointer text-sm font-semibold text-chain underline hover:text-chain-bright">
          Αλλαγή
        </button>
      )}
    </div>
  )
}

const STEP_LABELS = ['Στοιχεία', 'Έλεγχος', 'Υποβολή']

function Stepper({ step }: { step: number }) {
  return (
    <ol className="flex items-center gap-2 text-sm">
      {STEP_LABELS.map((label, i) => {
        const done = i < step
        const active = i === step
        return (
          <li key={label} className="flex items-center gap-2">
            <span
              className={clsx(
                'grid h-7 w-7 place-items-center rounded-full border text-xs font-bold',
                done && 'border-brand/40 bg-brand/15 text-brand',
                active && 'border-brand bg-brand text-[#04150E]',
                !done && !active && 'border-white/10 text-ink-faint',
              )}
            >
              {done ? <Check size={14} strokeWidth={3} /> : i + 1}
            </span>
            <span className={clsx('hidden sm:inline', active ? 'font-semibold text-ink' : 'text-ink-muted')}>
              {label}
            </span>
            {i < STEP_LABELS.length - 1 && <span className="mx-1 h-px w-6 bg-white/10" />}
          </li>
        )
      })}
    </ol>
  )
}

type Step = 'form' | 'review' | 'done'

export default function SubsidyForm() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? 'FARMER-001'
  const { data: farmer } = useFarmer(effectiveFarmerId)
  const { data: entitlements, isLoading: entLoading } = useEntitlements(effectiveFarmerId)
  const { data: subsidyCampaign, isLoading: campLoading } = useSubsidyCampaign(SUBSIDY_YEAR)
  const { data: activeApp, isLoading: appLoading } = useActiveApplication(effectiveFarmerId, SUBSIDY_YEAR)
  const { data: policy } = useActivePolicy()
  const { data: registryParcels } = useFarmerParcels(effectiveFarmerId)
  const submitMutation = useSubmitApplication()
  const updateMutation = useUpdateApplication()

  const [step, setStep] = useState<Step>('form')
  const [selectedSchemes, setSelectedSchemes] = useState<SubsidyScheme[]>([])
  const [parcels, setParcels] = useState<ParcelForm[]>([emptyParcel()])
  const [errors, setErrors] = useState<FieldError[]>([])
  const [prefilledFor, setPrefilledFor] = useState<string | null>(null)
  // Ποιά ενέργεια όντως εκτελέστηκε, «παγωμένη» τη στιγμή του submit — το isEditing
  // είναι ζωντανό (πηγάζει από ένα polled activeApp) και ξαναγράφεται σε 'true' αμέσως
  // μετά την ΠΡΩΤΗ (create) υποβολή, μόλις η αίτηση επιστρέψει ως SUBMITTED από το
  // refetch· χωρίς αυτό το snapshot η οθόνη «done» θα έδειχνε πάντα κείμενο «ενημέρωσης».
  const [completedAction, setCompletedAction] = useState<'create' | 'update' | null>(null)
  const topRef = useRef<HTMLDivElement>(null)

  // Επεξεργάσιμη μόνο όσο η ενεργή αίτηση είναι ακόμη SUBMITTED (ίδιος κανόνας με το
  // chaincode). Prefill κατά το render (όχι σε effect) — ίδιο idiom με το
  // EntitlementRequest.tsx — μία φορά ανά applicationId, ώστε τοπικές αλλαγές του
  // αγρότη να μην ξαναγραφούν από κάθε live-poll refetch.
  const isEditing = activeApp?.status === 'SUBMITTED'
  if (isEditing && activeApp && prefilledFor !== activeApp.applicationId) {
    setPrefilledFor(activeApp.applicationId)
    setSelectedSchemes(activeApp.schemes)
    setParcels(
      activeApp.parcels && activeApp.parcels.length > 0
        ? activeApp.parcels.map((p) => ({
            parcelId: p.parcelId,
            declaredHectares: String(p.declaredHectares),
            landType: p.landType,
            municipality: p.municipality,
          }))
        : [emptyParcel()],
    )
  }

  // Ενιαία μεταβλητή για ΟΤΙδήποτε διαβάζει κατάσταση/αποτέλεσμα mutation (isPending,
  // isError, error, data) — ίδιο σχήμα SubsidyApplication και στα δύο, οπότε οι JSX
  // αναγνώσεις δουλεύουν αμετάβλητες όποια κι αν είναι ενεργή. Η ίδια η κλήση
  // mutateAsync γίνεται ρητά ανά περίπτωση στο handleConfirmedSubmit, αφού τα δύο
  // mutations περιμένουν διαφορετικό σχήμα ορίσματος (updateMutation χρειάζεται και
  // applicationId).
  const mutation = isEditing ? updateMutation : submitMutation

  // Τα καθεστώτα αντλούνται ζωντανά από την ενεργή policy (ό,τι όρισε ο ΟΠΕΚΕΠΕ) — έτσι
  // τα IDs που υποβάλλει ο αγρότης ταυτίζονται με τα on-chain keys και υπολογίζονται σωστά.
  const schemeOptions = useMemo(
    () =>
      Object.entries(policy?.paymentSchemes ?? {}).map(([id, ps]) => ({
        id,
        label: ps.name || id,
        description: schemeDescription(schemeMeta(id, ps, policy)),
      })),
    [policy],
  )
  const schemeLabel = (id: SubsidyScheme) => schemeOptions.find((s) => s.id === id)?.label ?? id

  // Τα επίσημα αγροτεμάχια του αγρότη, με κλειδί τον ΑΤΑΚ — η μοναδική αξιόπιστη πηγή
  // για δήμο και κατηγορία γης.
  const registryByParcelId = useMemo(() => {
    const m = new Map<string, { municipality: string; landType: LandType | null }>()
    for (const p of registryParcels ?? []) {
      if (!p.parcelId) continue
      m.set(p.parcelId, { municipality: p.municipality, landType: landTypeFromCategory(p.landCategory) })
    }
    return m
  }, [registryParcels])
  const registryFor = (parcelId: string) => registryByParcelId.get(parcelId.trim())

  // Μόλις ένας ΑΤΑΚ αναγνωριστεί στο μητρώο, ο δήμος και η κατηγορία γης έρχονται από το
  // επίσημο αρχείο — ο αγρότης δεν ξαναπληκτρολογεί ποτέ στοιχεία που το κράτος ήδη
  // γνωρίζει. Παράγωγη τιμή, όχι εγγραφή σε state: η αντιστοίχιση ξαναϋπολογίζεται σε
  // κάθε πληκτρολόγηση του ΑΤΑΚ, χωρίς αλυσιδωτά renders και χωρίς να «κολλάει» παλιά
  // τιμή αν ο αγρότης διορθώσει τον κωδικό.

  const effectiveParcels = useMemo(
    () =>
      parcels.map((p) => {
        const reg = registryByParcelId.get(p.parcelId.trim())
        if (!reg) return p
        return {
          ...p,
          municipality: reg.municipality || p.municipality,
          landType: reg.landType ?? p.landType,
        }
      }),
    [parcels, registryByParcelId],
  )

  // Προεπιλογή BISS (ή το πρώτο διαθέσιμο) μόλις φορτώσει η policy — μία φορά, ώστε ο
  // αγρότης να μη μένει με κενή επιλογή, χωρίς να «ξαναγράφει» τις δικές του αλλαγές.
  const defaultedRef = useRef(false)
  useEffect(() => {
    if (defaultedRef.current || schemeOptions.length === 0) return
    defaultedRef.current = true
    setSelectedSchemes((prev) => {
      if (prev.length > 0) return prev
      const biss = schemeOptions.find((s) => s.id === 'BISS')
      return [biss ? biss.id : schemeOptions[0].id]
    })
  }, [schemeOptions])

  // ── Πύλη ΚΑΠ: η ΕΑΕ ενεργοποιεί δικαιώματα — χωρίς ενεργά δικαιώματα για την
  // περίοδο, η αξιολόγηση επιλεξιμότητας αποκλείει την αίτηση on-chain
  // (eligibility_contract: ActiveCount == 0 → exclusion). Δεν αφήνουμε τον αγρότη
  // να υποβάλει κάτι που θα απορριφθεί σίγουρα — τον οδηγούμε στη σωστή σειρά.
  if (entLoading || campLoading || appLoading)
    return (
      <OrgLayout orgId="farmer" pageTitle="Νέα αίτηση ενίσχυσης">
        <PageSpinner />
      </OrgLayout>
    )

  const windowOpen = subsidyCampaign?.status === 'OPEN'

  if (!entitlements) {
    const pending = hasPendingEntitlementRequest(farmerId, farmer?.registrationDate)
    return (
      <OrgLayout
        orgId="farmer"
        pageTitle="Νέα αίτηση ενίσχυσης"
        breadcrumb={[{ label: 'Επισκόπηση', path: '/dashboard' }, { label: 'Νέα αίτηση' }]}
      >
        <div className="mx-auto max-w-2xl space-y-6">
          <div>
            <p className="m-0 text-sm text-ink-muted">Ενιαία Αίτηση Ενίσχυσης {SUBSIDY_YEAR}</p>
            <h1 className="m-0 mt-1 text-2xl font-bold text-ink">Νέα αίτηση ενίσχυσης</h1>
          </div>
          <Card>
            <div className="flex items-start gap-4">
              <span
                className={clsx(
                  'grid h-12 w-12 shrink-0 place-items-center rounded-xl border',
                  pending
                    ? 'border-amber/30 bg-amber/10 text-amber'
                    : 'border-brand/25 bg-brand/10 text-brand',
                )}
              >
                {pending ? <Clock size={22} /> : <Sprout size={22} />}
              </span>
              <div className="min-w-0">
                <h2 className="m-0 text-lg font-bold text-ink">
                  {pending
                    ? 'Η αίτηση δικαιωμάτων σας εξετάζεται'
                    : 'Χρειάζεστε πρώτα δικαιώματα ενίσχυσης'}
                </h2>
                <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                  Η Ενιαία Αίτηση Ενίσχυσης ενεργοποιεί κάθε έτος τα δικαιώματα ενίσχυσής σας.
                  {pending
                    ? ` Μόλις ολοκληρωθούν οι έλεγχοι (ΑΑΔΕ, Περιφέρεια, ΛΠΙΣ) και εκδοθούν τα δικαιώματά σας για την περίοδο ΚΑΠ ${policy?.kapPeriod || KAP_PERIOD}, θα μπορείτε να υποβάλετε αίτηση ενιαίας ενίσχυσης. Θα ενημερωθείτε με email.`
                    : ` Δεν έχουν εκδοθεί δικαιώματα στον λογαριασμό σας για την περίοδο ΚΑΠ ${policy?.kapPeriod || KAP_PERIOD} — χωρίς αυτά η αίτηση απορρίπτεται στην αξιολόγηση επιλεξιμότητας.`}
                </p>
                <div className="mt-4 flex flex-wrap gap-3">
                  {!pending && (
                    <Button onClick={() => navigate('/entitlements/request')}>
                      Αίτηση χορήγησης δικαιωμάτων
                    </Button>
                  )}
                  <Button variant="secondary" onClick={() => navigate('/dashboard')}>
                    Επιστροφή στην επισκόπηση
                  </Button>
                </div>
              </div>
            </div>
          </Card>
        </div>
      </OrgLayout>
    )
  }

  // ── Η αίτηση προχώρησε ήδη σε έλεγχο: ο ΟΠΕΚΕΠΕ μπορεί να ξεκινήσει την επικύρωση
  // ανά πάσα στιγμή όσο η αίτηση είναι SUBMITTED, ακόμη κι όσο το παράθυρο υποβολής
  // παραμένει ανοιχτό (χωρίς δικό του deadline-gate, σε αντίθεση με τα δικαιώματα).
  // Άρα δεν αρκεί το «isEditing» — χρειάζεται ξεχωριστή πύλη πριν από αυτήν του παραθύρου.
  if (step !== 'done' && activeApp && activeApp.status !== 'SUBMITTED') {
    return (
      <OrgLayout
        orgId="farmer"
        pageTitle="Νέα αίτηση ενίσχυσης"
        breadcrumb={[{ label: 'Επισκόπηση', path: '/dashboard' }, { label: 'Νέα αίτηση' }]}
      >
        <div className="mx-auto max-w-2xl space-y-6">
          <div>
            <p className="m-0 text-sm text-ink-muted">Ενιαία Αίτηση Ενίσχυσης {SUBSIDY_YEAR}</p>
            <h1 className="m-0 mt-1 text-2xl font-bold text-ink">Νέα αίτηση ενίσχυσης</h1>
          </div>
          <Card>
            <div className="flex items-start gap-4">
              <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-amber/30 bg-amber/10 text-amber">
                <Clock size={22} />
              </span>
              <div className="min-w-0">
                <h2 className="m-0 text-lg font-bold text-ink">Η αίτησή σας βρίσκεται ήδη σε επεξεργασία</h2>
                <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                  Έχετε ήδη μία αίτηση ενίσχυσης για το {SUBSIDY_YEAR} που έχει προχωρήσει σε έλεγχο
                  από τον ΟΠΕΚΕΠΕ και δεν μπορεί πλέον να τροποποιηθεί. Μπορείτε να παρακολουθήσετε
                  την πορεία της.
                </p>
                <div className="mt-4 flex flex-wrap gap-3">
                  <Button onClick={() => navigate(`/applications/${activeApp.applicationId}`)}>
                    Η πορεία της αίτησής μου
                  </Button>
                  <Button variant="secondary" onClick={() => navigate('/dashboard')}>
                    Επιστροφή στην επισκόπηση
                  </Button>
                </div>
              </div>
            </div>
          </Card>
        </div>
      </OrgLayout>
    )
  }

  // ── Πύλη παραθύρου ΕΑΕ: η υποβολή επιτρέπεται μόνο όσο η ετήσια περίοδος είναι
  // ανοιχτή (on-chain window gate). Ο αγρότης έχει δικαιώματα αλλά η περίοδος έκλεισε.
  if (step !== 'done' && !windowOpen) {
    return (
      <OrgLayout
        orgId="farmer"
        pageTitle="Νέα αίτηση ενίσχυσης"
        breadcrumb={[{ label: 'Επισκόπηση', path: '/dashboard' }, { label: 'Νέα αίτηση' }]}
      >
        <div className="mx-auto max-w-2xl space-y-6">
          <div>
            <p className="m-0 text-sm text-ink-muted">Ενιαία Αίτηση Ενίσχυσης {SUBSIDY_YEAR}</p>
            <h1 className="m-0 mt-1 text-2xl font-bold text-ink">Νέα αίτηση ενίσχυσης</h1>
          </div>
          <Card>
            <div className="flex items-start gap-4">
              <span
                className={clsx(
                  'grid h-12 w-12 shrink-0 place-items-center rounded-xl border',
                  isEditing
                    ? 'border-amber/30 bg-amber/10 text-amber'
                    : 'border-ink-muted/25 bg-ink-muted/10 text-ink-muted',
                )}
              >
                <Clock size={22} />
              </span>
              <div className="min-w-0">
                <h2 className="m-0 text-lg font-bold text-ink">
                  {isEditing
                    ? 'Η προθεσμία έκλεισε — η αίτησή σας εξετάζεται'
                    : 'Η περίοδος υποβολής ΕΑΕ δεν είναι ανοιχτή'}
                </h2>
                <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                  {isEditing
                    ? `Η περίοδος υποβολής ΕΑΕ για το ${SUBSIDY_YEAR} έκλεισε. Ακολουθούν οι έλεγχοι
                       πληρότητας και η αξιολόγηση επιλεξιμότητας — θα ενημερωθείτε με email για την
                       έγκριση ή την απόρριψη της αίτησής σας.`
                    : `Η υποβολή Ενιαίας Αίτησης Ενίσχυσης για το έτος ${SUBSIDY_YEAR} δεν είναι αυτή τη
                       στιγμή ανοιχτή. Θα ενημερωθείτε μόλις ανοίξει η περίοδος.`}
                </p>
                <div className="mt-4 flex flex-wrap gap-3">
                  {isEditing && activeApp && (
                    <Button onClick={() => navigate(`/applications/${activeApp.applicationId}`)}>
                      Η πορεία της αίτησής μου
                    </Button>
                  )}
                  <Button variant="secondary" onClick={() => navigate('/dashboard')}>
                    Επιστροφή στην επισκόπηση
                  </Button>
                </div>
              </div>
            </div>
          </Card>
        </div>
      </OrgLayout>
    )
  }

  const errorFor = (id: string) => errors.find((e) => e.id === id)?.message
  const totalHectares = parcels.reduce((s, p) => s + (parseFloat(p.declaredHectares) || 0), 0)
  const stepIndex = step === 'form' ? 0 : step === 'review' ? 1 : 2

  // ── Ενδεικτική ενίσχυση ανά καθεστώς ──────────────────────────────────────────
  // Κάθε καθεστώς της ενεργής ΚΑΠ αποδίδει το δικό του ποσό, οπότε ο αγρότης πρέπει να
  // βλέπει ΠΡΙΝ την υποβολή τι του προσθέτει το καθένα. Αυθεντικός υπολογισμός είναι του
  // chaincode· εδώ η εκτίμηση γίνεται πάνω στα εκτάρια που δηλώνει ο ίδιος, χωρίς τη
  // διασταύρωση ΛΠΙΣ, την ποινή υπερ-δήλωσης και το πλαφόν των δικαιωμάτων.
  const perHectareValue = entitlements?.entitlementValue ?? policy?.paymentSchemes?.BISS?.baseValuePerHectare ?? 0
  const isYoungFarmer = farmer?.category === 'YOUNG'
  const estimateFor = (schemeId: SubsidyScheme): number => {
    if (totalHectares <= 0) return 0
    if (schemeId === 'BISS')
      return estimateBaseAmount(policy?.paymentSchemes?.BISS, totalHectares, entitlements?.entitlementValue)
    if (schemeId === 'CIS-YF')
      return isYoungFarmer
        ? estimateYoungFarmerBonus(policy?.youngFarmerBonus, totalHectares, perHectareValue)
        : 0
    return estimateSchemeAmount(policy?.paymentSchemes?.[schemeId], totalHectares)
  }
  const estimatedTotal = selectedSchemes.reduce((sum, id) => sum + estimateFor(id), 0)

  const toggleScheme = (scheme: SubsidyScheme) =>
    setSelectedSchemes((prev) => (prev.includes(scheme) ? prev.filter((s) => s !== scheme) : [...prev, scheme]))
  const updateParcel = (index: number, field: keyof ParcelForm, value: string) =>
    setParcels((prev) =>
      // Ο ΑΤΑΚ δεν περιέχει ποτέ κενά. Αν μείνει έστω ένα κενό από επικόλληση, το
      // αναγνωριστικό δεν ταιριάζει με το ΛΠΙΣ, η επαλήθευση επιστρέφει 0 εκτάρια και
      // η αίτηση καταλήγει σιωπηλά σε μηδενικό ποσό — γι' αυτό καθαρίζεται εδώ.
      prev.map((p, i) => (i === index ? { ...p, [field]: field === 'parcelId' ? value.trim() : value } : p)),
    )
  const addParcel = () => setParcels((prev) => [...prev, emptyParcel()])
  const removeParcel = (index: number) => setParcels((prev) => prev.filter((_, i) => i !== index))

  const validate = (): FieldError[] => {
    const found: FieldError[] = []
    if (selectedSchemes.length === 0)
      found.push({ id: 'schemes-fieldset', message: 'Επιλέξτε τουλάχιστον ένα καθεστώς ενίσχυσης' })
    effectiveParcels.forEach((p, i) => {
      if (!p.parcelId.trim())
        found.push({ id: `parcel-${i}-id`, message: `Αγροτεμάχιο ${i + 1}: συμπληρώστε τον ΑΤΑΚ` })
      const ha = parseFloat(p.declaredHectares)
      if (isNaN(ha) || ha <= 0)
        found.push({ id: `parcel-${i}-ha`, message: `Αγροτεμάχιο ${i + 1}: έγκυρη έκταση σε εκτάρια` })
      // Ο δήμος αποθηκεύεται πλέον on-chain και συμπληρώνεται αυτόματα από το μητρώο,
      // άρα μπορεί να απαιτηθεί με ασφάλεια: σε επεξεργασία επιστρέφει γεμάτος και δεν
      // μπλοκάρει τα ήδη-δηλωμένα τεμάχια. Παραμένει υποχρεωτικός μόνο για τεμάχια που
      // το μητρώο δεν αναγνωρίζει, όπου ο αγρότης τον γράφει ο ίδιος.
      if (!p.municipality.trim())
        found.push({ id: `parcel-${i}-mun`, message: `Αγροτεμάχιο ${i + 1}: συμπληρώστε τον δήμο ή την κοινότητα` })
    })
    return found
  }

  const goToReview = () => {
    const found = validate()
    setErrors(found)
    if (found.length > 0) {
      requestAnimationFrame(() => document.getElementById('error-summary')?.focus())
      return
    }
    setStep('review')
    topRef.current?.scrollIntoView()
  }

  const handleConfirmedSubmit = async () => {
    const form: SubsidyApplicationForm = {
      farmerId: effectiveFarmerId,
      subsidyYear: SUBSIDY_YEAR,
      schemes: selectedSchemes,
      parcels: effectiveParcels.map((p) => ({
        parcelId: p.parcelId.trim(),
        declaredHectares: parseFloat(p.declaredHectares),
        landType: p.landType,
        municipality: p.municipality.trim(),
      })),
    }
    const wasEditing = isEditing && !!activeApp
    try {
      if (wasEditing) {
        await updateMutation.mutateAsync({ applicationId: activeApp.applicationId, form })
      } else {
        await submitMutation.mutateAsync(form)
      }
      setCompletedAction(wasEditing ? 'update' : 'create')
      setStep('done')
      topRef.current?.scrollIntoView()
    } catch {
      /* mutation.isError */
    }
  }

  // ── Βήμα 3 ──
  if (step === 'done') {
    // ΟΧΙ το `mutation`: εκείνο ακολουθεί το ζωντανό isEditing, το οποίο γυρίζει σε true
    // αμέσως μετά την ΠΡΩΤΗ υποβολή (μόλις το polled activeApp επιστρέψει SUBMITTED).
    // Έτσι η οθόνη διάβαζε το updateMutation — που δεν είχε τρέξει ποτέ — και ο αριθμός
    // αίτησης μαζί με τη χρονοσήμανση έβγαιναν «—». Διαβάζουμε το mutation που ΟΝΤΩΣ
    // εκτελέστηκε, με βάση το ίδιο «παγωμένο» completedAction που κρίνει και το κείμενο.
    const doneMutation = completedAction === 'update' ? updateMutation : submitMutation
    const ref = doneMutation.data?.applicationId ?? '—'
    // Ο αριθμός αίτησης δεν αλλάζει ποτέ· ο κωδικός συναλλαγής αλλάζει σε κάθε ενέργεια.
    const txRef = doneMutation.data?.lastTxId ?? ref
    const wasUpdate = completedAction === 'update'
    return (
      <OrgLayout orgId="farmer" pageTitle={wasUpdate ? 'Η αίτηση ενημερώθηκε' : 'Η αίτηση υποβλήθηκε'}>
        <div className="mx-auto max-w-2xl scroll-mt-24 space-y-6" ref={topRef}>
          <Card className="text-center">
            <span className="mx-auto grid h-16 w-16 place-items-center rounded-2xl border border-brand/30 bg-brand/10 text-brand shadow-[0_0_40px_-8px_rgba(16,185,129,0.7)]">
              <Check size={34} strokeWidth={2.4} />
            </span>
            <h1 className="mt-5 text-2xl font-bold text-ink">
              {wasUpdate ? 'Η αίτηση ενίσχυσης ενημερώθηκε' : 'Η αίτηση υποβλήθηκε'}
            </h1>
            <p className="mt-1 text-ink-muted">
              Αριθμός αίτησης: <span className="font-mono font-bold text-ink">{ref}</span>
            </p>
          </Card>
          <BlockchainRecord
            txId={txRef}
            timestamp={doneMutation.data?.updatedAt ?? doneMutation.data?.submittedAt}
            headline="Η αίτησή σας καταγράφηκε οριστικά στο μητρώο"
          />
          <div className="flex flex-wrap gap-3">
            <Button onClick={() => navigate('/applications')}>Οι αιτήσεις μου</Button>
            <Button variant="secondary" onClick={() => navigate('/dashboard')}>
              Επιστροφή στην επισκόπηση
            </Button>
          </div>
        </div>
      </OrgLayout>
    )
  }

  // ── Βήμα 2 ──
  if (step === 'review') {
    return (
      <OrgLayout
        orgId="farmer"
        pageTitle="Έλεγχος αίτησης"
        breadcrumb={[{ label: 'Επισκόπηση', path: '/dashboard' }, { label: 'Νέα αίτηση' }, { label: 'Έλεγχος' }]}
      >
        <div className="mx-auto max-w-3xl scroll-mt-24 space-y-6" ref={topRef}>
          <Stepper step={stepIndex} />
          <h1 className="text-2xl font-bold text-ink">Ελέγξτε τα στοιχεία πριν την υποβολή</h1>

          {mutation.isError && (
            <Alert variant="error" title="Η υποβολή δεν ολοκληρώθηκε">
              {mutation.error?.message ?? 'Παρουσιάστηκε σφάλμα. Δοκιμάστε ξανά.'}
            </Alert>
          )}

          <Card header={<CardHeader title="Στοιχεία αιτούντος" />}>
            <dl className="m-0">
              <SummaryRow label="Ονοματεπώνυμο" value={farmer ? `${farmer.firstName} ${farmer.lastName}` : effectiveFarmerId} />
              <SummaryRow label="ΑΦΜ" value={<span className="font-mono">{farmer?.afm ?? '—'}</span>} />
              <SummaryRow label="Έτος ενίσχυσης" value={SUBSIDY_YEAR} />
            </dl>
          </Card>

          <Card header={<CardHeader title="Καθεστώτα ενίσχυσης" />}>
            <SummaryRow
              label="Επιλεγμένα καθεστώτα"
              value={
                <ul className="m-0 mt-1 list-disc pl-5 text-ink">
                  {selectedSchemes.map((s) => {
                    const estimate = estimateFor(s)
                    return (
                      <li key={s}>
                        {schemeLabel(s)}
                        {estimate > 0 && (
                          <span className="font-mono text-ink-muted"> · ενδεικτικά {fmtEUR(estimate)}</span>
                        )}
                      </li>
                    )
                  })}
                </ul>
              }
              onChange={() => setStep('form')}
            />
          </Card>

          <Card header={<CardHeader title="Αγροτεμάχια" subtitle={`Σύνολο ${fmtHa(totalHectares)}`} />}>
            <dl className="m-0">
              {effectiveParcels.map((p, i) => (
                <SummaryRow
                  key={i}
                  label={`Αγροτεμάχιο ${i + 1}`}
                  value={
                    <span className="font-mono text-xs">
                      ΑΤΑΚ {p.parcelId} · {fmtHa(parseFloat(p.declaredHectares) || 0)} ·{' '}
                      {LAND_TYPES.find((lt) => lt.value === p.landType)?.label}
                      {p.municipality.trim() ? ` · ${p.municipality.trim()}` : ''}
                    </span>
                  }
                  onChange={() => setStep('form')}
                />
              ))}
            </dl>
          </Card>

          <Alert variant="info" title="Δήλωση & ψηφιακή υπογραφή">
            Με την υποβολή δηλώνω υπεύθυνα ότι τα στοιχεία είναι ακριβή. Η αίτηση υπογράφεται ψηφιακά
            με το προσωπικό μου πιστοποιητικό και καταχωρίζεται οριστικά στο μητρώο.
          </Alert>

          <div className="flex flex-wrap gap-3">
            <Button size="lg" onClick={handleConfirmedSubmit} loading={mutation.isPending} icon={<Check size={18} />}>
              {isEditing ? 'Υπογραφή και αποθήκευση αλλαγών' : 'Υποβολή αίτησης'}
            </Button>
            <Button variant="secondary" size="lg" onClick={() => setStep('form')} icon={<ArrowLeft size={16} />}>
              Διόρθωση
            </Button>
          </div>
        </div>
      </OrgLayout>
    )
  }

  // ── Βήμα 1 ──
  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Νέα αίτηση ενίσχυσης"
      breadcrumb={[{ label: 'Επισκόπηση', path: '/dashboard' }, { label: 'Νέα αίτηση' }]}
    >
      <div className="mx-auto max-w-3xl scroll-mt-24 space-y-6" ref={topRef}>
        <Stepper step={stepIndex} />
        <ErrorSummary errors={errors} />

        {/* Οι κανόνες με τους οποίους θα κριθεί η αίτηση — αν δεν είναι ζωντανοί ή δεν
            είναι σε ισχύ, ο αγρότης το μαθαίνει πριν συμπληρώσει, όχι μετά. */}
        <PolicyStatusNotice policy={policy} />

        <div>
          <p className="m-0 text-sm text-ink-muted">Ενιαία Αίτηση Ενίσχυσης {SUBSIDY_YEAR}</p>
          <h1 className="m-0 mt-1 text-2xl font-bold text-ink">
            {isEditing ? 'Επεξεργασία αίτησης ενίσχυσης' : 'Νέα αίτηση ενίσχυσης'}
          </h1>
        </div>

        <Alert variant="info" title="Μία αίτηση ανά αγρότη ανά έτος">
          {isEditing
            ? 'Έχετε ήδη υποβάλει αίτηση ενίσχυσης για φέτος. Όσο η προθεσμία είναι ανοιχτή μπορείτε να προσθέσετε, να αφαιρέσετε ή να τροποποιήσετε αγροτεμάχια σε αυτήν.'
            : 'Κάθε αγρότης υποβάλλει μία ενιαία αίτηση ενίσχυσης ανά έτος, με όλα τα αγροτεμάχιά του. Αν χρειαστεί να προσθέσετε ή να διορθώσετε κάτι αργότερα, θα επεξεργαστείτε την ίδια αίτηση αντί να ανοίξετε νέα.'}
        </Alert>

        {subsidyCampaign?.deadline && (
          <Alert variant="warning" title="Προθεσμία υποβολής">
            {isEditing ? 'Μπορείτε να επεξεργαστείτε την αίτησή σας έως' : 'Η περίοδος υποβολής ΕΑΕ κλείνει στις'}{' '}
            <strong>{fmtDeadline(subsidyCampaign.deadline)}</strong>. Μετά το κλείσιμο της προθεσμίας
            ξεκινούν οι έλεγχοι πληρότητας και η αξιολόγηση επιλεξιμότητας.
          </Alert>
        )}

        {/* Schemes */}
        <Card>
          <fieldset id="schemes-fieldset" className="m-0 border-0 p-0">
            <legend className="p-0 text-base font-bold text-ink">Καθεστώτα ενίσχυσης</legend>
            <p className="m-0 mt-1 text-sm text-ink-muted">
              Επιλέξτε όλα όσα σας αφορούν. Τα διαθέσιμα καθεστώτα και οι τιμές τους ορίζονται
              από την ενεργή πολιτική ΚΑΠ του ΟΠΕΚΕΠΕ.
            </p>
            {errorFor('schemes-fieldset') && (
              <p className="m-0 mt-2 text-sm font-semibold text-rose">{errorFor('schemes-fieldset')}</p>
            )}
            {schemeOptions.length === 0 ? (
              <p className="mt-4 text-sm text-ink-muted">Φόρτωση διαθέσιμων καθεστώτων…</p>
            ) : (
            <div className="mt-4 space-y-2.5">
              {schemeOptions.map((scheme) => {
                const checked = selectedSchemes.includes(scheme.id)
                const estimate = estimateFor(scheme.id)
                return (
                  <label
                    key={scheme.id}
                    className={clsx(
                      'flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 transition-colors',
                      checked ? 'border-brand/40 bg-brand/[0.07]' : 'border-[var(--border)] hover:bg-white/[0.03]',
                    )}
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleScheme(scheme.id)}
                      className="mt-0.5 h-5 w-5 shrink-0 cursor-pointer accent-brand"
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block text-sm font-semibold text-ink">{scheme.label}</span>
                      <span className="mt-0.5 block text-xs text-ink-muted">{scheme.description}</span>
                    </span>
                    {/* Τι προσθέτει ΑΥΤΟ το καθεστώς για τα εκτάρια που δηλώθηκαν μέχρι
                        στιγμής — ενδεικτικό, ο αυθεντικός υπολογισμός γίνεται on-chain. */}
                    {totalHectares > 0 && (
                      <span className="shrink-0 text-right">
                        <span
                          className={clsx(
                            'block font-mono text-sm font-semibold',
                            estimate > 0 ? (checked ? 'text-brand' : 'text-ink-muted') : 'text-ink-faint',
                          )}
                        >
                          {estimate > 0 ? `+ ${fmtEUR(estimate)}` : '—'}
                        </span>
                        {scheme.id === 'CIS-YF' && !isYoungFarmer && (
                          <span className="block text-[11px] text-ink-faint">μόνο νέοι γεωργοί</span>
                        )}
                      </span>
                    )}
                  </label>
                )
              })}
            </div>
            )}
            {/* Ενδεικτικό σύνολο — η επιφύλαξη είναι μέρος του μηνύματος, όχι ψιλά γράμματα:
                η τελική ενίσχυση κρίνεται από το ΛΠΙΣ, τα δικαιώματα και την πιστοποίηση
                των καθεστώτων από την Περιφέρεια. */}
            {totalHectares > 0 && estimatedTotal > 0 && (
              <div className="mt-4 rounded-xl border border-brand/25 bg-brand/[0.06] p-3.5">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <span className="text-sm font-semibold text-ink">
                    Ενδεικτικό σύνολο για {fmtHa(totalHectares)}
                  </span>
                  <span className="font-mono text-lg font-bold text-brand">{fmtEUR(estimatedTotal)}</span>
                </div>
                <p className="m-0 mt-1.5 text-xs text-ink-muted">
                  Εκτίμηση με βάση τα εκτάρια που δηλώνετε και τις τιμές της ενεργής ΚΑΠ. Το τελικό
                  ποσό προκύπτει μετά τη διασταύρωση με το ΛΠΙΣ, τον έλεγχο των ενεργών
                  δικαιωμάτων σας και την πιστοποίηση κάθε καθεστώτος από την Περιφέρεια — και
                  μειώνεται αν διαπιστωθεί υπερ-δήλωση έκτασης.
                </p>
              </div>
            )}
          </fieldset>
        </Card>

        {/* Parcels */}
        <Card
          header={
            <CardHeader
              title="Αγροτεμάχια"
              subtitle={`${fmtNum(parcels.length)} τεμάχια · σύνολο ${fmtHa(totalHectares)}`}
              action={
                <Button variant="secondary" size="sm" onClick={addParcel}>
                  Προσθήκη
                </Button>
              }
            />
          }
        >
          <div className="space-y-5">
            {effectiveParcels.map((parcel, index) => (
              <fieldset key={index} className="m-0 rounded-xl border border-[var(--border)] p-4">
                <legend className="px-2 text-sm font-bold text-ink">Αγροτεμάχιο {index + 1}</legend>
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <Input
                    id={`parcel-${index}-id`}
                    label="ΑΤΑΚ αγροτεμαχίου"
                    helper="Ο 11ψήφιος κωδικός από το Ε9."
                    placeholder="01234567890"
                    value={parcel.parcelId}
                    onChange={(e) => updateParcel(index, 'parcelId', e.target.value)}
                    error={errorFor(`parcel-${index}-id`)}
                  />
                  <Input
                    id={`parcel-${index}-ha`}
                    label="Έκταση (εκτάρια)"
                    type="number"
                    step="0.01"
                    min="0.01"
                    placeholder="5,50"
                    value={parcel.declaredHectares}
                    onChange={(e) => updateParcel(index, 'declaredHectares', e.target.value)}
                    error={errorFor(`parcel-${index}-ha`)}
                  />
                  <Select
                    id={`parcel-${index}-type`}
                    label="Κατηγορία γης"
                    value={parcel.landType}
                    disabled={!!registryFor(parcel.parcelId)?.landType}
                    helper={
                      registryFor(parcel.parcelId)?.landType ? 'Από το επίσημο μητρώο αγροτεμαχίων' : undefined
                    }
                    onChange={(e) => updateParcel(index, 'landType', e.target.value as LandType)}
                  >
                    {LAND_TYPES.map((lt) => (
                      <option key={lt.value} value={lt.value}>
                        {lt.label}
                      </option>
                    ))}
                  </Select>
                  <Input
                    id={`parcel-${index}-mun`}
                    label="Δήμος / κοινότητα"
                    placeholder="Δήμος Τρικκαίων"
                    value={parcel.municipality}
                    readOnly={!!registryFor(parcel.parcelId)?.municipality}
                    helper={
                      registryFor(parcel.parcelId)?.municipality ? 'Από το επίσημο μητρώο αγροτεμαχίων' : undefined
                    }
                    onChange={(e) => updateParcel(index, 'municipality', e.target.value)}
                    error={errorFor(`parcel-${index}-mun`)}
                  />
                </div>
                {parcels.length > 1 && (
                  <button
                    onClick={() => removeParcel(index)}
                    className="mt-3 inline-flex cursor-pointer items-center gap-1.5 text-sm text-rose hover:brightness-110"
                  >
                    <Trash2 size={14} /> Αφαίρεση
                  </button>
                )}
              </fieldset>
            ))}
          </div>
        </Card>

        <div className="flex flex-wrap items-center gap-4">
          <Button size="lg" onClick={goToReview} icon={<ArrowRight size={18} />}>
            Συνέχεια στον έλεγχο
          </Button>
          <p className="m-0 text-sm text-ink-muted">
            {fmtNum(parcels.length)} τεμάχια · {fmtHa(totalHectares)} · {fmtNum(selectedSchemes.length)} καθεστώτα
          </p>
        </div>
      </div>
    </OrgLayout>
  )
}

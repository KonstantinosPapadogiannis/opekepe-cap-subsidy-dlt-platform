import { useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Check, ArrowRight, ArrowLeft, Trash2, Award, Clock, CalendarClock } from 'lucide-react'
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
  useSubmitEntitlementRequest,
  useUpdateEntitlementRequest,
  useEntitlementCampaign,
  useEntitlementRequestDetail,
  useActivePolicy,
  KAP_PERIOD,
} from '../api/farmer'
import { fmtDeadline, fmtHa, fmtNum } from '../lib/format'

const LAND_USE = [
  { value: 'AC', label: 'Αρόσιμη γη (AC)' },
  { value: 'PC', label: 'Μόνιμες καλλιέργειες (PC)' },
  { value: 'PG', label: 'Μόνιμοι βοσκότοποι (PG)' },
]

interface ParcelForm {
  parcelId: string
  hectares: string
  landUseCode: string
}
const emptyParcel = (): ParcelForm => ({ parcelId: '', hectares: '', landUseCode: 'AC' })

interface FieldError {
  id: string
  message: string
}

function ErrorSummary({ errors }: { errors: FieldError[] }) {
  if (errors.length === 0) return null
  return (
    <div id="error-summary" role="alert" tabIndex={-1} className="rounded-2xl border border-rose/30 bg-rose/[0.07] p-4">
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

type Step = 'form' | 'review' | 'done'

export default function EntitlementRequest() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? ''
  const { data: farmer } = useFarmer(effectiveFarmerId)
  const { data: entitlements, isLoading: entLoading } = useEntitlements(effectiveFarmerId)
  const { data: campaign, isLoading: campLoading } = useEntitlementCampaign()
  const { data: existingReq, isLoading: reqLoading } = useEntitlementRequestDetail(effectiveFarmerId)
  const { data: policy } = useActivePolicy()
  const kapPeriod = policy?.kapPeriod || KAP_PERIOD
  const submit = useSubmitEntitlementRequest()
  const updateReq = useUpdateEntitlementRequest()

  const [step, setStep] = useState<Step>('form')
  const [parcels, setParcels] = useState<ParcelForm[]>([emptyParcel()])
  const [errors, setErrors] = useState<FieldError[]>([])
  const [prefilledFor, setPrefilledFor] = useState<string | null>(null)
  // Ποιά ενέργεια όντως εκτελέστηκε, «παγωμένη» τη στιγμή της υποβολής — το isEditing
  // παρακάτω είναι ζωντανό (πηγάζει από ένα polled query) και γυρίζει σε true αμέσως μετά
  // την ΠΡΩΤΗ υποβολή, μόλις η αίτηση επιστρέψει με δηλωμένα τεμάχια. Χωρίς αυτό το
  // στιγμιότυπο η οθόνη «done» έδειχνε κείμενο ενημέρωσης και διάβαζε το λάθος mutation.
  const [completedAction, setCompletedAction] = useState<'create' | 'update' | null>(null)
  const topRef = useRef<HTMLDivElement>(null)

  // Prefill the form with the farmer's existing declared parcels (edit mode), once
  // per farmer. Adjusted during render (not in an effect) per the React-recommended
  // pattern for syncing state to a prop/query change — avoids the extra
  // commit+re-render pass an effect-driven setState would cause.
  const isEditing = !!existingReq && existingReq.parcels.length > 0
  if (isEditing && existingReq && prefilledFor !== effectiveFarmerId) {
    setPrefilledFor(effectiveFarmerId)
    setParcels(
      existingReq.parcels.map((p) => ({
        parcelId: p.parcelId,
        hectares: String(p.hectares),
        landUseCode: p.landUseCode || 'AC',
      })),
    )
  }

  const mutation = isEditing ? updateReq : submit
  const windowOpen = campaign?.status === 'OPEN'

  const BREADCRUMB = [
    { label: 'Επισκόπηση', path: '/dashboard' },
    { label: 'Τα δικαιώματά μου', path: '/entitlements' },
    { label: 'Αίτηση δικαιωμάτων' },
  ]

  // ── Πύλη ΚΑΠ + παράθυρο υποβολής ──────────────────────────────────────────
  // Τα δικαιώματα χορηγούνται ΜΙΑ φορά ανά (αγρότη, περίοδο). Εντός του ανοιχτού
  // παραθύρου ο αγρότης υποβάλλει/επεξεργάζεται· μόλις κλείσει η προθεσμία, τρέχουν
  // οι έλεγχοι. Οι σκληροί κανόνες επιβάλλονται on-chain.
  if (step !== 'done') {
    if (entLoading || campLoading || reqLoading)
      return (
        <OrgLayout orgId="farmer" pageTitle="Αίτηση χορήγησης δικαιωμάτων">
          <PageSpinner />
        </OrgLayout>
      )

    if (entitlements) {
      return (
        <OrgLayout orgId="farmer" pageTitle="Αίτηση χορήγησης δικαιωμάτων" breadcrumb={BREADCRUMB}>
          <div className="mx-auto max-w-2xl space-y-6">
            <div>
              <p className="m-0 text-sm text-ink-muted">Περίοδος ΚΑΠ {kapPeriod}</p>
              <h1 className="m-0 mt-1 text-2xl font-bold text-ink">Αίτηση χορήγησης δικαιωμάτων</h1>
            </div>
            <Card>
              <div className="flex items-start gap-4">
                <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-brand/25 bg-brand/10 text-brand">
                  <Award size={22} />
                </span>
                <div className="min-w-0">
                  <h2 className="m-0 text-lg font-bold text-ink">Έχετε ήδη δικαιώματα ενίσχυσης</h2>
                  <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                    Σας έχουν εκδοθεί {fmtNum(entitlements.totalCount)} δικαιώματα για την περίοδο ΚΑΠ{' '}
                    {kapPeriod}. Τα δικαιώματα χορηγούνται μία φορά ανά περίοδο και ενεργοποιούνται
                    κάθε έτος με την Ενιαία Αίτηση Ενίσχυσης.
                  </p>
                  <div className="mt-4 flex flex-wrap gap-3">
                    <Button onClick={() => navigate('/entitlements')}>Τα δικαιώματά μου</Button>
                    <Button variant="secondary" onClick={() => navigate('/apply')}>
                      Νέα αίτηση ενιαίας ενίσχυσης
                    </Button>
                  </div>
                </div>
              </div>
            </Card>
          </div>
        </OrgLayout>
      )
    }

    // Παράθυρο κλειστό (ή δεν έχει ανοίξει) ΚΑΙ υπάρχει υποβεβλημένη αίτηση → υπό έλεγχο.
    if (!windowOpen && isEditing) {
      return (
        <OrgLayout orgId="farmer" pageTitle="Αίτηση χορήγησης δικαιωμάτων" breadcrumb={BREADCRUMB}>
          <div className="mx-auto max-w-2xl space-y-6">
            <div>
              <p className="m-0 text-sm text-ink-muted">Περίοδος ΚΑΠ {kapPeriod}</p>
              <h1 className="m-0 mt-1 text-2xl font-bold text-ink">Αίτηση χορήγησης δικαιωμάτων</h1>
            </div>
            <Card>
              <div className="flex items-start gap-4">
                <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-amber/30 bg-amber/10 text-amber">
                  <Clock size={22} />
                </span>
                <div className="min-w-0">
                  <h2 className="m-0 text-lg font-bold text-ink">Η προθεσμία έκλεισε — η αίτησή σας εξετάζεται</h2>
                  <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                    Η περίοδος υποβολής για το ΚΑΠ {kapPeriod} έκλεισε. Ακολουθούν οι έλεγχοι ΑΑΔΕ και
                    Περιφέρειας, η επιβεβαίωση ΛΠΙΣ και η εθνική κατανομή — θα ενημερωθείτε με email για
                    την έκδοση ή την απόρριψη των δικαιωμάτων σας.
                  </p>
                  <div className="mt-4">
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

    // Δεν υπάρχει ανοιχτό παράθυρο και δεν έχει υποβληθεί τίποτα → καμία ενέργεια δυνατή.
    if (!windowOpen) {
      return (
        <OrgLayout orgId="farmer" pageTitle="Αίτηση χορήγησης δικαιωμάτων" breadcrumb={BREADCRUMB}>
          <div className="mx-auto max-w-2xl space-y-6">
            <div>
              <p className="m-0 text-sm text-ink-muted">Περίοδος ΚΑΠ {kapPeriod}</p>
              <h1 className="m-0 mt-1 text-2xl font-bold text-ink">Αίτηση χορήγησης δικαιωμάτων</h1>
            </div>
            <Card>
              <div className="flex items-start gap-4">
                <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-ink-muted/25 bg-ink-muted/10 text-ink-muted">
                  <CalendarClock size={22} />
                </span>
                <div className="min-w-0">
                  <h2 className="m-0 text-lg font-bold text-ink">Δεν υπάρχει ανοιχτή περίοδος υποβολής</h2>
                  <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                    Η υποβολή αιτήσεων δικαιωμάτων για το ΚΑΠ {kapPeriod} δεν είναι αυτή τη στιγμή
                    ανοιχτή. Θα ενημερωθείτε μόλις ανοίξει η περίοδος.
                  </p>
                  <div className="mt-4">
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
  }

  const errorFor = (id: string) => errors.find((e) => e.id === id)?.message
  const totalHa = parcels.reduce((s, p) => s + (parseFloat(p.hectares) || 0), 0)

  const update = (i: number, field: keyof ParcelForm, value: string) =>
    setParcels((prev) =>
      // Ο κωδικός ΛΠΙΣ δεν περιέχει ποτέ κενά. Ένα κενό από επικόλληση αρκεί για να μην
      // ταιριάξει το τεμάχιο με το μητρώο, οπότε η επαλήθευση επιστρέφει 0 εκτάρια χωρίς
      // κανένα ορατό σφάλμα — γι' αυτό καθαρίζεται κατά την πληκτρολόγηση.
      prev.map((p, idx) => (idx === i ? { ...p, [field]: field === 'parcelId' ? value.trim() : value } : p)),
    )
  const add = () => setParcels((prev) => [...prev, emptyParcel()])
  const remove = (i: number) => setParcels((prev) => prev.filter((_, idx) => idx !== i))

  const validate = (): FieldError[] => {
    const found: FieldError[] = []
    parcels.forEach((p, i) => {
      if (!p.parcelId.trim()) found.push({ id: `p-${i}-id`, message: `Αγροτεμάχιο ${i + 1}: κωδικός ΛΠΙΣ` })
      const ha = parseFloat(p.hectares)
      if (isNaN(ha) || ha <= 0) found.push({ id: `p-${i}-ha`, message: `Αγροτεμάχιο ${i + 1}: έγκυρη έκταση` })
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

  const onConfirmed = async () => {
    const wasEditing = isEditing
    try {
      await mutation.mutateAsync({
        parcels: parcels.map((p) => ({
          parcelId: p.parcelId.trim(),
          hectares: parseFloat(p.hectares),
          landUseCode: p.landUseCode,
        })),
      })
      setCompletedAction(wasEditing ? 'update' : 'create')
      setStep('done')
      topRef.current?.scrollIntoView()
    } catch {
      /* mutation.isError */
    }
  }

  if (step === 'done') {
    const wasUpdate = completedAction === 'update'
    // Το mutation που ΟΝΤΩΣ εκτελέστηκε — όχι το ζωντανό `mutation`, που έχει ήδη γυρίσει
    // στο updateReq μέχρι να φτάσει εδώ το render της πρώτης υποβολής.
    const doneMutation = wasUpdate ? updateReq : submit
    return (
      <OrgLayout orgId="farmer" pageTitle={wasUpdate ? 'Η αίτηση ενημερώθηκε' : 'Η αίτηση υποβλήθηκε'}>
        <div className="mx-auto max-w-2xl scroll-mt-24 space-y-6" ref={topRef}>
          <Card className="text-center">
            <span className="mx-auto grid h-16 w-16 place-items-center rounded-2xl border border-brand/30 bg-brand/10 text-brand shadow-[0_0_40px_-8px_rgba(16,185,129,0.7)]">
              <Check size={34} strokeWidth={2.4} />
            </span>
            <h1 className="mt-5 text-2xl font-bold text-ink">
              {wasUpdate ? 'Η αίτηση δικαιωμάτων ενημερώθηκε' : 'Η αίτηση δικαιωμάτων υποβλήθηκε'}
            </h1>
            <p className="mt-2 text-sm text-ink-muted">
              Μπορείτε να την επεξεργαστείτε ξανά όσο η προθεσμία είναι ανοιχτή. Μόλις κλείσει, θα
              ενημερωθείτε με email για την έκδοση ή απόρριψη των δικαιωμάτων σας.
            </p>
          </Card>
          <BlockchainRecord
            txId={doneMutation.data?.txId ?? '—'}
            timestamp={new Date().toISOString()}
            headline="Η αίτησή σας καταγράφηκε οριστικά στο μητρώο"
          />
          <div className="flex flex-wrap gap-3">
            <Button onClick={() => navigate('/entitlements')}>Τα δικαιώματά μου</Button>
            <Button variant="secondary" onClick={() => navigate('/dashboard')}>
              Επισκόπηση
            </Button>
          </div>
        </div>
      </OrgLayout>
    )
  }

  if (step === 'review') {
    return (
      <OrgLayout
        orgId="farmer"
        pageTitle="Έλεγχος αίτησης"
        breadcrumb={[
          { label: 'Επισκόπηση', path: '/dashboard' },
          { label: 'Τα δικαιώματά μου', path: '/entitlements' },
          { label: 'Αίτηση δικαιωμάτων' },
        ]}
      >
        <div className="mx-auto max-w-3xl scroll-mt-24 space-y-6" ref={topRef}>
          <h1 className="text-2xl font-bold text-ink">Ελέγξτε τα στοιχεία πριν την υπογραφή</h1>
          {mutation.isError && (
            <Alert variant="error" title="Η υποβολή δεν ολοκληρώθηκε">
              {mutation.error?.message ?? 'Παρουσιάστηκε σφάλμα. Δοκιμάστε ξανά.'}
            </Alert>
          )}
          <Card header={<CardHeader title="Στοιχεία αιτούντος" />}>
            <dl className="m-0">
              <SummaryRow label="ΑΦΜ" value={<span className="font-mono">{(farmer?.afm ?? effectiveFarmerId) || '—'}</span>} />
              <SummaryRow label="Ονοματεπώνυμο" value={farmer ? `${farmer.firstName} ${farmer.lastName}` : '—'} />
              <SummaryRow label="Περίοδος ΚΑΠ" value={kapPeriod} />
            </dl>
          </Card>
          <Card header={<CardHeader title="Δηλωθέντα αγροτεμάχια" subtitle={`Σύνολο ${fmtHa(totalHa)}`} />}>
            <dl className="m-0">
              {parcels.map((p, i) => (
                <SummaryRow
                  key={i}
                  label={`Αγροτεμάχιο ${i + 1}`}
                  value={
                    <span className="font-mono text-xs">
                      ΛΠΙΣ {p.parcelId} · {fmtHa(parseFloat(p.hectares) || 0)} ·{' '}
                      {LAND_USE.find((lu) => lu.value === p.landUseCode)?.label}
                    </span>
                  }
                  onChange={() => setStep('form')}
                />
              ))}
            </dl>
          </Card>
          <Alert variant="info" title="Ψηφιακή υπογραφή">
            Θα υπογράψετε δύο φορές με το ΟΠΕΚΕΠΕ Wallet. Η αίτηση καταχωρίζεται οριστικά στο μητρώο.
          </Alert>
          <div className="flex flex-wrap gap-3">
            <Button size="lg" onClick={onConfirmed} loading={mutation.isPending} icon={<Check size={18} />}>
              {isEditing ? 'Υπογραφή και αποθήκευση αλλαγών' : 'Υπογραφή και υποβολή'}
            </Button>
            <Button variant="secondary" size="lg" onClick={() => setStep('form')} icon={<ArrowLeft size={16} />}>
              Διόρθωση
            </Button>
          </div>
        </div>
      </OrgLayout>
    )
  }

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Αίτηση χορήγησης δικαιωμάτων"
      breadcrumb={[
        { label: 'Επισκόπηση', path: '/dashboard' },
        { label: 'Τα δικαιώματά μου', path: '/entitlements' },
        { label: 'Αίτηση δικαιωμάτων' },
      ]}
    >
      <div className="mx-auto max-w-3xl scroll-mt-24 space-y-6" ref={topRef}>
        <ErrorSummary errors={errors} />

        {/* Οι κανόνες με τους οποίους θα υπολογιστούν τα δικαιώματα — αν δεν είναι ζωντανοί
            ή δεν είναι σε ισχύ, φαίνεται πριν την υποβολή. */}
        <PolicyStatusNotice policy={policy} />

        <div>
          <p className="m-0 text-sm text-ink-muted">Περίοδος ΚΑΠ {kapPeriod}</p>
          <h1 className="m-0 mt-1 text-2xl font-bold text-ink">
            {isEditing ? 'Επεξεργασία αίτησης δικαιωμάτων' : 'Αίτηση χορήγησης δικαιωμάτων'}
          </h1>
        </div>

        {campaign?.deadline && (
          <Alert variant="warning" title="Προθεσμία υποβολής">
            Μπορείτε να υποβάλετε ή να επεξεργαστείτε την αίτησή σας έως <strong>{fmtDeadline(campaign.deadline)}</strong>.
            Μετά το κλείσιμο της προθεσμίας ξεκινούν οι έλεγχοι από ΑΑΔΕ, Περιφέρεια και ΛΠΙΣ.
          </Alert>
        )}

        <Alert variant="info" title="Τα δικαιώματα χορηγούνται μία φορά ανά περίοδο ΚΑΠ">
          {isEditing
            ? 'Έχετε ήδη υποβάλει αίτηση για αυτή την περίοδο. Όσο η προθεσμία είναι ανοιχτή μπορείτε να προσθέσετε, να αφαιρέσετε ή να τροποποιήσετε αγροτεμάχια.'
            : 'Κατανέμονται βάσει των επιλέξιμων εκτάσεών σας και ενεργοποιούνται κάθε έτος με την αίτηση ενιαίας ενίσχυσης.'}
        </Alert>

        <Card
          header={
            <CardHeader
              title="Επιλέξιμα αγροτεμάχια"
              subtitle={`${fmtNum(parcels.length)} τεμάχια · σύνολο ${fmtHa(totalHa)}`}
              action={
                <Button variant="secondary" size="sm" onClick={add}>
                  Προσθήκη
                </Button>
              }
            />
          }
        >
          <div className="space-y-5">
            {parcels.map((parcel, i) => (
              <fieldset key={i} className="m-0 rounded-xl border border-[var(--border)] p-4">
                <legend className="px-2 text-sm font-bold text-ink">Αγροτεμάχιο {i + 1}</legend>
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                  <Input
                    id={`p-${i}-id`}
                    label="Κωδικός ΛΠΙΣ"
                    helper="13ψήφιος κωδικός."
                    placeholder="4110212300457"
                    value={parcel.parcelId}
                    onChange={(e) => update(i, 'parcelId', e.target.value)}
                    error={errorFor(`p-${i}-id`)}
                  />
                  <Input
                    id={`p-${i}-ha`}
                    label="Έκταση (εκτάρια)"
                    type="number"
                    step="0.01"
                    min="0.01"
                    value={parcel.hectares}
                    onChange={(e) => update(i, 'hectares', e.target.value)}
                    error={errorFor(`p-${i}-ha`)}
                  />
                  <Select id={`p-${i}-use`} label="Χρήση γης" value={parcel.landUseCode} onChange={(e) => update(i, 'landUseCode', e.target.value)}>
                    {LAND_USE.map((lu) => (
                      <option key={lu.value} value={lu.value}>
                        {lu.label}
                      </option>
                    ))}
                  </Select>
                </div>
                {parcels.length > 1 && (
                  <button
                    onClick={() => remove(i)}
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
            {fmtNum(parcels.length)} τεμάχια · {fmtHa(totalHa)}
          </p>
        </div>
      </div>
    </OrgLayout>
  )
}

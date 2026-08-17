import { useState } from 'react'
import { ScrollText, Pencil, ShieldCheck, AlertTriangle, Trash2, Plus, Layers } from 'lucide-react'
import { Card, CardHeader } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Badge } from '../../components/ui/Badge'
import { Alert } from '../../components/ui/Alert'
import { Modal } from '../../components/ui/Modal'
import { Input } from '../../components/ui/Input'
import { Spinner } from '../../components/ui/Spinner'
import { useActivePolicy, useUpdatePolicy } from '../../api/admin'
import { DEFAULT_CAP_POLICY } from '../../api/defaultPolicy'
import type { EligibilityPolicy, PaymentScheme } from '../../types'

function fmtDate(iso?: string) {
  if (!iso) return '—'
  const d = new Date(iso)
  return isNaN(d.getTime())
    ? iso
    : new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(d)
}

function fmtEUR(n?: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n ?? 0)
}

function fmtPct(f: number) {
  return `${Math.round(f * 100)}%`
}

// Bump the trailing -vN so a change always carries a fresh version (the chaincode
// rejects re-using an existing version string).
function nextVersion(v: string): string {
  const m = v.match(/^(.*-v)(\d+)$/)
  if (m) return `${m[1]}${Number(m[2]) + 1}`
  return `${v}-v2`
}

// yyyy-mm-dd (for <input type=date>) ↔ RFC3339.
const toDateInput = (iso: string) => (iso && iso.length >= 10 ? iso.slice(0, 10) : '')

// Τα δύο «βασικά» καθεστώτα, ίδιος ορισμός με το subsidy-chaincode (isBaseScheme στο
// eligibility_contract.go): δεν είναι συμπληρώματα και δεν διαβάζονται τα πεδία τους.
const isBaseScheme = (key: string) => key === 'BISS' || key === 'CIS-YF'

// Ένα καθεστώς πληρωμής ως γραμμή φόρμας (όλα string για ελεγχόμενα inputs). Το `key`
// είναι το on-chain ID (π.χ. BISS) που πρέπει να ταυτίζεται με ό,τι επιλέγει ο αγρότης.
interface SchemeRow {
  key: string
  name: string
  baseValuePerHectare: string
  maxPaymentEuros: string
  maxHectares: string
}

const emptyScheme = (): SchemeRow => ({
  key: '',
  name: '',
  baseValuePerHectare: '',
  maxPaymentEuros: '',
  maxHectares: '',
})

// number|undefined → string πεδίου (κενό όταν δεν έχει τιμή, ώστε να μη γράφεται 0 όπου
// το scheme δεν ορίζει το πεδίο).
const optStr = (n?: number) => (n === undefined || n === null ? '' : String(n))

export interface PolicyForm {
  version: string
  kapPeriod: string
  effectiveDate: string
  expiryDate: string
  minHectares: string
  maxHectares: string
  minAge: string
  maxDebtEuros: string
  baseValuePerHectare: string
  youngFarmerBonusFactor: string
  maxEntitlementsPerFarmer: string
  thresholdEuros: string
  bonusFactor: string
  bonusMaxHectares: string
  bonusMaxAge: string
  schemes: SchemeRow[]
}

export function toForm(p: EligibilityPolicy, bump: boolean): PolicyForm {
  return {
    version: bump ? nextVersion(p.version) : p.version,
    kapPeriod: p.kapPeriod || '2023-2027',
    effectiveDate: toDateInput(p.effectiveDate),
    expiryDate: toDateInput(p.expiryDate),
    minHectares: String(p.eligibility.minHectares),
    maxHectares: String(p.eligibility.maxHectares),
    minAge: String(p.eligibility.minAge),
    // optStr όπως και το bonusMaxAge: προαιρετικό πεδίο, όπου «απόν» σημαίνει «κανένα
    // κατώφλι οφειλής» — ουσιωδώς διαφορετικό από «κατώφλι 0 €» και δεν πρέπει να
    // εμφανιστεί ως τέτοιο στη φόρμα.
    maxDebtEuros: optStr(p.eligibility.maxDebtEuros),
    baseValuePerHectare: String(p.entitlementRules.baseValuePerHectare),
    youngFarmerBonusFactor: String(p.entitlementRules.youngFarmerBonusFactor),
    maxEntitlementsPerFarmer: String(p.entitlementRules.maxEntitlementsPerFarmer),
    thresholdEuros: String(p.escalation.thresholdEuros),
    bonusFactor: String(p.youngFarmerBonus.bonusFactor),
    bonusMaxHectares: String(p.youngFarmerBonus.maxHectares),
    // optStr (όχι String): το maxAge είναι προαιρετικό — απόν σημαίνει «καμία ρητή
    // ανώτατη ηλικία», που δεν είναι το ίδιο με 0 και δεν πρέπει να εμφανιστεί ως τέτοιο.
    bonusMaxAge: optStr(p.youngFarmerBonus.maxAge),
    schemes: Object.entries(p.paymentSchemes ?? {}).map(([key, ps]) => ({
      key,
      name: ps.name ?? '',
      baseValuePerHectare: optStr(ps.baseValuePerHectare),
      maxPaymentEuros: optStr(ps.maxPaymentEuros),
      maxHectares: optStr(ps.maxHectares),
    })),
  }
}

// Build the paymentSchemes record from the edited rows. A field left blank is omitted
// (not coerced to 0) so the on-chain scheme keeps only the attributes it actually defines.
function toPaymentSchemes(rows: SchemeRow[]): Record<string, PaymentScheme> {
  const num = (s: string) => Number(s)
  const out: Record<string, PaymentScheme> = {}
  for (const r of rows) {
    const key = r.key.trim()
    if (!key) continue
    const ps: PaymentScheme = { name: r.name.trim() }
    if (r.baseValuePerHectare !== '') ps.baseValuePerHectare = num(r.baseValuePerHectare)
    if (r.maxPaymentEuros !== '') ps.maxPaymentEuros = num(r.maxPaymentEuros)
    if (r.maxHectares !== '') ps.maxHectares = num(r.maxHectares)
    out[key] = ps
  }
  return out
}

// Merge the edited fields back onto the base policy, preserving the penaltyRules and
// eligibility categories that the form does not edit. paymentSchemes are now edited in
// the form. Server-set metadata (updatedBy/updatedAt/txId) is dropped — the chaincode fills it.
export function toPolicy(base: EligibilityPolicy, f: PolicyForm): EligibilityPolicy {
  const num = (s: string) => Number(s)
  return {
    version: f.version.trim(),
    kapPeriod: f.kapPeriod.trim(),
    effectiveDate: `${f.effectiveDate}T00:00:00Z`,
    expiryDate: `${f.expiryDate}T23:59:59Z`,
    eligibility: {
      ...base.eligibility,
      minHectares: num(f.minHectares),
      maxHectares: num(f.maxHectares),
      minAge: num(f.minAge),
      // ΛΠ-08 — γράφεται ΡΗΤΑ, όχι μέσω του spread. Μέχρι τώρα το κατώφλι οφειλής
      // επιβίωνε μόνο επειδή τύχαινε να το κουβαλάει το `...base.eligibility`: ο
      // ΟΠΕΚΕΠΕ δεν είχε πουθενά να το δει ούτε να το αλλάξει, κι ας είναι ο κανόνας
      // που ΑΠΟΡΡΙΠΤΕΙ αγρότες. Κενό = καμία ρητή τιμή (undefined → το JSON.stringify
      // το παραλείπει), που η ΑΑΔΕ διαβάζει ως «κανένα κατώφλι, κρίνε μόνο από το
      // μητρώο» — γι' αυτό ΔΕΝ γράφεται 0, που θα ήταν κατώφλι μηδενικής ανοχής.
      maxDebtEuros: f.maxDebtEuros !== '' ? num(f.maxDebtEuros) : undefined,
    },
    // Spread του base, όπως ήδη γίνεται στο eligibility: το αντικείμενο χτιζόταν από το
    // μηδέν και ΚΑΘΕ πεδίο εκτός των δύο παρακάτω σβηνόταν σιωπηλά σε κάθε ενημέρωση
    // πολιτικής — έτσι χανόταν το maxAge και το chaincode έπεφτε στην ενσωματωμένη
    // προεπιλογή του (40), δηλαδή ο κανόνας έπαυε να ζει στην πολιτική. Το spread κρατά
    // και όποιο πεδίο προστεθεί εδώ στο μέλλον χωρίς να χρειαστεί αλλαγή σε αυτή τη
    // συνάρτηση — ακριβώς η προστασία που έλειπε.
    youngFarmerBonus: {
      ...base.youngFarmerBonus,
      bonusFactor: num(f.bonusFactor),
      maxHectares: num(f.bonusMaxHectares),
      // Κενό πεδίο = καμία ρητή ανώτατη ηλικία. Γράφεται undefined (το JSON.stringify το
      // παραλείπει) και ΟΧΙ 0 — το chaincode διαβάζει το 0/απόν ως «κράτα την προεπιλογή»,
      // ενώ ένα γραμμένο 0 θα ήταν πραγματικό όριο που κανένας δεν ικανοποιεί.
      maxAge: f.bonusMaxAge !== '' ? num(f.bonusMaxAge) : undefined,
    },
    penaltyRules: base.penaltyRules,
    paymentSchemes: toPaymentSchemes(f.schemes),
    entitlementRules: {
      baseValuePerHectare: num(f.baseValuePerHectare),
      youngFarmerBonusFactor: num(f.youngFarmerBonusFactor),
      maxEntitlementsPerFarmer: num(f.maxEntitlementsPerFarmer),
    },
    escalation: {
      thresholdEuros: num(f.thresholdEuros),
    },
  }
}

export function validate(f: PolicyForm, base: EligibilityPolicy, isNew: boolean): string | null {
  if (!f.version.trim()) return 'Η έκδοση είναι υποχρεωτική.'
  if (!isNew && f.version.trim() === base.version)
    return 'Δώστε νέα έκδοση — δεν επιτρέπεται επανάχρηση της τρέχουσας.'
  if (!/^\d{4}-\d{4}$/.test(f.kapPeriod.trim())) return 'Η περίοδος ΚΑΠ πρέπει να έχει μορφή ΕΕΕΕ-ΕΕΕΕ (π.χ. 2023-2027).'
  if (!f.effectiveDate || !f.expiryDate) return 'Ημερομηνία έναρξης και λήξης είναι υποχρεωτικές.'
  if (new Date(f.effectiveDate) >= new Date(f.expiryDate))
    return 'Η ημερομηνία έναρξης πρέπει να προηγείται της λήξης.'
  const nums: [string, string][] = [
    ['minHectares', f.minHectares], ['maxHectares', f.maxHectares], ['minAge', f.minAge],
    ['baseValuePerHectare', f.baseValuePerHectare], ['youngFarmerBonusFactor', f.youngFarmerBonusFactor],
    ['maxEntitlementsPerFarmer', f.maxEntitlementsPerFarmer], ['thresholdEuros', f.thresholdEuros],
    ['bonusFactor', f.bonusFactor], ['bonusMaxHectares', f.bonusMaxHectares],
  ]
  for (const [, v] of nums) {
    if (v === '' || isNaN(Number(v)) || Number(v) < 0) return 'Όλες οι αριθμητικές τιμές πρέπει να είναι μη-αρνητικοί αριθμοί.'
  }
  if (Number(f.maxHectares) <= Number(f.minHectares))
    return 'Τα μέγιστα εκτάρια πρέπει να είναι μεγαλύτερα από τα ελάχιστα.'

  // ΛΠ-08 — ανώτατη ανεκτή οφειλή. Προαιρετική (κενό = κανένα κατώφλι· η ΑΑΔΕ κρίνει
  // τότε αποκλειστικά από το μητρώο της), αλλά ποτέ αρνητική: αρνητικό κατώφλι θα
  // απέκλειε ακόμη και αγρότη με μηδενική οφειλή. Ίδιος έλεγχος με το chaincode
  // (validatePolicy), ώστε ο διαχειριστής να το μάθει εδώ και όχι από αποτυχία
  // συναλλαγής αφού έχει ήδη ζητήσει τη συνυπογραφή του Υπουργείου.
  if (f.maxDebtEuros !== '') {
    const debt = Number(f.maxDebtEuros)
    if (isNaN(debt) || debt < 0)
      return 'Η ανώτατη ανεκτή οφειλή πρέπει να είναι μη-αρνητικό ποσό σε ευρώ (κενό = κανένα κατώφλι).'
  }

  // Ανώτατη ηλικία νέου γεωργού — προαιρετική (κενό = ισχύει η προεπιλογή του chaincode),
  // αλλά αν δοθεί πρέπει να είναι πραγματικό όριο: ακέραιη, θετική, και πάνω από την
  // ελάχιστη ηλικία. Διαφορετικά κανένας αγρότης δεν θα ικανοποιούσε ταυτόχρονα τα δύο
  // ηλικιακά όρια και η κατηγορία ΝΕΟΣ ΓΕΩΡΓΟΣ θα γινόταν αδύνατη χωρίς προφανή λόγο.
  if (f.bonusMaxAge !== '') {
    const maxAge = Number(f.bonusMaxAge)
    if (isNaN(maxAge) || maxAge <= 0 || !Number.isInteger(maxAge))
      return 'Η ανώτατη ηλικία νέου γεωργού πρέπει να είναι θετικός ακέραιος αριθμός ετών (π.χ. 40).'
    if (maxAge <= Number(f.minAge))
      return 'Η ανώτατη ηλικία νέου γεωργού πρέπει να είναι μεγαλύτερη από την ελάχιστη ηλικία επιλεξιμότητας.'
  }

  // Καθεστώτα πληρωμής — το chaincode απαιτεί τουλάχιστον ένα· εμείς ελέγχουμε επιπλέον
  // μοναδικά/μη-κενά keys, ονομασία, και μη-αρνητικές αριθμητικές τιμές.
  if (f.schemes.length === 0) return 'Πρέπει να οριστεί τουλάχιστον ένα καθεστώς πληρωμής.'
  const keys = new Set<string>()
  for (const s of f.schemes) {
    const key = s.key.trim()
    if (!key) return 'Κάθε καθεστώς χρειάζεται κωδικό (π.χ. BISS).'
    if (keys.has(key)) return `Διπλότυπος κωδικός καθεστώτος: «${key}».`
    keys.add(key)
    if (!s.name.trim()) return `Το καθεστώς «${key}» χρειάζεται ονομασία.`
    for (const v of [s.baseValuePerHectare, s.maxPaymentEuros, s.maxHectares]) {
      if (v !== '' && (isNaN(Number(v)) || Number(v) < 0))
        return `Μη έγκυρη αριθμητική τιμή στο καθεστώς «${key}» — χρησιμοποιήστε μη-αρνητικούς αριθμούς.`
    }
  }
  return null
}

function Field({
  label, value, onChange, type = 'number', step, helper,
}: { label: string; value: string; onChange: (v: string) => void; type?: string; step?: string; helper?: string }) {
  return (
    <Input
      label={label}
      value={value}
      type={type}
      step={step}
      helper={helper}
      onChange={(e) => onChange(e.target.value)}
    />
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-gray-200 bg-white p-3">
      <p className="text-xs text-gray-500">{label}</p>
      <p className="mt-0.5 text-base font-semibold text-gray-900">{value}</p>
    </div>
  )
}

export function PolicyCard() {
  const { data: policy, isLoading } = useActivePolicy()
  const updateMutation = useUpdatePolicy()

  const isNew = !policy
  const base = policy ?? DEFAULT_CAP_POLICY

  const [open, setOpen] = useState(false)
  const [form, setForm] = useState<PolicyForm>(() => toForm(base, false))
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)

  const openEditor = () => {
    setForm(toForm(base, !isNew)) // bump version when changing an existing policy
    setError(null)
    setOpen(true)
  }

  // Μόνο τα string-πεδία περνούν από το `set` (το `schemes` έχει δικούς του handlers).
  const set = (k: Exclude<keyof PolicyForm, 'schemes'>) => (v: string) =>
    setForm((f) => ({ ...f, [k]: v }))

  const setScheme = (i: number, k: keyof SchemeRow) => (v: string) =>
    setForm((f) => ({ ...f, schemes: f.schemes.map((s, idx) => (idx === i ? { ...s, [k]: v } : s)) }))
  const addScheme = () => setForm((f) => ({ ...f, schemes: [...f.schemes, emptyScheme()] }))
  const removeScheme = (i: number) => setForm((f) => ({ ...f, schemes: f.schemes.filter((_, idx) => idx !== i) }))

  const handleSubmit = async () => {
    const err = validate(form, base, isNew)
    if (err) {
      setError(err)
      return
    }
    try {
      await updateMutation.mutateAsync(toPolicy(base, form))
      setOpen(false)
      setSuccess(isNew ? 'Η πολιτική ΚΑΠ φορτώθηκε στο blockchain.' : `Νέα έκδοση πολιτικής «${form.version.trim()}» ενεργοποιήθηκε.`)
      setTimeout(() => setSuccess(null), 5000)
    } catch (e) {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      const msg = (e as any)?.response?.data?.error ?? (e as Error)?.message ?? 'Άγνωστο σφάλμα'
      setError(`Η αλλαγή απέτυχε: ${msg}`)
    }
  }

  return (
    <>
      {success && (
        <Alert variant="success" onClose={() => setSuccess(null)}>
          {success}
        </Alert>
      )}

      <Card
        header={
          <CardHeader
            title="Πολιτική ΚΑΠ"
            subtitle="Ενεργοί κανόνες επιλεξιμότητας, ποινών & αξίας δικαιωμάτων (on-chain)"
            action={
              <Button
                variant="primary"
                icon={<Pencil size={15} />}
                onClick={openEditor}
                disabled={isLoading}
              >
                {isNew ? 'Φόρτωση πολιτικής' : 'Αλλαγή πολιτικής'}
              </Button>
            }
          />
        }
      >
        {isLoading ? (
          <div className="flex justify-center py-8"><Spinner /></div>
        ) : isNew ? (
          <div className="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50 p-4">
            <AlertTriangle size={18} className="mt-0.5 shrink-0 text-amber-600" />
            <div>
              <p className="text-sm font-semibold text-amber-900">Δεν υπάρχει ενεργή πολιτική ΚΑΠ</p>
              <p className="mt-1 text-sm text-amber-800">
                Πατήστε «Φόρτωση πολιτικής» για να καταχωρήσετε τη βασική πολιτική {DEFAULT_CAP_POLICY.version} στο ledger.
              </p>
            </div>
          </div>
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
              <ScrollText size={18} className="text-green-700" />
              <span className="text-lg font-bold text-gray-900">{policy!.version}</span>
              {/* ΛΠ-10: «Ενεργή» σήμαινε μόνο «είναι ο ACTIVE δείκτης». Πλέον δείχνει και
                  αν η πολιτική είναι όντως μέσα στο παράθυρο ισχύος της. */}
              {policy!.timeValidity === 'EXPIRED' ? (
                <Badge variant="red" dot>Έληξε</Badge>
              ) : policy!.timeValidity === 'NOT_YET_EFFECTIVE' ? (
                <Badge variant="orange" dot>Δεν ισχύει ακόμη</Badge>
              ) : (
                <Badge variant="green" dot>Ενεργή</Badge>
              )}
              {policy!.kapPeriod && <Badge variant="gray">ΚΑΠ {policy!.kapPeriod}</Badge>}
              <span className="text-xs text-gray-500">
                Ισχύς: {fmtDate(policy!.effectiveDate)} — {fmtDate(policy!.expiryDate)}
              </span>
            </div>

            {policy!.timeValidity && policy!.timeValidity !== 'ACTIVE' && (
              <div className="flex items-start gap-3 rounded-xl border border-red-200 bg-red-50 p-4">
                <AlertTriangle size={18} className="mt-0.5 shrink-0 text-red-600" />
                <div>
                  <p className="text-sm font-semibold text-red-900">
                    {policy!.timeValidity === 'EXPIRED'
                      ? 'Η ενεργή πολιτική έχει λήξει — το σύστημα δεν αξιολογεί αιτήσεις'
                      : 'Η ενεργή πολιτική δεν έχει τεθεί ακόμη σε ισχύ'}
                  </p>
                  <p className="mt-1 text-sm text-red-800">
                    {policy!.timeValidity === 'EXPIRED'
                      ? `Η ισχύς της ${policy!.version} έληξε στις ${fmtDate(policy!.expiryDate)}. Κάθε αξιολόγηση επιλεξιμότητας και κάθε απόδοση δικαιωμάτων απορρίπτεται από τα chaincodes μέχρι να ενεργοποιηθεί νέα έκδοση.`
                      : `Η ${policy!.version} τίθεται σε ισχύ στις ${fmtDate(policy!.effectiveDate)}. Μέχρι τότε τα chaincodes δεν εκτελούν αξιολογήσεις ούτε αποδίδουν δικαιώματα.`}
                  </p>
                </div>
              </div>
            )}

            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <Stat label="Αξία ανά εκτάριο" value={fmtEUR(policy!.entitlementRules.baseValuePerHectare)} />
              <Stat label="Όριο κλιμάκωσης" value={fmtEUR(policy!.escalation.thresholdEuros)} />
              <Stat label="Bonus νέων γεωργών" value={fmtPct(policy!.entitlementRules.youngFarmerBonusFactor)} />
              <Stat label="Μέγ. δικαιώματα/αγρότη" value={String(policy!.entitlementRules.maxEntitlementsPerFarmer)} />
              <Stat label="Ελάχ. εκτάρια" value={`${policy!.eligibility.minHectares} ha`} />
              <Stat label="Μέγ. εκτάρια" value={`${policy!.eligibility.maxHectares} ha`} />
              <Stat label="Ελάχ. ηλικία" value={`${policy!.eligibility.minAge} ετών`} />
              {/* Δείχνει την τιμή που ΟΝΤΩΣ εφαρμόζεται: όταν η πολιτική δεν ορίζει
                  maxAge, το entitlement-chaincode κρίνει με την ενσωματωμένη προεπιλογή
                  του (40). Σιωπή εδώ θα άφηνε τον διαχειριστή να νομίζει ότι δεν υπάρχει
                  ηλικιακό όριο για τη ΝΕΟΣ ΓΕΩΡΓΟΣ, ενώ υπάρχει και απορρίπτει εγγραφές. */}
              <Stat
                label="Ανώτ. ηλικία νέου γεωργού"
                value={
                  policy!.youngFarmerBonus.maxAge
                    ? `${policy!.youngFarmerBonus.maxAge} ετών`
                    : '40 ετών (προεπιλογή)'
                }
              />
              {/* ΛΠ-08 — το κατώφλι που εφαρμόζει η ΑΑΔΕ σε κάθε έλεγχο ενημερότητας.
                  Χωρίς αυτό στην οθόνη, ο μόνος κανόνας που ΑΠΟΡΡΙΠΤΕΙ αγρότες ήταν
                  αόρατος στον ίδιο τον φορέα που τον ορίζει. Το «χωρίς κατώφλι» δεν
                  είναι κενό πεδίο αλλά ρητή κατάσταση: η κρίση γίνεται τότε μόνο από
                  το μητρώο της ΑΑΔΕ, ανεξαρτήτως ποσού. */}
              <Stat
                label="Ανώτ. ανεκτή οφειλή"
                value={
                  policy!.eligibility.maxDebtEuros
                    ? fmtEUR(policy!.eligibility.maxDebtEuros)
                    : 'χωρίς κατώφλι'
                }
              />
              <Stat label="Καθεστώτα πληρωμής" value={String(Object.keys(policy!.paymentSchemes ?? {}).length)} />
            </div>

            <div>
              <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-gray-500">Κλίμακα ποινών (διαφορά εκτάσεων)</p>
              <div className="flex flex-wrap gap-2">
                {policy!.penaltyRules.map((r, i) => (
                  <span key={i} className="rounded-lg border border-gray-200 bg-gray-50 px-2.5 py-1 text-xs text-gray-700">
                    ≤ {fmtPct(r.maxDiffPercent)} →{' '}
                    {r.penaltyFactor === -1 ? (
                      <span className="font-semibold text-red-600">αποκλεισμός</span>
                    ) : r.penaltyFactor === 0 ? (
                      <span className="font-semibold text-green-700">καμία</span>
                    ) : (
                      <span className="font-semibold text-orange-600">−{fmtPct(r.penaltyFactor)}</span>
                    )}
                  </span>
                ))}
              </div>
            </div>

            {Object.keys(policy!.paymentSchemes ?? {}).length > 0 && (
              <div>
                <p className="mb-2 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-gray-500">
                  <Layers size={13} /> Καθεστώτα πληρωμής
                </p>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  {Object.entries(policy!.paymentSchemes).map(([key, ps]) => (
                    <div key={key} className="flex min-w-0 items-start justify-between gap-3 rounded-lg border border-gray-200 bg-white px-3 py-2">
                      <div className="min-w-0">
                        <p className="truncate text-sm font-semibold text-gray-900">{ps.name || key}</p>
                        {/* ΛΠ-11 — τα BISS και CIS-YF δεν πληρώνονται από τα δικά τους πεδία: το
                            πρώτο είναι η βάση (αξία δικαιώματος) και το δεύτερο η προσαύξηση
                            νέου γεωργού. Χωρίς αυτή τη σήμανση, ο ΟΠΕΚΕΠΕ θα άλλαζε εδώ
                            αριθμούς νομίζοντας ότι αλλάζει την πληρωμή. */}
                        {isBaseScheme(key) && (
                          <p className="mt-0.5 text-xs font-medium text-amber-700">
                            {key === 'BISS'
                              ? 'Υπολογίζεται από την αξία δικαιώματος — τα πεδία εδώ δεν επηρεάζουν την πληρωμή.'
                              : 'Υπολογίζεται από την προσαύξηση νέων γεωργών — τα πεδία εδώ δεν επηρεάζουν την πληρωμή.'}
                          </p>
                        )}
                        <p className="mt-0.5 text-xs text-gray-500">
                          {[
                            ps.baseValuePerHectare ? `${fmtEUR(ps.baseValuePerHectare)}/εκτάριο` : null,
                            ps.maxHectares ? `έως ${ps.maxHectares} ha` : null,
                            ps.maxPaymentEuros ? `ανώτατο ${fmtEUR(ps.maxPaymentEuros)}` : null,
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        </p>
                      </div>
                      <span className="shrink-0 rounded-md border border-gray-200 bg-gray-50 px-1.5 py-0.5 font-mono text-[11px] text-gray-500">
                        {key}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {policy!.updatedBy && (
              <p className="text-xs text-gray-400">
                Τελευταία τροποποίηση: {policy!.updatedBy} · {fmtDate(policy!.updatedAt)}
              </p>
            )}
          </div>
        )}
      </Card>

      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title={isNew ? 'Φόρτωση πολιτικής ΚΑΠ' : 'Αλλαγή πολιτικής ΚΑΠ'}
        size="xl"
        footer={
          <>
            <Button variant="ghost" onClick={() => setOpen(false)} disabled={updateMutation.isPending}>
              Άκυρο
            </Button>
            <Button variant="primary" onClick={handleSubmit} loading={updateMutation.isPending}>
              {isNew ? 'Καταχώρηση' : 'Ενεργοποίηση νέας έκδοσης'}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="flex items-start gap-2.5 rounded-xl border border-blue-200 bg-blue-50 p-3">
            <ShieldCheck size={17} className="mt-0.5 shrink-0 text-blue-600" />
            <p className="text-xs leading-relaxed text-blue-800">
              Η αλλαγή πολιτικής απαιτεί συνυπογραφή <strong>ΟΠΕΚΕΠΕ και Υπουργείου</strong> (AND endorsement)
              και καταγράφεται στο blockchain ως νέα έκδοση — η προηγούμενη διατηρείται στο ιστορικό.
              Τα καθεστώτα πληρωμής (ID, τιμές, όρια) ορίζονται εδώ και εφαρμόζονται άμεσα στις νέες
              αιτήσεις· οι κλίμακες ποινών μεταφέρονται αυτούσια.
            </p>
          </div>

          {error && <Alert variant="error">{error}</Alert>}

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-4">
            <Field label="Έκδοση" value={form.version} onChange={set('version')} type="text" helper="π.χ. CAP-2026-v2" />
            <Field label="Περίοδος ΚΑΠ" value={form.kapPeriod} onChange={set('kapPeriod')} type="text" helper="π.χ. 2023-2027" />
            <Field label="Ημ/νία έναρξης" value={form.effectiveDate} onChange={set('effectiveDate')} type="date" />
            <Field label="Ημ/νία λήξης" value={form.expiryDate} onChange={set('expiryDate')} type="date" />
          </div>

          <p className="text-xs font-semibold uppercase tracking-wide text-gray-500">Επιλεξιμότητα</p>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Field label="Ελάχ. εκτάρια" value={form.minHectares} onChange={set('minHectares')} step="0.1" />
            <Field label="Μέγ. εκτάρια" value={form.maxHectares} onChange={set('maxHectares')} step="1" />
            <Field label="Ελάχ. ηλικία" value={form.minAge} onChange={set('minAge')} step="1" />
            <Field
              label="Ανώτ. ανεκτή οφειλή (€)"
              value={form.maxDebtEuros}
              onChange={set('maxDebtEuros')}
              step="500"
              helper="πάνω από αυτό η ΑΑΔΕ απορρίπτει · κενό = κανένα κατώφλι"
            />
          </div>

          <p className="text-xs font-semibold uppercase tracking-wide text-gray-500">Δικαιώματα & πληρωμή</p>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Field label="Αξία ανά εκτάριο (€)" value={form.baseValuePerHectare} onChange={set('baseValuePerHectare')} step="1" />
            <Field label="Bonus νέων (0–1)" value={form.youngFarmerBonusFactor} onChange={set('youngFarmerBonusFactor')} step="0.01" />
            <Field label="Μέγ. δικαιώματα/αγρότη" value={form.maxEntitlementsPerFarmer} onChange={set('maxEntitlementsPerFarmer')} step="1" />
            <Field label="Όριο κλιμάκωσης (€)" value={form.thresholdEuros} onChange={set('thresholdEuros')} step="1000" helper="Πάνω από αυτό απαιτείται έγκριση Υπουργείου" />
            <Field label="Bonus factor νέων (0–1)" value={form.bonusFactor} onChange={set('bonusFactor')} step="0.01" />
            <Field label="Μέγ. εκτάρια bonus" value={form.bonusMaxHectares} onChange={set('bonusMaxHectares')} step="1" />
            <Field
              label="Ανώτ. ηλικία νέου γεωργού"
              value={form.bonusMaxAge}
              onChange={set('bonusMaxAge')}
              step="1"
              helper="έτη · κενό = προεπιλογή 40"
            />
          </div>

          <div className="flex items-center justify-between">
            <p className="text-xs font-semibold uppercase tracking-wide text-gray-500">
              Καθεστώτα πληρωμής ({form.schemes.length})
            </p>
            <Button variant="secondary" size="sm" icon={<Plus size={14} />} onClick={addScheme} type="button">
              Προσθήκη καθεστώτος
            </Button>
          </div>
          <p className="-mt-2 text-xs text-gray-500">
            Ο <strong>κωδικός</strong> κάθε καθεστώτος είναι το ID που επιλέγει ο αγρότης στην αίτησή του
            και με το οποίο υπολογίζεται η κατανομή της ενίσχυσης — πρέπει να είναι μοναδικός.
          </p>

          <div className="space-y-3">
            {form.schemes.map((s, i) => (
              <div key={i} className="rounded-xl border border-gray-200 bg-gray-50/60 p-3">
                <div className="flex items-start gap-3">
                  <div className="grid flex-1 grid-cols-1 gap-3 sm:grid-cols-2">
                    <Field label="Κωδικός (ID)" value={s.key} onChange={setScheme(i, 'key')} type="text" helper="π.χ. BISS" />
                    <Field label="Ονομασία" value={s.name} onChange={setScheme(i, 'name')} type="text" />
                  </div>
                  <button
                    type="button"
                    onClick={() => removeScheme(i)}
                    className="mt-6 shrink-0 rounded-lg p-2 text-gray-400 transition-colors hover:bg-red-50 hover:text-red-600"
                    aria-label={`Αφαίρεση καθεστώτος ${s.key || i + 1}`}
                    title="Αφαίρεση"
                  >
                    <Trash2 size={16} />
                  </button>
                </div>
                {/* ΛΠ-11 — τα δύο ΒΑΣΙΚΑ καθεστώτα δεν πληρώνονται από τα δικά τους
                    πεδία: το BISS υπολογίζεται στην αξία του δικαιώματος
                    (entitlementRules.baseValuePerHectare) και το CIS-YF από το
                    youngFarmerBonus. Ό,τι κι αν γραφόταν εδώ, ο υπολογισμός δεν το
                    διάβαζε ποτέ.
                    Η κάρτα το έλεγε ήδη· η ΦΟΡΜΑ όμως εξακολουθούσε να προσφέρει
                    επεξεργάσιμα κουτιά, οπότε ο διαχειριστής μπορούσε να αλλάξει το
                    «Ανώτατο ποσό» του BISS και να φύγει πιστεύοντας ότι έβαλε πλαφόν
                    100.000 € — που κανείς δεν επιβάλλει. Εδώ τα πεδία αντικαθίστανται
                    από την πραγματική πηγή της τιμής, ώστε φόρμα και υπολογισμός να
                    λένε το ίδιο πράγμα. */}
                {isBaseScheme(s.key.trim()) ? (
                  <div className="mt-3 rounded-lg border border-amber-200 bg-amber-50 p-3">
                    <p className="text-xs font-semibold text-amber-900">
                      {s.key.trim() === 'BISS'
                        ? 'Η βασική ενίσχυση δεν ρυθμίζεται εδώ'
                        : 'Η προσαύξηση νέου γεωργού δεν ρυθμίζεται εδώ'}
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-amber-800">
                      {s.key.trim() === 'BISS' ? (
                        <>
                          Το ποσό προκύπτει από την <strong>αξία δικαιώματος</strong> (
                          {form.baseValuePerHectare || '—'} €/εκτάριο), που ορίζεται παραπάνω στην
                          ενότητα «Δικαιώματα &amp; πληρωμή». Τιμές ανά εκτάριο ή ανώτατα ποσά σε
                          αυτό το καθεστώς <strong>δεν επηρεάζουν καμία πληρωμή</strong>.
                        </>
                      ) : (
                        <>
                          Το ποσό προκύπτει από την <strong>προσαύξηση νέων γεωργών</strong> (
                          {form.bonusFactor ? `${Math.round(Number(form.bonusFactor) * 100)}%` : '—'} έως{' '}
                          {form.bonusMaxHectares || '—'} εκτάρια), που ορίζεται παραπάνω. Τιμές σε
                          αυτό το καθεστώς <strong>δεν επηρεάζουν καμία πληρωμή</strong>.
                        </>
                      )}
                    </p>
                  </div>
                ) : (
                  <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-4">
                    <Field label="€/εκτάριο" value={s.baseValuePerHectare} onChange={setScheme(i, 'baseValuePerHectare')} step="1" />
                    <Field label="Ανώτατο ποσό (€)" value={s.maxPaymentEuros} onChange={setScheme(i, 'maxPaymentEuros')} step="1000" />
                    <Field label="Μέγ. εκτάρια" value={s.maxHectares} onChange={setScheme(i, 'maxHectares')} step="1" helper="προαιρετικό" />
                  </div>
                )}
              </div>
            ))}
            {form.schemes.length === 0 && (
              <p className="rounded-xl border border-dashed border-gray-300 p-4 text-center text-sm text-gray-500">
                Δεν έχει οριστεί κανένα καθεστώς. Προσθέστε τουλάχιστον ένα.
              </p>
            )}
          </div>
        </div>
      </Modal>
    </>
  )
}

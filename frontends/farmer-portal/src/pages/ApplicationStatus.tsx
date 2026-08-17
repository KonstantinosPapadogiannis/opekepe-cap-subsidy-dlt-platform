import { useParams, useNavigate } from 'react-router-dom'
import { Check, Clock, X, Minus } from 'lucide-react'
import { clsx } from 'clsx'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Alert } from '../components/ui/Alert'
import { ApplicationStatusBadge } from '../components/shared/StatusBadge'
import { Timeline } from '../components/shared/Timeline'
import { PolicyStatusNotice } from '../components/shared/PolicyStatusNotice'
import { BlockchainRecord } from '../components/web3/Verification'
import { useApplicationDetail, useApplicationHistory, useActivePolicy } from '../api/farmer'
import { rejectionMessage, rejectionDetail } from '../lib/rejection'
import { schemeShortName } from '../lib/schemeEstimate'
import { PageSpinner } from '../components/ui/Spinner'
import { fmtDateTime, fmtEUR, fmtHa, fmtId, fmtNum } from '../lib/format'

type StepState = 'done' | 'active' | 'pending' | 'failed'

const VALIDATION_STEPS = [
  { label: 'Φορολογική επαλήθευση', description: 'Έλεγχος φορολογικής ενημερότητας', org: 'ΑΑΔΕ' },
  { label: 'Επαλήθευση αγροτεμαχίων', description: 'Έλεγχος δηλωθέντων τεμαχίων', org: 'Περιφέρεια' },
  { label: 'Διασταύρωση ΛΠΙΣ', description: 'Σύστημα Αναγνώρισης Αγροτεμαχίων', org: 'ΟΠΕΚΕΠΕ' },
]

const STATUS_ORDER = [
  'SUBMITTED',
  'UNDER_VALIDATION',
  'ALL_VALIDATIONS_COMPLETE',
  'ELIGIBILITY_ASSESSED',
  'APPROVED',
  'PAYMENT_ORDER_ISSUED',
  'PAYMENT_COMPLETED',
]

function getStepState(stepIndex: number, currentStatus: string): StepState {
  const currentIdx = STATUS_ORDER.indexOf(currentStatus)
  const thresholds = [1, 2, 3]
  if (currentStatus === 'REJECTED' || currentStatus === 'CANCELLED') return 'failed'
  if (currentIdx > thresholds[stepIndex]) return 'done'
  if (currentIdx === thresholds[stepIndex]) return 'active'
  return 'pending'
}

const STEP_UI: Record<StepState, { icon: typeof Check; ring: string; text: string; label: string }> = {
  done: { icon: Check, ring: 'border-brand/40 bg-brand/10 text-brand', text: 'text-ink', label: 'Ολοκληρώθηκε' },
  active: { icon: Clock, ring: 'border-amber/40 bg-amber/10 text-amber', text: 'text-ink', label: 'Σε εξέλιξη' },
  pending: { icon: Minus, ring: 'border-white/10 bg-white/5 text-ink-faint', text: 'text-ink-muted', label: 'Εκκρεμεί' },
  failed: { icon: X, ring: 'border-rose/40 bg-rose/10 text-rose', text: 'text-ink', label: 'Απορρίφθηκε' },
}

function SummaryRow({ label, value, bold }: { label: string; value: React.ReactNode; bold?: boolean }) {
  return (
    <div className="grid grid-cols-1 gap-1 border-b border-[var(--border)] py-3 last:border-b-0 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] sm:gap-4">
      <dt className="text-sm text-ink-muted">{label}</dt>
      <dd className={clsx('m-0 text-sm text-ink', bold && 'font-mono font-bold')}>{value}</dd>
    </div>
  )
}

export default function ApplicationStatus() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { data: app, isLoading, error } = useApplicationDetail(id ?? null)
  const { data: history, isLoading: histLoading } = useApplicationHistory(id ?? null)
  // Η ενεργή ΚΑΠ δίνει το ελληνικό όνομα και την τιμή/εκτάριο κάθε καθεστώτος, ώστε η
  // ανάλυση να μη δείχνει γυμνούς κωδικούς («ECO-ORGANIC») στον αγρότη.
  const { data: policy } = useActivePolicy()

  if (isLoading)
    return (
      <OrgLayout orgId="farmer" pageTitle="Αίτηση">
        <PageSpinner />
      </OrgLayout>
    )

  if (error || !app)
    return (
      <OrgLayout orgId="farmer" pageTitle="Αίτηση">
        <Alert variant="error" title="Η αίτηση δεν βρέθηκε">
          Ελέγξτε τον κωδικό ή{' '}
          <button
            onClick={() => navigate('/applications')}
            className="cursor-pointer text-chain underline hover:text-chain-bright"
          >
            επιστρέψτε στις αιτήσεις σας
          </button>
          .
        </Alert>
      </OrgLayout>
    )

  const currentIdx = STATUS_ORDER.indexOf(app.status)
  const progress = Math.min(100, Math.round(((currentIdx + 1) / STATUS_ORDER.length) * 100))

  // Ποινή υπερ-δήλωσης (Καν. (ΕΕ) 640/2014, άρ. 19). Το κλιμάκιο `penaltyPercent` προκύπτει από
  // την απόκλιση δηλωθέντων/επιβεβαιωμένων εκταρίων και ΔΕΝ σημαίνει από μόνο του ότι κόπηκε ποσό
  // σε αυτό το στάδιο: η ίδια ποινή έχει ήδη μειώσει τον αριθμό των δικαιωμάτων κατά τη χορήγησή
  // τους, οπότε η ΕΑΕ δεν επιβάλλει δεύτερη μείωση. Γι' αυτό ξεχωρίζουμε το κλιμάκιο (penaltyPct)
  // από την πραγματική μείωση ευρώ αυτού του σταδίου (penaltyReduction).
  //
  // Η μείωση έρχεται ΑΥΘΕΝΤΙΚΑ από το chaincode (`penaltyAmount`). Η παλιά αφαίρεση
  // μικτού−καθαρού κρατείται μόνο ως εφεδρεία για αιτήσεις που αξιολογήθηκαν πριν υπάρξει
  // το πεδίο: από τη στιγμή που τα καθεστώτα προσθέτουν ποσά, το καθαρό μπορεί να είναι
  // μεγαλύτερο του μικτού και η αφαίρεση δίνει λάθος (ή αρνητικό) αποτέλεσμα.
  const penaltyPct = app.penaltyPercent ?? 0
  const penaltyReduction =
    app.penaltyAmount ??
    (app.eligibleAmount != null && app.netAmount != null
      ? Math.max(0, Math.round((app.eligibleAmount - app.netAmount) * 100) / 100)
      : 0)
  const showPenalty = penaltyPct > 0 && app.status !== 'REJECTED' && app.status !== 'CANCELLED'

  // Υπο-δήλωση: πόσα εκτάρια αναγνώρισε το ΛΠΙΣ πέρα από όσα δήλωσε ο αγρότης. Θετικό
  // μόνο στη μία κατεύθυνση — η υπερ-δήλωση είναι άλλη ιστορία (ποινή) και την καλύπτει
  // το showPenalty παραπάνω. Το `validatedHectares` λείπει από αιτήσεις που
  // αξιολογήθηκαν πριν προστεθεί το πεδίο, οπότε ο έλεγχος μένει σιωπηλός εκεί.
  const underDeclaredHa =
    app.validatedHectares != null && app.validatedHectares > app.totalDeclaredHectares
      ? Math.round((app.validatedHectares - app.totalDeclaredHectares) * 100) / 100
      : 0

  // Ανάλυση ανά καθεστώς: το άθροισμά της ΕΙΝΑΙ το πληρωτέο ποσό (δεν είναι αναλογική
  // κατανομή). Ταξινομείται φθίνουσα, με τη βασική ενίσχυση πάντα πρώτη.
  const supplementTotal = app.supplementAmount ?? 0
  const breakdown = Object.entries(app.schemeAmounts ?? {})
    .filter(([, amount]) => amount > 0)
    .sort((a, b) => (a[0] === 'BISS' ? -1 : b[0] === 'BISS' ? 1 : b[1] - a[1]))

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle={`Αίτηση ${fmtId(app.applicationId)}`}
      breadcrumb={[
        { label: 'Επισκόπηση', path: '/dashboard' },
        { label: 'Οι αιτήσεις μου', path: '/applications' },
        { label: fmtId(app.applicationId) },
      ]}
    >
      <div className="space-y-6">
        {/* Header */}
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <p className="m-0 text-sm text-ink-muted">Ενιαία Αίτηση Ενίσχυσης {app.subsidyYear}</p>
            <div className="mt-1 flex flex-wrap items-center gap-3">
              <h1
                className="m-0 font-mono text-2xl font-bold tracking-tight text-ink"
                title={app.applicationId}
              >
                {fmtId(app.applicationId)}
              </h1>
              <ApplicationStatusBadge status={app.status} />
            </div>
          </div>
        </div>

        {/* ΛΠ-12/ΛΠ-10 — η σελίδα εξηγεί το ποσό με νούμερα της πολιτικής (όρια
            εκταρίων, κατώφλι οφειλής, ηλικία νέου γεωργού). Αν αυτά είναι εφεδρικά ή η
            πολιτική εκτός ισχύος, ο αγρότης πρέπει να το δει δίπλα στο ποσό. */}
        <PolicyStatusNotice policy={policy} />

        {/* Progress */}
        <Card>
          <div className="mb-2 flex items-center justify-between text-xs text-ink-muted">
            <span>Πρόοδος επεξεργασίας</span>
            <span className="font-mono text-ink">{progress}%</span>
          </div>
          <div className="h-2 overflow-hidden rounded-full bg-white/5">
            <div
              className="h-full rounded-full bg-gradient-to-r from-brand to-brand-bright shadow-[0_0_16px_rgba(16,185,129,0.6)] transition-all duration-700"
              style={{ width: `${progress}%` }}
            />
          </div>
        </Card>

        <div className="grid gap-6 lg:grid-cols-[1.5fr_1fr]">
          <div className="space-y-6">
            {/* Details */}
            <Card header={<CardHeader title="Στοιχεία αίτησης" />}>
              <dl className="m-0">
                <SummaryRow label="Έτος ενίσχυσης" value={app.subsidyYear} />
                <SummaryRow label="Ημερομηνία υποβολής" value={fmtDateTime(app.submittedAt)} />
                <SummaryRow label="Τελευταία ενημέρωση" value={fmtDateTime(app.updatedAt)} />
                <SummaryRow label="Δηλωθείσα έκταση" value={fmtHa(app.totalDeclaredHectares)} />
                <SummaryRow label="Καθεστώτα" value={app.schemes.join(', ')} />
                {(penaltyReduction > 0 || supplementTotal > 0) && app.eligibleAmount != null && (
                  <SummaryRow
                    label="Βασική εισοδηματική στήριξη (πριν την ποινή)"
                    value={fmtEUR(app.eligibleAmount)}
                  />
                )}
                {penaltyReduction > 0 && (
                  <SummaryRow
                    label={`Μείωση λόγω ποινής (${penaltyPct}%)`}
                    value={<span className="text-rose">− {fmtEUR(penaltyReduction)}</span>}
                  />
                )}
                {supplementTotal > 0 && (
                  <SummaryRow
                    label="Συμπληρωματικές ενισχύσεις προγραμμάτων"
                    value={<span className="text-brand">+ {fmtEUR(supplementTotal)}</span>}
                  />
                )}
                {app.netAmount != null && (
                  <SummaryRow label="Καθαρό πληρωτέο ποσό" value={fmtEUR(app.netAmount)} bold />
                )}
              </dl>
            </Card>

            {/* Ανάλυση ανά πρόγραμμα — τι απέδωσε ξεχωριστά κάθε καθεστώς που δηλώθηκε.
                Το άθροισμα ισούται με το πληρωτέο ποσό: ο αγρότης βλέπει γιατί άξιζε να
                δηλώσει κάθε πρόγραμμα. */}
            {breakdown.length > 0 && (
              <Card
                header={
                  <CardHeader
                    title="Ανάλυση ενίσχυσης ανά πρόγραμμα"
                    subtitle="Κάθε καθεστώς υπολογίζεται χωριστά με τους κανόνες της ενεργής ΚΑΠ"
                  />
                }
                padding="none"
              >
                <ul className="m-0 list-none p-0">
                  {breakdown.map(([schemeId, amount]) => {
                    const ps = policy?.paymentSchemes?.[schemeId]
                    const isBase = schemeId === 'BISS'
                    const isYoung = schemeId === 'CIS-YF'
                    const rate = isBase
                      ? 'Βάση: ενεργά δικαιώματα × αξία δικαιώματος'
                      : isYoung
                        ? `Προσαύξηση νέου γεωργού +${Math.round((policy?.youngFarmerBonus?.bonusFactor ?? 0) * 100)}%`
                        : ps?.baseValuePerHectare
                          ? `${fmtNum(ps.baseValuePerHectare)} €/εκτάριο${ps.maxHectares ? ` · έως ${fmtNum(ps.maxHectares)} ha` : ''}`
                          : 'Συμπληρωματική ενίσχυση'
                    return (
                      <li
                        key={schemeId}
                        className="flex items-start justify-between gap-4 border-b border-[var(--border)] px-5 py-3.5 last:border-b-0"
                      >
                        <div className="min-w-0">
                          <p className="m-0 text-sm font-semibold text-ink">
                            {schemeShortName(ps?.name, schemeId)}
                          </p>
                          <p className="m-0 mt-0.5 text-xs text-ink-muted">
                            <span className="font-mono">{schemeId}</span> · {rate}
                          </p>
                        </div>
                        <span className="shrink-0 font-mono text-sm font-semibold text-ink">
                          {fmtEUR(amount)}
                        </span>
                      </li>
                    )
                  })}
                  <li className="flex items-center justify-between gap-4 bg-white/[0.03] px-5 py-3.5">
                    <span className="text-sm font-semibold text-ink">Σύνολο πληρωτέου</span>
                    <span className="shrink-0 font-mono text-base font-bold text-brand">
                      {fmtEUR(app.netAmount ?? 0)}
                    </span>
                  </li>
                </ul>
              </Card>
            )}

            {/* Validation steps */}
            <Card header={<CardHeader title="Στάδια επαλήθευσης" />} padding="none">
              <ol className="m-0 list-none p-0">
                {VALIDATION_STEPS.map((vstep, i) => {
                  const state = getStepState(i, app.status)
                  const ui = STEP_UI[state]
                  const Icon = ui.icon
                  return (
                    <li
                      key={vstep.label}
                      className="flex items-center gap-4 border-b border-[var(--border)] px-5 py-4 last:border-b-0"
                    >
                      <span
                        className={clsx(
                          'grid h-9 w-9 shrink-0 place-items-center rounded-xl border',
                          ui.ring,
                        )}
                      >
                        <Icon size={17} strokeWidth={2.4} />
                      </span>
                      <div className="min-w-0 flex-1">
                        <p className={clsx('m-0 text-sm font-semibold', ui.text)}>
                          {vstep.label}{' '}
                          <span className="font-normal text-ink-muted">· {vstep.org}</span>
                        </p>
                        <p className="m-0 mt-0.5 text-xs text-ink-muted">{vstep.description}</p>
                      </div>
                      <span className="shrink-0 text-xs font-semibold text-ink-muted">{ui.label}</span>
                    </li>
                  )
                })}
              </ol>
            </Card>

            {/* Προγράμματα που αφαιρέθηκαν ως ασύμβατα με τα δηλωμένα αγροτεμάχια */}
            {app.ineligibleSchemes != null && app.ineligibleSchemes.length > 0 && (
              <Alert variant="warning" title="Ορισμένα προγράμματα δεν εφαρμόστηκαν">
                Τα εξής προγράμματα που ζητήσατε δεν είναι επιλέξιμα για κανένα από τα δηλωμένα
                αγροτεμάχιά σας (η Περιφέρεια δεν τα πιστοποίησε στη χρήση γης τους) και δεν
                συμπεριλήφθηκαν στον υπολογισμό της ενίσχυσης:{' '}
                <strong>{app.ineligibleSchemes.join(', ')}</strong>. Η υπόλοιπη αίτηση αξιολογήθηκε
                κανονικά.
              </Alert>
            )}

            {/* Ποινή υπερ-δήλωσης — εξήγηση γιατί το ποσό είναι μικρότερο του αναμενόμενου */}
            {showPenalty && (
              <Alert variant="warning" title={`Ποινή υπερ-δήλωσης ${penaltyPct}%`}>
                Δηλώσατε <strong>{fmtHa(app.totalDeclaredHectares)}</strong>, ενώ η διασταύρωση με το
                ΛΠΙΣ επιβεβαίωσε μικρότερη έκταση. Για την απόκλιση αυτή ο Καν. (ΕΕ) 640/2014
                (άρ. 19) προβλέπει μείωση <strong>{penaltyPct}%</strong>.{' '}
                {penaltyReduction > 0 ? (
                  <>
                    Η μείωση εφαρμόστηκε στο ποσό της ενίσχυσης:{' '}
                    <strong>−{fmtEUR(penaltyReduction)}</strong> από το μικτό ποσό των{' '}
                    <strong>{fmtEUR(app.eligibleAmount ?? 0)}</strong>.
                  </>
                ) : (
                  <>
                    Η μείωση <strong>έχει ήδη εφαρμοστεί στα δικαιώματά σας</strong>, ο αριθμός των
                    οποίων περιορίστηκε αναλόγως κατά τη χορήγηση. Η ενίσχυση υπολογίστηκε πάνω στα
                    εναπομείναντα ενεργά δικαιώματα, επομένως{' '}
                    <strong>δεν επιβλήθηκε δεύτερη μείωση</strong> σε αυτό το στάδιο. Δείτε την
                    ανάλυση στη σελίδα «Τα δικαιώματά μου».
                  </>
                )}
              </Alert>
            )}

            {/* Υπο-δήλωση: το ΛΠΙΣ αναγνώρισε ΠΕΡΙΣΣΟΤΕΡΑ εκτάρια από όσα δηλώθηκαν.
                Δεν είναι παράβαση και δεν επισύρει καμία ποινή (Καν. (ΕΕ) 640/2014 άρ. 19
                τιμωρεί μόνο τη δήλωση έκτασης που ΔΕΝ υπάρχει), αλλά η ενίσχυση υπολογίζεται
                στα δηλωθέντα — άρα ο αγρότης παίρνει λιγότερα από όσα δικαιούται. Χωρίς αυτό
                το μήνυμα θα έβλεπε ένα μικρότερο ποσό χωρίς να καταλαβαίνει γιατί, ούτε ότι
                μπορεί να το διορθώσει στην επόμενη δήλωση. */}
            {underDeclaredHa > 0 && app.status !== 'REJECTED' && app.status !== 'CANCELLED' && (
              <Alert variant="info" title="Δηλώσατε λιγότερα εκτάρια από όσα σας αναγνωρίστηκαν">
                Η διασταύρωση με το ΛΠΙΣ επιβεβαίωσε{' '}
                <strong>{fmtHa(app.validatedHectares ?? 0)}</strong>, ενώ εσείς δηλώσατε{' '}
                <strong>{fmtHa(app.totalDeclaredHectares)}</strong> — διαφορά{' '}
                <strong>{fmtHa(underDeclaredHa)}</strong>. Η ενίσχυση υπολογίστηκε στα
                δηλωθέντα εκτάρια. <strong>Δεν επιβλήθηκε καμία ποινή</strong>: η υπο-δήλωση
                δεν αποτελεί παράβαση. Αν η επιπλέον έκταση σας ανήκει και καλλιεργείται,
                δηλώστε την στην επόμενη Ενιαία Αίτηση για να ενισχυθεί.
              </Alert>
            )}

            {/* ΛΠ-04 — η προσαύξηση νέου γεωργού σταματά όταν περάσει το ηλικιακό όριο.
                Ο αγρότης παραμένει καταχωρημένος ως νέος γεωργός στο μητρώο (η κατηγορία
                δεν λήγει), οπότε χωρίς αυτή την εξήγηση η μείωση του ποσού σε σχέση με
                πέρσι δεν έχει καμία ορατή αιτία — ούτε στην ανάλυση ανά καθεστώς, όπου
                απλώς λείπει μια γραμμή. */}
            {app.youngFarmerAgeExceeded && app.status !== 'REJECTED' && app.status !== 'CANCELLED' && (
              <Alert variant="warning" title="Δεν εφαρμόστηκε η προσαύξηση νέου γεωργού">
                Έχετε συμπληρώσει το ανώτατο όριο ηλικίας
                {policy?.youngFarmerBonus.maxAge ? ` των ${policy.youngFarmerBonus.maxAge} ετών` : ''} που
                ορίζει η ενεργή πολιτική ΚΑΠ{policy?.version ? ` ${policy.version}` : ''} για την
                κατηγορία του νέου γεωργού. Η προσαύξηση{' '}
                {policy?.youngFarmerBonus.bonusFactor
                  ? `${Math.round(policy.youngFarmerBonus.bonusFactor * 100)}%`
                  : ''}{' '}
                δεν προστίθεται πλέον στην ενίσχυσή σας. Η <strong>βασική εισοδηματική
                στήριξη και όλα τα υπόλοιπα καθεστώτα καταβάλλονται κανονικά</strong> — η αίτησή
                σας δεν απορρίπτεται.
              </Alert>
            )}

            {/* Outcome */}
            {app.status === 'PAYMENT_COMPLETED' && (
              <Alert variant="success" title="Η ενίσχυση έχει καταβληθεί">
                Το ποσό των <strong>{fmtEUR(app.netAmount ?? 0)}</strong> καταβλήθηκε στον δηλωμένο
                τραπεζικό σας λογαριασμό.
              </Alert>
            )}
            {/* ΛΠ-09 — πλαφόν έκτασης: η αίτηση ΕΓΚΡΙΝΕΤΑΙ, απλώς πληρώνεται για λιγότερα
                εκτάρια. Χωρίς αυτή την εξήγηση η διαφορά ποσού είναι ανεξήγητη. */}
            {app.cappedByMaxHectares && policy && (
              <Alert variant="warning" title="Εφαρμόστηκε ανώτατο όριο έκτασης">
                Η ενεργή πολιτική ΚΑΠ <strong>{policy.version}</strong> ορίζει ανώτατη επιλέξιμη
                έκταση <strong>{fmtHa(policy.eligibility.maxHectares)}</strong> ανά αγρότη. Δηλώσατε{' '}
                <strong>{fmtHa(app.totalDeclaredHectares)}</strong>, επομένως η ενίσχυση
                υπολογίστηκε στα <strong>{fmtHa(policy.eligibility.maxHectares)}</strong>. Η αίτησή
                σας <strong>δεν απορρίπτεται</strong> — η έκταση πάνω από το όριο απλώς δεν
                ενισχύεται.
              </Alert>
            )}
            {(app.status === 'REJECTED' || app.status === 'PAYMENT_FAILED') && (
              <Alert variant="error" title="Η αίτηση δεν ολοκληρώθηκε">
                {app.status === 'REJECTED' ? (
                  <>
                    {rejectionMessage(app.rejectionCode, app.rejectionReason)}
                    {/* Τα πραγματικά νούμερα της πολιτικής, ώστε ο αγρότης να μη μαντεύει
                        πόσο του λείπει για να είναι επιλέξιμος. */}
                    {(() => {
                      const detail = rejectionDetail(app.rejectionCode, {
                        minHectares: policy?.eligibility.minHectares,
                        eligibleHa: app.eligibleHectares,
                        maxDebtEuros: policy?.eligibility.maxDebtEuros,
                      })
                      return detail ? <span className="mt-2 block text-sm">{detail}</span> : null
                    })()}
                  </>
                ) : (
                  'Η πληρωμή δεν ολοκληρώθηκε. Επικοινωνήστε με την Τράπεζα ή τον ΟΠΕΚΕΠΕ (1500) για διευθέτηση.'
                )}
              </Alert>
            )}
          </div>

          {/* Right: blockchain + timeline */}
          <div className="space-y-6">
            <BlockchainRecord
              txId={app.applicationId}
              timestamp={app.submittedAt}
              headline="Η αίτησή σας είναι καταγεγραμμένη και αμετάβλητη"
            />
            <Card
              header={
                <CardHeader
                  title="Ιστορικό ενεργειών"
                  subtitle="Επαληθευμένες εγγραφές στο μητρώο"
                />
              }
            >
              {histLoading ? (
                <p className="py-4 text-sm text-ink-muted">Φόρτωση ιστορικού…</p>
              ) : (
                <Timeline events={history ?? []} />
              )}
            </Card>
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

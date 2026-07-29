import { useParams, useNavigate } from 'react-router-dom'
import { Check, Clock, X, Minus } from 'lucide-react'
import { clsx } from 'clsx'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Alert } from '../components/ui/Alert'
import { ApplicationStatusBadge } from '../components/shared/StatusBadge'
import { Timeline } from '../components/shared/Timeline'
import { BlockchainRecord } from '../components/web3/Verification'
import { useApplicationDetail, useApplicationHistory } from '../api/farmer'
import { rejectionMessage } from '../lib/rejection'
import { PageSpinner } from '../components/ui/Spinner'
import { fmtDateTime, fmtEUR, fmtHa, fmtId } from '../lib/format'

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
  const penaltyPct = app.penaltyPercent ?? 0
  const penaltyReduction =
    app.eligibleAmount != null && app.netAmount != null
      ? Math.max(0, Math.round((app.eligibleAmount - app.netAmount) * 100) / 100)
      : 0
  const showPenalty = penaltyPct > 0 && app.status !== 'REJECTED' && app.status !== 'CANCELLED'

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
                {penaltyReduction > 0 && (
                  <>
                    <SummaryRow
                      label="Μικτό ποσό (πριν την ποινή)"
                      value={fmtEUR(app.eligibleAmount ?? 0)}
                    />
                    <SummaryRow
                      label={`Μείωση λόγω ποινής (${penaltyPct}%)`}
                      value={<span className="text-rose">− {fmtEUR(penaltyReduction)}</span>}
                    />
                  </>
                )}
                {app.netAmount != null && (
                  <SummaryRow label="Καθαρό πληρωτέο ποσό" value={fmtEUR(app.netAmount)} bold />
                )}
              </dl>
            </Card>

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

            {/* Outcome */}
            {app.status === 'PAYMENT_COMPLETED' && (
              <Alert variant="success" title="Η ενίσχυση έχει καταβληθεί">
                Το ποσό των <strong>{fmtEUR(app.netAmount ?? 0)}</strong> καταβλήθηκε στον δηλωμένο
                τραπεζικό σας λογαριασμό.
              </Alert>
            )}
            {(app.status === 'REJECTED' || app.status === 'PAYMENT_FAILED') && (
              <Alert variant="error" title="Η αίτηση δεν ολοκληρώθηκε">
                {app.status === 'REJECTED'
                  ? rejectionMessage(app.rejectionCode, app.rejectionReason)
                  : 'Η πληρωμή δεν ολοκληρώθηκε. Επικοινωνήστε με την Τράπεζα ή τον ΟΠΕΚΕΠΕ (1500) για διευθέτηση.'}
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

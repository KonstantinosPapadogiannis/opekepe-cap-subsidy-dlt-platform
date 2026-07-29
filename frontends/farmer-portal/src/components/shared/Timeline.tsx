import type { TimelineEvent } from '../../types'
import { clsx } from 'clsx'
import { fmtDateTime } from '../../lib/format'

type EventTone = 'success' | 'error' | 'neutral' | 'progress'

const EVENT_LABELS: Record<string, { label: string; tone: EventTone }> = {
  // Στιγμιότυπα κατάστασης από το ledger history (value.status κάθε συναλλαγής)
  SUBMITTED: { label: 'Υποβολή αίτησης', tone: 'neutral' },
  UNDER_VALIDATION: { label: 'Σε διαδικασία επαλήθευσης', tone: 'progress' },
  APPROVED: { label: 'Έγκριση αίτησης', tone: 'success' },
  REJECTED: { label: 'Απόρριψη αίτησης', tone: 'error' },
  CANCELLED: { label: 'Ακύρωση αίτησης', tone: 'error' },
  APPLICATION_SUBMITTED: { label: 'Υποβολή αίτησης', tone: 'neutral' },
  // Επεξεργασία της ήδη υποβληθείσας ΕΑΕ όσο το παράθυρο είναι ανοιχτό: το status μένει
  // SUBMITTED, οπότε η ετικέτα δεν παράγεται από αυτό — το chaincode τη σημαδεύει ρητά
  // (markApplicationEdits) ώστε να μη διαβάζονται δύο πανομοιότυπες «Υποβολή αίτησης».
  APPLICATION_UPDATED: { label: 'Επεξεργασία αίτησης', tone: 'neutral' },
  TAX_VALIDATION_PASSED: { label: 'Φορολογική επαλήθευση — ολοκληρώθηκε', tone: 'success' },
  TAX_VALIDATION_FAILED: { label: 'Φορολογική επαλήθευση — απορρίφθηκε', tone: 'error' },
  LAND_VALIDATION_PASSED: { label: 'Επαλήθευση αγροτεμαχίων — ολοκληρώθηκε', tone: 'success' },
  LAND_VALIDATION_FAILED: { label: 'Επαλήθευση αγροτεμαχίων — απορρίφθηκε', tone: 'error' },
  LPIS_VALIDATION_PASSED: { label: 'Επαλήθευση ΛΠΙΣ — ολοκληρώθηκε', tone: 'success' },
  ALL_VALIDATIONS_COMPLETE: { label: 'Ολοκλήρωση όλων των επαληθεύσεων', tone: 'success' },
  ELIGIBILITY_ASSESSED: { label: 'Αξιολόγηση επιλεξιμότητας', tone: 'progress' },
  MINISTRY_DECISION_RECORDED: { label: 'Σύμφωνη γνώμη Υπουργείου — αναμένεται οριστικοποίηση ΟΠΕΚΕΠΕ', tone: 'progress' },
  APPLICATION_APPROVED: { label: 'Έγκριση αίτησης', tone: 'success' },
  APPLICATION_REJECTED: { label: 'Απόρριψη αίτησης', tone: 'error' },
  PAYMENT_ORDER_ISSUED: { label: 'Έκδοση εντολής πληρωμής', tone: 'progress' },
  PAYMENT_COMPLETED: { label: 'Καταβολή ενίσχυσης', tone: 'success' },
  PAYMENT_FAILED: { label: 'Αποτυχία καταβολής', tone: 'error' },
}

const TONE: Record<EventTone, { dot: string; glow: string }> = {
  success: { dot: 'bg-brand', glow: 'shadow-[0_0_0_4px_rgba(16,185,129,0.15)]' },
  error: { dot: 'bg-rose', glow: 'shadow-[0_0_0_4px_rgba(244,63,94,0.15)]' },
  neutral: { dot: 'bg-chain', glow: 'shadow-[0_0_0_4px_rgba(59,130,246,0.15)]' },
  progress: { dot: 'bg-amber', glow: 'shadow-[0_0_0_4px_rgba(245,158,11,0.15)]' },
}

const ORG_LABELS: Record<string, string> = {
  opekepe: 'ΟΠΕΚΕΠΕ',
  aade: 'ΑΑΔΕ',
  regional: 'Περιφέρεια',
  ministry: 'ΥΠ.Α.Α.Τ.',
  bank: 'Τράπεζα',
  observer: 'Ε. Επιτροπή',
}

function shorten(txId: string): string {
  if (txId.length <= 16) return txId
  return `${txId.slice(0, 8)}…${txId.slice(-8)}`
}

interface TimelineProps {
  events: TimelineEvent[]
  className?: string
}

/**
 * Ιστορικό ενεργειών: κατακόρυφη ράγα με φωτεινούς κόμβους στο χρώμα της
 * κατάστασης — κάθε βήμα είναι μια επαληθευμένη εγγραφή στο μητρώο.
 */
export function Timeline({ events, className }: TimelineProps) {
  if (events.length === 0) {
    return (
      <p className="py-4 text-sm text-ink-muted">
        Δεν υπάρχουν καταχωρισμένες ενέργειες για την αίτηση.
      </p>
    )
  }

  return (
    <ol className={clsx('relative m-0 list-none p-0', className)}>
      {events.map((event, index) => {
        const config = EVENT_LABELS[event.event] ?? {
          label: event.event || 'Καταχώριση στο μητρώο',
          tone: 'progress' as EventTone,
        }
        const tone = TONE[config.tone]
        const isLast = index === events.length - 1
        return (
          <li key={`${event.txId}-${index}`} className="relative pb-6 pl-9 last:pb-0">
            {!isLast && (
              <span
                className="absolute top-4 bottom-0 left-[7px] w-px bg-gradient-to-b from-white/15 to-white/5"
                aria-hidden="true"
              />
            )}
            <span
              className={clsx('absolute top-1.5 left-1 h-3.5 w-3.5 rounded-full', tone.dot, tone.glow)}
              aria-hidden="true"
            />
            <div className="min-w-0">
              <p className="m-0 text-sm font-semibold text-ink">{config.label}</p>
              <p className="m-0 mt-0.5 text-xs text-ink-muted">
                {fmtDateTime(event.timestamp)}
                {event.org && ` · ${ORG_LABELS[event.org] ?? event.org}`}
              </p>
              <p className="m-0 mt-1 font-mono text-[11px] text-ink-faint">
                {shorten(event.txId)}
              </p>
            </div>
          </li>
        )
      })}
    </ol>
  )
}

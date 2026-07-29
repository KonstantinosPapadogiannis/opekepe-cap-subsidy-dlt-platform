import type { TimelineEvent } from '../../types'
import { clsx } from 'clsx'
import {
  Send,
  Pencil,
  CheckCircle2,
  XCircle,
  FileCheck,
  CreditCard,
  Shield,
  MapPin,
  Landmark,
} from 'lucide-react'

const EVENT_LABELS: Record<string, { label: string; icon: typeof Send; color: string }> = {
  APPLICATION_SUBMITTED: { label: 'Υποβολή Αίτησης', icon: Send, color: '#1565C0' },
  APPLICATION_UPDATED: { label: 'Επεξεργασία Αίτησης', icon: Pencil, color: '#1565C0' },
  TAX_VALIDATION_PASSED: { label: 'Φορολογική Επαλήθευση — Επιτυχία', icon: CheckCircle2, color: '#2E7D32' },
  TAX_VALIDATION_FAILED: { label: 'Φορολογική Επαλήθευση — Αποτυχία', icon: XCircle, color: '#C62828' },
  LAND_VALIDATION_PASSED: { label: 'Επαλήθευση Γης — Επιτυχία', icon: MapPin, color: '#00695C' },
  LAND_VALIDATION_FAILED: { label: 'Επαλήθευση Γης — Αποτυχία', icon: XCircle, color: '#C62828' },
  LPIS_VALIDATION_PASSED: { label: 'Επαλήθευση LPIS — Επιτυχία', icon: FileCheck, color: '#2E7D32' },
  ALL_VALIDATIONS_COMPLETE: { label: 'Όλες Οι Επαληθεύσεις Ολοκληρώθηκαν', icon: Shield, color: '#00838F' },
  ELIGIBILITY_ASSESSED: { label: 'Αξιολόγηση Επιλεξιμότητας', icon: FileCheck, color: '#6A1B9A' },
  APPLICATION_APPROVED: { label: 'Αίτηση Εγκρίθηκε', icon: CheckCircle2, color: '#2E7D32' },
  APPLICATION_REJECTED: { label: 'Αίτηση Απορρίφθηκε', icon: XCircle, color: '#C62828' },
  PAYMENT_ORDER_ISSUED: { label: 'Εντολή Πληρωμής Εκδόθηκε', icon: Landmark, color: '#E65100' },
  PAYMENT_COMPLETED: { label: 'Πληρωμή Ολοκληρώθηκε', icon: CreditCard, color: '#2E7D32' },
  PAYMENT_FAILED: { label: 'Αποτυχία Πληρωμής', icon: XCircle, color: '#C62828' },
}

const ORG_LABELS: Record<string, string> = {
  opekepe: 'ΟΠΕΚΕΠΕ',
  aade: 'ΑΑΔΕ',
  regional: 'Περιφέρεια',
  ministry: 'ΥΠ.Α.Α.Τ.',
  bank: 'ΕΤΕ',
  observer: 'Ε.Ε.',
}

function formatDate(iso: string): string {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(iso))
}

function truncateTxId(txId: string): string {
  if (txId.length <= 16) return txId
  return `${txId.slice(0, 8)}...${txId.slice(-8)}`
}

interface TimelineProps {
  events: TimelineEvent[]
  className?: string
}

export function Timeline({ events, className }: TimelineProps) {
  if (events.length === 0) {
    return (
      <p className="text-sm text-gray-500 italic py-4">
        Δεν υπάρχουν εγγραφές στο blockchain
      </p>
    )
  }

  return (
    <ol className={clsx('relative space-y-0', className)}>
      {events.map((event, index) => {
        const config = EVENT_LABELS[event.event] ?? {
          label: event.event,
          icon: FileCheck,
          color: '#64748B',
        }
        const Icon = config.icon
        const isLast = index === events.length - 1

        return (
          <li key={`${event.txId}-${index}`} className="relative pl-10 pb-6">
            {/* Vertical line */}
            {!isLast && (
              <div className="absolute left-4 top-6 bottom-0 w-0.5 bg-gray-200" aria-hidden="true" />
            )}

            {/* Icon circle */}
            <div
              className="absolute left-0 top-0 w-8 h-8 rounded-full flex items-center justify-center shadow-sm border-2 border-white"
              style={{ backgroundColor: `${config.color}18`, color: config.color, borderColor: `${config.color}30` }}
            >
              <Icon size={14} />
            </div>

            {/* Content */}
            <div className="min-w-0">
              <p className="text-sm font-semibold text-gray-900">{config.label}</p>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 mt-0.5">
                <span className="text-xs text-gray-500">{formatDate(event.timestamp)}</span>
                <span
                  className="text-xs font-medium px-1.5 py-0.5 rounded"
                  style={{ backgroundColor: `${config.color}15`, color: config.color }}
                >
                  {ORG_LABELS[event.org] ?? event.org}
                </span>
              </div>
              <p className="text-xs text-gray-400 mt-1 font-mono">
                Tx: {truncateTxId(event.txId)}
              </p>
            </div>
          </li>
        )
      })}
    </ol>
  )
}

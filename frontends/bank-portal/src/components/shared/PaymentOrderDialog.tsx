import type { ReactNode } from 'react'
import { clsx } from 'clsx'
import { Landmark, ShieldCheck, AlertTriangle, CheckCircle2 } from 'lucide-react'
import { Modal } from '../ui/Modal'
import { Button } from '../ui/Button'
import type { PaymentOrder } from '../../types'
import { amountInGreekWords } from '../../lib/amountInWords'
import { formatCurrency, formatDateTime, maskIBAN } from './paymentFormat'

const NAVY = '#0A1728'
const BLUE = '#0D47A1'

interface PaymentOrderDialogProps {
  order: PaymentOrder | null
  onClose: () => void
  onConfirm: () => void
  loading?: boolean
}

/** Μία γραμμή του εντύπου: ετικέτα αριστερά, τιμή δεξιά, με σπάσιμο σε στενή οθόνη. */
function Field({ label, children, mono }: { label: string; children: ReactNode; mono?: boolean }) {
  return (
    <div className="grid grid-cols-1 sm:grid-cols-[11rem_minmax(0,1fr)] gap-x-4 px-4 py-2.5">
      <dt className="text-[11px] uppercase tracking-wide text-gray-500 sm:pt-0.5">{label}</dt>
      <dd className={clsx('min-w-0 break-words text-gray-900', mono ? 'font-mono text-xs' : 'text-sm')}>
        {children}
      </dd>
    </div>
  )
}

/**
 * Το έντυπο έγκρισης μιας εντολής πληρωμής, όπως θα το έβλεπε ο υπάλληλος
 * εκκαθάρισης: κεφαλίδα ιδρύματος, ποσό αριθμητικώς ΚΑΙ ολογράφως σε δικό του
 * πλαίσιο (δεν μπορεί να ξεφύγει από το κουτί όσο μεγάλο κι αν είναι), και από
 * κάτω τα πεδία της εντολής το ένα κάτω από το άλλο.
 *
 * Καθαρά παρουσίαση — η εκτέλεση παραμένει ευθύνη της σελίδας που το καλεί.
 */
export function PaymentOrderDialog({ order, onClose, onConfirm, loading }: PaymentOrderDialogProps) {
  return (
    <Modal
      open={!!order}
      onClose={onClose}
      size="xl"
      title="Έγκριση εκτέλεσης εντολής πληρωμής"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>Ακύρωση</Button>
          <Button
            orgColor={BLUE}
            icon={<CheckCircle2 size={14} />}
            onClick={onConfirm}
            loading={loading}
          >
            Εκτέλεση πληρωμής
          </Button>
        </>
      }
    >
      {order && (
        <div className="space-y-4">
          <div className="rounded-lg border border-gray-200 overflow-hidden">
            {/* Κεφαλίδα εντύπου */}
            <div
              className="px-5 py-4 flex items-start justify-between gap-4"
              style={{ backgroundColor: NAVY }}
            >
              <div className="min-w-0">
                <p className="text-[10px] uppercase tracking-[0.2em] text-white/55">
                  Εθνική Τράπεζα της Ελλάδος
                </p>
                <p className="text-white font-semibold text-base leading-tight mt-1">
                  Εντολή πληρωμής
                </p>
                <p className="text-[11px] text-white/60 mt-1">
                  SEPA Credit Transfer · BIC ETHNGRAA · Εκκαθάριση D+1
                </p>
              </div>
              <Landmark size={26} className="text-white/35 shrink-0" aria-hidden="true" />
            </div>

            {/* Ποσό — δικό του πλαίσιο σε όλο το πλάτος */}
            <div className="px-5 py-4 bg-[#F6F8FB] border-b border-gray-200">
              <div className="flex flex-wrap items-end justify-between gap-x-4 gap-y-1">
                <p className="text-[11px] uppercase tracking-wide text-gray-500">Ποσό εντολής</p>
                <p
                  className="min-w-0 break-words text-right font-bold tabular-nums leading-none text-2xl sm:text-3xl"
                  style={{ color: NAVY }}
                >
                  {formatCurrency(order.amount)}
                </p>
              </div>
              <p className="mt-3 pt-3 border-t border-dashed border-gray-300 text-xs text-gray-600 break-words">
                <span className="uppercase tracking-wide text-gray-400">Ολογράφως</span>
                {' · '}
                {amountInGreekWords(order.amount)}
              </p>
            </div>

            {/* Πεδία εντολής */}
            <dl className="divide-y divide-gray-100 bg-white">
              <Field label="Δικαιούχος">
                <span className="font-semibold">{order.farmerName}</span>
              </Field>
              <Field label="IBAN δικαιούχου" mono>
                <span className="tracking-wide">{maskIBAN(order.iban)}</span>
              </Field>
              <Field label="Αιτιολογία">
                Ενίσχυση ΚΑΠ — Ενιαία Αίτηση Ενίσχυσης
              </Field>
              <Field label="Κωδικός αίτησης" mono>
                {order.applicationId}
              </Field>
              <Field label="Ημερομηνία εντολής">{formatDateTime(order.issuedAt)}</Field>
              <Field label="Εντολέας">
                Ο.Π.Ε.Κ.Ε.Π.Ε. — Οργανισμός Πληρωμών ΚΑΠ
              </Field>
              <Field label="Εκτελών οργανισμός">
                Εθνική Τράπεζα της Ελλάδος (BankMSP)
              </Field>
            </dl>

            {/* Υποσέλιδο εντύπου */}
            <div className="px-5 py-3 bg-gray-50 border-t border-gray-200 flex items-start gap-2 text-[11px] text-gray-500">
              <ShieldCheck size={14} className="shrink-0 mt-px text-gray-400" aria-hidden="true" />
              <p>
                Η επιβεβαίωση εκτέλεσης καταχωρείται στο κατάστιχο (RecordPaymentExecution) με
                υπογραφή BankMSP και λαμβάνει αριθμό αναφοράς τράπεζας.
              </p>
            </div>
          </div>

          <div className="flex items-start gap-2 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
            <AlertTriangle size={16} className="shrink-0 mt-0.5 text-amber-600" aria-hidden="true" />
            <p>
              Η εκτέλεση είναι <strong>μη αναστρέψιμη</strong>. Ελέγξτε τον δικαιούχο, το IBAN και
              το ποσό πριν την έγκριση.
            </p>
          </div>
        </div>
      )}
    </Modal>
  )
}

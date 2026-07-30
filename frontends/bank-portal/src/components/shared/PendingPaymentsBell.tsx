import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { clsx } from 'clsx'
import { Bell, Euro, ArrowRight, X } from 'lucide-react'
import { usePaymentOrders } from '../../api/admin'
import type { PaymentOrder } from '../../types'
import { formatCurrency, maskIBAN, relativeTime } from './paymentFormat'

const BLUE = '#0D47A1'
const ORDERS_ROUTE = '/bank/orders'
const SEEN_KEY = 'bank.seenPaymentOrders'
const ANNOUNCEMENT_MS = 12_000

function readSeen(): string[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(SEEN_KEY) ?? 'null')
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

function writeSeen(ids: string[]) {
  try {
    localStorage.setItem(SEEN_KEY, JSON.stringify(ids))
  } catch {
    /* ιδιωτική περιήγηση / γεμάτο storage — η ειδοποίηση απλώς δεν θυμάται τι είδαμε */
  }
}

/**
 * Η ζωντανή ειδοποίηση εκκρεμών εντολών πληρωμής, στην κεφαλίδα της τράπεζας.
 *
 * Δείχνει πάντα πόσες εντολές περιμένουν εκτέλεση (1, 2, …), με την πιο πρόσφατη
 * πρώτη στη λίστα, και «χτυπάει» όταν φτάνει καινούργια όσο η σελίδα είναι
 * ανοιχτή. Ο αριθμός ενημερώνεται μόνος του: διαβάζει το ίδιο query με τις
 * σελίδες των εντολών, το οποίο ανανεώνεται από τα ζωντανά συμβάντα του
 * blockchain (useLiveUpdates). Καμία δική της κλήση, καμία ενέργεια πληρωμής —
 * μόνο εμφάνιση και πλοήγηση.
 */
export function PendingPaymentsBell() {
  const { data } = usePaymentOrders()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [seen, setSeen] = useState<string[]>(readSeen)
  const [arrivals, setArrivals] = useState(0)

  const pending = useMemo<PaymentOrder[]>(
    () =>
      (data ?? [])
        .filter((o) => o.paymentStatus === 'PENDING')
        .slice()
        .sort((a, b) => new Date(b.issuedAt).getTime() - new Date(a.issuedAt).getTime()),
    [data],
  )

  const count = pending.length
  const total = pending.reduce((s, o) => s + o.amount, 0)
  const unseenCount = pending.filter((o) => !seen.includes(o.applicationId)).length

  // Άφιξη νέας εντολής όσο η σελίδα είναι ανοιχτή → σύντομο μήνυμα κάτω από την
  // κεφαλίδα. Η πρώτη φόρτωση δεν μετράει ως άφιξη.
  const knownIdsRef = useRef<string[] | null>(null)
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => {
    const ids = pending.map((o) => o.applicationId)
    const known = knownIdsRef.current
    knownIdsRef.current = ids
    if (known === null) return
    const arrived = ids.filter((id) => !known.includes(id))
    if (arrived.length === 0) return
    setArrivals(arrived.length)
    clearTimeout(timerRef.current)
    timerRef.current = setTimeout(() => setArrivals(0), ANNOUNCEMENT_MS)
  }, [pending])

  useEffect(() => () => clearTimeout(timerRef.current), [])

  const markSeen = () => {
    const ids = pending.map((o) => o.applicationId)
    setSeen(ids)
    writeSeen(ids)
  }

  const closePanel = () => {
    setOpen(false)
    markSeen()
  }

  const openPanel = () => {
    setArrivals(0)
    setOpen(true)
  }

  const goToOrders = () => {
    closePanel()
    navigate(ORDERS_ROUTE)
  }

  return (
    <>
      <div className="relative shrink-0">
        <button
          onClick={() => (open ? closePanel() : openPanel())}
          className="relative flex items-center justify-center w-9 h-9 rounded-full text-white/80 hover:text-white hover:bg-white/15 transition-colors cursor-pointer"
          aria-label={
            count > 0
              ? `Ειδοποιήσεις — ${count} εντολές πληρωμής προς εκτέλεση`
              : 'Ειδοποιήσεις — καμία εκκρεμής εντολή'
          }
        >
          <Bell size={18} className={clsx(unseenCount > 0 && !open && 'text-white')} />
          {count > 0 && (
            <>
              {unseenCount > 0 && !open && (
                <span className="absolute -top-0.5 -right-0.5 w-5 h-5 rounded-full bg-orange-400/70 animate-ping" />
              )}
              <span className="absolute -top-0.5 -right-0.5 min-w-[1.25rem] h-5 px-1 rounded-full bg-orange-500 text-white text-[11px] font-bold flex items-center justify-center ring-2 ring-[#0A1728] tabular-nums">
                {count > 99 ? '99+' : count}
              </span>
            </>
          )}
        </button>

        {open && (
          <>
            <div className="fixed inset-0 z-20" onClick={closePanel} aria-hidden="true" />
            <div className="absolute right-0 mt-2 w-[21rem] max-w-[calc(100vw-2rem)] bg-white rounded-xl shadow-xl border border-gray-100 z-30 overflow-hidden">
              <div className="px-4 py-3 border-b border-gray-100 bg-gray-50">
                <div className="flex items-center justify-between gap-2">
                  <p className="font-semibold text-sm text-gray-900">Εντολές προς εκτέλεση</p>
                  <span
                    className="text-xs font-bold px-2 py-0.5 rounded-full text-white tabular-nums"
                    style={{ backgroundColor: count > 0 ? '#E65100' : '#9CA3AF' }}
                  >
                    {count}
                  </span>
                </div>
                <p className="text-xs text-gray-500 mt-0.5">
                  {count > 0
                    ? <>Σύνολο προς πληρωμή <strong className="text-gray-700">{formatCurrency(total)}</strong></>
                    : 'Όλες οι εντολές έχουν εκτελεστεί.'}
                </p>
              </div>

              {count === 0 ? (
                <div className="px-4 py-8 text-center text-sm text-gray-400">
                  Δεν εκκρεμεί καμία εντολή πληρωμής.
                </div>
              ) : (
                <ul className="max-h-80 overflow-y-auto divide-y divide-gray-100">
                  {pending.map((order, i) => (
                    <li key={order.applicationId}>
                      <button
                        onClick={goToOrders}
                        className="w-full text-left px-4 py-3 hover:bg-gray-50 transition-colors cursor-pointer flex items-start gap-3"
                      >
                        <span
                          className="w-8 h-8 rounded-lg flex items-center justify-center shrink-0 mt-0.5"
                          style={{ backgroundColor: '#E3F2FD', color: BLUE }}
                        >
                          <Euro size={15} />
                        </span>
                        <span className="flex-1 min-w-0">
                          <span className="flex items-baseline justify-between gap-2">
                            <span className="font-medium text-sm text-gray-900 truncate">
                              {order.farmerName}
                            </span>
                            <span
                              className="font-bold text-sm tabular-nums shrink-0"
                              style={{ color: BLUE }}
                            >
                              {formatCurrency(order.amount)}
                            </span>
                          </span>
                          <span className="flex items-baseline justify-between gap-2 mt-0.5">
                            <span className="font-mono text-[11px] text-gray-400 truncate">
                              {maskIBAN(order.iban)}
                            </span>
                            <span className="text-[11px] text-gray-400 shrink-0">
                              {relativeTime(order.issuedAt)}
                            </span>
                          </span>
                          {(i === 0 || !seen.includes(order.applicationId)) && (
                            <span className="inline-flex items-center gap-1 mt-1.5 text-[10px] font-bold uppercase tracking-wide px-1.5 py-0.5 rounded"
                              style={{ backgroundColor: i === 0 ? '#FFF3E0' : '#E3F2FD', color: i === 0 ? '#E65100' : BLUE }}>
                              {i === 0 ? 'Πιο πρόσφατη' : 'Νέα'}
                            </span>
                          )}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}

              <button
                onClick={goToOrders}
                className="w-full flex items-center justify-center gap-1.5 px-4 py-3 text-sm font-semibold border-t border-gray-100 hover:bg-gray-50 transition-colors cursor-pointer"
                style={{ color: BLUE }}
              >
                Άνοιγμα πίνακα εντολών
                <ArrowRight size={14} />
              </button>
            </div>
          </>
        )}
      </div>

      {/* Άφιξη νέας εντολής — φεύγει μόνη της */}
      {arrivals > 0 && !open && (
        <div className="fixed top-24 right-4 z-40 w-[20rem] max-w-[calc(100vw-2rem)] bg-white rounded-xl shadow-2xl border border-gray-200 overflow-hidden">
          <div className="h-1" style={{ backgroundColor: '#E65100' }} />
          <div className="p-3 flex items-start gap-3">
            <span className="w-9 h-9 rounded-lg bg-orange-50 text-orange-700 flex items-center justify-center shrink-0">
              <Bell size={17} />
            </span>
            <div className="flex-1 min-w-0">
              <p className="text-sm font-semibold text-gray-900">
                {arrivals === 1 ? 'Νέα εντολή πληρωμής' : `${arrivals} νέες εντολές πληρωμής`}
              </p>
              <p className="text-xs text-gray-500 mt-0.5 truncate">
                {pending[0]?.farmerName} · {pending[0] ? formatCurrency(pending[0].amount) : ''}
              </p>
              <button
                onClick={openPanel}
                className="mt-2 text-xs font-semibold cursor-pointer hover:underline"
                style={{ color: BLUE }}
              >
                Προβολή {count === 1 ? 'της εντολής' : `και των ${count} εντολών`}
              </button>
            </div>
            <button
              onClick={() => setArrivals(0)}
              className="shrink-0 p-1 rounded text-gray-400 hover:text-gray-600 hover:bg-gray-100 cursor-pointer"
              aria-label="Κλείσιμο ειδοποίησης"
            >
              <X size={14} />
            </button>
          </div>
        </div>
      )}
    </>
  )
}

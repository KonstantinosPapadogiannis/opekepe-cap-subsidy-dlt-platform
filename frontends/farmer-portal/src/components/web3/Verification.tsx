import { useState } from 'react'
import { clsx } from 'clsx'
import { ShieldCheck, ChevronDown, Link2, Hash, Clock } from 'lucide-react'
import { fmtDateTime } from '../../lib/format'

/** Σήμα επαλήθευσης: emerald/blue pill με ασπίδα. */
export function VerificationBadge({
  label = 'Επαληθευμένο στο μητρώο',
  tone = 'emerald',
  className,
}: {
  label?: string
  tone?: 'emerald' | 'chain'
  className?: string
}) {
  const color = tone === 'emerald' ? 'text-brand' : 'text-chain'
  const ring = tone === 'emerald' ? 'border-brand/30 bg-brand/10' : 'border-chain/30 bg-chain/10'
  return (
    <span
      className={clsx(
        'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold',
        ring,
        color,
        className,
      )}
    >
      <ShieldCheck size={13} strokeWidth={2.4} />
      {label}
    </span>
  )
}

interface BlockchainRecordProps {
  txId: string
  block?: number
  timestamp?: string | number | Date
  /** Επικεφαλίδα σε απλά ελληνικά — όχι τεχνική ορολογία. */
  headline?: string
  className?: string
}

function shorten(hash: string) {
  if (hash.length <= 22) return hash
  return `${hash.slice(0, 10)}…${hash.slice(-8)}`
}

/**
 * Εγγραφή blockchain σε γλώσσα κατανοητή στον αγρότη: η επικεφαλίδα λέει
 * «καταγράφηκε οριστικά», και τα τεχνικά (κωδικός συναλλαγής, block, ώρα)
 * κρύβονται πίσω από expander — ποτέ ως πρωταγωνιστές.
 */
export function BlockchainRecord({
  txId,
  block,
  timestamp,
  headline = 'Καταγράφηκε οριστικά και δεν μπορεί να τροποποιηθεί',
  className,
}: BlockchainRecordProps) {
  const [open, setOpen] = useState(false)

  return (
    <div className={clsx('glass rounded-2xl p-4', className)}>
      <div className="flex items-start gap-3">
        <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-chain/30 bg-chain/10 text-chain">
          <ShieldCheck size={17} strokeWidth={2.2} />
        </span>
        <div className="min-w-0 flex-1">
          <p className="m-0 text-sm font-semibold text-ink">{headline}</p>
          <p className="m-0 mt-0.5 text-xs text-ink-muted">
            Η καταχώριση φυλάσσεται στο κατανεμημένο μητρώο του ΟΠΕΚΕΠΕ και μπορεί να
            ελεγχθεί ανά πάσα στιγμή.
          </p>
          <button
            onClick={() => setOpen((v) => !v)}
            aria-expanded={open}
            className="mt-2 inline-flex cursor-pointer items-center gap-1 text-xs font-semibold text-chain hover:text-chain-bright"
          >
            Τεχνικά στοιχεία επαλήθευσης
            <ChevronDown
              size={14}
              className={clsx('transition-transform', open && 'rotate-180')}
            />
          </button>

          {open && (
            <dl className="mt-3 grid gap-2 border-t border-[var(--border)] pt-3 text-xs">
              <div className="flex items-center gap-2">
                <Hash size={13} className="shrink-0 text-ink-faint" />
                <dt className="w-28 shrink-0 text-ink-muted">Κωδικός συναλλαγής</dt>
                <dd className="m-0 truncate font-mono text-ink" title={txId}>
                  {shorten(txId)}
                </dd>
              </div>
              {block != null && (
                <div className="flex items-center gap-2">
                  <Link2 size={13} className="shrink-0 text-ink-faint" />
                  <dt className="w-28 shrink-0 text-ink-muted">Αριθμός block</dt>
                  <dd className="m-0 font-mono text-ink">#{block}</dd>
                </div>
              )}
              {timestamp != null && (
                <div className="flex items-center gap-2">
                  <Clock size={13} className="shrink-0 text-ink-faint" />
                  <dt className="w-28 shrink-0 text-ink-muted">Χρονοσήμανση</dt>
                  <dd className="m-0 font-mono text-ink">{fmtDateTime(timestamp)}</dd>
                </div>
              )}
            </dl>
          )}
        </div>
      </div>
    </div>
  )
}

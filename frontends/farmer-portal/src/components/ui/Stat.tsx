import type { ReactNode } from 'react'
import { clsx } from 'clsx'
import { TrendingUp, TrendingDown } from 'lucide-react'

interface StatProps {
  label: string
  value: string | number
  /** Μικρή διευκρίνιση κάτω από την ετικέτα, όταν ο αριθμός δεν είναι αυτονόητος. */
  hint?: string
  icon?: ReactNode
  trend?: { value: number; label?: string }
  /** accent χρώμα: emerald | chain | violet | amber. */
  accent?: 'emerald' | 'chain' | 'violet' | 'amber'
  /** Δεδομένα για μικρό sparkline. */
  spark?: number[]
  className?: string
  size?: 'sm' | 'md' | 'lg'
  /** Διατηρείται για συμβατότητα. */
  color?: string
}

const ACCENT: Record<
  NonNullable<StatProps['accent']>,
  { text: string; glow: string; stroke: string }
> = {
  emerald: { text: 'text-brand', glow: 'shadow-[0_0_30px_-10px_rgba(16,185,129,0.6)]', stroke: '#34D399' },
  chain: { text: 'text-chain', glow: 'shadow-[0_0_30px_-10px_rgba(59,130,246,0.6)]', stroke: '#60A5FA' },
  violet: { text: 'text-violet', glow: 'shadow-[0_0_30px_-10px_rgba(139,92,246,0.6)]', stroke: '#A78BFA' },
  amber: { text: 'text-amber', glow: 'shadow-[0_0_30px_-10px_rgba(245,158,11,0.6)]', stroke: '#FBBF24' },
}

function Sparkline({ data, stroke }: { data: number[]; stroke: string }) {
  if (data.length < 2) return null
  const w = 96
  const h = 30
  const min = Math.min(...data)
  const max = Math.max(...data)
  const span = max - min || 1
  const pts = data.map((d, i) => {
    const x = (i / (data.length - 1)) * w
    const y = h - ((d - min) / span) * h
    return `${x.toFixed(1)},${y.toFixed(1)}`
  })
  const id = `sp-${stroke.replace('#', '')}`
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} className="overflow-visible" aria-hidden="true">
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor={stroke} stopOpacity="0.25" />
          <stop offset="1" stopColor={stroke} stopOpacity="0" />
        </linearGradient>
      </defs>
      <polygon points={`0,${h} ${pts.join(' ')} ${w},${h}`} fill={`url(#${id})`} />
      <polyline
        points={pts.join(' ')}
        fill="none"
        stroke={stroke}
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

/**
 * Κάρτα μεγέθους σε Web3 ύφος: γυάλινη, με εικονίδιο σε φωτεινό πλαίσιο, μεγάλο
 * αριθμό σε moνόχωρη γραμματοσειρά και προαιρετικό sparkline/delta.
 */
export function Stat({
  label,
  value,
  hint,
  icon,
  trend,
  accent = 'emerald',
  spark,
  className,
  size = 'md',
}: StatProps) {
  const a = ACCENT[accent]
  const iconBox = size === 'sm' ? 'h-9 w-9' : 'h-10 w-10'
  return (
    <div
      className={clsx(
        'glass group relative flex flex-col overflow-hidden rounded-2xl transition-all duration-200 [transition-timing-function:var(--ease-out-quart)] hover:-translate-y-0.5 hover:border-[var(--border-strong)]',
        size === 'sm' ? 'p-4' : 'p-5',
        className,
      )}
    >
      {/* Ζώνη κορυφής σταθερού ύψους ώστε οι αριθμοί όλων των καρτών να ξεκινούν
          στο ίδιο ύψος, ανεξάρτητα από εικονίδιο/sparkline. */}
      <div className={clsx('flex items-start justify-between gap-3', size === 'sm' ? 'h-9' : 'h-10')}>
        <span
          className={clsx(
            'flex shrink-0 items-center justify-center rounded-xl border border-white/10 bg-white/[0.03]',
            iconBox,
            a.text,
            icon && a.glow,
          )}
        >
          {icon}
        </span>
        {spark && <Sparkline data={spark} stroke={a.stroke} />}
      </div>
      <p className="mt-4 font-mono text-[26px] font-bold leading-none tracking-tight text-ink">
        {value}
      </p>
      <div className="mt-1.5 flex items-center gap-2">
        {/* Σε δύο στήλες στο κινητό η κάρτα πέφτει στα ~130px και η αποκοπή με
            αποσιωπητικά κρύβει το νόημα του αριθμού («Καταβληθείσες εν…»). Κάτω από
            τα 640px η ετικέτα τυλίγεται σε δεύτερη σειρά· από εκεί και πάνω μένει
            η μονόγραμμη αποκοπή που είχε ήδη. */}
        <p className="min-w-0 break-words text-sm text-ink-muted sm:truncate">{label}</p>
        {trend !== undefined && (
          <span
            className={clsx(
              'inline-flex items-center gap-0.5 text-xs font-semibold',
              trend.value >= 0 ? 'text-brand' : 'text-rose',
            )}
          >
            {trend.value >= 0 ? <TrendingUp size={12} /> : <TrendingDown size={12} />}
            {trend.value >= 0 ? '+' : ''}
            {trend.value}%
          </span>
        )}
      </div>
      {hint && <p className="mt-1 text-xs leading-snug text-ink-faint">{hint}</p>}
    </div>
  )
}

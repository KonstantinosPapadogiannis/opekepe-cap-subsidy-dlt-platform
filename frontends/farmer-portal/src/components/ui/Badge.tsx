import type { ReactNode } from 'react'
import { clsx } from 'clsx'

type BadgeVariant = 'green' | 'yellow' | 'red' | 'blue' | 'teal' | 'purple' | 'orange' | 'gray'
type BadgeSize = 'sm' | 'md'

interface BadgeProps {
  variant?: BadgeVariant
  size?: BadgeSize
  children: ReactNode
  dot?: boolean
  className?: string
}

/**
 * Ετικέτες κατάστασης σε dark theme: ημιδιαφανές tinted fill + border + φωτεινό
 * κείμενο ίδιας απόχρωσης, με προαιρετική φωτεινή κουκκίδα.
 */
const variantStyles: Record<BadgeVariant, string> = {
  green: 'border-brand/25 bg-brand/10 text-brand-bright',
  teal: 'border-teal-400/25 bg-teal-400/10 text-teal-300',
  blue: 'border-chain/25 bg-chain/10 text-chain-bright',
  purple: 'border-violet/25 bg-violet/10 text-violet',
  yellow: 'border-amber/25 bg-amber/10 text-amber',
  orange: 'border-orange-400/25 bg-orange-400/10 text-orange-300',
  red: 'border-rose/25 bg-rose/10 text-rose',
  gray: 'border-white/12 bg-white/5 text-ink-muted',
}

const dotColors: Record<BadgeVariant, string> = {
  green: 'bg-brand',
  teal: 'bg-teal-400',
  blue: 'bg-chain',
  purple: 'bg-violet',
  yellow: 'bg-amber',
  orange: 'bg-orange-400',
  red: 'bg-rose',
  gray: 'bg-ink-faint',
}

export function Badge({ variant = 'gray', size = 'md', children, dot = false, className }: BadgeProps) {
  return (
    <span
      className={clsx(
        'inline-flex items-center gap-1.5 rounded-full border font-semibold leading-tight',
        size === 'sm' ? 'px-2 py-0.5 text-[11px]' : 'px-2.5 py-1 text-xs',
        variantStyles[variant],
        className,
      )}
    >
      {dot && (
        <span
          className={clsx('h-1.5 w-1.5 shrink-0 rounded-full', dotColors[variant])}
          aria-hidden="true"
        />
      )}
      {children}
    </span>
  )
}

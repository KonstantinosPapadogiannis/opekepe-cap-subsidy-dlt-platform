import type { HTMLAttributes, ReactNode } from 'react'
import { clsx } from 'clsx'

interface CardProps extends HTMLAttributes<HTMLDivElement> {
  header?: ReactNode
  footer?: ReactNode
  padding?: 'none' | 'sm' | 'md' | 'lg'
  /** Διακριτικό hover glow (για clickable κάρτες). */
  interactive?: boolean
  children?: ReactNode
  /** Διατηρείται για συμβατότητα. */
  shadow?: 'none' | 'sm' | 'md' | 'lg'
  noBorder?: boolean
}

const paddingStyles = {
  none: '',
  sm: 'p-4',
  md: 'p-5',
  lg: 'p-6',
}

/**
 * Γυάλινη επιφάνεια (glass): ημιδιαφανές fill + blur + hairline border,
 * radius 16px. Το βάθος έρχεται από το border και τη λάμψη στο hover — όχι
 * από σκιές που δεν διαβάζονται στο σκούρο.
 */
export function Card({
  header,
  footer,
  padding = 'md',
  interactive = false,
  children,
  className,
  ...props
}: CardProps) {
  return (
    <div
      className={clsx(
        'glass overflow-hidden rounded-2xl',
        interactive &&
          'cursor-pointer transition-all duration-200 [transition-timing-function:var(--ease-out-quart)] hover:-translate-y-0.5 hover:border-[var(--border-strong)] hover:shadow-[0_16px_40px_-16px_rgba(16,185,129,0.35)]',
        className,
      )}
      {...props}
    >
      {header && (
        <div className="flex items-center justify-between gap-4 border-b border-[var(--border)] px-5 py-4">
          {header}
        </div>
      )}
      <div className={clsx(paddingStyles[padding])}>{children}</div>
      {footer && (
        <div className="border-t border-[var(--border)] bg-white/[0.02] px-5 py-3">{footer}</div>
      )}
    </div>
  )
}

interface CardHeaderProps {
  title: string
  subtitle?: string
  action?: ReactNode
  icon?: ReactNode
}

export function CardHeader({ title, subtitle, action, icon }: CardHeaderProps) {
  return (
    <>
      <div className="flex min-w-0 flex-1 items-center gap-3">
        {icon && (
          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[var(--border)] bg-white/[0.03] text-brand">
            {icon}
          </span>
        )}
        <div className="min-w-0">
          <h3 className="truncate text-[15px] font-bold text-ink">{title}</h3>
          {subtitle && <p className="mt-0.5 truncate text-xs text-ink-muted">{subtitle}</p>}
        </div>
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </>
  )
}

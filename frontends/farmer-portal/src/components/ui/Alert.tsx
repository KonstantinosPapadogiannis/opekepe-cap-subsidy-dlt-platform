import type { ReactNode } from 'react'
import { clsx } from 'clsx'
import { CheckCircle2, AlertCircle, AlertTriangle, Info, X } from 'lucide-react'

type AlertVariant = 'success' | 'error' | 'warning' | 'info'

interface AlertProps {
  variant?: AlertVariant
  title?: string
  children: ReactNode
  onClose?: () => void
  className?: string
}

const configs: Record<
  AlertVariant,
  { ring: string; iconColor: string; icon: ReactNode }
> = {
  success: {
    ring: 'border-brand/25 bg-brand/[0.07]',
    iconColor: 'text-brand',
    icon: <CheckCircle2 size={18} />,
  },
  error: {
    ring: 'border-rose/25 bg-rose/[0.07]',
    iconColor: 'text-rose',
    icon: <AlertCircle size={18} />,
  },
  warning: {
    ring: 'border-amber/25 bg-amber/[0.07]',
    iconColor: 'text-amber',
    icon: <AlertTriangle size={18} />,
  },
  info: {
    ring: 'border-chain/25 bg-chain/[0.07]',
    iconColor: 'text-chain',
    icon: <Info size={18} />,
  },
}

/** Ενημερωτικό πλαίσιο: tinted glass ανά κατάσταση, με εικονίδιο αριστερά. */
export function Alert({ variant = 'info', title, children, onClose, className }: AlertProps) {
  const { ring, iconColor, icon } = configs[variant]
  return (
    <div
      role="alert"
      className={clsx(
        'flex items-start gap-3 rounded-2xl border p-4 backdrop-blur-sm',
        ring,
        className,
      )}
    >
      <span className={clsx('mt-0.5 shrink-0', iconColor)}>{icon}</span>
      <div className="min-w-0 flex-1">
        {title && <p className="m-0 mb-1 text-sm font-bold text-ink">{title}</p>}
        <div className="text-sm leading-relaxed text-ink-muted [&_strong]:text-ink">{children}</div>
      </div>
      {onClose && (
        <button
          onClick={onClose}
          className="shrink-0 cursor-pointer rounded-md p-0.5 text-ink-faint hover:text-ink"
          aria-label="Κλείσιμο"
        >
          <X size={15} />
        </button>
      )}
    </div>
  )
}

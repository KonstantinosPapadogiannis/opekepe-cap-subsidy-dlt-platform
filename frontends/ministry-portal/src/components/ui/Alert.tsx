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

const configs: Record<AlertVariant, { bg: string; border: string; text: string; icon: ReactNode }> = {
  success: {
    bg: 'bg-green-50',
    border: 'border-green-200',
    text: 'text-green-800',
    icon: <CheckCircle2 size={18} className="text-green-600 shrink-0" />,
  },
  error: {
    bg: 'bg-red-50',
    border: 'border-red-200',
    text: 'text-red-800',
    icon: <AlertCircle size={18} className="text-red-600 shrink-0" />,
  },
  warning: {
    bg: 'bg-yellow-50',
    border: 'border-yellow-200',
    text: 'text-yellow-800',
    icon: <AlertTriangle size={18} className="text-yellow-600 shrink-0" />,
  },
  info: {
    bg: 'bg-blue-50',
    border: 'border-blue-200',
    text: 'text-blue-800',
    icon: <Info size={18} className="text-blue-600 shrink-0" />,
  },
}

export function Alert({ variant = 'info', title, children, onClose, className }: AlertProps) {
  const { bg, border, text, icon } = configs[variant]

  return (
    <div
      role="alert"
      className={clsx(
        'flex items-start gap-3 rounded-lg border p-4',
        bg, border, text,
        className,
      )}
    >
      {icon}
      <div className="flex-1 min-w-0">
        {title && <p className="font-semibold text-sm mb-0.5">{title}</p>}
        <div className="text-sm">{children}</div>
      </div>
      {onClose && (
        <button
          onClick={onClose}
          className="shrink-0 p-0.5 rounded hover:opacity-70 transition-opacity cursor-pointer"
          aria-label="Κλείσιμο"
        >
          <X size={14} />
        </button>
      )}
    </div>
  )
}

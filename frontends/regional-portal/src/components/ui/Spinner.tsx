import { clsx } from 'clsx'

interface SpinnerProps {
  size?: 'sm' | 'md' | 'lg' | 'xl'
  color?: string
  className?: string
  label?: string
}

const sizes = {
  sm: 'w-4 h-4 border-2',
  md: 'w-6 h-6 border-2',
  lg: 'w-10 h-10 border-3',
  xl: 'w-16 h-16 border-4',
}

export function Spinner({ size = 'md', color, className, label }: SpinnerProps) {
  return (
    <div
      role="status"
      aria-label={label ?? 'Φόρτωση...'}
      className={clsx('inline-flex flex-col items-center gap-2', className)}
    >
      <div
        className={clsx(
          'rounded-full border-gray-200 border-t-current animate-spin',
          sizes[size],
        )}
        style={color ? { borderTopColor: color } : undefined}
      />
      {label && <span className="text-sm text-gray-500">{label}</span>}
    </div>
  )
}

export function PageSpinner({ label = 'Φόρτωση δεδομένων...' }: { label?: string }) {
  return (
    <div className="flex items-center justify-center min-h-64 w-full">
      <Spinner size="lg" label={label} className="text-green-700" />
    </div>
  )
}

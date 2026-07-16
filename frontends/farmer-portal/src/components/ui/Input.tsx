import type { InputHTMLAttributes, ReactNode } from 'react'
import { clsx } from 'clsx'

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  label?: string
  error?: string
  helper?: string
  leftIcon?: ReactNode
  rightIcon?: ReactNode
  fullWidth?: boolean
}

const fieldBase =
  'block w-full rounded-xl border bg-white/[0.03] px-3.5 text-sm text-ink placeholder-ink-faint outline-none transition-all ' +
  'focus:border-brand/60 focus:bg-white/[0.05] focus:ring-2 focus:ring-brand/20 ' +
  'disabled:cursor-not-allowed disabled:opacity-50'

/**
 * Πεδία φόρμας σε dark glass ύφος. Η ετικέτα είναι πάντα μονή γραμμή στην κορυφή
 * και το input ακριβώς από κάτω, ώστε τα πεδία σε μία σειρά να ΕΥΘΥΓΡΑΜΜΙΖΟΝΤΑΙ
 * πάντα — το βοηθητικό κείμενο και το σφάλμα μπαίνουν ΚΑΤΩ από το input.
 */
export function Input({
  label,
  error,
  helper,
  leftIcon,
  rightIcon,
  fullWidth = true,
  id,
  className,
  ...props
}: InputProps) {
  const inputId = id ?? label?.toLowerCase().replace(/\s+/g, '-')
  return (
    <div className={clsx('flex flex-col gap-1.5', fullWidth && 'w-full')}>
      {label && (
        <label htmlFor={inputId} className="text-sm font-semibold text-ink">
          {label}
          {props.required && <span className="ml-1 font-normal text-ink-faint">(υποχρεωτικό)</span>}
        </label>
      )}
      <div className="relative">
        {leftIcon && (
          <span className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-faint">
            {leftIcon}
          </span>
        )}
        <input
          id={inputId}
          className={clsx(
            fieldBase,
            'h-11',
            leftIcon && 'pl-10',
            rightIcon && 'pr-10',
            error ? 'border-rose/60 focus:border-rose/60 focus:ring-rose/20' : 'border-[var(--border)]',
            className,
          )}
          aria-invalid={!!error}
          aria-describedby={error ? `${inputId}-error` : helper ? `${inputId}-helper` : undefined}
          {...props}
        />
        {rightIcon && (
          <span className="absolute top-1/2 right-3 -translate-y-1/2 text-ink-faint">{rightIcon}</span>
        )}
      </div>
      {error ? (
        <p id={`${inputId}-error`} className="m-0 text-xs font-semibold text-rose">
          <span className="sr-only">Σφάλμα: </span>
          {error}
        </p>
      ) : helper ? (
        <p id={`${inputId}-helper`} className="m-0 text-xs text-ink-muted">
          {helper}
        </p>
      ) : null}
    </div>
  )
}

interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  label?: string
  error?: string
  helper?: string
  fullWidth?: boolean
  children: ReactNode
}

export function Select({
  label,
  error,
  helper,
  fullWidth = true,
  id,
  children,
  className,
  ...props
}: SelectProps) {
  const selectId = id ?? label?.toLowerCase().replace(/\s+/g, '-')
  return (
    <div className={clsx('flex flex-col gap-1.5', fullWidth && 'w-full')}>
      {label && (
        <label htmlFor={selectId} className="text-sm font-semibold text-ink">
          {label}
          {props.required && <span className="ml-1 font-normal text-ink-faint">(υποχρεωτικό)</span>}
        </label>
      )}
      <select
        id={selectId}
        className={clsx(
          fieldBase,
          'h-11 appearance-none bg-[right_0.75rem_center] bg-no-repeat pr-9',
          "bg-[url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='16' height='16' fill='none' stroke='%2393A1B5' stroke-width='2' viewBox='0 0 24 24'%3E%3Cpath d='M6 9l6 6 6-6'/%3E%3C/svg%3E\")]",
          error ? 'border-rose/60' : 'border-[var(--border)]',
          '[&>option]:bg-[#0e1626] [&>option]:text-ink',
          className,
        )}
        {...props}
      >
        {children}
      </select>
      {error ? (
        <p className="m-0 text-xs font-semibold text-rose">
          <span className="sr-only">Σφάλμα: </span>
          {error}
        </p>
      ) : helper ? (
        <p className="m-0 text-xs text-ink-muted">{helper}</p>
      ) : null}
    </div>
  )
}

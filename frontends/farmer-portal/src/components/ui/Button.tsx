import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { clsx } from 'clsx'
import { Loader2 } from 'lucide-react'

type Variant = 'primary' | 'secondary' | 'danger' | 'ghost' | 'outline'
type Size = 'sm' | 'md' | 'lg'

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant
  size?: Size
  loading?: boolean
  icon?: ReactNode
  children?: ReactNode
  fullWidth?: boolean
  /** Διατηρείται για συμβατότητα — αγνοείται στο Web3 theme. */
  orgColor?: string
}

/**
 * Κουμπιά Web3: το primary είναι emerald με απαλή λάμψη (glow), το secondary
 * είναι γυάλινο με hairline border. Χωρίς έντονες σκιές — το βάθος έρχεται
 * από φωτισμό, όχι από drop shadow.
 */
const variantStyles: Record<Variant, string> = {
  primary:
    'bg-brand text-[#04150E] font-bold shadow-[0_0_0_1px_rgba(16,185,129,0.4),0_8px_24px_-8px_rgba(16,185,129,0.55)] hover:bg-brand-bright hover:shadow-[0_0_0_1px_rgba(52,211,153,0.5),0_10px_30px_-8px_rgba(16,185,129,0.7)] active:translate-y-px disabled:opacity-50 disabled:shadow-none',
  secondary:
    'glass text-ink font-semibold hover:border-[var(--border-strong)] hover:bg-[var(--surface-strong)] active:translate-y-px disabled:opacity-50',
  danger:
    'bg-rose text-white font-bold shadow-[0_8px_24px_-8px_rgba(244,63,94,0.6)] hover:brightness-110 active:translate-y-px disabled:opacity-50',
  ghost:
    'bg-transparent text-ink-muted font-semibold hover:bg-white/5 hover:text-ink disabled:opacity-50',
  outline:
    'border border-brand/40 bg-brand/5 text-brand font-semibold hover:bg-brand/10 hover:border-brand/60 disabled:opacity-50',
}

const sizeStyles: Record<Size, string> = {
  sm: 'h-9 px-3.5 text-sm gap-1.5 rounded-lg',
  md: 'h-11 px-5 text-sm gap-2 rounded-xl',
  lg: 'h-12 px-6 text-base gap-2 rounded-xl',
}

export function Button({
  variant = 'primary',
  size = 'md',
  loading = false,
  icon,
  children,
  fullWidth = false,
  orgColor: _orgColor,
  className,
  disabled,
  ...props
}: ButtonProps) {
  return (
    <button
      disabled={disabled || loading}
      className={clsx(
        'inline-flex cursor-pointer items-center justify-center whitespace-nowrap',
        'transition-all duration-200 [transition-timing-function:var(--ease-out-quart)]',
        'disabled:cursor-not-allowed',
        variantStyles[variant],
        sizeStyles[size],
        fullWidth && 'w-full',
        className,
      )}
      {...props}
    >
      {loading ? (
        <Loader2 size={size === 'sm' ? 15 : 17} className="shrink-0 animate-spin" />
      ) : icon ? (
        <span className="shrink-0">{icon}</span>
      ) : null}
      {children && <span>{children}</span>}
    </button>
  )
}

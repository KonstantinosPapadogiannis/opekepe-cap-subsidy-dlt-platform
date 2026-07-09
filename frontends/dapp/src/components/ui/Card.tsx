import type { HTMLAttributes, ReactNode } from 'react'
import { clsx } from 'clsx'

interface CardProps extends HTMLAttributes<HTMLDivElement> {
  header?: ReactNode
  footer?: ReactNode
  shadow?: 'none' | 'sm' | 'md' | 'lg'
  padding?: 'none' | 'sm' | 'md' | 'lg'
  noBorder?: boolean
  children?: ReactNode
}

const shadowStyles = {
  none: '',
  sm: 'shadow-sm',
  md: 'shadow-md',
  lg: 'shadow-lg',
}

const paddingStyles = {
  none: '',
  sm: 'p-3',
  md: 'p-5',
  lg: 'p-6',
}

export function Card({
  header,
  footer,
  shadow = 'sm',
  padding = 'md',
  noBorder = false,
  children,
  className,
  ...props
}: CardProps) {
  return (
    <div
      className={clsx(
        'bg-white rounded-xl overflow-hidden',
        !noBorder && 'border border-gray-200',
        shadowStyles[shadow],
        className,
      )}
      {...props}
    >
      {header && (
        <div className="px-5 py-4 border-b border-gray-100 flex items-center justify-between gap-4">
          {header}
        </div>
      )}
      <div className={clsx(paddingStyles[padding])}>{children}</div>
      {footer && (
        <div className="px-5 py-3 border-t border-gray-100 bg-gray-50">{footer}</div>
      )}
    </div>
  )
}

interface CardHeaderProps {
  title: string
  subtitle?: string
  action?: ReactNode
}

export function CardHeader({ title, subtitle, action }: CardHeaderProps) {
  return (
    <>
      <div className="flex-1 min-w-0">
        <h3 className="text-base font-semibold text-gray-900 truncate">{title}</h3>
        {subtitle && <p className="text-sm text-gray-500 mt-0.5">{subtitle}</p>}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </>
  )
}

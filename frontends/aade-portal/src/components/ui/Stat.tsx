import type { ReactNode } from 'react'
import { clsx } from 'clsx'
import { TrendingUp, TrendingDown } from 'lucide-react'

interface StatProps {
  label: string
  value: string | number
  icon?: ReactNode
  trend?: { value: number; label?: string }
  color?: string
  className?: string
  size?: 'sm' | 'md' | 'lg'
}

export function Stat({ label, value, icon, trend, color = '#2E7D32', className, size = 'md' }: StatProps) {
  return (
    <div
      className={clsx(
        'bg-white rounded-xl border border-gray-200 shadow-sm',
        size === 'sm' && 'p-4',
        size === 'md' && 'p-5',
        size === 'lg' && 'p-6',
        className,
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex-1 min-w-0">
          <p className="text-sm text-gray-500 font-medium truncate">{label}</p>
          <p
            className={clsx(
              'font-bold text-gray-900 mt-1 truncate',
              size === 'sm' && 'text-xl',
              size === 'md' && 'text-2xl',
              size === 'lg' && 'text-3xl',
            )}
          >
            {value}
          </p>
          {trend !== undefined && (
            <p
              className={clsx(
                'text-xs mt-1 flex items-center gap-1',
                trend.value >= 0 ? 'text-green-600' : 'text-red-600',
              )}
            >
              {trend.value >= 0 ? (
                <TrendingUp size={12} />
              ) : (
                <TrendingDown size={12} />
              )}
              {trend.value >= 0 ? '+' : ''}
              {trend.value}%{trend.label ? ` ${trend.label}` : ''}
            </p>
          )}
        </div>
        {icon && (
          <div
            className="w-10 h-10 rounded-xl flex items-center justify-center shrink-0"
            style={{ backgroundColor: `${color}18`, color }}
          >
            {icon}
          </div>
        )}
      </div>
    </div>
  )
}

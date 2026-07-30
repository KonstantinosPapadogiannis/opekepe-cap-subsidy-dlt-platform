import type { ReactNode, HTMLAttributes } from 'react'
import { clsx } from 'clsx'
import { ChevronUp, ChevronDown, Inbox } from 'lucide-react'

export interface Column<T> {
  key: string
  header: string
  render: (row: T) => ReactNode
  sortable?: boolean
  width?: string
  align?: 'left' | 'center' | 'right'
  /** Επιπλέον classes στο κελί — π.χ. `sticky right-0` για στήλη ενεργειών που δεν φεύγει εκτός οθόνης. */
  cellClassName?: string
  /** Το αντίστοιχο για την κεφαλίδα της στήλης. */
  headerClassName?: string
}

interface TableProps<T> {
  columns: Column<T>[]
  rows: T[]
  keyExtractor: (row: T) => string
  sortKey?: string
  sortDir?: 'asc' | 'desc'
  onSort?: (key: string) => void
  emptyMessage?: string
  className?: string
  onRowClick?: (row: T) => void
  loading?: boolean
}

export function Table<T>({
  columns,
  rows,
  keyExtractor,
  sortKey,
  sortDir = 'asc',
  onSort,
  emptyMessage = 'Δεν υπάρχουν εγγραφές',
  className,
  onRowClick,
  loading,
}: TableProps<T>) {
  return (
    <div className={clsx('overflow-x-auto rounded-lg border border-gray-200', className)}>
      <table className="min-w-full text-sm">
        <thead>
          <tr className="bg-gray-50 border-b border-gray-200">
            {columns.map((col) => (
              <th
                key={col.key}
                style={{ width: col.width }}
                className={clsx(
                  'px-4 py-3 font-semibold text-gray-600 whitespace-nowrap select-none',
                  col.align === 'center' && 'text-center',
                  col.align === 'right' && 'text-right',
                  !col.align && 'text-left',
                  col.sortable && 'cursor-pointer hover:text-gray-900',
                  col.headerClassName,
                )}
                onClick={() => col.sortable && onSort?.(col.key)}
              >
                <span className="inline-flex items-center gap-1">
                  {col.header}
                  {col.sortable && sortKey === col.key ? (
                    sortDir === 'asc' ? (
                      <ChevronUp size={14} />
                    ) : (
                      <ChevronDown size={14} />
                    )
                  ) : null}
                </span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100 bg-white">
          {loading ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-8 text-center text-gray-400">
                <div className="flex items-center justify-center gap-2">
                  <div className="w-4 h-4 border-2 border-gray-300 border-t-gray-600 rounded-full animate-spin" />
                  <span>Φόρτωση...</span>
                </div>
              </td>
            </tr>
          ) : rows.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-12 text-center">
                <div className="flex flex-col items-center gap-2 text-gray-400">
                  <Inbox size={32} strokeWidth={1.5} />
                  <span className="text-sm">{emptyMessage}</span>
                </div>
              </td>
            </tr>
          ) : (
            rows.map((row) => (
              <tr
                key={keyExtractor(row)}
                onClick={() => onRowClick?.(row)}
                className={clsx(
                  'transition-colors',
                  onRowClick && 'cursor-pointer hover:bg-gray-50',
                )}
              >
                {columns.map((col) => (
                  <td
                    key={col.key}
                    className={clsx(
                      'px-4 py-3 text-gray-700',
                      col.align === 'center' && 'text-center',
                      col.align === 'right' && 'text-right',
                      col.cellClassName,
                    )}
                  >
                    {col.render(row)}
                  </td>
                ))}
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  )
}

// Utility wrapper for table container with pagination info
interface TableContainerProps extends HTMLAttributes<HTMLDivElement> {
  total?: number
  showing?: number
}

export function TableContainer({ total, showing, children, className, ...props }: TableContainerProps) {
  return (
    <div className={clsx('space-y-2', className)} {...props}>
      {children}
      {total !== undefined && (
        <p className="text-xs text-gray-500 px-1">
          Εμφάνιση {showing ?? total} από {total} εγγραφές
        </p>
      )}
    </div>
  )
}

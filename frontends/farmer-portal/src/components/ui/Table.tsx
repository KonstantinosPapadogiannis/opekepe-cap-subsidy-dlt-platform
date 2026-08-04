import { useEffect, useRef, useState, type ReactNode } from 'react'
import { clsx } from 'clsx'
import { ChevronUp, ChevronDown, MoveHorizontal } from 'lucide-react'

export interface Column<T> {
  key: string
  header: string
  render: (row: T) => ReactNode
  sortable?: boolean
  width?: string
  align?: 'left' | 'center' | 'right'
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

/**
 * Πίνακας δεδομένων σε dark theme: επικεφαλίδα με ήπιο uppercase label, γραμμές
 * με hairline διαχωριστικά και απαλό φωτισμό στο hover.
 */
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
  // Ο πίνακας κυλάει ήδη οριζόντια, αλλά σε οθόνη κινητού οι τελευταίες στήλες
  // (π.χ. η «Κατάσταση») κόβονται χωρίς καμία ένδειξη ότι υπάρχει κι άλλο δεξιά.
  // Το μήνυμα εμφανίζεται μόνο όταν όντως κρύβεται περιεχόμενο, και μόνο κάτω από
  // τα 640px — σε desktop δεν προστίθεται τίποτα.
  const scrollerRef = useRef<HTMLDivElement>(null)
  const [hasHiddenColumns, setHasHiddenColumns] = useState(false)
  useEffect(() => {
    const el = scrollerRef.current
    if (!el) return
    const measure = () => setHasHiddenColumns(el.scrollWidth - el.clientWidth > 4)
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [rows, columns, loading])

  return (
    <>
    <div ref={scrollerRef} className={clsx('overflow-x-auto', className)}>
      <table className="min-w-full border-collapse text-sm">
        <thead>
          <tr className="border-b border-[var(--border)]">
            {columns.map((col) => (
              <th
                key={col.key}
                style={{ width: col.width }}
                scope="col"
                className={clsx(
                  'select-none whitespace-nowrap px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-ink-faint',
                  col.align === 'center' && 'text-center',
                  col.align === 'right' && 'text-right',
                  !col.align && 'text-left',
                  col.sortable && 'cursor-pointer hover:text-ink-muted',
                )}
                onClick={() => col.sortable && onSort?.(col.key)}
              >
                <span className="inline-flex items-center gap-1">
                  {col.header}
                  {col.sortable && sortKey === col.key ? (
                    sortDir === 'asc' ? (
                      <ChevronUp size={13} />
                    ) : (
                      <ChevronDown size={13} />
                    )
                  ) : null}
                </span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {loading ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-10 text-center text-ink-muted">
                <span className="inline-flex items-center gap-2">
                  <span className="h-4 w-4 animate-spin rounded-full border-2 border-white/15 border-t-brand" />
                  Φόρτωση…
                </span>
              </td>
            </tr>
          ) : rows.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-12 text-center text-sm text-ink-muted">
                {emptyMessage}
              </td>
            </tr>
          ) : (
            rows.map((row) => (
              <tr
                key={keyExtractor(row)}
                onClick={() => onRowClick?.(row)}
                className={clsx(
                  'border-b border-[var(--border)] transition-colors last:border-b-0',
                  onRowClick && 'cursor-pointer hover:bg-white/[0.03]',
                )}
              >
                {columns.map((col) => (
                  <td
                    key={col.key}
                    className={clsx(
                      'px-4 py-3.5 text-ink',
                      col.align === 'center' && 'text-center',
                      col.align === 'right' && 'text-right',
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
    {hasHiddenColumns && (
      <p className="m-0 flex items-center justify-center gap-1.5 py-2 text-[11px] text-ink-faint sm:hidden">
        <MoveHorizontal size={12} aria-hidden="true" />
        Σύρετε οριζόντια για τις υπόλοιπες στήλες
      </p>
    )}
    </>
  )
}

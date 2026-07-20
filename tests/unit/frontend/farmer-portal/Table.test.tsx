import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Table, type Column } from '../../../../frontends/farmer-portal/src/components/ui/Table'

interface Row {
  id: string
  name: string
}
const columns: Column<Row>[] = [
  { key: 'name', header: 'Όνομα', render: (r) => r.name },
]
const sortableColumns: Column<Row>[] = [
  { key: 'name', header: 'Όνομα', sortable: true, render: (r) => r.name },
]
const rows: Row[] = [
  { id: '1', name: 'Αγρότης Α' },
  { id: '2', name: 'Αγρότης Β' },
]

describe('Table', () => {
  it('renders one row per item using keyExtractor/render', () => {
    render(<Table columns={columns} rows={rows} keyExtractor={(r) => r.id} />)
    expect(screen.getByText('Αγρότης Α')).toBeInTheDocument()
    expect(screen.getByText('Αγρότης Β')).toBeInTheDocument()
    expect(screen.getAllByRole('row')).toHaveLength(3) // header + 2 data rows
  })

  it('shows the default empty message when rows is empty', () => {
    render(<Table columns={columns} rows={[]} keyExtractor={(r) => r.id} />)
    expect(screen.getByText('Δεν υπάρχουν εγγραφές')).toBeInTheDocument()
  })

  it('shows a custom empty message when provided', () => {
    render(
      <Table columns={columns} rows={[]} keyExtractor={(r) => r.id} emptyMessage="Καμία επαλήθευση" />,
    )
    expect(screen.getByText('Καμία επαλήθευση')).toBeInTheDocument()
  })

  it('shows a loading indicator instead of rows/empty-message when loading', () => {
    render(<Table columns={columns} rows={rows} keyExtractor={(r) => r.id} loading />)
    expect(screen.getByText('Φόρτωση…')).toBeInTheDocument()
    expect(screen.queryByText('Αγρότης Α')).toBeNull()
  })

  it('calls onSort with the column key when a sortable header is clicked', () => {
    const onSort = vi.fn()
    render(
      <Table columns={sortableColumns} rows={rows} keyExtractor={(r) => r.id} onSort={onSort} />,
    )
    fireEvent.click(screen.getByText('Όνομα'))
    expect(onSort).toHaveBeenCalledWith('name')
  })

  it('does not call onSort when a non-sortable header is clicked', () => {
    const onSort = vi.fn()
    render(<Table columns={columns} rows={rows} keyExtractor={(r) => r.id} onSort={onSort} />)
    fireEvent.click(screen.getByText('Όνομα'))
    expect(onSort).not.toHaveBeenCalled()
  })

  it('calls onRowClick with the clicked row', () => {
    const onRowClick = vi.fn()
    render(
      <Table columns={columns} rows={rows} keyExtractor={(r) => r.id} onRowClick={onRowClick} />,
    )
    fireEvent.click(screen.getByText('Αγρότης Β'))
    expect(onRowClick).toHaveBeenCalledWith(rows[1])
  })
})

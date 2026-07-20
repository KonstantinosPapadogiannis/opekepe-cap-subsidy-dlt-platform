import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { Modal } from '../../../../frontends/farmer-portal/src/components/ui/Modal'

describe('Modal', () => {
  it('renders nothing when open is false', () => {
    const { container } = render(
      <Modal open={false} onClose={vi.fn()}>
        Περιεχόμενο
      </Modal>,
    )
    expect(container).toBeEmptyDOMElement()
  })

  it('renders the dialog with its children when open is true', () => {
    render(
      <Modal open onClose={vi.fn()}>
        Περιεχόμενο
      </Modal>,
    )
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(screen.getByText('Περιεχόμενο')).toBeInTheDocument()
  })

  it('omits the header entirely when no title is given', () => {
    render(
      <Modal open onClose={vi.fn()}>
        Περιεχόμενο
      </Modal>,
    )
    expect(screen.queryByLabelText('Κλείσιμο')).toBeNull()
  })

  it('renders a title and a close button when title is given', () => {
    render(
      <Modal open onClose={vi.fn()} title="Επιβεβαίωση">
        Περιεχόμενο
      </Modal>,
    )
    expect(screen.getByText('Επιβεβαίωση')).toBeInTheDocument()
    expect(screen.getByLabelText('Κλείσιμο')).toBeInTheDocument()
  })

  it('calls onClose when the close button is clicked', () => {
    const onClose = vi.fn()
    render(
      <Modal open onClose={onClose} title="Τίτλος">
        Περιεχόμενο
      </Modal>,
    )
    fireEvent.click(screen.getByLabelText('Κλείσιμο'))
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('calls onClose when the Escape key is pressed', () => {
    const onClose = vi.fn()
    render(
      <Modal open onClose={onClose}>
        Περιεχόμενο
      </Modal>,
    )
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('does not call onClose for a non-Escape key', () => {
    const onClose = vi.fn()
    render(
      <Modal open onClose={onClose}>
        Περιεχόμενο
      </Modal>,
    )
    fireEvent.keyDown(document, { key: 'Enter' })
    expect(onClose).not.toHaveBeenCalled()
  })

  it('calls onClose when the backdrop is clicked', () => {
    const onClose = vi.fn()
    const { container } = render(
      <Modal open onClose={onClose}>
        Περιεχόμενο
      </Modal>,
    )
    const backdrop = container.querySelector('[aria-hidden="true"]')
    expect(backdrop).not.toBeNull()
    fireEvent.click(backdrop!)
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('renders the footer only when provided', () => {
    const { rerender } = render(
      <Modal open onClose={vi.fn()}>
        Περιεχόμενο
      </Modal>,
    )
    expect(screen.queryByText('Επιβεβαίωση ενέργειας')).toBeNull()

    rerender(
      <Modal open onClose={vi.fn()} footer={<button>Επιβεβαίωση ενέργειας</button>}>
        Περιεχόμενο
      </Modal>,
    )
    expect(screen.getByText('Επιβεβαίωση ενέργειας')).toBeInTheDocument()
  })
})

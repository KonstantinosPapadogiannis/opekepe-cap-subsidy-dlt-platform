import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Badge } from '../../../../frontends/farmer-portal/src/components/ui/Badge'

describe('Badge', () => {
  it('renders its children as text content', () => {
    render(<Badge>Εγκρίθηκε</Badge>)
    expect(screen.getByText('Εγκρίθηκε')).toBeInTheDocument()
  })

  it('defaults to the gray variant and md size when no props are given', () => {
    render(<Badge>Default</Badge>)
    const el = screen.getByText('Default')
    expect(el.className).toContain('border-white/12')
    expect(el.className).toContain('text-xs')
  })

  it('applies distinct classes per variant (green vs red must not collide)', () => {
    const { rerender } = render(<Badge variant="green">Ενεργό</Badge>)
    const green = screen.getByText('Ενεργό').className
    expect(green).toContain('text-brand-bright')

    rerender(<Badge variant="red">Ενεργό</Badge>)
    const red = screen.getByText('Ενεργό').className
    expect(red).toContain('text-rose')
    expect(red).not.toBe(green)
  })

  it('the "sm" size uses the smaller padding/text scale', () => {
    render(<Badge size="sm">Μικρό</Badge>)
    expect(screen.getByText('Μικρό').className).toContain('text-[11px]')
  })

  it('does not render a dot span when dot is false (default)', () => {
    render(<Badge>Χωρίς κουκκίδα</Badge>)
    const el = screen.getByText('Χωρίς κουκκίδα')
    expect(el.querySelector('[aria-hidden="true"]')).toBeNull()
  })

  it('renders a colored dot span when dot is true', () => {
    render(
      <Badge variant="blue" dot>
        Με κουκκίδα
      </Badge>,
    )
    const el = screen.getByText('Με κουκκίδα')
    const dot = el.querySelector('[aria-hidden="true"]')
    expect(dot).not.toBeNull()
    expect(dot!.className).toContain('bg-chain')
  })
})

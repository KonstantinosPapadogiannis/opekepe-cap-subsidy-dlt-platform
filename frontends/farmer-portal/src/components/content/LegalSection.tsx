import type { ReactNode } from 'react'

interface LegalSectionProps {
  /** Αριθμός ενότητας (1, 2, 3…) — τυπικό σε νομικά/κανονιστικά κείμενα. */
  n: number
  title: string
  children: ReactNode
}

/** Μία αριθμημένη ενότητα νομικού κειμένου (Όροι/Απόρρητο/Προσβασιμότητα/Cookies). */
export function LegalSection({ n, title, children }: LegalSectionProps) {
  return (
    <section className="scroll-mt-24" id={`s${n}`}>
      <h2 className="flex items-baseline gap-2.5 text-base font-bold text-ink">
        <span className="font-mono text-sm font-semibold text-ink-faint">{String(n).padStart(2, '0')}</span>
        {title}
      </h2>
      <div className="mt-2.5 space-y-3 pl-[2.1rem] text-sm leading-relaxed text-ink-muted [&_a]:text-brand-bright [&_a]:underline [&_a]:decoration-brand/40 [&_a]:underline-offset-2 [&_a:hover]:decoration-brand-bright [&_strong]:font-semibold [&_strong]:text-ink">
        {children}
      </div>
    </section>
  )
}

/** Λίστα με κουκκίδες σε ίδιο ύφος με τα υπόλοιπα νομικά κείμενα. */
export function LegalList({ items }: { items: ReactNode[] }) {
  return (
    <ul className="m-0 list-none space-y-1.5 p-0">
      {items.map((item, i) => (
        <li key={i} className="flex gap-2">
          <span className="mt-2 h-1 w-1 shrink-0 rounded-full bg-ink-faint" aria-hidden="true" />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  )
}

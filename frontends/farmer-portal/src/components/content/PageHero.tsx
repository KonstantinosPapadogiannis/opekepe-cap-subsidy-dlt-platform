import type { LucideIcon } from 'lucide-react'
import { motion } from 'motion/react'
import { clsx } from 'clsx'
import { NetworkBackground } from '../web3/NetworkBackground'

const fadeUp = {
  hidden: { opacity: 0, y: 16 },
  show: (i: number) => ({
    opacity: 1,
    y: 0,
    transition: { delay: i * 0.08, duration: 0.55, ease: [0.16, 1, 0.3, 1] as const },
  }),
}

type Tone = 'emerald' | 'chain' | 'violet' | 'amber'

const TONE: Record<Tone, { ring: string; text: string; glow: string }> = {
  emerald: {
    ring: 'border-brand/30 bg-brand/10',
    text: 'text-brand',
    glow: 'rgba(16,185,129,0.16)',
  },
  chain: {
    ring: 'border-chain/30 bg-chain/10',
    text: 'text-chain',
    glow: 'rgba(59,130,246,0.16)',
  },
  violet: {
    ring: 'border-violet/30 bg-violet/10',
    text: 'text-violet',
    glow: 'rgba(139,92,246,0.16)',
  },
  amber: {
    ring: 'border-amber/30 bg-amber/10',
    text: 'text-amber',
    glow: 'rgba(245,158,11,0.16)',
  },
}

interface PageHeroProps {
  icon: LucideIcon
  eyebrow: string
  title: string
  lede: string
  tone?: Tone
  meta?: string
}

/**
 * Κοινή «ζωντανή» κεφαλίδα για τις 9 σελίδες footer (Η υπηρεσία / Νομικά):
 * ίδιο δίκτυο κόμβων με το hero της αρχικής (μικρότερη πυκνότητα, περιορισμένο
 * σε αυτό το πλαίσιο) ώστε κάθε σελίδα να νιώθει μέρος του ίδιου DApp χωρίς να
 * εφευρίσκουμε νέο εφέ ανά σελίδα.
 */
export function PageHero({ icon: Icon, eyebrow, title, lede, tone = 'emerald', meta }: PageHeroProps) {
  const t = TONE[tone]
  return (
    <div className="glass-strong relative overflow-hidden rounded-3xl">
      <div className="absolute inset-0 z-0 opacity-70">
        <NetworkBackground density={22} />
      </div>
      <div
        className="pointer-events-none absolute inset-0 z-0"
        style={{ background: `radial-gradient(38rem 20rem at 12% -15%, ${t.glow}, transparent 60%)` }}
      />
      <div className="relative z-10 px-6 py-10 md:px-10 md:py-14">
        <motion.div
          variants={fadeUp}
          custom={0}
          initial="hidden"
          animate="show"
          className="flex items-center gap-3"
        >
          <span className={clsx('flex h-11 w-11 shrink-0 items-center justify-center rounded-xl border', t.ring, t.text)}>
            <Icon size={20} strokeWidth={2.2} />
          </span>
          <span className={clsx('text-xs font-semibold uppercase tracking-wider', t.text)}>{eyebrow}</span>
        </motion.div>
        <motion.h1
          variants={fadeUp}
          custom={1}
          initial="hidden"
          animate="show"
          className="mt-5 max-w-2xl text-balance text-3xl font-extrabold leading-[1.15] tracking-tight text-ink sm:text-4xl"
        >
          {title}
        </motion.h1>
        <motion.p
          variants={fadeUp}
          custom={2}
          initial="hidden"
          animate="show"
          className="mt-4 max-w-2xl text-base leading-relaxed text-ink-muted"
        >
          {lede}
        </motion.p>
        {meta && (
          <motion.p
            variants={fadeUp}
            custom={3}
            initial="hidden"
            animate="show"
            className="mt-5 font-mono text-xs text-ink-faint"
          >
            {meta}
          </motion.p>
        )}
      </div>
    </div>
  )
}

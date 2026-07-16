import { clsx } from 'clsx'

/**
 * Έμβλημα Πύλης Αγρότη: εξάγωνο κόμβου blockchain που περικλείει ένα φύτρο —
 * η ένωση γεωργίας (φύλλο/βλαστός) και δικτύου (κόμβοι + ακμές). Emerald→blue.
 */
export function BrandMark({ className, size = 40 }: { className?: string; size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 48 48"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={className}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="bm-hex" x1="6" y1="4" x2="42" y2="44" gradientUnits="userSpaceOnUse">
          <stop stopColor="#34D399" />
          <stop offset="1" stopColor="#3B82F6" />
        </linearGradient>
        <linearGradient id="bm-leaf" x1="24" y1="14" x2="24" y2="36" gradientUnits="userSpaceOnUse">
          <stop stopColor="#6EE7B7" />
          <stop offset="1" stopColor="#10B981" />
        </linearGradient>
      </defs>
      {/* Εξάγωνο κόμβου */}
      <path
        d="M24 3.5 41.7 13.75V34.25L24 44.5 6.3 34.25V13.75Z"
        fill="url(#bm-hex)"
        fillOpacity="0.12"
        stroke="url(#bm-hex)"
        strokeWidth="1.6"
        strokeLinejoin="round"
      />
      {/* Βλαστός/φύλλο */}
      <path
        d="M24 35c0-6 0-9 0-9"
        stroke="url(#bm-leaf)"
        strokeWidth="2.2"
        strokeLinecap="round"
      />
      <path
        d="M24 26c0-4.4 3-7.8 7.2-8.6C31 22 27.8 25.6 24 26Z"
        fill="url(#bm-leaf)"
      />
      <path
        d="M24 29.5c0-3.8-2.6-6.9-6.4-7.6C17.9 26 20.7 29.1 24 29.5Z"
        fill="#10B981"
        fillOpacity="0.9"
      />
      {/* Κόμβοι δικτύου στις κορυφές */}
      <circle cx="24" cy="3.5" r="2.4" fill="#34D399" />
      <circle cx="41.7" cy="13.75" r="2" fill="#3B82F6" />
      <circle cx="41.7" cy="34.25" r="2" fill="#3B82F6" />
      <circle cx="6.3" cy="34.25" r="2" fill="#34D399" />
    </svg>
  )
}

/** Λογότυπο με λεκτικό: έμβλημα + «Πύλη Αγρότη / ΟΠΕΚΕΠΕ». */
export function BrandLockup({
  className,
  compact = false,
}: {
  className?: string
  compact?: boolean
}) {
  return (
    <span className={clsx('flex items-center gap-2.5', className)}>
      <BrandMark size={compact ? 30 : 36} />
      <span className="flex flex-col leading-none">
        <span className="text-[15px] font-extrabold tracking-tight text-ink">Πύλη Αγρότη</span>
        {!compact && (
          <span className="mt-1 text-[11px] font-medium tracking-wide text-ink-muted">
            ΟΠΕΚΕΠΕ · Blockchain
          </span>
        )}
      </span>
    </span>
  )
}

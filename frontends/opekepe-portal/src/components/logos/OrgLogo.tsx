import type { OrgId } from '../../types'
import { ORG_CONFIGS } from '../../theme/orgs'

type LogoSize = 'sm' | 'md' | 'lg' | 'xl'

const SIZE_PX: Record<LogoSize, number> = {
  sm: 32,
  md: 48,
  lg: 64,
  xl: 96,
}

interface LogoProps {
  orgId: OrgId
  size?: LogoSize
  showText?: boolean
  className?: string
}

// OPEKEPE — wheat cross badge
function OPEKEPELogo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <circle cx="32" cy="32" r="30" fill="#2E7D32" />
      <circle cx="32" cy="32" r="26" fill="none" stroke="#81C784" strokeWidth="1.5" />
      {/* Wheat stem */}
      <line x1="32" y1="48" x2="32" y2="20" stroke="#A5D6A7" strokeWidth="2" />
      {/* Wheat grains */}
      <ellipse cx="32" cy="20" rx="4" ry="6" fill="#C8E6C9" transform="rotate(-15 32 20)" />
      <ellipse cx="27" cy="26" rx="3.5" ry="5.5" fill="#C8E6C9" transform="rotate(-35 27 26)" />
      <ellipse cx="37" cy="26" rx="3.5" ry="5.5" fill="#C8E6C9" transform="rotate(35 37 26)" />
      <ellipse cx="25" cy="33" rx="3" ry="5" fill="#A5D6A7" transform="rotate(-40 25 33)" />
      <ellipse cx="39" cy="33" rx="3" ry="5" fill="#A5D6A7" transform="rotate(40 39 33)" />
      {/* Greek cross overlay subtle */}
      <rect x="30" y="14" width="4" height="36" fill="none" stroke="#FFFFFF20" strokeWidth="0.5" />
      <rect x="14" y="30" width="36" height="4" fill="none" stroke="#FFFFFF20" strokeWidth="0.5" />
      {/* Bottom olive branch suggestion */}
      <path d="M24 46 Q28 42 32 46 Q36 42 40 46" stroke="#81C784" strokeWidth="1.5" fill="none" strokeLinecap="round" />
    </svg>
  )
}

// AADE — scales of justice
function AADELogo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <rect x="2" y="2" width="60" height="60" rx="12" fill="#1565C0" />
      <rect x="2" y="2" width="60" height="60" rx="12" fill="none" stroke="#42A5F5" strokeWidth="1.5" />
      {/* Scales pole */}
      <line x1="32" y1="14" x2="32" y2="52" stroke="#BBDEFB" strokeWidth="2.5" strokeLinecap="round" />
      {/* Top crossbar */}
      <line x1="16" y1="22" x2="48" y2="22" stroke="#BBDEFB" strokeWidth="2" strokeLinecap="round" />
      {/* Left pan */}
      <line x1="16" y1="22" x2="16" y2="34" stroke="#90CAF9" strokeWidth="1.5" />
      <path d="M11 34 Q16 38 21 34" stroke="#90CAF9" strokeWidth="1.5" fill="none" />
      {/* Right pan */}
      <line x1="48" y1="22" x2="48" y2="34" stroke="#90CAF9" strokeWidth="1.5" />
      <path d="M43 34 Q48 38 53 34" stroke="#90CAF9" strokeWidth="1.5" fill="none" />
      {/* Base */}
      <path d="M26 50 L38 50" stroke="#BBDEFB" strokeWidth="2" strokeLinecap="round" />
      {/* Greek key border suggestion */}
      <rect x="5" y="5" width="54" height="3" rx="1.5" fill="#1976D2" />
      <rect x="5" y="56" width="54" height="3" rx="1.5" fill="#1976D2" />
    </svg>
  )
}

// Regional — map outline with pin
function RegionalLogo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <circle cx="32" cy="32" r="30" fill="#00695C" />
      <circle cx="32" cy="32" r="26" fill="none" stroke="#4DB6AC" strokeWidth="1" />
      {/* Stylized map outline (Greece-like silhouette) */}
      <path
        d="M20 18 L24 16 L30 18 L34 15 L40 17 L44 22 L42 28 L38 30 L40 36 L36 42 L32 46 L28 44 L26 38 L22 36 L18 30 L20 24 Z"
        fill="#B2DFDB"
        stroke="#80CBC4"
        strokeWidth="1"
      />
      {/* Location pin */}
      <circle cx="32" cy="30" r="5" fill="#FF5722" stroke="white" strokeWidth="1.5" />
      <path d="M32 35 L32 42" stroke="#FF5722" strokeWidth="2" strokeLinecap="round" />
      <circle cx="32" cy="31" r="2" fill="white" />
    </svg>
  )
}

// Ministry — olive wreath
function MinistryLogo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <rect x="2" y="2" width="60" height="60" rx="8" fill="#4A148C" />
      <rect x="2" y="2" width="60" height="60" rx="8" fill="none" stroke="#CE93D8" strokeWidth="1.5" />
      {/* Olive wreath left */}
      <path d="M16 44 Q12 36 14 28 Q16 20 20 18" stroke="#CE93D8" strokeWidth="2" fill="none" strokeLinecap="round" />
      <ellipse cx="14" cy="38" rx="4" ry="2.5" fill="#BA68C8" transform="rotate(-30 14 38)" />
      <ellipse cx="13" cy="30" rx="4" ry="2.5" fill="#BA68C8" transform="rotate(-20 13 30)" />
      <ellipse cx="16" cy="22" rx="4" ry="2.5" fill="#BA68C8" transform="rotate(-10 16 22)" />
      {/* Olive wreath right */}
      <path d="M48 44 Q52 36 50 28 Q48 20 44 18" stroke="#CE93D8" strokeWidth="2" fill="none" strokeLinecap="round" />
      <ellipse cx="50" cy="38" rx="4" ry="2.5" fill="#BA68C8" transform="rotate(30 50 38)" />
      <ellipse cx="51" cy="30" rx="4" ry="2.5" fill="#BA68C8" transform="rotate(20 51 30)" />
      <ellipse cx="48" cy="22" rx="4" ry="2.5" fill="#BA68C8" transform="rotate(10 48 22)" />
      {/* Center — wheat/amphora */}
      <path d="M28 44 L28 30 Q28 26 32 24 Q36 26 36 30 L36 44" stroke="#E1BEE7" strokeWidth="2" fill="none" />
      <ellipse cx="32" cy="22" rx="5" ry="3" fill="#CE93D8" />
      {/* Bottom ribbon */}
      <path d="M22 46 Q32 48 42 46" stroke="#CE93D8" strokeWidth="1.5" fill="none" strokeLinecap="round" />
    </svg>
  )
}

// Bank — Ionic columns
function BankLogo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <rect x="2" y="2" width="60" height="60" rx="6" fill="#0D47A1" />
      {/* Pediment (triangle) */}
      <polygon points="8,24 32,10 56,24" fill="#1565C0" stroke="#42A5F5" strokeWidth="1.5" />
      {/* Entablature */}
      <rect x="10" y="24" width="44" height="5" fill="#1976D2" />
      {/* Three columns */}
      {[17, 30, 43].map((x, i) => (
        <g key={i}>
          {/* Capital */}
          <ellipse cx={x} cy={29} rx={4} ry={1.5} fill="#42A5F5" />
          {/* Shaft */}
          <rect x={x - 3} y={30} width={6} height={20} fill="#1E88E5" rx={1} />
          {/* Base */}
          <rect x={x - 4} y={50} width={8} height={2.5} fill="#42A5F5" rx={0.5} />
        </g>
      ))}
      {/* Stylobate */}
      <rect x="8" y="52" width="48" height="4" rx="1" fill="#1565C0" />
      <rect x="8" y="56" width="48" height="4" rx="1" fill="#0D47A1" stroke="#42A5F5" strokeWidth="0.5" />
    </svg>
  )
}

// EU Observer — 12-star EU ring
function ObserverLogo({ size }: { size: number }) {
  const stars = Array.from({ length: 12 }, (_, i) => {
    const angle = (i * 30 - 90) * (Math.PI / 180)
    const r = 20
    return { cx: 32 + r * Math.cos(angle), cy: 32 + r * Math.sin(angle) }
  })

  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <circle cx="32" cy="32" r="30" fill="#003399" />
      <circle cx="32" cy="32" r="26" fill="none" stroke="#FFCC00" strokeWidth="0.5" />
      {stars.map((pos, i) => (
        <polygon
          key={i}
          points={`${pos.cx},${pos.cy - 4} ${pos.cx + 1.5},${pos.cy - 1} ${pos.cx + 4},${pos.cy - 1} ${pos.cx + 2},${pos.cy + 1.5} ${pos.cx + 2.5},${pos.cy + 4} ${pos.cx},${pos.cy + 2.5} ${pos.cx - 2.5},${pos.cy + 4} ${pos.cx - 2},${pos.cy + 1.5} ${pos.cx - 4},${pos.cy - 1} ${pos.cx - 1.5},${pos.cy - 1}`}
          fill="#FFCC00"
        />
      ))}
      {/* Eye in center — observer */}
      <ellipse cx="32" cy="32" rx="7" ry="4.5" fill="none" stroke="#FFCC00" strokeWidth="1.5" />
      <circle cx="32" cy="32" r="2.5" fill="#FFCC00" />
    </svg>
  )
}

// Farmer — tractor/wheat
function FarmerLogo({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <circle cx="32" cy="32" r="30" fill="#33691E" />
      <circle cx="32" cy="32" r="26" fill="none" stroke="#8BC34A" strokeWidth="1" />
      {/* Tractor body */}
      <rect x="18" y="30" width="22" height="12" rx="2" fill="#AED581" />
      {/* Tractor cab */}
      <rect x="30" y="24" width="10" height="10" rx="2" fill="#8BC34A" />
      {/* Tractor bonnet */}
      <rect x="18" y="28" width="14" height="8" rx="2" fill="#9CCC65" />
      {/* Large rear wheel */}
      <circle cx="24" cy="42" r="8" fill="none" stroke="#558B2F" strokeWidth="3" />
      <circle cx="24" cy="42" r="3" fill="#558B2F" />
      {/* Small front wheel */}
      <circle cx="38" cy="44" r="5" fill="none" stroke="#558B2F" strokeWidth="2.5" />
      <circle cx="38" cy="44" r="2" fill="#558B2F" />
      {/* Exhaust pipe */}
      <rect x="18" y="20" width="3" height="10" rx="1.5" fill="#9CCC65" />
      <ellipse cx="19.5" cy="19" rx="2.5" ry="2" fill="#C5E1A5" />
      {/* Wheat sprigs above */}
      <line x1="46" y1="26" x2="46" y2="14" stroke="#C5E1A5" strokeWidth="1.5" />
      <ellipse cx="46" cy="14" rx="3" ry="4.5" fill="#DCEDC8" transform="rotate(-10 46 14)" />
      <ellipse cx="43" cy="18" rx="2.5" ry="4" fill="#DCEDC8" transform="rotate(-25 43 18)" />
      <ellipse cx="49" cy="18" rx="2.5" ry="4" fill="#DCEDC8" transform="rotate(25 49 18)" />
    </svg>
  )
}

function renderLogo(orgId: OrgId, px: number) {
  switch (orgId) {
    case 'opekepe': return <OPEKEPELogo size={px} />
    case 'aade': return <AADELogo size={px} />
    case 'regional': return <RegionalLogo size={px} />
    case 'ministry': return <MinistryLogo size={px} />
    case 'bank': return <BankLogo size={px} />
    case 'observer': return <ObserverLogo size={px} />
    case 'farmer': return <FarmerLogo size={px} />
  }
}

export function OrgLogo({ orgId, size = 'md', showText = false, className }: LogoProps) {
  const px = SIZE_PX[size]
  const config = ORG_CONFIGS[orgId]

  if (!showText) {
    return (
      <span className={className} aria-label={config.nameShort}>
        {renderLogo(orgId, px)}
      </span>
    )
  }

  return (
    <span className={`inline-flex items-center gap-2 ${className ?? ''}`}>
      {renderLogo(orgId, px)}
      <span
        className="font-bold tracking-wide"
        style={{
          color: config.primary,
          fontSize: px * 0.3,
        }}
      >
        {config.nameShort}
      </span>
    </span>
  )
}

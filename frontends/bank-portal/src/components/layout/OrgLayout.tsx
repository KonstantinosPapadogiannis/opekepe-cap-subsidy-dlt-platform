import type { ReactNode } from 'react'
import { useState } from 'react'
import { NavLink, useNavigate } from 'react-router-dom'
import { clsx } from 'clsx'
import {
  LayoutDashboard,
  Users,
  FileText,
  AlertCircle,
  UserCheck,
  FileCheck,
  Map,
  CheckSquare,
  Database,
  CheckCircle,
  Clipboard,
  CreditCard,
  Clock,
  Eye,
  Activity,
  Download,
  Award,
  PlusCircle,
  Menu,
  X,
  LogOut,
  ChevronRight,
  ChevronDown,
  ShieldCheck,
  Mail,
  Building,
} from 'lucide-react'
import type { OrgId } from '../../types'
import { ORG_CONFIGS } from '../../theme/orgs'
import { OrgLogo } from '../logos/OrgLogo'
import { EUFlag } from '../shared/EUFlag'
import { usePendingPaymentCount } from '../../api/admin'
import { useAuthStore } from '../../store/auth'
import { ROLE_LABELS } from '../../api/auth'

const ICON_MAP: Record<string, React.ComponentType<{ size?: number; className?: string }>> = {
  'layout-dashboard': LayoutDashboard,
  users: Users,
  'file-text': FileText,
  'alert-circle': AlertCircle,
  'user-check': UserCheck,
  'file-check': FileCheck,
  map: Map,
  'check-square': CheckSquare,
  database: Database,
  'check-circle': CheckCircle,
  clipboard: Clipboard,
  'credit-card': CreditCard,
  clock: Clock,
  eye: Eye,
  activity: Activity,
  download: Download,
  award: Award,
  'plus-circle': PlusCircle,
}

// Neutral chrome text on the (dark, per-org) masthead band — hue-independent so it
// reads on green / navy / purple alike.
const CINK = 'rgba(255,255,255,0.95)'
const CMUTED = 'rgba(255,255,255,0.60)'
const CSUP = 'rgba(255,255,255,0.72)'
const CFAINT = 'rgba(255,255,255,0.50)'

/** Small Greek-flag glyph — the only blue permitted in the government micro-strip. */
function GreekFlag() {
  return (
    <svg width="18" height="12" viewBox="0 0 27 18" aria-hidden="true" className="rounded-[1px] shrink-0">
      <rect width="27" height="18" fill="#0D5EAF" />
      <rect y="2" width="27" height="2" fill="#fff" />
      <rect y="6" width="27" height="2" fill="#fff" />
      <rect y="10" width="27" height="2" fill="#fff" />
      <rect y="14" width="27" height="2" fill="#fff" />
      <rect width="10" height="10" fill="#0D5EAF" />
      <rect x="4" width="2" height="10" fill="#fff" />
      <rect y="4" width="10" height="2" fill="#fff" />
    </svg>
  )
}

function getInitials(name: string) {
  return name
    .split(' ')
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0])
    .join('')
    .toUpperCase()
}

interface OrgLayoutProps {
  orgId: OrgId
  children: ReactNode
  pageTitle?: string
  breadcrumb?: { label: string; path?: string }[]
}

export function OrgLayout({ orgId, children, pageTitle, breadcrumb }: OrgLayoutProps) {
  const config = ORG_CONFIGS[orgId]
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [userMenuOpen, setUserMenuOpen] = useState(false)
  const navigate = useNavigate()

  const user = useAuthStore((s) => s.user)
  const logout = useAuthStore((s) => s.logout)

  const navItems = config.navItems

  // Ζωντανός μετρητής εκκρεμών εντολών πληρωμής — εμφανίζεται δίπλα στο
  // αντίστοιχο στοιχείο του μενού, όπως οι κλιμακώσεις στον ΟΠΕΚΕΠΕ.
  const pendingPayments = usePendingPaymentCount()

  // ── «Χαρτί & Μελάνι» chrome tokens (per-org, from theme) ────────────────────
  // Deep institutional band (header + footer + sidebar caps). The bright primary
  // stays reserved for interactive accents only (active nav, buttons, links).
  const masthead = config.masthead ?? config.dark
  const mastheadStrip = config.mastheadStrip ?? masthead
  const mastheadLine = config.mastheadLine ?? 'rgba(255,255,255,0.12)'
  const accent = config.primary
  const tint = config.light
  const paper = config.paper ?? '#F5F6F4'
  const supervisor = config.parentAuthority.split('·').pop()?.trim() ?? config.parentAuthority

  const handleLogout = () => {
    logout()
    navigate('/login', { replace: true })
  }

  return (
    <div className="flex h-screen overflow-hidden" style={{ backgroundColor: paper }}>
      {/* Mobile overlay */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 z-20 bg-black/40 lg:hidden"
          onClick={() => setSidebarOpen(false)}
          aria-hidden="true"
        />
      )}

      {/* Sidebar — light «paper» aside */}
      <aside
        className={clsx(
          'fixed inset-y-0 left-0 z-30 w-64 flex flex-col bg-white border-r border-gray-200 shadow-xl transition-transform duration-300',
          'lg:relative lg:translate-x-0 lg:shadow-none',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full',
        )}
      >
        {/* Sidebar header — deep cap. Height == gov micro-strip (h-7=28px) + header
            (h-14=56px) = 84px, so the top bands line up across both columns. */}
        <div
          className="flex items-center gap-3 px-4 h-[84px] shrink-0"
          style={{ backgroundColor: masthead }}
        >
          <OrgLogo orgId={orgId} size="sm" />
          <div className="flex-1 min-w-0">
            <p className="font-bold text-sm leading-tight truncate" style={{ color: CINK }}>
              {config.nameShort}
            </p>
            <p className="text-xs leading-tight truncate" style={{ color: CMUTED }}>Εσωτερικό Δίκτυο</p>
          </div>
          <button
            className="lg:hidden text-white/60 hover:text-white p-1 cursor-pointer"
            onClick={() => setSidebarOpen(false)}
            aria-label="Κλείσιμο μενού"
          >
            <X size={18} />
          </button>
        </div>
        {/* Accent hairline — continuous with the main column's accent strip */}
        <div className="h-0.5 shrink-0" style={{ backgroundColor: accent }} />

        {/* Nav items */}
        <nav className="flex-1 min-h-0 overflow-y-auto py-3 px-2 space-y-0.5">
          {navItems.map((item) => {
            const Icon = ICON_MAP[item.icon] ?? LayoutDashboard
            return (
              <NavLink
                key={item.path}
                to={item.path}
                end={item.path === config.route}
                className={({ isActive }) =>
                  clsx(
                    'flex items-center gap-3 pr-3 pl-2.5 py-2.5 rounded-lg text-sm font-medium transition-all border-l-[3px]',
                    isActive
                      ? 'font-semibold'
                      : 'text-gray-600 border-transparent hover:bg-gray-50 hover:text-gray-900',
                  )
                }
                style={({ isActive }) =>
                  isActive ? { backgroundColor: tint, color: accent, borderLeftColor: accent } : undefined
                }
                onClick={() => setSidebarOpen(false)}
              >
                {({ isActive }) => (
                  <>
                    <Icon size={16} className="shrink-0" />
                    <span className="flex-1 truncate">{item.label}</span>
                    {orgId === 'bank' && item.path === '/bank/orders' && pendingPayments > 0 && (
                      <span className="bg-red-500 text-white text-[10px] font-bold px-1.5 py-0.5 rounded-full">
                        {pendingPayments}
                      </span>
                    )}
                    {isActive && <ChevronRight size={14} className="shrink-0 opacity-70" />}
                  </>
                )}
              </NavLink>
            )
          })}
        </nav>

        {/* Bottom cap — deep band. Height == footer (h-[52px]) so the bottom bands
            align. User identity lives in the top-right menu; here only the logout. */}
        <div
          className="h-[52px] shrink-0 flex items-center px-3"
          style={{ backgroundColor: masthead, borderTop: `1px solid ${mastheadLine}` }}
        >
          <button
            onClick={handleLogout}
            className="w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-white/70 hover:text-white hover:bg-white/10 transition-colors cursor-pointer"
          >
            <LogOut size={15} />
            <span>Αποσύνδεση</span>
          </button>
        </div>
      </aside>

      {/* Main content area */}
      <div className="flex-1 flex flex-col overflow-hidden">
        {/* Government micro-strip */}
        <div
          className="flex items-center justify-between px-4 h-7 shrink-0 text-[11px]"
          style={{ backgroundColor: mastheadStrip, color: CMUTED }}
        >
          <span className="flex items-center gap-2">
            <GreekFlag />
            Ελληνική Δημοκρατία
          </span>
          <span className="hidden sm:block truncate max-w-[55%]" style={{ color: CSUP }}>
            {supervisor}
          </span>
        </div>

        {/* Top navbar — deep masthead */}
        <header
          className="h-14 flex items-center gap-3 px-4 shadow-sm shrink-0 z-10"
          style={{ backgroundColor: masthead }}
        >
          <button
            className="lg:hidden text-white/80 hover:text-white p-1 cursor-pointer"
            onClick={() => setSidebarOpen(true)}
            aria-label="Άνοιγμα μενού"
          >
            <Menu size={22} />
          </button>

          {/* Breadcrumb / Title */}
          <div className="flex-1 flex items-center gap-2 min-w-0">
            {breadcrumb && breadcrumb.length > 0 ? (
              <nav aria-label="Breadcrumb" className="flex items-center gap-1.5 text-sm text-white/80">
                {breadcrumb.map((crumb, i) => (
                  <span key={i} className="flex items-center gap-1.5">
                    {i > 0 && <ChevronRight size={13} className="text-white/50" />}
                    {crumb.path ? (
                      <button
                        onClick={() => navigate(crumb.path!)}
                        className="hover:text-white transition-colors cursor-pointer"
                      >
                        {crumb.label}
                      </button>
                    ) : (
                      <span className="text-white font-semibold">{crumb.label}</span>
                    )}
                  </span>
                ))}
              </nav>
            ) : pageTitle ? (
              <h1 className="text-white font-semibold text-base truncate">{pageTitle}</h1>
            ) : (
              <span className="text-white/80 text-sm font-medium">{config.nameGr}</span>
            )}
          </div>

          {/* User menu */}
          {user && (
            <div className="relative shrink-0">
              <button
                onClick={() => setUserMenuOpen((v) => !v)}
                className="flex items-center gap-2 rounded-full pl-1 pr-2 py-1 hover:bg-white/15 transition-colors cursor-pointer"
              >
                <div className="w-8 h-8 rounded-full bg-white/25 flex items-center justify-center text-xs font-bold text-white">
                  {getInitials(user.displayName)}
                </div>
                <span className="hidden sm:block text-white text-sm font-medium max-w-[140px] truncate">
                  {user.displayName}
                </span>
                <ChevronDown size={15} className="text-white/70 hidden sm:block" />
              </button>

              {userMenuOpen && (
                <>
                  <div className="fixed inset-0 z-20" onClick={() => setUserMenuOpen(false)} />
                  <div className="absolute right-0 mt-2 w-72 bg-white rounded-xl shadow-xl border border-gray-100 z-30 overflow-hidden">
                    <div className="p-4 border-b border-gray-100" style={{ backgroundColor: config.light }}>
                      <p className="font-semibold text-gray-900 text-sm">{user.displayName}</p>
                      <span
                        className="inline-block mt-1 text-xs font-semibold px-2 py-0.5 rounded-full"
                        style={{ backgroundColor: accent, color: 'white' }}
                      >
                        {ROLE_LABELS[user.role]}
                      </span>
                    </div>
                    <div className="p-3 space-y-2 text-xs text-gray-600">
                      <p className="flex items-center gap-2">
                        <Mail size={13} className="text-gray-400 shrink-0" />
                        <span className="truncate">{user.email}</span>
                      </p>
                      <p className="flex items-start gap-2">
                        <Building size={13} className="text-gray-400 shrink-0 mt-0.5" />
                        <span>{user.department}</span>
                      </p>
                      <p className="flex items-center gap-2">
                        <ShieldCheck size={13} className="text-gray-400 shrink-0" />
                        <span className="font-mono">{user.orgMsp}</span>
                      </p>
                    </div>
                    <button
                      onClick={handleLogout}
                      className="w-full flex items-center gap-2 px-4 py-3 text-sm text-red-600 hover:bg-red-50 border-t border-gray-100 cursor-pointer font-medium"
                    >
                      <LogOut size={15} />
                      Αποσύνδεση
                    </button>
                  </div>
                </>
              )}
            </div>
          )}
        </header>

        {/* Accent strip — the interactive accent, echoed as a hairline */}
        <div className="h-0.5 shrink-0" style={{ backgroundColor: accent }} />

        {/* Page content */}
        <main className="flex-1 min-h-0 overflow-y-auto p-4 lg:p-6">
          {children}
        </main>

        {/* Footer masthead — fixed height, aligned with the sidebar bottom cap;
            single-line at every width (progressive responsive hiding). */}
        <footer
          className="h-[52px] shrink-0 px-4 flex items-center justify-between gap-3 overflow-hidden text-[11px]"
          style={{ backgroundColor: masthead, color: CMUTED, borderTop: `1px solid ${mastheadLine}` }}
        >
          <span className="flex items-center gap-2 min-w-0">
            <span className="font-bold tracking-wide whitespace-nowrap" style={{ color: CINK }}>
              {config.nameShort}
            </span>
            <span className="hidden sm:inline truncate">{config.systemName}</span>
            <span className="hidden md:inline-flex items-center gap-1.5 shrink-0">
              <span aria-hidden="true">·</span>
              <ShieldCheck size={12} style={{ color: CFAINT }} />
              <span className="font-mono">{user?.orgMsp ?? config.mspId}</span>
            </span>
          </span>
          <span className="flex items-center gap-4 shrink-0 whitespace-nowrap">
            <span className="hidden sm:flex items-center gap-1.5">
              <EUFlag className="w-[22px] h-[15px] rounded-[2px] shrink-0" />
              Με τη συγχρηματοδότηση της Ε.Ε.
            </span>
            <span>
              © {new Date().getFullYear()}
              <span className="hidden sm:inline"> — Εσωτερικό Πληροφοριακό Σύστημα</span>
            </span>
          </span>
        </footer>
      </div>
    </div>
  )
}

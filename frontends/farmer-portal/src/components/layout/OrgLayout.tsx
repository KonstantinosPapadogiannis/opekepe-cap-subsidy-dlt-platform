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
  User,
  Home,
} from 'lucide-react'
import type { OrgId } from '../../types'
import { ORG_CONFIGS } from '../../theme/orgs'
import { OrgLogo } from '../logos/OrgLogo'
import { useAuthStore } from '../../store/auth'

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

interface OrgLayoutProps {
  orgId: OrgId
  children: ReactNode
  pageTitle?: string
  breadcrumb?: { label: string; path?: string }[]
}

export function OrgLayout({ orgId, children, pageTitle, breadcrumb }: OrgLayoutProps) {
  const config = ORG_CONFIGS[orgId]
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const navigate = useNavigate()
  const { afm, sessionActive, endSession } = useAuthStore()

  const navItems = config.navItems

  // Portal-level sign-out: end the session and return to the public landing. The
  // wallet is NOT locked here — locking lives in the extension. (A farmer who also
  // wants to lock the key does so from the ΟΠΕΚΕΠΕ Wallet popup.)
  const handleSignOut = () => {
    endSession()
    navigate('/')
  }

  return (
    <div className="flex h-screen overflow-hidden bg-gray-50">
      {/* Mobile overlay */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 z-20 bg-black/40 lg:hidden"
          onClick={() => setSidebarOpen(false)}
          aria-hidden="true"
        />
      )}

      {/* Sidebar */}
      <aside
        className={clsx(
          'fixed inset-y-0 left-0 z-30 w-64 flex flex-col shadow-xl transition-transform duration-300',
          'lg:relative lg:translate-x-0',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full',
        )}
        style={{ backgroundColor: config.dark }}
      >
        {/* Sidebar header */}
        <div
          className="flex items-center gap-3 px-4 py-4 border-b"
          style={{ borderColor: `${config.primary}60` }}
        >
          <OrgLogo orgId={orgId} size="sm" />
          <div className="flex-1 min-w-0">
            <p className="text-white font-bold text-sm leading-tight truncate">{config.nameShort}</p>
            <p className="text-xs leading-tight truncate" style={{ color: `${config.primary}cc` }}>
              {config.description}
            </p>
          </div>
          <button
            className="lg:hidden text-white/60 hover:text-white p-1 cursor-pointer"
            onClick={() => setSidebarOpen(false)}
            aria-label="Κλείσιμο μενού"
          >
            <X size={18} />
          </button>
        </div>

        {/* Nav items */}
        <nav className="flex-1 overflow-y-auto py-3 px-2 space-y-0.5">
          {navItems.map((item) => {
            const Icon = ICON_MAP[item.icon] ?? LayoutDashboard
            return (
              <NavLink
                key={item.path}
                to={item.path}
                end={item.path === config.route}
                className={({ isActive }) =>
                  clsx(
                    'flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-all',
                    isActive
                      ? 'text-white shadow-sm'
                      : 'text-white/60 hover:text-white hover:bg-white/10',
                  )
                }
                style={({ isActive }) =>
                  isActive ? { backgroundColor: config.primary } : undefined
                }
                onClick={() => setSidebarOpen(false)}
              >
                {({ isActive }) => (
                  <>
                    <Icon size={16} className="shrink-0" />
                    <span className="flex-1 truncate">{item.label}</span>
                    {isActive && <ChevronRight size={14} className="shrink-0 opacity-70" />}
                  </>
                )}
              </NavLink>
            )
          })}
        </nav>

        {/* Bottom — account + sign out (when signed in) */}
        <div className="p-3 border-t" style={{ borderColor: `${config.primary}40` }}>
          {sessionActive ? (
            <div className="space-y-2">
              <div className="flex items-center gap-2.5 px-2 py-1">
                <div className="w-8 h-8 rounded-full bg-white/15 flex items-center justify-center shrink-0">
                  <User size={15} className="text-white/90" />
                </div>
                <div className="min-w-0">
                  <p className="text-white text-sm font-semibold leading-tight truncate">Αγρότης</p>
                  {afm && <p className="text-xs text-white/50 leading-tight truncate">ΑΦΜ {afm}</p>}
                </div>
              </div>
              <button
                onClick={handleSignOut}
                className="w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-white/70 hover:text-white hover:bg-white/10 transition-colors cursor-pointer"
              >
                <LogOut size={15} />
                <span>Αποσύνδεση</span>
              </button>
            </div>
          ) : (
            <button
              onClick={() => navigate('/')}
              className="w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-white/50 hover:text-white hover:bg-white/10 transition-colors cursor-pointer"
            >
              <Home size={15} />
              <span>Αρχική Σελίδα</span>
            </button>
          )}
        </div>
      </aside>

      {/* Main content area */}
      <div className="flex-1 flex flex-col overflow-hidden">
        {/* Top navbar */}
        <header
          className="h-14 flex items-center gap-3 px-4 shadow-sm shrink-0 z-10"
          style={{ backgroundColor: config.primary }}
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

          {/* Account / org badge */}
          <div className="flex items-center gap-2 shrink-0">
            <span
              className="hidden sm:block text-xs font-bold px-2.5 py-1 rounded-full"
              style={{ backgroundColor: 'rgba(255,255,255,0.2)', color: 'white' }}
            >
              {sessionActive && afm ? `ΑΦΜ ${afm}` : config.nameShort}
            </span>
            <div className="w-8 h-8 rounded-full bg-white/20 flex items-center justify-center">
              <OrgLogo orgId={orgId} size="sm" />
            </div>
          </div>
        </header>

        {/* Color accent strip */}
        <div className="h-0.5 shrink-0" style={{ backgroundColor: config.dark }} />

        {/* Page content */}
        <main className="flex-1 overflow-y-auto p-4 lg:p-6">
          {children}
        </main>
      </div>
    </div>
  )
}

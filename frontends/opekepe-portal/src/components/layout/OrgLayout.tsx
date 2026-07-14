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
import { useAuthStore } from '../../store/auth'
import { ROLE_LABELS } from '../../api/auth'
import { usePendingRegistrationCount } from '../../api/admin'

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
  'user-plus': UserCheck,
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
  const pendingRegistrations = usePendingRegistrationCount()

  const navItems = config.navItems

  const handleLogout = () => {
    logout()
    navigate('/login', { replace: true })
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
          <div className="bg-white/95 rounded-xl p-1 shrink-0">
            <OrgLogo orgId={orgId} size="sm" />
          </div>
          <div className="flex-1 min-w-0">
            <p className="text-white font-bold text-sm leading-tight truncate">{config.nameShort}</p>
            <p className="text-xs leading-tight truncate" style={{ color: `${config.primary}cc` }}>
              Εσωτερικό Δίκτυο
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
                    {orgId === 'opekepe' && item.path === '/admin/registration-requests' && pendingRegistrations > 0 && (
                      <span className="bg-amber-400 text-amber-900 text-[10px] font-bold px-1.5 py-0.5 rounded-full">
                        {pendingRegistrations}
                      </span>
                    )}
                    {isActive && <ChevronRight size={14} className="shrink-0 opacity-70" />}
                  </>
                )}
              </NavLink>
            )
          })}
        </nav>

        {/* MSP identity badge */}
        <div className="px-3 pb-2">
          <div
            className="flex items-center gap-2 rounded-lg px-3 py-2 text-xs"
            style={{ backgroundColor: 'rgba(255,255,255,0.08)' }}
          >
            <ShieldCheck size={14} className="shrink-0" style={{ color: config.primary }} />
            <div className="min-w-0">
              <p className="text-white/50 leading-none text-[10px]">Blockchain Identity</p>
              <p className="font-mono text-white/90 truncate leading-tight mt-0.5">
                {user?.orgMsp ?? config.mspId}
              </p>
            </div>
          </div>
        </div>

        {/* User card + logout */}
        <div className="p-3 border-t" style={{ borderColor: `${config.primary}40` }}>
          {user && (
            <div className="flex items-center gap-2.5 px-1 pb-2.5">
              <div
                className="w-9 h-9 rounded-full flex items-center justify-center text-sm font-bold text-white shrink-0"
                style={{ backgroundColor: config.primary }}
              >
                {getInitials(user.displayName)}
              </div>
              <div className="min-w-0">
                <p className="text-white text-sm font-medium truncate leading-tight">
                  {user.displayName}
                </p>
                <p className="text-white/50 text-xs truncate leading-tight">
                  {ROLE_LABELS[user.role]}
                </p>
              </div>
            </div>
          )}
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
                        style={{ backgroundColor: config.primary, color: 'white' }}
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

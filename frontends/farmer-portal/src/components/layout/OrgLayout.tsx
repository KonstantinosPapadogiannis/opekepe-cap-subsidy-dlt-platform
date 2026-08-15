import type { ReactNode } from 'react'
import { useEffect, useState } from 'react'
import { NavLink, useNavigate } from 'react-router-dom'
import { clsx } from 'clsx'
import {
  LayoutDashboard,
  FileText,
  Sprout,
  LogOut,
  Menu,
  ShieldCheck,
  ChevronRight,
} from 'lucide-react'
import type { OrgId } from '../../types'
import { BrandLockup, BrandMark } from '../web3/Brand'
import { SessionBlockedNotice } from '../shared/SessionBlockedNotice'
import { AppFooter } from '../web3/Footer'
import { useAuthStore } from '../../store/auth'
import { useFarmer } from '../../api/farmer'

interface Crumb {
  label: string
  path?: string
}

const NAV = [
  { label: 'Επισκόπηση', path: '/dashboard', icon: LayoutDashboard, end: true },
  { label: 'Οι αιτήσεις μου', path: '/applications', icon: FileText, end: false },
  { label: 'Τα δικαιώματά μου', path: '/entitlements', icon: Sprout, end: false },
]

interface OrgLayoutProps {
  orgId: OrgId
  children: ReactNode
  pageTitle?: string
  breadcrumb?: Crumb[]
}

/** Ένδειξη ταυτότητας + κατάστασης δικτύου του αγρότη (κάτω στο sidebar). */
function IdentityBadge({ afm, compact }: { afm: string | null; compact?: boolean }) {
  return (
    <div className={clsx('glass flex items-center gap-3 rounded-xl p-3', compact && 'p-2.5')}>
      <span className="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-brand/30 bg-brand/10 text-brand">
        <ShieldCheck size={17} strokeWidth={2.2} />
        <span
          className="live-dot absolute -right-0.5 -bottom-0.5 h-2.5 w-2.5 rounded-full border-2 border-[#0b1220] bg-brand"
          aria-hidden="true"
        />
      </span>
      <div className="min-w-0 flex-1">
        <p className="m-0 truncate text-sm font-semibold text-ink">Ψηφιακή ταυτότητα</p>
        <p className="m-0 truncate font-mono text-xs text-ink-muted">
          {afm ? `ΑΦΜ ${afm}` : 'Συνδεδεμένος'}
        </p>
      </div>
    </div>
  )
}

function SidebarContent({ afm, onNavigate }: { afm: string | null; onNavigate?: () => void }) {
  const navigate = useNavigate()
  const { sessionActive, endSession } = useAuthStore()

  const handleSignOut = () => {
    endSession()
    navigate('/')
    onNavigate?.()
  }

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-16 shrink-0 items-center px-5">
        {sessionActive ? (
          // Με ενεργή σύνοδο ο μοναδικός τρόπος εξόδου είναι το «Αποσύνδεση» —
          // το λογότυπο δεν πρέπει να λειτουργεί ως συντόμευση προς την αρχική.
          <BrandLockup />
        ) : (
          <NavLink to="/" onClick={onNavigate} className="no-underline">
            <BrandLockup />
          </NavLink>
        )}
      </div>

      {/* Πλοήγηση + ταυτότητα ΜΟΝΟ με ενεργή σύνοδο: στα βήματα εγγραφής/έκδοσης
          ο επισκέπτης δεν πρέπει να βλέπει «Συνδεδεμένος» ή links που τον
          αναπηδούν πίσω — το κέλυφος μένει καθαρό onboarding. */}
      {sessionActive ? (
        <nav className="flex-1 space-y-1 overflow-y-auto px-3 py-4" aria-label="Κύρια πλοήγηση">
          {NAV.map((item) => {
            const Icon = item.icon
            return (
              <NavLink
                key={item.path}
                to={item.path}
                end={item.end}
                onClick={onNavigate}
                className={({ isActive }) =>
                  clsx(
                    'group flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium no-underline transition-all',
                    isActive
                      ? 'border border-brand/25 bg-brand/10 text-brand-bright'
                      : 'border border-transparent text-ink-muted hover:bg-white/5 hover:text-ink',
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <Icon size={18} className={clsx('shrink-0', isActive && 'text-brand')} />
                    <span className="flex-1">{item.label}</span>
                    {isActive && <ChevronRight size={15} className="shrink-0 opacity-60" />}
                  </>
                )}
              </NavLink>
            )
          })}
        </nav>
      ) : (
        <div className="flex-1 px-5 py-4">
          <p className="m-0 text-xs leading-relaxed text-ink-faint">
            Ολοκληρώστε την εγγραφή για πρόσβαση στις αιτήσεις και τα δικαιώματά σας.
          </p>
        </div>
      )}

      <div className="space-y-2 border-t border-[var(--border)] p-3">
        {sessionActive ? (
          <>
            <IdentityBadge afm={afm} />
            <button
              onClick={handleSignOut}
              className="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium text-ink-muted transition-colors hover:bg-white/5 hover:text-ink"
            >
              <LogOut size={16} />
              Αποσύνδεση
            </button>
          </>
        ) : (
          <NavLink
            to="/"
            onClick={onNavigate}
            className="flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium text-ink-muted no-underline transition-colors hover:bg-white/5 hover:text-ink"
          >
            <LogOut size={16} className="rotate-180" />
            Επιστροφή στην αρχική
          </NavLink>
        )}
      </div>
    </div>
  )
}

/**
 * Κέλυφος DApp: σταθερό σκούρο γυάλινο sidebar + λεπτό topbar (breadcrumb,
 * ένδειξη δικτύου, ειδοποιήσεις, ταυτότητα) πάνω σε mesh + δίκτυο κόμβων.
 */
export function OrgLayout({ children, pageTitle, breadcrumb }: OrgLayoutProps) {
  const navigate = useNavigate()
  const { afm, sessionActive } = useAuthStore()
  const [drawerOpen, setDrawerOpen] = useState(false)

  // Το chip της κεφαλίδας δείχνει το ονοματεπώνυμο από το μητρώο· μέχρι να
  // απαντήσει το προφίλ (ή αν λείπει) μένει το ουδέτερο «Αγρότης».
  const { data: farmer } = useFarmer(sessionActive ? afm : null)
  const fullName = [farmer?.firstName, farmer?.lastName].filter(Boolean).join(' ')
  const farmerName = sessionActive ? fullName || 'Αγρότης' : 'Επισκέπτης'

  useEffect(() => {
    document.title = pageTitle ? `${pageTitle} · Πύλη Αγρότη` : 'Πύλη Αγρότη — ΟΠΕΚΕΠΕ'
  }, [pageTitle])

  return (
    <div className="relative min-h-screen">
      <div className="mesh-bg" />

      {/* Sidebar — desktop */}
      <aside className="fixed inset-y-0 left-0 z-[var(--z-sticky)] hidden w-64 border-r border-[var(--border)] bg-[#0b1220]/80 backdrop-blur-xl lg:block">
        <SidebarContent afm={afm} />
      </aside>

      {/* Drawer — mobile */}
      {drawerOpen && (
        <div
          className="fixed inset-0 z-[var(--z-backdrop)] bg-[#04070E]/70 backdrop-blur-sm lg:hidden"
          onClick={() => setDrawerOpen(false)}
          aria-hidden="true"
        />
      )}
      <aside
        className={clsx(
          'fixed inset-y-0 left-0 z-[var(--z-drawer)] w-72 border-r border-[var(--border)] bg-[#0b1220] transition-transform duration-300 [transition-timing-function:var(--ease-out-quart)] lg:hidden',
          drawerOpen ? 'translate-x-0' : '-translate-x-full',
        )}
      >
        <SidebarContent afm={afm} onNavigate={() => setDrawerOpen(false)} />
      </aside>

      {/* Main column */}
      <div className="relative z-10 flex min-h-screen flex-col lg:pl-64">
        <header className="sticky top-0 z-[var(--z-sticky)] flex h-16 shrink-0 items-center gap-3 border-b border-[var(--border)] bg-[#070B14]/70 px-4 backdrop-blur-xl md:px-6">
          <button
            onClick={() => setDrawerOpen(true)}
            className="grid h-9 w-9 place-items-center rounded-lg text-ink-muted hover:bg-white/5 hover:text-ink lg:hidden"
            aria-label="Άνοιγμα μενού"
          >
            <Menu size={20} />
          </button>

          <div className="min-w-0 flex-1">
            {/* Σε οθόνη κινητού χωράει μόνο η τρέχουσα σελίδα: μια πλήρης διαδρομή
                τριών κρίκων τυλίγεται σε τρεις σειρές και ξεχειλίζει από το header
                ύψους h-16. Οι προηγούμενοι κρίκοι εμφανίζονται από τα 768px και πάνω,
                όπου υπάρχει χώρος — το πλήκτρο του μενού καλύπτει την πλοήγηση προς
                τα πίσω στο κινητό. */}
            {breadcrumb && breadcrumb.length > 0 ? (
              <nav aria-label="Διαδρομή" className="flex min-w-0 items-center gap-1.5 text-sm">
                {breadcrumb.map((c, i) => {
                  const last = i === breadcrumb.length - 1
                  return (
                    <span
                      key={`${c.label}-${i}`}
                      className={clsx('flex min-w-0 items-center gap-1.5', !last && 'hidden md:flex')}
                    >
                      {i > 0 && (
                        <ChevronRight size={14} className="hidden shrink-0 text-ink-faint md:block" />
                      )}
                      {c.path && !last ? (
                        <button
                          onClick={() => navigate(c.path!)}
                          className="truncate text-ink-muted hover:text-ink"
                        >
                          {c.label}
                        </button>
                      ) : (
                        <span
                          className={clsx('truncate', last ? 'font-semibold text-ink' : 'text-ink-muted')}
                        >
                          {c.label}
                        </span>
                      )}
                    </span>
                  )
                })}
              </nav>
            ) : (
              <h1 className="truncate text-[15px] font-semibold text-ink">
                {pageTitle ?? 'Πύλη Αγρότη'}
              </h1>
            )}
          </div>

          {/* Ένδειξη δικτύου */}
          <span className="hidden shrink-0 items-center gap-1.5 rounded-full border border-brand/25 bg-brand/10 px-2.5 py-1 text-xs font-semibold text-brand-bright sm:inline-flex">
            <span className="live-dot h-1.5 w-1.5 rounded-full bg-brand" aria-hidden="true" />
            Δίκτυο ενεργό
          </span>

          <div className="hidden shrink-0 items-center gap-2 rounded-lg border border-[var(--border)] bg-white/[0.03] px-2.5 py-1.5 sm:flex">
            <BrandMark size={22} />
            <div className="leading-tight">
              <p className="m-0 text-xs font-semibold text-ink">{farmerName}</p>
              {afm && <p className="m-0 font-mono text-[10px] text-ink-muted">ΑΦΜ {afm}</p>}
            </div>
          </div>
        </header>

        <main className="flex-1 px-4 py-6 md:px-6 md:py-8">
          <div className="mx-auto w-full max-w-6xl">
            {/* Μία φορά, στο κέλυφος: αν λείπει η απόδειξη ταυτότητας, ΚΑΜΙΑ σελίδα
                δεν έχει δεδομένα να δείξει — άρα η εξήγηση ανήκει εδώ, όχι σε κάθε
                σελίδα χωριστά (όπου θα ξεχνιόταν ακριβώς στη μία που θα χρειαστεί). */}
            <SessionBlockedNotice />
            {children}
          </div>
        </main>
        <AppFooter />
      </div>
    </div>
  )
}

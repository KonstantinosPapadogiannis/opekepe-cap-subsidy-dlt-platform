import type { ReactNode } from 'react'
import { Routes, Route, Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from './store/auth'
import { useLiveUpdates } from './hooks/useLiveUpdates'
import { ORG_CONFIGS } from './theme/orgs'
import { PORTAL_ORG } from './portal'
import Login from './pages/Login'
import AADEPortal from './pages/aade'
import AADEEntitlements from './pages/aade/Entitlements'
import AADEApplications from './pages/aade/Applications'

const HOME = ORG_CONFIGS[PORTAL_ORG].route

function ProtectedRoute({ children }: { children: ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  const location = useLocation()
  if (!isAuthenticated) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  return <>{children}</>
}

function PublicOnlyRoute({ children }: { children: ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  if (isAuthenticated) return <Navigate to={HOME} replace />
  return <>{children}</>
}

export default function App() {
  useLiveUpdates()

  return (
    <Routes>
      <Route path="/login" element={<PublicOnlyRoute><Login /></PublicOnlyRoute>} />

      <Route path="/aade" element={<ProtectedRoute><AADEPortal /></ProtectedRoute>} />
      <Route path="/aade/entitlements" element={<ProtectedRoute><AADEEntitlements /></ProtectedRoute>} />
      <Route path="/aade/applications" element={<ProtectedRoute><AADEApplications /></ProtectedRoute>} />

      <Route path="/" element={<Navigate to={HOME} replace />} />
      <Route path="*" element={<Navigate to={HOME} replace />} />
    </Routes>
  )
}

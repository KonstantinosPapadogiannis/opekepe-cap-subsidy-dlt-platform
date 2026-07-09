import type { ReactNode } from 'react'
import { Routes, Route, Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from './store/auth'
import { ORG_CONFIGS } from './theme/orgs'
import { PORTAL_ORG } from './portal'
import Login from './pages/Login'
import ObserverPortal from './pages/observer'
import ObserverApplications from './pages/observer/Applications'
import ObserverTransactions from './pages/observer/Transactions'
import ObserverExport from './pages/observer/Export'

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
  return (
    <Routes>
      <Route path="/login" element={<PublicOnlyRoute><Login /></PublicOnlyRoute>} />

      <Route path="/observer" element={<ProtectedRoute><ObserverPortal /></ProtectedRoute>} />
      <Route path="/observer/applications" element={<ProtectedRoute><ObserverApplications /></ProtectedRoute>} />
      <Route path="/observer/transactions" element={<ProtectedRoute><ObserverTransactions /></ProtectedRoute>} />
      <Route path="/observer/export" element={<ProtectedRoute><ObserverExport /></ProtectedRoute>} />

      <Route path="/" element={<Navigate to={HOME} replace />} />
      <Route path="*" element={<Navigate to={HOME} replace />} />
    </Routes>
  )
}

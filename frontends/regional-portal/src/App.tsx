import type { ReactNode } from 'react'
import { Routes, Route, Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from './store/auth'
import { useLiveUpdates } from './hooks/useLiveUpdates'
import { ORG_CONFIGS } from './theme/orgs'
import { PORTAL_ORG } from './portal'
import Login from './pages/Login'
import RegionalPortal from './pages/regional'
import RegionalParcels from './pages/regional/Parcels'
import RegionalValidations from './pages/regional/Validations'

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

      <Route path="/regional" element={<ProtectedRoute><RegionalPortal /></ProtectedRoute>} />
      <Route path="/regional/parcels" element={<ProtectedRoute><RegionalParcels /></ProtectedRoute>} />
      <Route path="/regional/validations" element={<ProtectedRoute><RegionalValidations /></ProtectedRoute>} />

      <Route path="/" element={<Navigate to={HOME} replace />} />
      <Route path="*" element={<Navigate to={HOME} replace />} />
    </Routes>
  )
}

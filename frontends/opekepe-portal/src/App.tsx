import type { ReactNode } from 'react'
import { Routes, Route, Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from './store/auth'
import { useLiveUpdates } from './hooks/useLiveUpdates'
import Login from './pages/Login'
import AdminDashboard from './pages/admin'
import ApplicationsList from './pages/admin/ApplicationsList'
import FarmersList from './pages/admin/FarmersList'
import FarmerDetail from './pages/admin/FarmerDetail'
import Escalations from './pages/admin/Escalations'
import RegistrationRequests from './pages/admin/RegistrationRequests'
import Campaigns from './pages/admin/Campaigns'

/** Επιτρέπει πρόσβαση μόνο σε συνδεδεμένο υπάλληλο, αλλιώς → /login */
function ProtectedRoute({ children }: { children: ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  const location = useLocation()

  if (!isAuthenticated) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />
  }
  return <>{children}</>
}

/** Αν ο χρήστης είναι ήδη συνδεδεμένος, δεν ξαναβλέπει το login */
function PublicOnlyRoute({ children }: { children: ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  if (isAuthenticated) return <Navigate to="/admin" replace />
  return <>{children}</>
}

export default function App() {
  useLiveUpdates()

  return (
    <Routes>
      <Route path="/login" element={<PublicOnlyRoute><Login /></PublicOnlyRoute>} />

      <Route path="/admin" element={<ProtectedRoute><AdminDashboard /></ProtectedRoute>} />
      <Route path="/admin/applications" element={<ProtectedRoute><ApplicationsList /></ProtectedRoute>} />
      <Route path="/admin/farmers" element={<ProtectedRoute><FarmersList /></ProtectedRoute>} />
      <Route path="/admin/farmers/:farmerId" element={<ProtectedRoute><FarmerDetail /></ProtectedRoute>} />
      <Route path="/admin/escalations" element={<ProtectedRoute><Escalations /></ProtectedRoute>} />
      <Route path="/admin/campaigns" element={<ProtectedRoute><Campaigns /></ProtectedRoute>} />
      <Route path="/admin/registration-requests" element={<ProtectedRoute><RegistrationRequests /></ProtectedRoute>} />

      <Route path="/" element={<Navigate to="/admin" replace />} />
      <Route path="*" element={<Navigate to="/admin" replace />} />
    </Routes>
  )
}

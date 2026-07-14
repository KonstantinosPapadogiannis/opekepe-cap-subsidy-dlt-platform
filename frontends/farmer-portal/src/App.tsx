import { Routes, Route, Navigate } from 'react-router-dom'
import type { ReactElement } from 'react'
import { useEffect } from 'react'
import { useAuthStore } from './store/auth'
import { wallet } from './api/wallet'
import Landing from './pages/Landing'
import Dashboard from './pages/Dashboard'
import Applications from './pages/Applications'
import Entitlements from './pages/Entitlements'
import Enrollment from './pages/Enrollment'
import ApplicationStatus from './pages/ApplicationStatus'
import SubsidyForm from './pages/SubsidyForm'
import Register from './pages/Register'
import RegisterCallback from './pages/RegisterCallback'
import RegisterApplication from './pages/RegisterApplication'
import RegisterPending from './pages/RegisterPending'
import RegisterApproved from './pages/RegisterApproved'
import Login from './pages/Login'

function RequireUnlocked({ children }: { children: ReactElement }) {
  const { isEnrolled, isUnlocked } = useAuthStore()
  if (!isEnrolled) return <Navigate to="/enroll" replace />
  if (!isUnlocked) return <Navigate to="/login" replace />
  return children
}

function WalletHydrate() {
  useEffect(() => {
    wallet.getStatus().then((s) => {
      if (s.isEnrolled && s.farmerId) {
        const st = useAuthStore.getState()
        const afm = s.farmerId.replace(/^farmer_/, '')
        if (!st.isEnrolled) {
          st.setFarmer(afm, afm)
        }
        if (s.isLocked === false) {
          st.setUnlocked(true)
        }
      }
    }).catch(() => {})
  }, [])
  return null
}

export default function App() {
  return (
    <>
      <WalletHydrate />
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/register" element={<Register />} />
        <Route path="/register/callback" element={<RegisterCallback />} />
        <Route path="/register/application" element={<RegisterApplication />} />
        <Route path="/register/pending" element={<RegisterPending />} />
        <Route path="/register/approved" element={<RegisterApproved />} />
        <Route path="/login" element={<Login />} />
        <Route path="/enroll" element={<Enrollment />} />
        <Route path="/dashboard" element={<RequireUnlocked><Dashboard /></RequireUnlocked>} />
        <Route path="/applications" element={<RequireUnlocked><Applications /></RequireUnlocked>} />
        <Route path="/applications/:id" element={<RequireUnlocked><ApplicationStatus /></RequireUnlocked>} />
        <Route path="/entitlements" element={<RequireUnlocked><Entitlements /></RequireUnlocked>} />
        <Route path="/apply" element={<RequireUnlocked><SubsidyForm /></RequireUnlocked>} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </>
  )
}

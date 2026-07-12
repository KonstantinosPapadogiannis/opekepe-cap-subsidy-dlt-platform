import { Routes, Route, Navigate } from 'react-router-dom'
import type { ReactElement } from 'react'
import { useAuthStore } from './store/auth'
import Landing from './pages/Landing'
import Dashboard from './pages/Dashboard'
import Applications from './pages/Applications'
import Entitlements from './pages/Entitlements'
import Enrollment from './pages/Enrollment'
import ApplicationStatus from './pages/ApplicationStatus'
import SubsidyForm from './pages/SubsidyForm'

// RequireWallet gates the authenticated area: without an enrolled self-custody
// identity (FarmersMSP cert in the wallet) there is no farmer session, so we send
// the visitor to the enrollment flow. This is the farmer-side login gate.
function RequireWallet({ children }: { children: ReactElement }) {
  const isEnrolled = useAuthStore((s) => s.isEnrolled)
  return isEnrolled ? children : <Navigate to="/enroll" replace />
}

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<Landing />} />
      <Route path="/enroll" element={<Enrollment />} />
      <Route path="/dashboard" element={<RequireWallet><Dashboard /></RequireWallet>} />
      <Route path="/applications" element={<RequireWallet><Applications /></RequireWallet>} />
      <Route path="/applications/:id" element={<RequireWallet><ApplicationStatus /></RequireWallet>} />
      <Route path="/entitlements" element={<RequireWallet><Entitlements /></RequireWallet>} />
      <Route path="/apply" element={<RequireWallet><SubsidyForm /></RequireWallet>} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

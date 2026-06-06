import { Routes, Route, Navigate } from 'react-router-dom'
import Landing from './pages/Landing'
import Dashboard from './pages/Dashboard'
import Applications from './pages/Applications'
import Entitlements from './pages/Entitlements'
import Enrollment from './pages/Enrollment'
import ApplicationStatus from './pages/ApplicationStatus'
import SubsidyForm from './pages/SubsidyForm'

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<Landing />} />
      <Route path="/dashboard" element={<Dashboard />} />
      <Route path="/applications" element={<Applications />} />
      <Route path="/applications/:id" element={<ApplicationStatus />} />
      <Route path="/entitlements" element={<Entitlements />} />
      <Route path="/enroll" element={<Enrollment />} />
      <Route path="/apply" element={<SubsidyForm />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

import { Routes, Route, Navigate } from 'react-router-dom'
import Dashboard from './pages/Dashboard'
import Enrollment from './pages/Enrollment'
import ApplicationStatus from './pages/ApplicationStatus'
import SubsidyForm from './pages/SubsidyForm'

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<Dashboard />} />
      <Route path="/enroll" element={<Enrollment />} />
      <Route path="/apply" element={<SubsidyForm />} />
      <Route path="/applications" element={<Dashboard />} />
      <Route path="/applications/:id" element={<ApplicationStatus />} />
      <Route path="/entitlements" element={<Dashboard />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

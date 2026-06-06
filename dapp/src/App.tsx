import { Routes, Route, Navigate } from 'react-router-dom'
import Landing from './pages/Landing'
import AdminDashboard from './pages/admin/index'
import FarmerDetail from './pages/admin/FarmerDetail'
import AADEPortal from './pages/aade/index'
import RegionalPortal from './pages/regional/index'
import MinistryPortal from './pages/ministry/index'
import BankPortal from './pages/bank/index'
import ObserverPortal from './pages/observer/index'

export default function App() {
  return (
    <Routes>
      {/* Landing */}
      <Route path="/" element={<Landing />} />

      {/* Admin / OPEKEPE portal */}
      <Route path="/admin" element={<AdminDashboard />} />
      <Route path="/admin/farmers" element={<AdminDashboard />} />
      <Route path="/admin/farmers/:farmerId" element={<FarmerDetail />} />
      <Route path="/admin/applications" element={<AdminDashboard />} />
      <Route path="/admin/escalations" element={<AdminDashboard />} />

      {/* AADE portal */}
      <Route path="/aade" element={<AADEPortal />} />
      <Route path="/aade/*" element={<AADEPortal />} />

      {/* Regional portal */}
      <Route path="/regional" element={<RegionalPortal />} />
      <Route path="/regional/*" element={<RegionalPortal />} />

      {/* Ministry portal */}
      <Route path="/ministry" element={<MinistryPortal />} />
      <Route path="/ministry/*" element={<MinistryPortal />} />

      {/* Bank portal */}
      <Route path="/bank" element={<BankPortal />} />
      <Route path="/bank/*" element={<BankPortal />} />

      {/* Observer / EU portal */}
      <Route path="/observer" element={<ObserverPortal />} />
      <Route path="/observer/*" element={<ObserverPortal />} />

      {/* Catch-all */}
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

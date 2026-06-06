import { Routes, Route, Navigate } from 'react-router-dom'
import Landing from './pages/Landing'

// Admin / OPEKEPE
import AdminDashboard from './pages/admin/index'
import FarmerDetail from './pages/admin/FarmerDetail'
import FarmersList from './pages/admin/FarmersList'
import ApplicationsList from './pages/admin/ApplicationsList'
import Escalations from './pages/admin/Escalations'

// AADE
import AADEPortal from './pages/aade/index'
import AADEEntitlements from './pages/aade/Entitlements'
import AADEApplications from './pages/aade/Applications'

// Regional
import RegionalPortal from './pages/regional/index'
import RegionalParcels from './pages/regional/Parcels'
import RegionalValidations from './pages/regional/Validations'

// Ministry
import MinistryPortal from './pages/ministry/index'
import MinistryReserve from './pages/ministry/Reserve'
import MinistryApprovals from './pages/ministry/Approvals'
import MinistryDecisions from './pages/ministry/Decisions'

// Bank
import BankPortal from './pages/bank/index'
import BankOrders from './pages/bank/Orders'
import BankHistory from './pages/bank/History'

// Observer
import ObserverPortal from './pages/observer/index'
import ObserverApplications from './pages/observer/Applications'
import ObserverTransactions from './pages/observer/Transactions'
import ObserverExport from './pages/observer/Export'

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<Landing />} />

      {/* Admin / OPEKEPE */}
      <Route path="/admin" element={<AdminDashboard />} />
      <Route path="/admin/farmers" element={<FarmersList />} />
      <Route path="/admin/farmers/:farmerId" element={<FarmerDetail />} />
      <Route path="/admin/applications" element={<ApplicationsList />} />
      <Route path="/admin/escalations" element={<Escalations />} />

      {/* AADE */}
      <Route path="/aade" element={<AADEPortal />} />
      <Route path="/aade/entitlements" element={<AADEEntitlements />} />
      <Route path="/aade/applications" element={<AADEApplications />} />

      {/* Regional */}
      <Route path="/regional" element={<RegionalPortal />} />
      <Route path="/regional/parcels" element={<RegionalParcels />} />
      <Route path="/regional/validations" element={<RegionalValidations />} />

      {/* Ministry */}
      <Route path="/ministry" element={<MinistryPortal />} />
      <Route path="/ministry/reserve" element={<MinistryReserve />} />
      <Route path="/ministry/approvals" element={<MinistryApprovals />} />
      <Route path="/ministry/decisions" element={<MinistryDecisions />} />

      {/* Bank */}
      <Route path="/bank" element={<BankPortal />} />
      <Route path="/bank/orders" element={<BankOrders />} />
      <Route path="/bank/history" element={<BankHistory />} />

      {/* Observer */}
      <Route path="/observer" element={<ObserverPortal />} />
      <Route path="/observer/applications" element={<ObserverApplications />} />
      <Route path="/observer/transactions" element={<ObserverTransactions />} />
      <Route path="/observer/export" element={<ObserverExport />} />

      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

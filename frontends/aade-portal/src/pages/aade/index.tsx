import { useState } from 'react'
import { UserCheck, FileCheck, CheckCircle2, XCircle, BarChart3 } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Table, type Column } from '../../components/ui/Table'
import { Button } from '../../components/ui/Button'
import { Alert } from '../../components/ui/Alert'
import { Modal } from '../../components/ui/Modal'
import { EntitlementStatusBadge, ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useEntitlementRequests, useAllApplications } from '../../api/admin'
import type { EntitlementRequest, SubsidyApplication } from '../../types'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

export default function AADEPortal() {
  const { data: entitlementRequests, isLoading: entLoading } = useEntitlementRequests()
  const { data: applications, isLoading: appLoading } = useAllApplications()
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)
  const [selectedEnt, setSelectedEnt] = useState<EntitlementRequest | null>(null)
  const [selectedApp, setSelectedApp] = useState<SubsidyApplication | null>(null)

  const pendingEntitlements = entitlementRequests?.filter(
    (r) => r.status === 'SUBMITTED'
  ).length ?? 0

  const pendingApps = applications?.filter(
    (a) => a.status === 'SUBMITTED'
  ).length ?? 0

  const completedToday = 3 // mock
  const rejectionRate = 8.5 // mock

  const showToast = (type: 'success' | 'error', msg: string) => {
    setToast({ type, msg })
    setTimeout(() => setToast(null), 3500)
  }

  const handleApproveEnt = () => {
    setSelectedEnt(null)
    showToast('success', `Ο αγρότης ${selectedEnt?.farmerName} επαληθεύτηκε φορολογικά.`)
  }

  const handleRejectEnt = () => {
    setSelectedEnt(null)
    showToast('error', `Η αίτηση δικαιωμάτων απορρίφθηκε για ${selectedEnt?.farmerName}.`)
  }

  const handleApproveApp = () => {
    setSelectedApp(null)
    showToast('success', `Η ΕΑΕ ${selectedApp?.applicationId} επαληθεύτηκε φορολογικά.`)
  }

  const ENT_COLUMNS: Column<EntitlementRequest>[] = [
    {
      key: 'requestId',
      header: 'Κωδικός Αίτησης',
      render: (r) => <span className="font-mono text-xs">{r.requestId}</span>,
    },
    {
      key: 'farmerName',
      header: 'Αγρότης',
      render: (r) => (
        <div>
          <p className="font-medium text-sm">{r.farmerName}</p>
          <p className="text-xs text-gray-400 font-mono">{r.afm}</p>
        </div>
      ),
    },
    {
      key: 'declaredHectares',
      header: 'Ha',
      align: 'right',
      render: (r) => `${r.declaredHectares.toFixed(2)} ha`,
    },
    {
      key: 'submittedAt',
      header: 'Υποβολή',
      render: (r) => formatDate(r.submittedAt),
    },
    {
      key: 'status',
      header: 'Κατάσταση',
      render: (r) => <EntitlementStatusBadge status={r.status} />,
    },
    {
      key: 'actions',
      header: 'Ενέργειες',
      align: 'center',
      render: (r) => (
        <button
          onClick={(e) => { e.stopPropagation(); setSelectedEnt(r) }}
          className="text-blue-600 hover:text-blue-800 text-xs font-medium cursor-pointer"
        >
          Εξέταση
        </button>
      ),
    },
  ]

  const APP_COLUMNS: Column<SubsidyApplication>[] = [
    {
      key: 'applicationId',
      header: 'Κωδικός',
      render: (r) => <span className="font-mono text-xs">{r.applicationId}</span>,
    },
    {
      key: 'farmerName',
      header: 'Αγρότης',
      render: (r) => (
        <div>
          <p className="font-medium text-sm">{r.farmerName}</p>
          <p className="text-xs text-gray-400 font-mono">{r.afm}</p>
        </div>
      ),
    },
    {
      key: 'totalDeclaredHectares',
      header: 'Ha',
      align: 'right',
      render: (r) => `${r.totalDeclaredHectares.toFixed(1)} ha`,
    },
    {
      key: 'submittedAt',
      header: 'Υποβολή',
      render: (r) => formatDate(r.submittedAt),
    },
    {
      key: 'status',
      header: 'Κατάσταση',
      render: (r) => <ApplicationStatusBadge status={r.status} />,
    },
    {
      key: 'actions',
      header: 'Ενέργειες',
      align: 'center',
      render: (r) => (
        <button
          onClick={(e) => { e.stopPropagation(); setSelectedApp(r) }}
          className="text-blue-600 hover:text-blue-800 text-xs font-medium cursor-pointer"
        >
          Επαλήθευση
        </button>
      ),
    },
  ]

  return (
    <OrgLayout orgId="aade" pageTitle="Πίνακας Ελέγχου ΑΑΔΕ">
      <div className="space-y-6 max-w-7xl mx-auto">
        {/* Toast */}
        {toast && (
          <Alert variant={toast.type} onClose={() => setToast(null)}>
            {toast.msg}
          </Alert>
        )}

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Εκκρεμείς Επαλ. Δικαιωμάτων"
            value={pendingEntitlements}
            icon={<UserCheck size={18} />}
            color="#1565C0"
          />
          <Stat
            label="Εκκρεμείς Επαλ. ΕΑΕ"
            value={pendingApps}
            icon={<FileCheck size={18} />}
            color="#1565C0"
          />
          <Stat
            label="Ολοκληρώθηκαν Σήμερα"
            value={completedToday}
            icon={<CheckCircle2 size={18} />}
            color="#2E7D32"
          />
          <Stat
            label="Ποσοστό Απορρίψεων"
            value={`${rejectionRate}%`}
            icon={<BarChart3 size={18} />}
            color="#C62828"
          />
        </div>

        {/* AADE Info banner */}
        <Alert variant="info" title="Φορολογικός Έλεγχος Αγροτών — ΑΑΔΕ">
          Η ΑΑΔΕ επαληθεύει τη φορολογική συμμόρφωση κάθε αγρότη πριν τη χορήγηση δικαιωμάτων ή
          επιδοτήσεων ΚΑΠ. Ελέγχος φορολογικής ενημερότητας, ΑΦΜ και δηλωθέντων εισοδημάτων.
        </Alert>

        {/* Entitlement requests table */}
        <Card
          header={
            <CardHeader
              title="Αιτήσεις Δικαιωμάτων προς Επαλήθευση"
              subtitle={`${entitlementRequests?.length ?? 0} αιτήσεις`}
            />
          }
          padding="none"
        >
          <Table
            columns={ENT_COLUMNS}
            rows={entitlementRequests ?? []}
            keyExtractor={(r) => r.requestId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς αιτήσεις δικαιωμάτων"
            loading={entLoading}
          />
        </Card>

        {/* EAE applications table */}
        <Card
          header={
            <CardHeader
              title="ΕΑΕ Αιτήσεις προς Φορολογική Επαλήθευση"
              subtitle={`${applications?.filter(a => a.status === 'SUBMITTED').length ?? 0} εκκρεμείς`}
            />
          }
          padding="none"
        >
          <Table
            columns={APP_COLUMNS}
            rows={applications?.filter(a => ['SUBMITTED', 'UNDER_VALIDATION'].includes(a.status)) ?? []}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν εκκρεμείς ΕΑΕ για επαλήθευση"
            loading={appLoading}
          />
        </Card>
      </div>

      {/* Entitlement review modal */}
      <Modal
        open={!!selectedEnt}
        onClose={() => setSelectedEnt(null)}
        title="Φορολογική Επαλήθευση Αγρότη"
        footer={
          <>
            <Button variant="danger" icon={<XCircle size={15} />} onClick={handleRejectEnt}>
              Απόρριψη
            </Button>
            <Button orgColor="#1565C0" icon={<CheckCircle2 size={15} />} onClick={handleApproveEnt}>
              Έγκριση Επαλήθευσης
            </Button>
          </>
        }
      >
        {selectedEnt && (
          <div className="space-y-4">
            <div className="bg-blue-50 rounded-xl p-4 border border-blue-100 space-y-3">
              <p className="text-sm font-semibold text-blue-900">Στοιχεία Αγρότη</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <p className="text-xs text-gray-500">Ονοματεπώνυμο</p>
                  <p className="font-medium">{selectedEnt.farmerName}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">ΑΦΜ</p>
                  <p className="font-mono font-medium">{selectedEnt.afm}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">Περίοδος ΚΑΠ</p>
                  <p className="font-medium">{selectedEnt.kapPeriod}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">Εκτάρια</p>
                  <p className="font-medium">{selectedEnt.declaredHectares.toFixed(2)} ha</p>
                </div>
              </div>
            </div>
            <Alert variant="info">
              Ελέγχετε τη φορολογική ενημερότητα και τη συμμόρφωση του αγρότη με τις υποχρεώσεις
              του στη φορολογική αρχή (ΑΑΔΕ).
            </Alert>
          </div>
        )}
      </Modal>

      {/* Application review modal */}
      <Modal
        open={!!selectedApp}
        onClose={() => setSelectedApp(null)}
        title="Φορολογική Επαλήθευση ΕΑΕ"
        footer={
          <>
            <Button variant="secondary" onClick={() => setSelectedApp(null)}>Ακύρωση</Button>
            <Button orgColor="#1565C0" icon={<CheckCircle2 size={15} />} onClick={handleApproveApp}>
              Επαλήθευση
            </Button>
          </>
        }
      >
        {selectedApp && (
          <div className="space-y-4">
            <div className="bg-blue-50 rounded-xl p-4 border border-blue-100 space-y-2">
              <p className="text-sm font-semibold text-blue-900">{selectedApp.applicationId}</p>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <p className="text-xs text-gray-500">Αγρότης</p>
                  <p className="font-medium">{selectedApp.farmerName}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">ΑΦΜ</p>
                  <p className="font-mono font-medium">{selectedApp.afm}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">Δηλωθέντα Ha</p>
                  <p className="font-medium">{selectedApp.totalDeclaredHectares.toFixed(2)} ha</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">Καθεστώτα</p>
                  <p className="font-medium text-xs">{selectedApp.schemes.join(', ')}</p>
                </div>
              </div>
            </div>
            <Alert variant="info">
              Η φορολογική επαλήθευση αφορά τον έλεγχο ΑΦΜ, φορολογικής ενημερότητας και
              δηλωθέντων αγροτικών εισοδημάτων στο τελευταίο φορολογικό έτος.
            </Alert>
          </div>
        )}
      </Modal>
    </OrgLayout>
  )
}

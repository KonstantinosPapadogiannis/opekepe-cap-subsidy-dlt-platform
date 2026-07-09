import { useNavigate } from 'react-router-dom'
import { PlusCircle, Award, FileText, Wheat } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Table, type Column } from '../../components/ui/Table'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { useAuthStore } from '../../store/auth'
import { useApplications, useEntitlements, useFarmer } from '../../api/farmer'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

const APP_COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Κωδικός Αίτησης',
    render: (r) => <span className="font-mono text-xs text-gray-600">{r.applicationId}</span>,
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => <span className="font-semibold">{r.subsidyYear}</span>,
  },
  {
    key: 'totalDeclaredHectares',
    header: 'Δηλωθέντα Ha',
    align: 'right',
    render: (r) => `${r.totalDeclaredHectares.toFixed(2)} ha`,
  },
  {
    key: 'netAmount',
    header: 'Ποσό (€)',
    align: 'right',
    render: (r) => r.netAmount != null ? formatCurrency(r.netAmount) : '—',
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
]

export default function FarmerDashboard() {
  const navigate = useNavigate()
  const { farmerId, isEnrolled } = useAuthStore()
  const { data: farmer, isLoading: farmerLoading } = useFarmer(farmerId ?? 'FARMER-001')
  const { data: applications, isLoading: appsLoading } = useApplications(farmerId ?? 'FARMER-001')
  const { data: entitlements } = useEntitlements(farmerId ?? 'FARMER-001')

  const effectiveFarmerId = farmerId ?? 'FARMER-001'

  if (farmerLoading) return (
    <OrgLayout orgId="farmer" pageTitle="Πίνακας Αγρότη">
      <PageSpinner />
    </OrgLayout>
  )

  const totalPaid = applications?.filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0) ?? 0

  const pendingCount = applications?.filter((a) =>
    ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(a.status)
  ).length ?? 0

  return (
    <OrgLayout orgId="farmer" pageTitle="Πίνακας Αγρότη">
      <div className="space-y-6 max-w-5xl mx-auto">
        {/* Enrollment alert */}
        {!isEnrolled && (
          <Alert variant="warning" title="Ο Λογαριασμός σας δεν έχει ενεργοποιηθεί">
            <p>Για να υποβάλλετε αιτήσεις χρειάζεστε ψηφιακό πιστοποιητικό.</p>
            <Button
              variant="secondary"
              size="sm"
              className="mt-2"
              onClick={() => navigate('/farmer/enroll')}
            >
              Εγγραφή Wallet
            </Button>
          </Alert>
        )}

        {/* Welcome */}
        <div>
          <h1 className="text-2xl font-bold text-gray-900">
            Καλώς ορίσατε,{' '}
            {farmer ? `${farmer.firstName} ${farmer.lastName}` : effectiveFarmerId}
          </h1>
          <p className="text-gray-500 text-sm mt-1">
            ΑΦΜ: {farmer?.afm ?? '—'} ·{' '}
            {farmer?.category === 'YOUNG' ? 'Νέος Αγρότης' : 'Επαγγελματίας Αγρότης'}
          </p>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          <Stat
            label="Δικαιώματα ΚΑΠ"
            value={entitlements?.totalCount ?? 0}
            icon={<Award size={18} />}
            color="#33691E"
          />
          <Stat
            label="Εκτάρια (ha)"
            value={`${entitlements?.totalHectares?.toFixed(1) ?? '0.0'} ha`}
            icon={<Wheat size={18} />}
            color="#33691E"
          />
          <Stat
            label="Αιτήσεις σε Εξέλιξη"
            value={pendingCount}
            icon={<FileText size={18} />}
            color="#1565C0"
          />
          <Stat
            label="Πληρωθέντα Ποσά"
            value={new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(totalPaid)}
            icon={<Award size={18} />}
            color="#2E7D32"
          />
        </div>

        {/* Quick actions */}
        <div className="flex flex-wrap gap-3">
          <Button
            onClick={() => navigate('/farmer/apply')}
            icon={<PlusCircle size={16} />}
            orgColor="#33691E"
          >
            Νέα ΕΑΕ Αίτηση
          </Button>
          <Button
            variant="secondary"
            onClick={() => navigate('/farmer/entitlements')}
            icon={<Award size={16} />}
          >
            Τα Δικαιώματά μου
          </Button>
        </div>

        {/* Applications table */}
        <Card
          header={
            <CardHeader
              title="Οι Αιτήσεις μου"
              subtitle={`${applications?.length ?? 0} αιτήσεις`}
              action={
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => navigate('/farmer/applications')}
                >
                  Όλες
                </Button>
              }
            />
          }
          padding="none"
        >
          <Table
            columns={APP_COLUMNS}
            rows={applications?.slice(0, 5) ?? []}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν έχετε υποβάλει αιτήσεις ακόμα"
            loading={appsLoading}
            onRowClick={(row) => navigate(`/farmer/applications/${row.applicationId}`)}
          />
        </Card>

        {/* Entitlements card */}
        {entitlements && (
          <Card header={<CardHeader title="Δικαιώματα Ενιαίας Ενίσχυσης" subtitle={`ΚΑΠ Περίοδος: ${entitlements.kapPeriod}`} />}>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
              {[
                { label: 'Αριθμός Δικαιωμάτων', value: entitlements.totalCount.toString() },
                { label: 'Συνολικά Εκτάρια', value: `${entitlements.totalHectares.toFixed(2)} ha` },
                { label: 'Αξία/Δικαίωμα', value: `€${entitlements.entitlementValue}` },
                { label: 'Συνολική Αξία', value: formatCurrency(entitlements.totalValue) },
              ].map(({ label, value }) => (
                <div key={label} className="text-center p-3 bg-green-50 rounded-lg">
                  <p className="text-lg font-bold text-green-800">{value}</p>
                  <p className="text-xs text-green-600 mt-0.5">{label}</p>
                </div>
              ))}
            </div>
          </Card>
        )}

        {/* Info banner */}
        <Alert variant="info" title="Προθεσμία Υποβολής ΕΑΕ 2025">
          Η προθεσμία υποβολής Ενιαίας Αίτησης Ενίσχυσης για το έτος 2025 λήγει{' '}
          <strong>15 Μαΐου 2025</strong>. Για εκπρόθεσμες υποβολές εφαρμόζονται μειώσεις.
        </Alert>
      </div>
    </OrgLayout>
  )
}

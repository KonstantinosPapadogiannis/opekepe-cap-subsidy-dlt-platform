import { useParams, useNavigate } from 'react-router-dom'
import { ArrowLeft, User, Award, FileText } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Alert } from '../../components/ui/Alert'
import { Table, type Column } from '../../components/ui/Table'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { Timeline } from '../../components/shared/Timeline'
import { useFarmer, useApplications, useApplicationHistory } from '../../api/farmer'
import { useEntitlements } from '../../api/farmer'
import type { SubsidyApplication } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'
import { Badge } from '../../components/ui/Badge'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: 'long', year: 'numeric',
  }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

const APP_COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Κωδικός',
    render: (r) => <span className="font-mono text-xs">{r.applicationId}</span>,
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => r.subsidyYear.toString(),
  },
  {
    key: 'totalDeclaredHectares',
    header: 'Ha',
    align: 'right',
    render: (r) => `${r.totalDeclaredHectares.toFixed(2)} ha`,
  },
  {
    key: 'netAmount',
    header: 'Ποσό',
    align: 'right',
    render: (r) =>
      r.netAmount != null ? (
        <span className="font-semibold text-green-700">{formatCurrency(r.netAmount)}</span>
      ) : (
        <span className="text-gray-400">—</span>
      ),
  },
  {
    key: 'status',
    header: 'Κατάσταση',
    render: (r) => <ApplicationStatusBadge status={r.status} />,
  },
]

export default function FarmerDetail() {
  const { farmerId } = useParams<{ farmerId: string }>()
  const navigate = useNavigate()

  const { data: farmer, isLoading: farmerLoading } = useFarmer(farmerId ?? null)
  const { data: applications, isLoading: appsLoading } = useApplications(farmerId ?? null)
  const { data: entitlements } = useEntitlements(farmerId ?? null)
  // use first application history as on-chain timeline demo
  const { data: history } = useApplicationHistory(
    applications?.[0]?.applicationId ?? null
  )

  if (farmerLoading) return (
    <OrgLayout orgId="opekepe" pageTitle="Προφίλ Αγρότη">
      <PageSpinner />
    </OrgLayout>
  )

  if (!farmer) return (
    <OrgLayout orgId="opekepe" pageTitle="Προφίλ Αγρότη">
      <Alert variant="error">Ο αγρότης δεν βρέθηκε.</Alert>
    </OrgLayout>
  )

  const totalPaid = applications
    ?.filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0) ?? 0

  return (
    <OrgLayout
      orgId="opekepe"
      pageTitle={`${farmer.firstName} ${farmer.lastName}`}
      breadcrumb={[
        { label: 'Πίνακας Ελέγχου', path: '/admin' },
        { label: `${farmer.firstName} ${farmer.lastName}` },
      ]}
    >
      <div className="max-w-5xl mx-auto space-y-6">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => navigate(-1)}
          icon={<ArrowLeft size={15} />}
        >
          Πίσω
        </Button>

        {/* Farmer info */}
        <Card header={<CardHeader title="Στοιχεία Αγρότη" />}>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-6">
            <div className="flex items-start gap-4">
              <div className="w-14 h-14 rounded-full bg-green-100 flex items-center justify-center shrink-0">
                <User size={24} className="text-green-700" />
              </div>
              <div className="space-y-1">
                <h2 className="text-xl font-bold text-gray-900">
                  {farmer.firstName} {farmer.lastName}
                </h2>
                <div className="flex items-center gap-2">
                  <Badge variant={farmer.category === 'YOUNG' ? 'blue' : 'green'}>
                    {farmer.category === 'YOUNG' ? 'Νέος Αγρότης' : 'Επαγγελματίας'}
                  </Badge>
                  <Badge variant={farmer.isActive ? 'green' : 'gray'}>
                    {farmer.isActive ? 'Ενεργός' : 'Ανενεργός'}
                  </Badge>
                </div>
              </div>
            </div>
            <div className="grid grid-cols-2 gap-3 text-sm">
              {[
                { label: 'Farmer ID', value: farmer.farmerId },
                { label: 'ΑΦΜ', value: farmer.afm },
                { label: 'Email', value: farmer.email },
                { label: 'Τηλέφωνο', value: farmer.phone },
                { label: 'IBAN', value: `${farmer.iban.slice(0, 8)}****${farmer.iban.slice(-4)}` },
                { label: 'Εγγραφή', value: formatDate(farmer.registrationDate) },
              ].map(({ label, value }) => (
                <div key={label}>
                  <p className="text-xs text-gray-400">{label}</p>
                  <p className="font-medium text-gray-800 font-mono text-xs mt-0.5">{value}</p>
                </div>
              ))}
            </div>
          </div>
        </Card>

        {/* Entitlements summary */}
        {entitlements ? (
          <Card header={<CardHeader title="Δικαιώματα ΕΑΕ" subtitle={`ΚΑΠ: ${entitlements.kapPeriod}`} />}>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
              {[
                { label: 'Δικαιώματα', value: entitlements.totalCount.toString(), icon: <Award size={16} className="text-green-700" /> },
                { label: 'Εκτάρια', value: `${entitlements.totalHectares.toFixed(2)} ha`, icon: <FileText size={16} className="text-blue-600" /> },
                { label: 'Αξία/Δικαίωμα', value: `€${entitlements.entitlementValue}`, icon: null },
                { label: 'Συνολική Αξία', value: formatCurrency(entitlements.totalValue), icon: null },
              ].map(({ label, value, icon }) => (
                <div key={label} className="text-center p-4 bg-green-50 rounded-xl border border-green-100">
                  {icon && <div className="flex justify-center mb-1">{icon}</div>}
                  <p className="text-xl font-bold text-green-800">{value}</p>
                  <p className="text-xs text-green-600 mt-0.5">{label}</p>
                </div>
              ))}
            </div>
          </Card>
        ) : (
          <Card>
            <p className="text-sm text-gray-500 text-center py-4">
              Δεν υπάρχουν δικαιώματα για αυτόν τον αγρότη.
            </p>
          </Card>
        )}

        {/* Payment summary */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 text-center">
            <p className="text-2xl font-bold text-gray-900">{applications?.length ?? 0}</p>
            <p className="text-xs text-gray-500 mt-1">Συνολικές Αιτήσεις</p>
          </div>
          <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 text-center">
            <p className="text-2xl font-bold text-green-700">{formatCurrency(totalPaid)}</p>
            <p className="text-xs text-gray-500 mt-1">Συνολικά Καταβληθέντα</p>
          </div>
          <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 text-center">
            <p className="text-2xl font-bold text-gray-900">
              {applications?.filter((a) => a.status === 'PAYMENT_COMPLETED').length ?? 0}
            </p>
            <p className="text-xs text-gray-500 mt-1">Πληρωμένες Αιτήσεις</p>
          </div>
        </div>

        {/* Applications table */}
        <Card header={<CardHeader title="Ιστορικό Αιτήσεων" />} padding="none">
          <Table
            columns={APP_COLUMNS}
            rows={applications ?? []}
            keyExtractor={(r) => r.applicationId}
            emptyMessage="Δεν υπάρχουν αιτήσεις"
            loading={appsLoading}
          />
        </Card>

        {/* Blockchain timeline */}
        <Card header={<CardHeader title="Ιστορικό On-Chain" subtitle="Τελευταία αίτηση" />}>
          <Timeline events={history ?? []} />
        </Card>
      </div>
    </OrgLayout>
  )
}

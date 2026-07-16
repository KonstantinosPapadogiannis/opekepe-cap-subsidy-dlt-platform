import { useNavigate } from 'react-router-dom'
import { motion } from 'motion/react'
import { Award, FileText, Coins, Boxes, ArrowRight } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Stat } from '../components/ui/Stat'
import { Alert } from '../components/ui/Alert'
import { Table, type Column } from '../components/ui/Table'
import { ApplicationStatusBadge } from '../components/shared/StatusBadge'
import { BlockchainRecord } from '../components/web3/Verification'
import { useAuthStore } from '../store/auth'
import { useApplications, useEntitlements, useFarmer } from '../api/farmer'
import type { SubsidyApplication } from '../types'
import { PageSpinner } from '../components/ui/Spinner'
import { fmtEUR, fmtHa, fmtNum } from '../lib/format'

const APP_COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Κωδικός',
    render: (r) => <span className="font-mono text-xs text-ink-muted">{r.applicationId}</span>,
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => <span className="font-semibold">{r.subsidyYear}</span>,
  },
  {
    key: 'totalDeclaredHectares',
    header: 'Έκταση',
    align: 'right',
    render: (r) => <span className="font-mono">{fmtHa(r.totalDeclaredHectares)}</span>,
  },
  {
    key: 'netAmount',
    header: 'Ποσό',
    align: 'right',
    render: (r) =>
      r.netAmount != null ? (
        <span className="font-mono font-semibold text-ink">{fmtEUR(r.netAmount)}</span>
      ) : (
        <span className="text-ink-faint">—</span>
      ),
  },
  {
    key: 'status',
    header: 'Κατάσταση',
    render: (r) => <ApplicationStatusBadge status={r.status} />,
  },
]

const cardVariant = {
  hidden: { opacity: 0, y: 14 },
  show: (i: number) => ({
    opacity: 1,
    y: 0,
    transition: { delay: i * 0.06, duration: 0.5, ease: [0.16, 1, 0.3, 1] as const },
  }),
}

export default function Dashboard() {
  const navigate = useNavigate()
  const { farmerId, isEnrolled } = useAuthStore()
  const { data: farmer, isLoading: farmerLoading } = useFarmer(farmerId ?? 'FARMER-001')
  const { data: applications, isLoading: appsLoading } = useApplications(farmerId ?? 'FARMER-001')
  const { data: entitlements } = useEntitlements(farmerId ?? 'FARMER-001')

  const effectiveFarmerId = farmerId ?? 'FARMER-001'

  if (farmerLoading)
    return (
      <OrgLayout orgId="farmer" pageTitle="Επισκόπηση">
        <PageSpinner />
      </OrgLayout>
    )

  const totalPaid =
    applications
      ?.filter((a) => a.status === 'PAYMENT_COMPLETED')
      .reduce((s, a) => s + (a.netAmount ?? 0), 0) ?? 0

  const pendingCount =
    applications?.filter((a) =>
      ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(
        a.status,
      ),
    ).length ?? 0

  const latest = applications?.[0]

  const stats = [
    {
      label: 'Καταβληθείσες ενισχύσεις',
      value: fmtEUR(totalPaid),
      icon: <Coins size={19} />,
      accent: 'emerald' as const,
      spark: [8, 10, 9, 13, 12, 15, 18],
    },
    {
      label: 'Ενεργές αιτήσεις',
      value: fmtNum(pendingCount),
      icon: <FileText size={19} />,
      accent: 'chain' as const,
      spark: [1, 1, 2, 2, 1, 2, 2],
    },
    {
      label: 'Δικαιώματα ενίσχυσης',
      value: fmtNum(entitlements?.totalCount ?? 0),
      icon: <Award size={19} />,
      accent: 'violet' as const,
    },
    {
      label: 'Επιλέξιμη έκταση',
      value: fmtHa(entitlements?.totalHectares ?? 0),
      icon: <Boxes size={19} />,
      accent: 'amber' as const,
    },
  ]

  return (
    <OrgLayout orgId="farmer" pageTitle="Επισκόπηση">
      <div className="space-y-6">
        {!isEnrolled && (
          <Alert variant="warning" title="Ο λογαριασμός σας δεν έχει ενεργοποιηθεί">
            <p className="m-0 mb-2">Για την υποβολή αιτήσεων απαιτείται ψηφιακό πιστοποιητικό αγρότη.</p>
            <Button variant="secondary" size="sm" onClick={() => navigate('/enroll')}>
              Έκδοση πιστοποιητικού
            </Button>
          </Alert>
        )}

        {/* Greeting */}
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <p className="m-0 text-sm text-ink-muted">Καλωσορίσατε ξανά</p>
            <h1 className="m-0 mt-1 text-2xl font-bold tracking-tight text-ink sm:text-[28px]">
              {farmer ? `${farmer.firstName} ${farmer.lastName}` : effectiveFarmerId}
            </h1>
            <p className="m-0 mt-1 font-mono text-sm text-ink-muted">
              ΑΦΜ {farmer?.afm ?? '—'} ·{' '}
              {farmer?.category === 'YOUNG' ? 'Νέος γεωργός' : 'Επαγγελματίας γεωργός'}
            </p>
          </div>
          <Button onClick={() => navigate('/apply')} icon={<ArrowRight size={16} />}>
            Νέα αίτηση ΕΑΕ 2025
          </Button>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
          {stats.map((s, i) => (
            <motion.div key={s.label} variants={cardVariant} custom={i} initial="hidden" animate="show">
              <Stat
                label={s.label}
                value={s.value}
                icon={s.icon}
                accent={s.accent}
                spark={s.spark}
              />
            </motion.div>
          ))}
        </div>

        <div className="grid gap-6 lg:grid-cols-[1.6fr_1fr]">
          {/* Applications */}
          <Card
            header={
              <CardHeader
                icon={<FileText size={17} />}
                title="Πρόσφατες αιτήσεις"
                subtitle={`${fmtNum(applications?.length ?? 0)} συνολικά`}
                action={
                  <Button variant="ghost" size="sm" onClick={() => navigate('/applications')}>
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
              emptyMessage="Δεν έχετε υποβάλει αιτήσεις ακόμη."
              loading={appsLoading}
              onRowClick={(row) => navigate(`/applications/${row.applicationId}`)}
            />
          </Card>

          {/* Right column */}
          <div className="space-y-6">
            {latest && (
              <BlockchainRecord
                txId={`0x${latest.applicationId.replace(/\W/g, '').padEnd(24, '0')}a1b2c3d4`}
                block={184223}
                timestamp={latest.submittedAt}
                headline="Η τελευταία σας αίτηση καταγράφηκε στο μητρώο"
              />
            )}

            {entitlements && (
              <Card
                header={
                  <CardHeader
                    icon={<Award size={17} />}
                    title="Δικαιώματα ενίσχυσης"
                    subtitle={`Περίοδος ΚΑΠ ${entitlements.kapPeriod}`}
                  />
                }
              >
                <dl className="m-0 grid grid-cols-2 gap-4">
                  {[
                    { label: 'Αριθμός δικαιωμάτων', value: fmtNum(entitlements.totalCount) },
                    { label: 'Μοναδιαία αξία', value: fmtEUR(entitlements.entitlementValue) },
                    { label: 'Συνολική έκταση', value: fmtHa(entitlements.totalHectares) },
                    { label: 'Συνολική αξία', value: fmtEUR(entitlements.totalValue) },
                  ].map((row) => (
                    <div key={row.label}>
                      <dt className="text-xs text-ink-muted">{row.label}</dt>
                      <dd className="m-0 mt-0.5 font-mono text-base font-bold text-ink">{row.value}</dd>
                    </div>
                  ))}
                </dl>
                <Button
                  variant="secondary"
                  size="sm"
                  fullWidth
                  className="mt-4"
                  onClick={() => navigate('/entitlements')}
                >
                  Αναλυτικά περιουσιακά στοιχεία
                </Button>
              </Card>
            )}
          </div>
        </div>

        <Alert variant="info" title="Προθεσμία υποβολής ΕΑΕ 2025">
          Η προθεσμία υποβολής της Ενιαίας Αίτησης Ενίσχυσης λήγει στις <strong>15/05/2025</strong>. Η
          εκπρόθεσμη υποβολή επιφέρει μείωση 1% ανά εργάσιμη ημέρα.
        </Alert>
      </div>
    </OrgLayout>
  )
}

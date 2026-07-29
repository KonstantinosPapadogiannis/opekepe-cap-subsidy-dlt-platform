import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { FileText, Plus, Pencil, Clock, CheckCircle2, Coins } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Stat } from '../components/ui/Stat'
import { Table, type Column } from '../components/ui/Table'
import { ApplicationStatusBadge } from '../components/shared/StatusBadge'
import { useAuthStore } from '../store/auth'
import { useApplications, useActiveApplication, useSubsidyCampaign, SUBSIDY_YEAR } from '../api/farmer'
import type { SubsidyApplication } from '../types'
import { PageSpinner } from '../components/ui/Spinner'
import { fmtDate, fmtEUR, fmtHa, fmtId, fmtNum } from '../lib/format'

const STATUS_GROUPS = [
  { label: 'Όλες', value: 'ALL' },
  { label: 'Σε εξέλιξη', value: 'PENDING' },
  { label: 'Εγκεκριμένες', value: 'APPROVED' },
  { label: 'Πληρωμένες', value: 'PAID' },
  { label: 'Απορριφθείσες', value: 'REJECTED' },
]

function filterByGroup(apps: SubsidyApplication[], group: string): SubsidyApplication[] {
  if (group === 'ALL') return apps
  if (group === 'PENDING')
    return apps.filter((a) =>
      ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(
        a.status,
      ),
    )
  if (group === 'APPROVED')
    return apps.filter((a) => ['APPROVED', 'PAYMENT_ORDER_ISSUED'].includes(a.status))
  if (group === 'PAID') return apps.filter((a) => a.status === 'PAYMENT_COMPLETED')
  if (group === 'REJECTED')
    return apps.filter((a) => ['REJECTED', 'CANCELLED', 'PAYMENT_FAILED'].includes(a.status))
  return apps
}

const COLUMNS: Column<SubsidyApplication>[] = [
  {
    key: 'applicationId',
    header: 'Κωδικός αίτησης',
    render: (r) => (
      <span className="font-mono text-xs text-ink-muted" title={r.applicationId}>
        {fmtId(r.applicationId)}
      </span>
    ),
  },
  {
    key: 'subsidyYear',
    header: 'Έτος',
    render: (r) => <span className="font-semibold text-ink">{r.subsidyYear}</span>,
  },
  {
    key: 'schemes',
    header: 'Καθεστώτα',
    render: (r) => <span className="text-xs text-ink-muted">{r.schemes.join(', ')}</span>,
  },
  {
    key: 'totalDeclaredHectares',
    header: 'Έκταση',
    align: 'right',
    render: (r) => <span className="whitespace-nowrap font-mono">{fmtHa(r.totalDeclaredHectares)}</span>,
  },
  {
    key: 'netAmount',
    header: 'Ποσό',
    align: 'right',
    render: (r) =>
      r.netAmount != null ? (
        <span className="whitespace-nowrap font-mono font-semibold text-ink">{fmtEUR(r.netAmount)}</span>
      ) : (
        <span className="text-ink-faint">—</span>
      ),
  },
  {
    key: 'submittedAt',
    header: 'Υποβολή',
    render: (r) => (
      <span className="whitespace-nowrap font-mono text-xs text-ink-muted">{fmtDate(r.submittedAt)}</span>
    ),
  },
  {
    key: 'status',
    header: 'Κατάσταση',
    render: (r) => <ApplicationStatusBadge status={r.status} />,
  },
]

export default function Applications() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const { data: applications, isLoading } = useApplications(farmerId ?? 'FARMER-001')
  // Live ΕΑΕ submission window: polled continuously, so opening/closing the period on
  // the ΟΠΕΚΕΠΕ side is reflected here on its own — no manual refresh.
  const { data: subsidyCampaign } = useSubsidyCampaign(SUBSIDY_YEAR)
  const windowOpen = subsidyCampaign?.status === 'OPEN'
  const { data: activeApp } = useActiveApplication(farmerId ?? 'FARMER-001', SUBSIDY_YEAR)
  // Ίδια σύμβαση με την Entitlements.tsx: όσο υπάρχει ήδη υποβληθείσα αίτηση και η
  // περίοδος είναι ανοιχτή, το «/apply» οδηγεί σε επεξεργασία — το κουμπί πρέπει να το λέει.
  const canEditActive = activeApp?.status === 'SUBMITTED' && windowOpen
  const [activeGroup, setActiveGroup] = useState('ALL')

  if (isLoading)
    return (
      <OrgLayout orgId="farmer" pageTitle="Οι αιτήσεις μου">
        <PageSpinner />
      </OrgLayout>
    )

  const all = applications ?? []
  const filtered = filterByGroup(all, activeGroup)
  const totalPaid = all
    .filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0)
  const pendingCount = all.filter((a) =>
    ['SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE', 'ELIGIBILITY_ASSESSED'].includes(
      a.status,
    ),
  ).length

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Οι αιτήσεις μου"
      breadcrumb={[{ label: 'Επισκόπηση', path: '/dashboard' }, { label: 'Οι αιτήσεις μου' }]}
    >
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="m-0 text-2xl font-bold tracking-tight text-ink">Οι αιτήσεις μου</h1>
            <p className="m-0 mt-1 text-sm text-ink-muted">
              Ιστορικό Ενιαίων Αιτήσεων Ενίσχυσης και πορεία επεξεργασίας τους.
            </p>
          </div>
          <Button
            onClick={() => navigate('/apply')}
            icon={canEditActive ? <Pencil size={16} /> : <Plus size={16} strokeWidth={2.6} />}
          >
            {canEditActive ? 'Επεξεργασία αίτησης' : 'Νέα αίτηση Ενιαίας Ενίσχυσης'}
          </Button>
        </div>

        {subsidyCampaign !== undefined && (
          <div
            className={`flex items-start gap-3 rounded-xl border px-4 py-3 ${
              windowOpen ? 'border-emerald-500/30 bg-emerald-500/10' : 'border-amber-500/30 bg-amber-500/10'
            }`}
          >
            <span className={`mt-0.5 shrink-0 ${windowOpen ? 'text-emerald-400' : 'text-amber-400'}`}>
              {windowOpen ? <CheckCircle2 size={18} /> : <Clock size={18} />}
            </span>
            <div className="min-w-0 text-sm">
              <p className="m-0 font-semibold text-ink">
                {windowOpen
                  ? `Η περίοδος υποβολής ΕΑΕ ${SUBSIDY_YEAR} είναι ανοιχτή`
                  : `Η περίοδος υποβολής ΕΑΕ ${SUBSIDY_YEAR} δεν είναι ανοιχτή αυτή τη στιγμή`}
              </p>
              <p className="m-0 mt-0.5 text-ink-muted">
                {windowOpen
                  ? subsidyCampaign?.deadline
                    ? `Μπορείτε να υποβάλετε νέα αίτηση έως ${fmtDate(subsidyCampaign.deadline)}.`
                    : 'Μπορείτε να υποβάλετε νέα αίτηση ενιαίας ενίσχυσης.'
                  : 'Θα ενημερωθείτε μόλις ο ΟΠΕΚΕΠΕ ανοίξει την προθεσμία υποβολής.'}
              </p>
            </div>
          </div>
        )}

        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          <Stat label="Σύνολο αιτήσεων" value={fmtNum(all.length)} icon={<FileText size={17} />} accent="chain" size="sm" />
          <Stat label="Σε εξέλιξη" value={fmtNum(pendingCount)} icon={<Clock size={17} />} accent="amber" size="sm" />
          <Stat
            label="Πληρωμένες"
            value={fmtNum(all.filter((a) => a.status === 'PAYMENT_COMPLETED').length)}
            icon={<CheckCircle2 size={17} />}
            accent="emerald"
            size="sm"
          />
          <Stat label="Καταβληθέντα" value={fmtEUR(totalPaid)} icon={<Coins size={17} />} accent="emerald" size="sm" />
        </div>

        <Card
          header={
            <CardHeader
              title="Ιστορικό αιτήσεων ενιαίας ενίσχυσης"
              subtitle={`Εμφανίζονται ${fmtNum(filtered.length)} από ${fmtNum(all.length)}`}
            />
          }
          padding="none"
        >
          <div
            className="flex items-center gap-1 overflow-x-auto border-b border-[var(--border)] px-3 py-2"
            role="tablist"
            aria-label="Φιλτράρισμα ανά κατάσταση"
          >
            {STATUS_GROUPS.map((g) => {
              const active = activeGroup === g.value
              return (
                <button
                  key={g.value}
                  role="tab"
                  aria-selected={active}
                  onClick={() => setActiveGroup(g.value)}
                  className={`shrink-0 cursor-pointer rounded-lg px-3 py-1.5 text-sm font-medium transition-colors ${
                    active
                      ? 'bg-brand/10 text-brand-bright'
                      : 'text-ink-muted hover:bg-white/5 hover:text-ink'
                  }`}
                >
                  {g.label}{' '}
                  <span className={active ? 'text-brand' : 'text-ink-faint'}>
                    {fmtNum(filterByGroup(all, g.value).length)}
                  </span>
                </button>
              )
            })}
          </div>

          <Table
            columns={COLUMNS}
            rows={filtered}
            keyExtractor={(r) => r.applicationId}
            emptyMessage={`Δεν υπάρχουν αιτήσεις στην κατηγορία «${STATUS_GROUPS.find((g) => g.value === activeGroup)?.label}».`}
            onRowClick={(row) => navigate(`/applications/${row.applicationId}`)}
          />
        </Card>
      </div>
    </OrgLayout>
  )
}

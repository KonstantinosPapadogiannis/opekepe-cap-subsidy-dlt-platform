import { useParams, useNavigate } from 'react-router-dom'
import {
  ArrowLeft,
  CheckCircle2,
  Clock,
  XCircle,
  FileText,
  Shield,
  MapPin,
  CreditCard,
} from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Alert } from '../../components/ui/Alert'
import { ApplicationStatusBadge } from '../../components/shared/StatusBadge'
import { Timeline } from '../../components/shared/Timeline'
import { useApplicationDetail, useApplicationHistory } from '../../api/farmer'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit', month: 'long', year: 'numeric',
    hour: '2-digit', minute: '2-digit',
  }).format(new Date(iso))
}

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR' }).format(n)
}

type StepState = 'done' | 'active' | 'pending' | 'failed'

interface ValidationStep {
  label: string
  description: string
  icon: typeof CheckCircle2
  org: string
}

const VALIDATION_STEPS: ValidationStep[] = [
  {
    label: 'Φορολογική Επαλήθευση (ΑΑΔΕ)',
    description: 'Έλεγχος φορολογικής συμμόρφωσης αγρότη',
    icon: Shield,
    org: 'ΑΑΔΕ',
  },
  {
    label: 'Επαλήθευση Αγροτεμαχίων',
    description: 'Επαλήθευση δηλωθέντων τεμαχίων από Περιφέρεια',
    icon: MapPin,
    org: 'Περιφέρεια',
  },
  {
    label: 'Επαλήθευση LPIS',
    description: 'Διασταύρωση με Σύστημα Αναγνώρισης Αγροτεμαχίων',
    icon: FileText,
    org: 'ΟΠΕΚΕΠΕ',
  },
]

function getStepState(
  stepIndex: number,
  statusOrder: string[],
  currentStatus: string,
  _startStatus: string,
): StepState {
  const currentIdx = statusOrder.indexOf(currentStatus)
  const thresholds = [1, 2, 3] // after SUBMITTED, after UNDER_VALIDATION, after ALL_VALIDATIONS_COMPLETE
  if (currentStatus === 'REJECTED' || currentStatus === 'CANCELLED') return 'failed'
  if (currentIdx > thresholds[stepIndex]) return 'done'
  if (currentIdx === thresholds[stepIndex]) return 'active'
  return 'pending'
}

const STATUS_ORDER = [
  'SUBMITTED', 'UNDER_VALIDATION', 'ALL_VALIDATIONS_COMPLETE',
  'ELIGIBILITY_ASSESSED', 'APPROVED', 'PAYMENT_ORDER_ISSUED', 'PAYMENT_COMPLETED',
]

export default function ApplicationStatus() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { data: app, isLoading, error } = useApplicationDetail(id ?? null)
  const { data: history, isLoading: histLoading } = useApplicationHistory(id ?? null)

  if (isLoading) return (
    <OrgLayout orgId="farmer" pageTitle="Αίτηση">
      <PageSpinner />
    </OrgLayout>
  )

  if (error || !app) return (
    <OrgLayout orgId="farmer" pageTitle="Αίτηση">
      <Alert variant="error">Η αίτηση δεν βρέθηκε.</Alert>
    </OrgLayout>
  )

  const currentIdx = STATUS_ORDER.indexOf(app.status)

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle={`Αίτηση ${app.applicationId}`}
      breadcrumb={[
        { label: 'Πίνακας μου', path: '/farmer' },
        { label: app.applicationId },
      ]}
    >
      <div className="max-w-4xl mx-auto space-y-6">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => navigate(-1)}
          icon={<ArrowLeft size={15} />}
        >
          Πίσω
        </Button>

        {/* Header card */}
        <Card>
          <div className="flex flex-col sm:flex-row sm:items-start justify-between gap-4">
            <div>
              <div className="flex items-center gap-3 mb-2">
                <h1 className="text-xl font-bold text-gray-900">{app.applicationId}</h1>
                <ApplicationStatusBadge status={app.status} />
              </div>
              <p className="text-sm text-gray-500">
                Υποβλήθηκε: {formatDate(app.submittedAt)}
              </p>
              <p className="text-sm text-gray-500">
                Τελευταία ενημέρωση: {formatDate(app.updatedAt)}
              </p>
            </div>
            <div className="text-right">
              <p className="text-xs text-gray-400">Επιδοτικό Έτος</p>
              <p className="text-2xl font-bold text-gray-900">{app.subsidyYear}</p>
            </div>
          </div>

          {/* Application details grid */}
          <div className="mt-5 grid grid-cols-2 sm:grid-cols-4 gap-4">
            <div className="text-center p-3 bg-gray-50 rounded-lg">
              <p className="text-lg font-bold text-gray-900">{app.totalDeclaredHectares.toFixed(2)}</p>
              <p className="text-xs text-gray-500 mt-0.5">Δηλωθέντα Ha</p>
            </div>
            <div className="text-center p-3 bg-gray-50 rounded-lg">
              <p className="text-sm font-bold text-gray-900">
                {app.schemes.join(', ')}
              </p>
              <p className="text-xs text-gray-500 mt-0.5">Καθεστώτα</p>
            </div>
            <div className="text-center p-3 bg-gray-50 rounded-lg">
              <p className="text-lg font-bold text-gray-900">
                {app.penaltyPercent != null ? `${app.penaltyPercent}%` : '—'}
              </p>
              <p className="text-xs text-gray-500 mt-0.5">Μείωση (%)</p>
            </div>
            <div className="text-center p-3 bg-green-50 rounded-lg">
              <p className="text-lg font-bold text-green-800">
                {app.netAmount != null ? formatCurrency(app.netAmount) : '—'}
              </p>
              <p className="text-xs text-green-600 mt-0.5">Καθαρό Ποσό</p>
            </div>
          </div>
        </Card>

        {/* Validation steps */}
        <Card header={<CardHeader title="Πρόοδος Επαλήθευσης" />}>
          <div className="space-y-3">
            {VALIDATION_STEPS.map((vstep, i) => {
              const state = getStepState(i, STATUS_ORDER, app.status, 'SUBMITTED')
              const Icon = vstep.icon
              return (
                <div
                  key={vstep.label}
                  className={`flex items-center gap-4 p-4 rounded-xl border ${
                    state === 'done' ? 'bg-green-50 border-green-200' :
                    state === 'active' ? 'bg-yellow-50 border-yellow-200' :
                    state === 'failed' ? 'bg-red-50 border-red-200' :
                    'bg-gray-50 border-gray-200'
                  }`}
                >
                  <div className={`w-10 h-10 rounded-full flex items-center justify-center shrink-0 ${
                    state === 'done' ? 'bg-green-100' :
                    state === 'active' ? 'bg-yellow-100' :
                    state === 'failed' ? 'bg-red-100' :
                    'bg-gray-100'
                  }`}>
                    {state === 'done' ? (
                      <CheckCircle2 size={20} className="text-green-600" />
                    ) : state === 'failed' ? (
                      <XCircle size={20} className="text-red-600" />
                    ) : state === 'active' ? (
                      <Clock size={20} className="text-yellow-600 animate-pulse" />
                    ) : (
                      <Icon size={20} className="text-gray-400" />
                    )}
                  </div>
                  <div className="flex-1">
                    <p className={`font-semibold text-sm ${
                      state === 'done' ? 'text-green-800' :
                      state === 'active' ? 'text-yellow-800' :
                      state === 'failed' ? 'text-red-800' :
                      'text-gray-400'
                    }`}>{vstep.label}</p>
                    <p className="text-xs text-gray-500 mt-0.5">{vstep.description}</p>
                  </div>
                  <span className={`text-xs font-medium px-2 py-1 rounded-full ${
                    state === 'done' ? 'bg-green-200 text-green-800' :
                    state === 'active' ? 'bg-yellow-200 text-yellow-800' :
                    state === 'failed' ? 'bg-red-200 text-red-800' :
                    'bg-gray-200 text-gray-500'
                  }`}>
                    {state === 'done' ? 'Επαληθεύτηκε' :
                     state === 'active' ? 'Σε Εξέλιξη' :
                     state === 'failed' ? 'Απέτυχε' :
                     'Αναμένει'}
                  </span>
                </div>
              )
            })}
          </div>
        </Card>

        {/* Eligibility */}
        {app.eligibleAmount != null && (
          <Card header={<CardHeader title="Αποτελέσματα Αξιολόγησης" />}>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
              <div className="p-4 bg-blue-50 rounded-xl border border-blue-100 text-center">
                <p className="text-2xl font-bold text-blue-800">
                  {formatCurrency(app.eligibleAmount)}
                </p>
                <p className="text-xs text-blue-600 mt-1">Επιλέξιμο Ποσό</p>
              </div>
              <div className="p-4 bg-orange-50 rounded-xl border border-orange-100 text-center">
                <p className="text-2xl font-bold text-orange-800">
                  {app.penaltyPercent ?? 0}%
                </p>
                <p className="text-xs text-orange-600 mt-1">Μείωση / Κύρωση</p>
              </div>
              <div className="p-4 bg-green-50 rounded-xl border border-green-100 text-center">
                <p className="text-2xl font-bold text-green-800">
                  {formatCurrency(app.netAmount ?? 0)}
                </p>
                <p className="text-xs text-green-600 mt-1">Καθαρό Πληρωτέο</p>
              </div>
            </div>
          </Card>
        )}

        {/* Payment info */}
        {(app.status === 'PAYMENT_ORDER_ISSUED' || app.status === 'PAYMENT_COMPLETED') && (
          <Card header={<CardHeader title="Στοιχεία Πληρωμής" />}>
            <div className="flex items-center gap-4 p-4 bg-green-50 rounded-xl border border-green-100">
              <div className="w-12 h-12 bg-green-100 rounded-full flex items-center justify-center">
                <CreditCard size={22} className="text-green-700" />
              </div>
              <div>
                <p className="font-semibold text-green-800">
                  {app.status === 'PAYMENT_COMPLETED' ? 'Η πληρωμή έχει ολοκληρωθεί' : 'Εντολή πληρωμής εκδόθηκε'}
                </p>
                <p className="text-sm text-green-600 mt-0.5">
                  Ποσό: <strong>{formatCurrency(app.netAmount ?? 0)}</strong>
                </p>
              </div>
            </div>
          </Card>
        )}

        {/* Progress bar */}
        {currentIdx >= 0 && (
          <Card header={<CardHeader title="Ολική Πρόοδος" />}>
            <div className="space-y-2">
              <div className="flex justify-between text-xs text-gray-500">
                <span>Υποβολή</span>
                <span>Πληρωμή</span>
              </div>
              <div className="h-3 bg-gray-200 rounded-full overflow-hidden">
                <div
                  className="h-full bg-green-600 rounded-full transition-all duration-700"
                  style={{ width: `${Math.min(100, ((currentIdx + 1) / STATUS_ORDER.length) * 100)}%` }}
                />
              </div>
              <p className="text-xs text-gray-500 text-right">
                Βήμα {currentIdx + 1} από {STATUS_ORDER.length}
              </p>
            </div>
          </Card>
        )}

        {/* Blockchain timeline */}
        <Card header={<CardHeader title="Ιστορικό Blockchain" subtitle="Αμετάβλητες εγγραφές στο ledger" />}>
          {histLoading ? (
            <div className="text-center py-6 text-gray-400 text-sm">Φόρτωση ιστορικού...</div>
          ) : (
            <Timeline events={history ?? []} />
          )}
        </Card>
      </div>
    </OrgLayout>
  )
}

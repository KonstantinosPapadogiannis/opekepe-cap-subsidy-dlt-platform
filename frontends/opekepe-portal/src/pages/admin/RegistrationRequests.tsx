import { useState } from 'react'
import { CheckCircle, XCircle, FileText } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Alert } from '../../components/ui/Alert'
import { Table, TableContainer, type Column } from '../../components/ui/Table'
import { Input } from '../../components/ui/Input'
import { Modal } from '../../components/ui/Modal'
import {
  useRegistrationRequests,
  useApproveRegistration,
  useRejectRegistration,
  fetchDiplomaBlob,
} from '../../api/admin'
import type { RegistrationRequest } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(iso))
}

const COLUMNS: Column<RegistrationRequest>[] = [
  {
    key: 'afm',
    header: 'ΑΦΜ',
    render: (r) => <span className="font-mono text-sm">{r.afm}</span>,
  },
  {
    key: 'fullName',
    header: 'Ονοματεπώνυμο',
    render: (r) => <span className="font-medium text-sm">{r.fullName}</span>,
  },
  {
    key: 'email',
    header: 'Email',
    render: (r) => <span className="text-xs text-gray-500">{r.email}</span>,
  },
  {
    key: 'category',
    header: 'Κατηγορία',
    render: (r) => <span className="text-xs">{r.category}</span>,
  },
  {
    key: 'createdAt',
    header: 'Υποβολή',
    render: (r) => <span className="text-xs">{formatDate(r.createdAt)}</span>,
  },
]

export default function RegistrationRequests() {
  const { data: requests, isLoading, refetch } = useRegistrationRequests('pending_review')
  const approveMutation = useApproveRegistration()
  const rejectMutation = useRejectRegistration()
  const [rejectId, setRejectId] = useState<string | null>(null)
  const [rejectReason, setRejectReason] = useState('')
  const [actionError, setActionError] = useState('')
  const [diplomaUrl, setDiplomaUrl] = useState<string | null>(null)
  const [diplomaLoading, setDiplomaLoading] = useState<string | null>(null)

  const openDiploma = async (id: string) => {
    setActionError('')
    setDiplomaLoading(id)
    try {
      setDiplomaUrl(await fetchDiplomaBlob(id))
    } catch {
      setActionError('Αποτυχία φόρτωσης πτυχίου')
    } finally {
      setDiplomaLoading(null)
    }
  }
  const closeDiploma = () => {
    if (diplomaUrl) URL.revokeObjectURL(diplomaUrl)
    setDiplomaUrl(null)
  }

  const handleApprove = async (id: string) => {
    setActionError('')
    try {
      await approveMutation.mutateAsync(id)
      await refetch()
    } catch (e) {
      setActionError(e instanceof Error ? e.message : 'Αποτυχία έγκρισης')
    }
  }

  const handleReject = async () => {
    if (!rejectId) return
    setActionError('')
    try {
      await rejectMutation.mutateAsync({ id: rejectId, reason: rejectReason || 'Απόρριψη από υπάλληλο' })
      setRejectId(null)
      setRejectReason('')
      await refetch()
    } catch (e) {
      setActionError(e instanceof Error ? e.message : 'Αποτυχία απόρριψης')
    }
  }

  if (isLoading) {
    return (
      <OrgLayout orgId="opekepe" pageTitle="Αιτήσεις Εγγραφής">
        <PageSpinner />
      </OrgLayout>
    )
  }

  return (
    <OrgLayout orgId="opekepe" pageTitle="Αιτήσεις Εγγραφής Αγροτών">
      <div className="space-y-6 max-w-6xl mx-auto">
        {actionError && (
          <Alert variant="error" onClose={() => setActionError('')}>
            {actionError}
          </Alert>
        )}

        <Card header={<CardHeader title="Εκκρεμείς αιτήσεις" subtitle="Απαιτείται έγκριση υπαλλήλου (φορολογικός έλεγχος ή έλεγχος πτυχίου νέου γεωργού)" />}>
          <TableContainer total={requests?.length} showing={requests?.length}>
            <Table
              columns={[
                ...COLUMNS,
                {
                  key: 'diploma',
                  header: 'Πτυχίο',
                  render: (r) =>
                    r.degreeIpfsCid ? (
                      <div className="flex items-center gap-2">
                        <span
                          className="font-mono text-[11px] text-gray-400"
                          title={r.degreeIpfsCid}
                        >
                          {r.degreeIpfsCid.slice(0, 8)}…{r.degreeIpfsCid.slice(-4)}
                        </span>
                        <Button
                          size="sm"
                          variant="secondary"
                          icon={<FileText size={14} />}
                          loading={diplomaLoading === r.id}
                          onClick={(e) => {
                            e.stopPropagation()
                            openDiploma(r.id)
                          }}
                        >
                          Προβολή
                        </Button>
                      </div>
                    ) : (
                      <span className="text-xs text-gray-400">—</span>
                    ),
                },
                {
                  key: 'actions',
                  header: 'Ενέργειες',
                  render: (r) => (
                    <div className="flex gap-2">
                      <Button
                        size="sm"
                        orgColor="#2E7D32"
                        icon={<CheckCircle size={14} />}
                        loading={approveMutation.isPending}
                        onClick={(e) => {
                          e.stopPropagation()
                          handleApprove(r.id)
                        }}
                      >
                        Έγκριση
                      </Button>
                      <Button
                        size="sm"
                        variant="danger"
                        icon={<XCircle size={14} />}
                        onClick={(e) => {
                          e.stopPropagation()
                          setRejectId(r.id)
                        }}
                      >
                        Απόρριψη
                      </Button>
                    </div>
                  ),
                },
              ]}
              rows={requests ?? []}
              keyExtractor={(r) => r.id}
              emptyMessage="Δεν υπάρχουν εκκρεμείς αιτήσεις εγγραφής"
            />
          </TableContainer>
        </Card>

        <Alert variant="info">
          Μετά την έγκριση, ο αγρότης λαμβάνει email (Mailpit :8025) με link{' '}
          <code className="text-xs">/enroll?afm=...</code> και τον κωδικό εγγραφής σε plaintext.
        </Alert>
      </div>

      <Modal
        open={!!rejectId}
        onClose={() => setRejectId(null)}
        title="Απόρριψη αίτησης"
      >
        <div className="space-y-4">
          <Input
            label="Λόγος απόρριψης"
            value={rejectReason}
            onChange={(e) => setRejectReason(e.target.value)}
            placeholder="π.χ. Μη έγκυρα φορολογικά στοιχεία"
          />
          <div className="flex gap-2 justify-end">
            <Button variant="secondary" onClick={() => setRejectId(null)}>Ακύρωση</Button>
            <Button variant="danger" loading={rejectMutation.isPending} onClick={handleReject}>
              Απόρριψη
            </Button>
          </div>
        </div>
      </Modal>

      <Modal open={!!diplomaUrl} onClose={closeDiploma} title="Πτυχίο νέου γεωργού">
        {diplomaUrl && (
          <object
            data={diplomaUrl}
            type="application/pdf"
            className="h-[70vh] w-full rounded-md border border-gray-200"
          >
            <p className="text-sm text-gray-500">
              Δεν είναι δυνατή η ενσωματωμένη προεπισκόπηση.{' '}
              <a
                href={diplomaUrl}
                target="_blank"
                rel="noreferrer"
                className="text-brand underline"
              >
                Άνοιγμα σε νέα καρτέλα
              </a>
            </p>
          </object>
        )}
      </Modal>
    </OrgLayout>
  )
}

import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Users, UserCheck, UserX, Search } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Input } from '../../components/ui/Input'
import { Table, type Column } from '../../components/ui/Table'
import { Badge } from '../../components/ui/Badge'
import { useAllFarmers } from '../../api/admin'
import type { Farmer } from '../../types'
import { PageSpinner } from '../../components/ui/Spinner'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(iso))
}

const COLUMNS: Column<Farmer>[] = [
  {
    key: 'farmerId',
    header: 'Κωδικός',
    render: (r) => <span className="font-mono text-xs text-gray-500">{r.farmerId}</span>,
  },
  {
    key: 'name',
    header: 'Ονοματεπώνυμο',
    render: (r) => (
      <div>
        <p className="font-semibold text-sm text-gray-900">{r.firstName} {r.lastName}</p>
        <p className="text-xs text-gray-400">ΑΦΜ: {r.afm}</p>
      </div>
    ),
  },
  {
    key: 'category',
    header: 'Κατηγορία',
    render: (r) => (
      <Badge variant={r.category === 'YOUNG' ? 'teal' : 'blue'}>
        {r.category === 'YOUNG' ? 'Νέος Αγρότης' : 'Επαγγελματίας'}
      </Badge>
    ),
  },
  {
    key: 'email',
    header: 'Email',
    render: (r) => <span className="text-xs text-gray-600">{r.email}</span>,
  },
  {
    key: 'phone',
    header: 'Τηλέφωνο',
    render: (r) => <span className="text-xs text-gray-600">{r.phone}</span>,
  },
  {
    key: 'registrationDate',
    header: 'Εγγραφή',
    render: (r) => <span className="text-xs">{formatDate(r.registrationDate)}</span>,
  },
  {
    key: 'isActive',
    header: 'Κατάσταση',
    render: (r) => (
      <Badge variant={r.isActive ? 'green' : 'red'}>
        {r.isActive ? 'Ενεργός' : 'Ανενεργός'}
      </Badge>
    ),
  },
]

export default function FarmersList() {
  const navigate = useNavigate()
  const { data: farmers, isLoading } = useAllFarmers()
  const [search, setSearch] = useState('')

  if (isLoading) return (
    <OrgLayout orgId="opekepe" pageTitle="Μητρώο Αγροτών">
      <PageSpinner />
    </OrgLayout>
  )

  const all = farmers ?? []
  const filtered = search
    ? all.filter((f) =>
        `${f.firstName} ${f.lastName} ${f.afm} ${f.farmerId}`.toLowerCase().includes(search.toLowerCase())
      )
    : all

  const activeCount = all.filter((f) => f.isActive).length
  const youngCount = all.filter((f) => f.category === 'YOUNG').length

  return (
    <OrgLayout orgId="opekepe" pageTitle="Μητρώο Αγροτών" breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/admin' }, { label: 'Αγρότες' }]}>
      <div className="space-y-6 max-w-7xl mx-auto">
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Σύνολο Αγροτών" value={all.length} icon={<Users size={18} />} color="#2E7D32" />
          <Stat label="Ενεργοί" value={activeCount} icon={<UserCheck size={18} />} color="#2E7D32" />
          <Stat label="Ανενεργοί" value={all.length - activeCount} icon={<UserX size={18} />} color="#C62828" />
          <Stat label="Νέοι Αγρότες" value={youngCount} icon={<Users size={18} />} color="#00695C" />
        </div>

        <Card
          header={
            <CardHeader
              title="Μητρώο Αγροτών ΟΠΕΚΕΠΕ"
              subtitle={`${filtered.length} από ${all.length} αγρότες`}
              action={
                <div className="w-56">
                  <Input
                    placeholder="Αναζήτηση..."
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    leftIcon={<Search size={14} />}
                  />
                </div>
              }
            />
          }
          padding="none"
        >
          <Table
            columns={COLUMNS}
            rows={filtered}
            keyExtractor={(r) => r.farmerId}
            emptyMessage="Δεν βρέθηκαν αγρότες"
            loading={isLoading}
            onRowClick={(r) => navigate(`/admin/farmers/${r.farmerId}`)}
          />
        </Card>
      </div>
    </OrgLayout>
  )
}

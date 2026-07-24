import { Activity, Shield, Hash, Check } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Badge } from '../../components/ui/Badge'
import { useTransactions } from '../../api/admin'

function formatDate(iso: string) {
  return new Intl.DateTimeFormat('el-GR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(new Date(iso))
}
function truncateTx(txId: string) {
  return `${txId.slice(0, 12)}...${txId.slice(-8)}`
}

const ORG_LABEL: Record<string, string> = {
  opekepe: 'ΟΠΕΚΕΠΕ', aade: 'ΑΑΔΕ', regional: 'Περιφέρεια', ministry: 'ΥΠ.Α.Α.Τ.', bank: 'ΕΤΕ',
}
const ORG_COLOR: Record<string, 'green' | 'blue' | 'teal' | 'purple' | 'orange'> = {
  opekepe: 'green', aade: 'blue', regional: 'teal', ministry: 'purple', bank: 'orange',
}

export default function ObserverTransactions() {
  // Real blockchain transaction log (GET /api/transactions) — every row is a real
  // committed txId + timestamp walked from the on-chain application history.
  const { data: txs = [], isLoading } = useTransactions()
  const sortedTx = [...txs].sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime())

  const orgCounts = sortedTx.reduce((acc, tx) => {
    acc[tx.org] = (acc[tx.org] ?? 0) + 1; return acc
  }, {} as Record<string, number>)

  return (
    <OrgLayout orgId="observer" pageTitle="Blockchain Transaction Log"
      breadcrumb={[{ label: 'Επισκόπηση', path: '/observer' }, { label: 'Συναλλαγές' }]}>
      <div className="space-y-6 max-w-6xl mx-auto">

        <Alert variant="info" title="Hyperledger Fabric Ledger — Read-Only Access">
          Πλήρης πρόσβαση στο transaction log του subsidychannel.
          Κάθε εγγραφή είναι κρυπτογραφικά υπογεγραμμένη και αναλλοίωτη (immutable).
        </Alert>

        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Συνολικά Transactions" value={sortedTx.length} icon={<Activity size={18} />} color="#003399" />
          <Stat label="Οργανισμοί" value={Object.keys(orgCounts).length} icon={<Shield size={18} />} color="#003399" />
          <Stat label="Τελευταία Εγγραφή" value={sortedTx.length ? formatDate(sortedTx[0].timestamp) : '—'} icon={<Hash size={18} />} color="#2E7D32" />
          <Stat label="Channel" value="subsidychannel" icon={<Activity size={18} />} color="#003399" />
        </div>

        {/* Org distribution */}
        <Card header={<CardHeader title="Κατανομή Transactions ανά Οργανισμό" />}>
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
            {Object.entries(orgCounts).map(([org, count]) => (
              <div key={org} className="text-center p-3 bg-gray-50 rounded-xl border border-gray-200">
                <p className="text-2xl font-bold text-gray-900">{count}</p>
                <p className="text-xs text-gray-500 mt-0.5">{ORG_LABEL[org] ?? org}</p>
              </div>
            ))}
          </div>
        </Card>

        {/* Transaction log */}
        <Card header={<CardHeader title="Transaction Log — subsidychannel" subtitle="Τελευταίες blockchain εγγραφές" />}>
          <div className="overflow-x-auto">
            <table className="min-w-full text-xs">
              <thead>
                <tr className="border-b border-gray-200 bg-gray-50">
                  {['#', 'Tx Hash', 'Event', 'Org', 'Timestamp', 'Status'].map((h) => (
                    <th key={h} className="text-left px-3 py-2.5 font-semibold text-gray-500 whitespace-nowrap">{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {sortedTx.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-3 py-8 text-center text-gray-400">
                      {isLoading ? 'Φόρτωση συναλλαγών από το ledger…' : 'Καμία συναλλαγή στο ledger ακόμη.'}
                    </td>
                  </tr>
                ) : sortedTx.map((tx, i) => (
                  <tr key={tx.txId + i} className="hover:bg-gray-50">
                    <td className="px-3 py-2.5 font-mono text-gray-400">{(sortedTx.length - i).toString().padStart(3, '0')}</td>
                    <td className="px-3 py-2.5">
                      <span className="font-mono text-blue-700 hover:text-blue-900 cursor-pointer">
                        {truncateTx(tx.txId)}
                      </span>
                    </td>
                    <td className="px-3 py-2.5 text-gray-700 font-medium whitespace-nowrap">{tx.event}</td>
                    <td className="px-3 py-2.5">
                      <Badge variant={ORG_COLOR[tx.org] ?? 'gray'} size="sm">
                        {ORG_LABEL[tx.org] ?? tx.org}
                      </Badge>
                    </td>
                    <td className="px-3 py-2.5 text-gray-500 whitespace-nowrap">{formatDate(tx.timestamp)}</td>
                    <td className="px-3 py-2.5">
                      <span className="inline-flex items-center gap-1 text-xs text-green-700 bg-green-100 px-1.5 py-0.5 rounded-full font-medium">
                        <Check size={11} className="shrink-0" /> Έγκυρη
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </div>
    </OrgLayout>
  )
}

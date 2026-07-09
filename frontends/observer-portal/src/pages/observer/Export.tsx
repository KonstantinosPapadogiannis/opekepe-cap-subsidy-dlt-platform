import { Download, FileText, Database, Shield, AlertTriangle } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { useAllApplications, useAllFarmers } from '../../api/admin'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

const EXPORT_FORMATS = [
  {
    id: 'csv-applications',
    title: 'Αιτήσεις ΕΑΕ 2025 (CSV)',
    format: 'CSV',
    desc: 'Πλήρη στοιχεία αιτήσεων: applicationId, farmerId, ΑΦΜ, Ha, ποσά, καταστάσεις.',
    icon: <FileText size={22} className="text-green-700" />,
    regulation: 'Καν. (ΕΕ) 2021/2116, Άρθρο 69',
    size: '~12 KB',
  },
  {
    id: 'json-blockchain',
    title: 'Blockchain Audit Trail (JSON)',
    format: 'JSON',
    desc: 'Πλήρες transaction log: tx hashes, events, timestamps, org signatures.',
    icon: <Database size={22} className="text-blue-700" />,
    regulation: 'IACS Regulation (EU) 2022/1172',
    size: '~8 KB',
  },
  {
    id: 'xml-iacs',
    title: 'IACS Report (XML)',
    format: 'XML',
    desc: 'Τυποποιημένη αναφορά IACS για υποβολή στη Γενική Διεύθυνση Γεωργίας (DG AGRI).',
    icon: <Shield size={22} className="text-purple-700" />,
    regulation: 'Commission Implementing Regulation (EU) 2022/1173',
    size: '~18 KB',
  },
  {
    id: 'pdf-annual',
    title: 'Ετήσια Έκθεση ΚΑΠ (PDF)',
    format: 'PDF',
    desc: 'Συγκεντρωτική ετήσια έκθεση επιδοτήσεων για την Ευρωπαϊκή Επιτροπή.',
    icon: <FileText size={22} className="text-red-700" />,
    regulation: 'Καν. (ΕΕ) 2021/2115, Άρθρο 134',
    size: '~45 KB',
  },
  {
    id: 'csv-payments',
    title: 'Εκτελεσμένες Πληρωμές (CSV)',
    format: 'CSV',
    desc: 'Αρχείο πληρωμών: IBAN (masked), ποσά, ημερομηνίες, αριθμοί αναφοράς τράπεζας.',
    icon: <FileText size={22} className="text-orange-700" />,
    regulation: 'EAGF Financial Regulation',
    size: '~6 KB',
  },
  {
    id: 'csv-farmers',
    title: 'Μητρώο Αγροτών (CSV)',
    format: 'CSV',
    desc: 'Ανωνυμοποιημένα δεδομένα αγροτών (χωρίς IBAN/ΑΦΜ) για στατιστικούς σκοπούς.',
    icon: <FileText size={22} className="text-teal-700" />,
    regulation: 'GDPR Art. 5 / Pseudonymisation',
    size: '~4 KB',
  },
]

export default function ObserverExport() {
  const { data: applications } = useAllApplications()
  const { data: farmers } = useAllFarmers()

  const totalDisbursed = (applications ?? [])
    .filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0)

  const handleExport = (id: string, format: string) => {
    alert(`Demo: Εξαγωγή "${id}" σε μορφή ${format}.\nΣε παραγωγικό σύστημα, τα δεδομένα θα ληφθούν κρυπτογραφημένα.`)
  }

  return (
    <OrgLayout orgId="observer" pageTitle="Εξαγωγή Δεδομένων ΚΑΠ"
      breadcrumb={[{ label: 'Επισκόπηση', path: '/observer' }, { label: 'Εξαγωγή' }]}>
      <div className="space-y-6 max-w-5xl mx-auto">

        <Alert variant="info" title="Εξαγωγή Δεδομένων — Ευρωπαϊκή Επιτροπή">
          Τα δεδομένα εξάγονται κρυπτογραφημένα (AES-256) και διαβιβάζονται
          αποκλειστικά σε εξουσιοδοτημένες αρχές της ΕΕ. Όλες οι εξαγωγές καταγράφονται
          στο audit log του blockchain.
        </Alert>

        {/* Summary stats for export */}
        <Card header={<CardHeader title="Στοιχεία Εξαγωγής" subtitle={`Snapshot: ${new Date().toLocaleDateString('el-GR')}`} />}>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-center">
            {[
              { label: 'Αιτήσεις', value: (applications ?? []).length.toString() },
              { label: 'Αγρότες', value: (farmers ?? []).length.toString() },
              { label: 'Εκταμιεύτηκαν', value: formatCurrency(totalDisbursed) },
              { label: 'Χρονική Περίοδος', value: '2024–2025' },
            ].map(({ label, value }) => (
              <div key={label} className="bg-blue-50 border border-blue-100 rounded-xl p-3">
                <p className="text-lg font-bold text-blue-900">{value}</p>
                <p className="text-xs text-blue-500 mt-0.5">{label}</p>
              </div>
            ))}
          </div>
        </Card>

        {/* Export formats */}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {EXPORT_FORMATS.map(({ id, title, format, desc, icon, regulation, size }) => (
            <Card key={id}>
              <div className="flex items-start gap-4">
                <div className="w-12 h-12 rounded-xl bg-gray-50 border border-gray-100 flex items-center justify-center shrink-0">
                  {icon}
                </div>
                <div className="flex-1 min-w-0">
                  <p className="font-bold text-gray-900 text-sm">{title}</p>
                  <p className="text-xs text-gray-500 mt-1 leading-relaxed">{desc}</p>
                  <p className="text-xs text-gray-400 mt-1.5">
                    <strong>Βάση:</strong> {regulation}
                  </p>
                  <p className="text-xs text-gray-400">
                    <strong>Μέγεθος:</strong> {size}
                  </p>
                  <Button
                    variant="secondary"
                    size="sm"
                    icon={<Download size={13} />}
                    className="mt-3"
                    onClick={() => handleExport(id, format)}
                  >
                    Λήψη {format}
                  </Button>
                </div>
              </div>
            </Card>
          ))}
        </div>

        <Alert variant="warning" title="Σημείωση Ασφαλείας & GDPR">
          <div className="flex items-start gap-2">
            <AlertTriangle size={14} className="text-yellow-600 shrink-0 mt-0.5" />
            <p className="text-sm">
              Τα δεδομένα αυτά αφορούν <strong>ακαδημαϊκό demo σύστημα</strong>.
              Σε παραγωγικό περιβάλλον, η εξαγωγή απαιτεί διπλή αυθεντικοποίηση (2FA)
              και καταγράφεται στο GDPR audit log σύμφωνα με τον Κανονισμό (ΕΕ) 2016/679.
            </p>
          </div>
        </Alert>
      </div>
    </OrgLayout>
  )
}

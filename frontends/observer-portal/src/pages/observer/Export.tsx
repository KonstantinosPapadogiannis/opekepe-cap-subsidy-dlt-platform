import { Download, FileText, Database, Code, Printer } from 'lucide-react'
import type { ReactNode } from 'react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Alert } from '../../components/ui/Alert'
import { Button } from '../../components/ui/Button'
import { useAllApplications, useAllFarmers, useTransactions } from '../../api/admin'
import {
  exportApplicationsCSV,
  exportPaymentsCSV,
  exportFarmersCSV,
  exportAuditJSON,
  exportIACSXML,
  exportAnnualPDF,
} from '../../lib/exporters'

function formatCurrency(n: number) {
  return new Intl.NumberFormat('el-GR', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 }).format(n)
}

interface ExportDef {
  id: string
  title: string
  format: string
  desc: string
  icon: ReactNode
  regulation: string
}

const EXPORT_FORMATS: ExportDef[] = [
  {
    id: 'csv-applications',
    title: 'Αιτήσεις ΕΑΕ (CSV)',
    format: 'CSV',
    desc: 'Πλήρη στοιχεία αιτήσεων: Application ID, ΑΦΜ, δικαιούχος, καθεστώτα, εκτάρια, ποσά, κατάσταση.',
    icon: <FileText size={20} />,
    regulation: 'Καν. (ΕΕ) 2021/2116, Άρθρο 69',
  },
  {
    id: 'json-blockchain',
    title: 'Ίχνος Ελέγχου Μητρώου (JSON)',
    format: 'JSON',
    desc: 'Πλήρες transaction log: tx hashes, γεγονότα, χρονοσημάνσεις, οργανισμός υπογραφής.',
    icon: <Database size={20} />,
    regulation: 'IACS Regulation (EU) 2022/1172',
  },
  {
    id: 'xml-iacs',
    title: 'Αναφορά IACS (XML)',
    format: 'XML',
    desc: 'Τυποποιημένη αναφορά IACS για υποβολή στη Γενική Διεύθυνση Γεωργίας (DG AGRI).',
    icon: <Code size={20} />,
    regulation: 'Commission Implementing Regulation (EU) 2022/1173',
  },
  {
    id: 'pdf-annual',
    title: 'Ετήσια Έκθεση ΚΑΠ (PDF)',
    format: 'PDF',
    desc: 'Συγκεντρωτική ετήσια έκθεση επιδοτήσεων — άνοιγμα σε εκτυπώσιμη μορφή A4.',
    icon: <Printer size={20} />,
    regulation: 'Καν. (ΕΕ) 2021/2115, Άρθρο 134',
  },
  {
    id: 'csv-payments',
    title: 'Εκτελεσμένες Πληρωμές (CSV)',
    format: 'CSV',
    desc: 'Αρχείο πληρωμών: ποσά, καταστάσεις, αριθμοί αναφοράς τράπεζας, IBAN (masked).',
    icon: <FileText size={20} />,
    regulation: 'EAGF Financial Regulation',
  },
  {
    id: 'csv-farmers',
    title: 'Μητρώο Δικαιούχων (CSV)',
    format: 'CSV',
    desc: 'Ψευδωνυμοποιημένα δεδομένα δικαιούχων (χωρίς ΑΦΜ/IBAN) για στατιστικούς σκοπούς.',
    icon: <FileText size={20} />,
    regulation: 'ΓΚΠΔ Άρθρο 5 / Pseudonymisation',
  },
]

export default function ObserverExport() {
  const { data: applications } = useAllApplications()
  const { data: farmers } = useAllFarmers()
  const { data: transactions = [] } = useTransactions()

  const apps = applications ?? []
  const fs = farmers ?? []
  const totalDisbursed = apps
    .filter((a) => a.status === 'PAYMENT_COMPLETED')
    .reduce((s, a) => s + (a.netAmount ?? 0), 0)

  const run: Record<string, () => void> = {
    'csv-applications': () => exportApplicationsCSV(apps),
    'json-blockchain': () => exportAuditJSON(transactions),
    'xml-iacs': () => exportIACSXML(apps),
    'pdf-annual': () => exportAnnualPDF(apps, fs),
    'csv-payments': () => exportPaymentsCSV(apps, fs),
    'csv-farmers': () => exportFarmersCSV(fs),
  }

  const summary = [
    { label: 'Αιτήσεις', value: apps.length.toString() },
    { label: 'Δικαιούχοι', value: fs.length.toString() },
    { label: 'Εκταμιεύτηκαν', value: formatCurrency(totalDisbursed) },
    { label: 'Συναλλαγές', value: transactions.length.toString() },
  ]

  return (
    <OrgLayout orgId="observer" pageTitle="Εξαγωγή Δεδομένων ΚΑΠ"
      breadcrumb={[{ label: 'Επισκόπηση', path: '/observer' }, { label: 'Εξαγωγή' }]}>
      <div className="space-y-6 max-w-5xl mx-auto">

        <Alert variant="info" title="Εξαγωγή Δεδομένων — Ευρωπαϊκή Επιτροπή">
          Τα αρχεία παράγονται από το ζωντανό μητρώο (Hyperledger Fabric) και φέρουν χρονοσήμανση
          και αναφορά μητρώου. Η εξαγωγή γίνεται μόνο ανάγνωσης· η πρόσβαση καταγράφεται.
        </Alert>

        {/* Snapshot summary */}
        <Card header={<CardHeader title="Στοιχεία Εξαγωγής" subtitle={`Στιγμιότυπο: ${new Date().toLocaleString('el-GR')}`} />}>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-center">
            {summary.map(({ label, value }) => (
              <div key={label} className="rounded-xl border border-gray-200 bg-white p-3">
                <p className="text-lg font-bold text-gray-900 tabular-nums">{value}</p>
                <p className="text-xs text-gray-500 mt-0.5">{label}</p>
              </div>
            ))}
          </div>
        </Card>

        {/* Export formats */}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {EXPORT_FORMATS.map(({ id, title, format, desc, icon, regulation }) => (
            <Card key={id}>
              <div className="flex items-start gap-4">
                <div
                  className="w-12 h-12 rounded-xl bg-gray-50 border border-gray-200 flex items-center justify-center shrink-0"
                  style={{ color: '#003399' }}
                >
                  {icon}
                </div>
                <div className="flex-1 min-w-0">
                  <p className="font-bold text-gray-900 text-sm">{title}</p>
                  <p className="text-xs text-gray-500 mt-1 leading-relaxed">{desc}</p>
                  <p className="text-xs text-gray-400 mt-1.5">
                    <strong>Νομική βάση:</strong> {regulation}
                  </p>
                  <Button
                    variant="secondary"
                    size="sm"
                    icon={<Download size={13} />}
                    className="mt-3"
                    disabled={apps.length === 0 && fs.length === 0}
                    onClick={() => run[id]?.()}
                  >
                    Λήψη {format}
                  </Button>
                </div>
              </div>
            </Card>
          ))}
        </div>

        <Alert variant="warning" title="Προστασία Δεδομένων (ΓΚΠΔ)">
          Τα αρχεία CSV/JSON/XML περιέχουν δεδομένα δικαιούχων· τα προσωπικά αναγνωριστικά (IBAN)
          εμφανίζονται masked και το μητρώο δικαιούχων εξάγεται ψευδωνυμοποιημένο. Η διαβίβαση σε
          τρίτους διέπεται από τον Κανονισμό (ΕΕ) 2016/679 (ΓΚΠΔ) και καταγράφεται στο audit log.
        </Alert>
      </div>
    </OrgLayout>
  )
}

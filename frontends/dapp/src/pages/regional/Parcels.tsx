import { Map, MapPin, Search } from 'lucide-react'
import { useState } from 'react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Input } from '../../components/ui/Input'
import { Table, type Column } from '../../components/ui/Table'
import { Badge } from '../../components/ui/Badge'

interface Parcel {
  parcelId: string
  farmerId: string
  farmerName: string
  hectares: number
  landType: string
  municipality: string
  prefecture: string
  lat: number
  lng: number
  verified: boolean
}

const MOCK_ALL_PARCELS: Parcel[] = [
  { parcelId: 'GR-EUB-001-A', farmerId: 'FARMER-001', farmerName: 'Γεώργιος Παπαδόπουλος', hectares: 12.5, landType: 'Αρόσιμη', municipality: 'Χαλκίδα', prefecture: 'Εύβοια', lat: 38.46, lng: 23.60, verified: true },
  { parcelId: 'GR-EUB-001-B', farmerId: 'FARMER-001', farmerName: 'Γεώργιος Παπαδόπουλος', hectares: 8.2, landType: 'Ελαιώνας', municipality: 'Ιστιαία', prefecture: 'Εύβοια', lat: 38.95, lng: 23.16, verified: true },
  { parcelId: 'GR-EUB-001-C', farmerId: 'FARMER-001', farmerName: 'Γεώργιος Παπαδόπουλος', hectares: 24.8, landType: 'Αρόσιμη', municipality: 'Κύμη', prefecture: 'Εύβοια', lat: 38.63, lng: 24.10, verified: true },
  { parcelId: 'GR-BOI-002-A', farmerId: 'FARMER-002', farmerName: 'Μαρία Κωνσταντίνου', hectares: 15.3, landType: 'Αρόσιμη', municipality: 'Λιβαδειά', prefecture: 'Βοιωτία', lat: 38.43, lng: 22.87, verified: true },
  { parcelId: 'GR-BOI-002-B', farmerId: 'FARMER-002', farmerName: 'Μαρία Κωνσταντίνου', hectares: 7.5, landType: 'Βοσκότοπος', municipality: 'Θήβα', prefecture: 'Βοιωτία', lat: 38.31, lng: 23.32, verified: false },
  { parcelId: 'GR-FTH-003-A', farmerId: 'FARMER-003', farmerName: 'Νίκος Αλεξίου', hectares: 35.1, landType: 'Αρόσιμη', municipality: 'Λαμία', prefecture: 'Φθιώτιδα', lat: 38.90, lng: 22.43, verified: true },
  { parcelId: 'GR-FTH-003-B', farmerId: 'FARMER-003', farmerName: 'Νίκος Αλεξίου', hectares: 22.4, landType: 'Αγρανάπαυση', municipality: 'Άμφισσα', prefecture: 'Φωκίδα', lat: 38.52, lng: 22.37, verified: true },
  { parcelId: 'GR-ATT-004-A', farmerId: 'FARMER-004', farmerName: 'Ελένη Δημητρίου', hectares: 18.7, landType: 'Μόνιμες Καλλιέργειες', municipality: 'Ελευσίνα', prefecture: 'Αττική', lat: 38.04, lng: 23.54, verified: false },
  { parcelId: 'GR-KOR-005-A', farmerId: 'FARMER-005', farmerName: 'Κώστας Ιωάννου', hectares: 9.8, landType: 'Αρόσιμη', municipality: 'Κόρινθος', prefecture: 'Κορινθία', lat: 37.94, lng: 22.93, verified: true },
  { parcelId: 'GR-ARG-007-A', farmerId: 'FARMER-007', farmerName: 'Άννα Χριστοδούλου', hectares: 14.2, landType: 'Βοσκότοπος', municipality: 'Ναύπλιο', prefecture: 'Αργολίδα', lat: 37.57, lng: 22.80, verified: true },
  { parcelId: 'GR-ARG-007-B', farmerId: 'FARMER-007', farmerName: 'Άννα Χριστοδούλου', hectares: 13.7, landType: 'Αρόσιμη', municipality: 'Άργος', prefecture: 'Αργολίδα', lat: 37.63, lng: 22.72, verified: true },
]

const LAND_TYPE_COLORS: Record<string, 'green' | 'blue' | 'teal' | 'purple' | 'yellow'> = {
  'Αρόσιμη': 'green',
  'Ελαιώνας': 'teal',
  'Βοσκότοπος': 'yellow',
  'Αγρανάπαυση': 'gray' as 'green',
  'Μόνιμες Καλλιέργειες': 'purple',
}

const COLUMNS: Column<Parcel>[] = [
  { key: 'parcelId', header: 'Κωδικός Τεμαχίου', render: (r) => <span className="font-mono text-xs text-gray-700">{r.parcelId}</span> },
  { key: 'farmerName', header: 'Αγρότης', render: (r) => <div><p className="font-medium text-sm">{r.farmerName}</p><p className="text-xs text-gray-400">{r.farmerId}</p></div> },
  { key: 'hectares', header: 'Εκτάρια', align: 'right', render: (r) => <span className="font-semibold">{r.hectares.toFixed(2)} ha</span> },
  { key: 'landType', header: 'Κατηγορία Γης', render: (r) => <Badge variant={LAND_TYPE_COLORS[r.landType] ?? 'gray'}>{r.landType}</Badge> },
  { key: 'municipality', header: 'Δήμος / Νομός', render: (r) => <div><p className="text-sm">{r.municipality}</p><p className="text-xs text-gray-400">{r.prefecture}</p></div> },
  { key: 'coords', header: 'Συντεταγμένες', render: (r) => <span className="font-mono text-xs text-gray-500">{r.lat.toFixed(3)}°N, {r.lng.toFixed(3)}°E</span> },
  { key: 'verified', header: 'ΛΠΙΣ', render: (r) => <Badge variant={r.verified ? 'green' : 'yellow'}>{r.verified ? 'Επαληθεύτηκε' : 'Εκκρεμεί'}</Badge> },
]

export default function RegionalParcels() {
  const [search, setSearch] = useState('')
  const filtered = search
    ? MOCK_ALL_PARCELS.filter((p) =>
        `${p.parcelId} ${p.farmerName} ${p.municipality} ${p.prefecture}`.toLowerCase().includes(search.toLowerCase()))
    : MOCK_ALL_PARCELS

  const totalHa = MOCK_ALL_PARCELS.reduce((s, p) => s + p.hectares, 0)
  const verifiedCount = MOCK_ALL_PARCELS.filter((p) => p.verified).length

  return (
    <OrgLayout orgId="regional" pageTitle="Βάση Αγροτεμαχίων"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/regional' }, { label: 'Αγροτεμάχια' }]}>
      <div className="space-y-6 max-w-7xl mx-auto">
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Σύνολο Τεμαχίων" value={MOCK_ALL_PARCELS.length} icon={<Map size={18} />} color="#00695C" />
          <Stat label="Συνολικά Εκτάρια" value={`${totalHa.toFixed(1)} ha`} icon={<MapPin size={18} />} color="#00695C" />
          <Stat label="Επαληθευμένα ΛΠΙΣ" value={verifiedCount} icon={<Map size={18} />} color="#2E7D32" />
          <Stat label="Εκκρεμούν" value={MOCK_ALL_PARCELS.length - verifiedCount} icon={<MapPin size={18} />} color="#E65100" />
        </div>

        <Alert variant="info" title="Σύστημα Αναγνώρισης Αγροτεμαχίων (ΛΠΙΣ/GIS)">
          Τα αγροτεμάχια επαληθεύονται μέσω του Συστήματος Αναγνώρισης Αγροτεμαχίων (ΛΠΙΣ) και
          των περιφερειακών αρχείων γης. Η επαλήθευση γίνεται με φωτοερμηνεία και GIS ανάλυση.
        </Alert>

        <Card
          header={
            <CardHeader title="Βάση Αγροτεμαχίων Περιφέρειας" subtitle={`${filtered.length} από ${MOCK_ALL_PARCELS.length} τεμάχια`}
              action={<div className="w-52"><Input placeholder="Αναζήτηση..." value={search} onChange={(e) => setSearch(e.target.value)} leftIcon={<Search size={13} />} /></div>}
            />
          }
          padding="none"
        >
          <Table columns={COLUMNS} rows={filtered} keyExtractor={(r) => r.parcelId} emptyMessage="Δεν βρέθηκαν τεμάχια" />
        </Card>
      </div>
    </OrgLayout>
  )
}

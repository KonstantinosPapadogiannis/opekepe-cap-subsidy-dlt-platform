import { Map as MapIcon, MapPin, Search, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Stat } from '../../components/ui/Stat'
import { Alert } from '../../components/ui/Alert'
import { Input } from '../../components/ui/Input'
import { Table, type Column } from '../../components/ui/Table'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { PageSpinner } from '../../components/ui/Spinner'
import { useRegistryParcels, useAllFarmers } from '../../api/admin'
import type { RegistryParcel } from '../../types'

// Οι κωδικοί κατηγορίας γης όπως τους γράφει το μητρώο, με την ελληνική τους απόδοση.
// Ό,τι δεν αναγνωρίζεται εμφανίζεται ως έχει — δεν επινοούμε κατηγορία.
const LAND_CATEGORIES: Record<string, { label: string; variant: 'green' | 'blue' | 'teal' | 'purple' | 'yellow' | 'gray' }> = {
  ARABLE_RAINFED: { label: 'Αρόσιμη (ξηρική)', variant: 'green' },
  ARABLE_IRRIGATED: { label: 'Αρόσιμη (αρδευόμενη)', variant: 'blue' },
  PERMANENT_CROP: { label: 'Μόνιμες Καλλιέργειες', variant: 'purple' },
  PASTURE: { label: 'Βοσκότοπος', variant: 'yellow' },
  FALLOW: { label: 'Αγρανάπαυση', variant: 'gray' },
}

/** Κεντροειδές του πολυγώνου· οι κορυφές έρχονται ως [lng, lat]. */
function centroid(coords: number[][] | null): { lat: number; lng: number } | null {
  if (!coords || coords.length === 0) return null
  let lng = 0
  let lat = 0
  let n = 0
  for (const p of coords) {
    if (!Array.isArray(p) || p.length < 2) continue
    lng += p[0]
    lat += p[1]
    n++
  }
  return n > 0 ? { lat: lat / n, lng: lng / n } : null
}

const PAGE = 100

export default function RegionalParcels() {
  const { data: parcels, isLoading } = useRegistryParcels()
  const { data: farmers } = useAllFarmers()
  const [search, setSearch] = useState('')
  const [visible, setVisible] = useState(PAGE)

  const rows = useMemo(() => parcels ?? [], [parcels])

  // ΑΦΜ → ονοματεπώνυμο από το μητρώο αγροτών. Το μητρώο γης της Περιφέρειας
  // κρατά τεμάχια και για ΑΦΜ που δεν έχουν εγγραφεί ακόμη ως αγρότες, οπότε
  // εκεί μένει το ΑΦΜ ως αναγνωριστικό.
  const nameByAfm = useMemo(() => {
    const m = new Map<string, string>()
    for (const f of farmers ?? []) {
      const full = `${f.firstName} ${f.lastName}`.trim()
      if (f.afm && full) m.set(f.afm, full)
    }
    return m
  }, [farmers])

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return rows
    return rows.filter((p) =>
      `${p.parcelId} ${p.afm} ${nameByAfm.get(p.afm) ?? ''} ${p.municipality}`.toLowerCase().includes(q),
    )
  }, [rows, search, nameByAfm])

  const totalHa = rows.reduce((s, p) => s + p.eligibleHa, 0)
  const verifiedCount = rows.filter((p) => p.status === 'VERIFIED').length
  const ownerCount = new Set(rows.map((p) => p.afm)).size

  const columns: Column<RegistryParcel>[] = [
    {
      key: 'parcelId',
      header: 'Κωδικός Τεμαχίου',
      render: (r) => <span className="font-mono text-xs text-gray-700">{r.parcelId}</span>,
    },
    {
      key: 'owner',
      header: 'Κάτοχος',
      render: (r) => {
        const name = nameByAfm.get(r.afm)
        return (
          <div>
            <p className="font-medium text-sm">{name ?? `ΑΦΜ ${r.afm}`}</p>
            <p className="text-xs text-gray-400 font-mono">{name ? r.afm : 'εκτός μητρώου αγροτών'}</p>
          </div>
        )
      },
    },
    {
      key: 'eligibleHa',
      header: 'Επιλέξιμα',
      align: 'right',
      render: (r) => <span className="font-semibold">{r.eligibleHa.toFixed(2)} ha</span>,
    },
    {
      key: 'declaredHa',
      header: 'Δηλωμένα ΕΑΕ',
      align: 'right',
      render: (r) =>
        r.declaredHa > 0 ? (
          <span className="text-sm text-gray-700">{r.declaredHa.toFixed(2)} ha</span>
        ) : (
          <span className="text-xs text-gray-400">—</span>
        ),
    },
    {
      key: 'landCategory',
      header: 'Κατηγορία Γης',
      render: (r) => {
        const c = LAND_CATEGORIES[r.landCategory]
        return <Badge variant={c?.variant ?? 'gray'}>{c?.label ?? r.landCategory}</Badge>
      },
    },
    {
      key: 'municipality',
      header: 'Δήμος',
      render: (r) => <span className="text-sm">{r.municipality || '—'}</span>,
    },
    {
      key: 'coords',
      header: 'Συντεταγμένες',
      render: (r) => {
        const c = centroid(r.coordinates)
        if (!c) return <span className="text-xs text-gray-400">χωρίς πολύγωνο</span>
        return (
          <span className="font-mono text-xs text-gray-500" title={`${r.coordinates?.length} κορυφές πολυγώνου`}>
            {c.lat.toFixed(3)}°N, {c.lng.toFixed(3)}°E
          </span>
        )
      },
    },
    {
      key: 'status',
      header: 'ΛΠΙΣ',
      render: (r) =>
        r.overlapDetected ? (
          <Badge variant="red">Επικάλυψη</Badge>
        ) : r.status === 'VERIFIED' ? (
          <Badge variant="green">Επαληθεύτηκε</Badge>
        ) : r.status === 'REJECTED' ? (
          <Badge variant="red">Απορρίφθηκε</Badge>
        ) : (
          <Badge variant="yellow">Εκκρεμεί</Badge>
        ),
    },
  ]

  if (isLoading) {
    return (
      <OrgLayout orgId="regional" pageTitle="Βάση Αγροτεμαχίων">
        <PageSpinner />
      </OrgLayout>
    )
  }

  const shown = filtered.slice(0, visible)

  return (
    <OrgLayout orgId="regional" pageTitle="Βάση Αγροτεμαχίων"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/regional' }, { label: 'Αγροτεμάχια' }]}>
      <div className="space-y-6 max-w-7xl mx-auto">
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <Stat label="Σύνολο Τεμαχίων" value={rows.length} icon={<MapIcon size={18} />} color="#00695C" />
          <Stat label="Επιλέξιμα Εκτάρια" value={`${totalHa.toFixed(1)} ha`} icon={<MapPin size={18} />} color="#00695C" />
          <Stat label="Επαληθευμένα ΛΠΙΣ" value={verifiedCount} icon={<MapIcon size={18} />} color="#2E7D32" />
          <Stat label="Κάτοχοι (ΑΦΜ)" value={ownerCount} icon={<Users size={18} />} color="#00695C" />
        </div>

        <Alert variant="info" title="Σύστημα Αναγνώρισης Αγροτεμαχίων (ΛΠΙΣ/GIS)">
          Τα αγροτεμάχια επαληθεύονται μέσω του Συστήματος Αναγνώρισης Αγροτεμαχίων (ΛΠΙΣ) και
          των περιφερειακών αρχείων γης. Η επαλήθευση γίνεται με φωτοερμηνεία και GIS ανάλυση.
          Ο πίνακας δείχνει το μητρώο της Περιφέρειας, από το οποίο αντλεί στοιχεία κάθε
          έλεγχος γης — τα επιλέξιμα εκτάρια αφορούν την περίοδο ΚΑΠ, τα δηλωμένα την ΕΑΕ.
        </Alert>

        <Card
          header={
            <CardHeader title="Βάση Αγροτεμαχίων Περιφέρειας"
              subtitle={`${filtered.length} από ${rows.length} τεμάχια`}
              action={<div className="w-52"><Input placeholder="Αναζήτηση..." value={search}
                onChange={(e) => { setSearch(e.target.value); setVisible(PAGE) }}
                leftIcon={<Search size={13} />} /></div>}
            />
          }
          padding="none"
        >
          <Table columns={columns} rows={shown} keyExtractor={(r) => `${r.afm}:${r.parcelId}`}
            emptyMessage={rows.length === 0
              ? 'Δεν έχει καταχωρηθεί ακόμη κανένα αγροτεμάχιο στο μητρώο της Περιφέρειας'
              : 'Δεν βρέθηκαν τεμάχια'} />
          {shown.length < filtered.length && (
            <div className="flex items-center justify-center gap-3 p-4 border-t border-gray-100">
              <span className="text-xs text-gray-500">
                Εμφανίζονται {shown.length} από {filtered.length}
              </span>
              <Button variant="secondary" size="sm" onClick={() => setVisible((v) => v + 250)}>
                Εμφάνιση περισσότερων
              </Button>
            </div>
          )}
        </Card>
      </div>
    </OrgLayout>
  )
}

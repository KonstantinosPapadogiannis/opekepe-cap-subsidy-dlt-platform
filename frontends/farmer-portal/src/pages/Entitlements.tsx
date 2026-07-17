import { useNavigate } from 'react-router-dom'
import { MapPin, Sprout, Award, Plus, Coins, Wallet, Clock, FileText, ShieldCheck } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { Stat } from '../components/ui/Stat'
import { VerificationBadge } from '../components/web3/Verification'
import { useAuthStore } from '../store/auth'
import { useEntitlements, useFarmer, hasPendingEntitlementRequest, KAP_PERIOD } from '../api/farmer'
import { PageSpinner } from '../components/ui/Spinner'
import { fmtDateLong, fmtEUR, fmtHa, fmtNum } from '../lib/format'

const BREADCRUMB = [
  { label: 'Επισκόπηση', path: '/dashboard' },
  { label: 'Τα δικαιώματά μου' },
]

interface Parcel {
  atak: string
  municipality: string
  hectares: number
  crop: string
  hash: string
}

/** Συνθέτει εύλογα αγροτεμάχια από τη σύνοψη δικαιωμάτων (mock demo). */
function deriveParcels(totalHa: number): Parcel[] {
  const templates = [
    { municipality: 'Δήμος Τρικκαίων', crop: 'Σκληρό σιτάρι', share: 0.45 },
    { municipality: 'Δήμος Φαρσάλων', crop: 'Βαμβάκι', share: 0.33 },
    { municipality: 'Δήμος Καρδίτσας', crop: 'Ελαιώνας', share: 0.22 },
  ]
  return templates.map((t, i) => ({
    atak: `${(1010001230 + i * 7451).toString()}`,
    municipality: t.municipality,
    hectares: Math.round(totalHa * t.share * 10) / 10,
    crop: t.crop,
    hash: `0x${(i + 3).toString(16)}a7${(9182 + i * 331).toString(16)}f4c…${(4400 + i).toString(16)}`,
  }))
}

/** Στυλιζαρισμένος «χάρτης» αγροτεμαχίου — grid + πολύγωνο (satellite-style). */
function ParcelMap({ seed }: { seed: number }) {
  const pts = [
    [12, 22 + (seed % 4)],
    [70 + (seed % 10), 14],
    [86, 52 - (seed % 6)],
    [58, 84],
    [18, 70 + (seed % 5)],
  ]
    .map((p) => p.join(','))
    .join(' ')
  return (
    <div className="grid-pattern relative h-24 overflow-hidden rounded-xl border border-[var(--border)] bg-white/[0.02]">
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="absolute inset-0 h-full w-full">
        <polygon
          points={pts}
          fill="rgba(16,185,129,0.14)"
          stroke="#34D399"
          strokeWidth="1.2"
          vectorEffect="non-scaling-stroke"
        />
      </svg>
      <span className="absolute right-2 top-2">
        <MapPin size={14} className="text-brand" />
      </span>
    </div>
  )
}

export default function Entitlements() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? 'FARMER-001'
  const { data: entitlements, isLoading } = useEntitlements(effectiveFarmerId)
  const { data: farmer } = useFarmer(effectiveFarmerId)

  if (isLoading)
    return (
      <OrgLayout orgId="farmer" pageTitle="Τα δικαιώματά μου">
        <PageSpinner />
      </OrgLayout>
    )

  if (!entitlements) {
    const pending = hasPendingEntitlementRequest(farmerId)
    // Τα 3 στάδια μέχρι την πρώτη ενίσχυση — για να ξέρει ο αγρότης πού βρίσκεται.
    const steps = [
      {
        icon: FileText,
        title: 'Αίτηση χορήγησης δικαιωμάτων',
        text: 'Δηλώνετε τα επιλέξιμα αγροτεμάχιά σας και υπογράφετε ψηφιακά.',
      },
      {
        icon: ShieldCheck,
        title: 'Έλεγχοι & εθνική κατανομή',
        text: 'ΑΑΔΕ, Περιφέρεια και ΛΠΙΣ επαληθεύουν · το Υπουργείο κατανέμει.',
      },
      {
        icon: Sprout,
        title: 'Έκδοση & ενεργοποίηση με αίτηση ενιαίας ενίσχυσης',
        text: 'Τα δικαιώματα εκδίδονται και ενεργοποιούνται κάθε έτος με την αίτησή σας.',
      },
    ]
    return (
      <OrgLayout orgId="farmer" pageTitle="Τα δικαιώματά μου" breadcrumb={BREADCRUMB}>
        <div className="mx-auto max-w-3xl space-y-6">
          <div>
            <p className="m-0 text-sm text-ink-muted">Περίοδος ΚΑΠ {KAP_PERIOD}</p>
            <h1 className="m-0 mt-1 text-2xl font-bold tracking-tight text-ink">Τα δικαιώματά μου</h1>
          </div>

          <Card>
            <div className="flex items-start gap-4">
              <span
                className={
                  pending
                    ? 'grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-amber/30 bg-amber/10 text-amber'
                    : 'grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-brand/25 bg-brand/10 text-brand'
                }
              >
                {pending ? <Clock size={22} /> : <Award size={22} />}
              </span>
              <div className="min-w-0 flex-1">
                <h2 className="m-0 text-lg font-bold text-ink">
                  {pending ? 'Η αίτηση δικαιωμάτων σας εξετάζεται' : 'Δεν έχουν εκδοθεί δικαιώματα ακόμη'}
                </h2>
                <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                  {pending
                    ? 'Η αίτησή σας βρίσκεται στους διασταυρωτικούς ελέγχους. Μόλις εκδοθούν τα δικαιώματα, θα εμφανιστούν εδώ και θα ενημερωθείτε με email.'
                    : `Τα δικαιώματα ενίσχυσης χορηγούνται μία φορά ανά περίοδο ΚΑΠ, με βάση τις επιλέξιμες εκτάσεις σας — και είναι απαραίτητα για τη Βασική Εισοδηματική Στήριξη (BISS) της Ενιαίας Αίτησης Ενίσχυσης.`}
                </p>
                {!pending && (
                  <div className="mt-4">
                    <Button
                      onClick={() => navigate('/entitlements/request')}
                      icon={<Plus size={16} strokeWidth={2.6} />}
                    >
                      Αίτηση χορήγησης δικαιωμάτων
                    </Button>
                  </div>
                )}
              </div>
            </div>
          </Card>

          <div className="grid gap-5 sm:grid-cols-3">
            {steps.map((s, i) => {
              const Icon = s.icon
              return (
                <div key={s.title} className="glass relative rounded-2xl p-5">
                  <span className="absolute right-4 top-4 font-mono text-sm font-bold text-ink-faint">
                    0{i + 1}
                  </span>
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-chain/25 bg-chain/10 text-chain">
                    <Icon size={18} />
                  </span>
                  <h3 className="mt-4 text-sm font-bold text-ink">{s.title}</h3>
                  <p className="mt-1 text-xs leading-relaxed text-ink-muted">{s.text}</p>
                </div>
              )
            })}
          </div>
        </div>
      </OrgLayout>
    )
  }

  const isYoung = farmer?.category === 'YOUNG'
  const parcels = deriveParcels(entitlements.totalHectares)

  return (
    <OrgLayout orgId="farmer" pageTitle="Τα δικαιώματά μου" breadcrumb={BREADCRUMB}>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="m-0 text-2xl font-bold tracking-tight text-ink">Τα δικαιώματά μου</h1>
            <p className="m-0 mt-1 text-sm text-ink-muted">
              Δικαιώματα ενίσχυσης και αγροτεμάχια — περίοδος ΚΑΠ {entitlements.kapPeriod}.
            </p>
          </div>
          <Button
            variant="secondary"
            onClick={() => navigate('/entitlements/request')}
            icon={<Plus size={16} strokeWidth={2.6} />}
          >
            Αίτηση δικαιωμάτων
          </Button>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          <Stat label="Δικαιώματα" value={fmtNum(entitlements.totalCount)} icon={<Award size={17} />} accent="violet" size="sm" />
          <Stat label="Συνολική έκταση" value={fmtHa(entitlements.totalHectares)} icon={<Sprout size={17} />} accent="emerald" size="sm" />
          <Stat label="Μοναδιαία αξία" value={fmtEUR(entitlements.entitlementValue)} icon={<Coins size={17} />} accent="chain" size="sm" />
          <Stat label="Συνολική αξία" value={fmtEUR(entitlements.totalValue)} icon={<Wallet size={17} />} accent="emerald" size="sm" />
        </div>

        {isYoung && (
          <Alert variant="success" title="Συμπληρωματική στήριξη νέων γεωργών">
            Ως νέος γεωργός λαμβάνετε προσαύξηση <strong>25%</strong> στη μοναδιαία αξία των
            δικαιωμάτων σας.
          </Alert>
        )}

        {/* Parcels */}
        <div>
          <h2 className="mb-3 text-lg font-bold text-ink">Αγροτεμάχια</h2>
          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {parcels.map((p, i) => (
              <Card key={p.atak} interactive>
                <ParcelMap seed={i + 1} />
                <div className="mt-4 flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="m-0 truncate text-sm font-bold text-ink">{p.municipality}</p>
                    <p className="m-0 mt-0.5 text-xs text-ink-muted">{p.crop}</p>
                  </div>
                  <Badge variant="green">{fmtHa(p.hectares)}</Badge>
                </div>
                <dl className="mt-3 space-y-1.5 border-t border-[var(--border)] pt-3 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <dt className="text-ink-muted">ΑΤΑΚ</dt>
                    <dd className="m-0 font-mono text-ink">{p.atak}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt className="text-ink-muted">Καταχώριση</dt>
                    <dd className="m-0 truncate font-mono text-ink-muted" title={p.hash}>
                      {p.hash}
                    </dd>
                  </div>
                </dl>
                <div className="mt-3">
                  <VerificationBadge label="Επαληθευμένο τεμάχιο" tone="emerald" />
                </div>
              </Card>
            ))}
          </div>
        </div>

        {/* Issuance history */}
        <Card header={<CardHeader title="Ιστορικό εκδόσεων δικαιωμάτων" />} padding="none">
          <ul className="m-0 list-none p-0">
            {[
              {
                period: entitlements.kapPeriod,
                count: entitlements.totalCount,
                value: entitlements.totalValue,
                date: entitlements.issuedAt,
                active: true,
              },
              {
                period: '2014–2022',
                count: Math.round(entitlements.totalCount * 0.9),
                value: entitlements.totalValue * 0.85,
                date: '2015-02-01T00:00:00Z',
                active: false,
              },
            ].map((row) => (
              <li
                key={row.period}
                className="flex flex-wrap items-center justify-between gap-4 border-b border-[var(--border)] px-5 py-4 last:border-b-0"
              >
                <div>
                  <p className="m-0 flex items-center gap-2 text-sm font-semibold text-ink">
                    Περίοδος ΚΑΠ {row.period}
                    {row.active && <Badge variant="green">Τρέχουσα</Badge>}
                  </p>
                  <p className="m-0 mt-0.5 text-xs text-ink-muted">Εκδόθηκαν: {fmtDateLong(row.date)}</p>
                </div>
                <div className="text-right">
                  <p className="m-0 font-mono text-sm font-bold text-ink">{fmtNum(row.count)} δικαιώματα</p>
                  <p className="m-0 mt-0.5 font-mono text-xs text-ink-muted">{fmtEUR(row.value)}</p>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </OrgLayout>
  )
}

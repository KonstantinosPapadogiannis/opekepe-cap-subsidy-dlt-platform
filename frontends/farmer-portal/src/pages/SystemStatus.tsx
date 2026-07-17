import { useCallback, useEffect, useState } from 'react'
import {
  Activity,
  Network,
  Database,
  Lock,
  Fingerprint,
  Wifi,
  WifiOff,
  Puzzle,
  RefreshCw,
} from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { Stat } from '../components/ui/Stat'
import { Alert } from '../components/ui/Alert'
import { Badge } from '../components/ui/Badge'
import { wallet } from '../api/wallet'
import { fmtDateTime } from '../lib/format'

const ARCHITECTURE_FACTS = [
  { label: 'Μηχανισμός συναίνεσης', value: 'SmartBFT', icon: Network, accent: 'chain' as const },
  { label: 'Αποθήκευση κατάστασης', value: 'CouchDB', icon: Database, accent: 'emerald' as const },
  { label: 'Κρυπτογράφηση μεταφοράς', value: 'TLS 1.3', icon: Lock, accent: 'violet' as const },
  { label: 'Ψηφιακή ταυτότητα', value: 'X.509', icon: Fingerprint, accent: 'amber' as const },
]

interface DeviceCheck {
  online: boolean
  walletDetected: boolean
  checkedAt: Date
}

function runDeviceCheck(): DeviceCheck {
  return {
    online: typeof navigator !== 'undefined' ? navigator.onLine : true,
    walletDetected: wallet.isInstalled(),
    checkedAt: new Date(),
  }
}

export default function SystemStatus() {
  const [check, setCheck] = useState<DeviceCheck>(() => runDeviceCheck())

  const refresh = useCallback(() => setCheck(runDeviceCheck()), [])

  useEffect(() => {
    window.addEventListener('online', refresh)
    window.addEventListener('offline', refresh)
    return () => {
      window.removeEventListener('online', refresh)
      window.removeEventListener('offline', refresh)
    }
  }, [refresh])

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Κατάσταση συστήματος"
      breadcrumb={[{ label: 'Αρχική', path: '/' }, { label: 'Κατάσταση συστήματος' }]}
    >
      <div className="space-y-8">
        <PageHero
          icon={Activity}
          eyebrow="Η υπηρεσία"
          title="Κατάσταση συστήματος"
          lede="Η υποδομή πίσω από την Πύλη Αγρότη είναι ένα ιδιωτικό δίκτυο Hyperledger Fabric. Εδώ περιγράφουμε την αρχιτεκτονική του και σας δίνουμε έναν πραγματικό, τοπικό έλεγχο της δικής σας σύνδεσης."
          tone="emerald"
        />

        <div>
          <h2 className="text-lg font-bold text-ink">Αρχιτεκτονική δικτύου</h2>
          <p className="mt-1 max-w-3xl text-sm text-ink-muted">
            Σταθερά χαρακτηριστικά της υποδομής — δεν πρόκειται για μετρήσεις σε πραγματικό χρόνο,
            αλλά για τον τρόπο με τον οποίο είναι σχεδιασμένο το δίκτυο.
          </p>
          <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {ARCHITECTURE_FACTS.map((f) => (
              <Stat key={f.label} label={f.label} value={f.value} icon={<f.icon size={18} />} accent={f.accent} />
            ))}
          </div>
        </div>

        <Alert variant="info" title="Ιδιωτικά δεδομένα">
          Στοιχεία ταυτότητας και τραπεζικά στοιχεία δεν είναι ορατά σε ολόκληρο το δίκτυο: τηρούνται
          σε ιδιωτικές συλλογές δεδομένων (Private Data Collections), προσβάσιμες μόνο από τους
          οργανισμούς που εμπλέκονται στη συγκεκριμένη συναλλαγή σας.
        </Alert>

        <div className="glass rounded-2xl p-6 md:p-8">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-lg font-bold text-ink">Έλεγχος από τη συσκευή σας</h2>
              <p className="mt-1 text-sm text-ink-muted">
                Πραγματικές ενδείξεις που υπολογίζονται τοπικά, από τον browser σας αυτή τη στιγμή —
                όχι μέτρηση του δικτύου.
              </p>
            </div>
            <button
              onClick={refresh}
              className="inline-flex items-center gap-2 rounded-lg border border-[var(--border-strong)] bg-white/5 px-3.5 py-2 text-xs font-semibold text-ink transition-colors hover:bg-white/10"
            >
              <RefreshCw size={13} />
              Επανέλεγχος
            </button>
          </div>

          <dl className="mt-5 divide-y divide-[var(--border)] border-t border-[var(--border)]">
            <div className="flex items-center justify-between gap-4 py-3.5">
              <dt className="flex items-center gap-2.5 text-sm text-ink-muted">
                {check.online ? (
                  <Wifi size={16} className="text-brand" />
                ) : (
                  <WifiOff size={16} className="text-rose" />
                )}
                Σύνδεση στο διαδίκτυο
              </dt>
              <dd className="m-0">
                <Badge variant={check.online ? 'green' : 'red'} dot>
                  {check.online ? 'Συνδεδεμένο' : 'Χωρίς σύνδεση'}
                </Badge>
              </dd>
            </div>
            <div className="flex items-center justify-between gap-4 py-3.5">
              <dt className="flex items-center gap-2.5 text-sm text-ink-muted">
                <Puzzle size={16} className={check.walletDetected ? 'text-brand' : 'text-ink-faint'} />
                Επέκταση ΟΠΕΚΕΠΕ Wallet
              </dt>
              <dd className="m-0">
                <Badge variant={check.walletDetected ? 'green' : 'gray'} dot>
                  {check.walletDetected ? 'Εντοπίστηκε' : 'Δεν εντοπίστηκε'}
                </Badge>
              </dd>
            </div>
            <div className="flex items-center justify-between gap-4 py-3.5">
              <dt className="text-sm text-ink-muted">Τελευταίος τοπικός έλεγχος</dt>
              <dd className="m-0 font-mono text-sm text-ink">{fmtDateTime(check.checkedAt)}</dd>
            </div>
          </dl>
        </div>
      </div>
    </OrgLayout>
  )
}

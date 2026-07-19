import { useState } from 'react'
import { CalendarClock, Lock, Unlock, ArrowRight, FileText, ShieldCheck, Timer } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Alert } from '../../components/ui/Alert'
import { Input } from '../../components/ui/Input'
import { PageSpinner } from '../../components/ui/Spinner'
import {
  useEntitlementCampaign,
  useSubsidyCampaign,
  useOpenEntitlementCampaign,
  useForceCloseEntitlementCampaign,
  useOpenSubsidyCampaign,
  useForceCloseSubsidyCampaign,
  KAP_PERIOD,
  CURRENT_YEAR,
  type Campaign,
} from '../../api/admin'

function fmtDeadline(iso: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  return isNaN(d.getTime()) ? '—' : d.toLocaleString('el-GR', { dateStyle: 'long', timeStyle: 'short' })
}

// Human-friendly relative deadline, e.g. «σε 21 ημέρες» / «σε 3 ώρες» / «έληξε».
function relDeadline(iso: string): string {
  const t = new Date(iso).getTime()
  if (isNaN(t)) return ''
  const diff = t - Date.now()
  if (diff <= 0) return 'η προθεσμία έληξε'
  const days = Math.floor(diff / 86400000)
  if (days >= 1) return `σε ${days} ημέρ${days === 1 ? 'α' : 'ες'}`
  const hrs = Math.floor(diff / 3600000)
  if (hrs >= 1) return `σε ${hrs} ώρ${hrs === 1 ? 'α' : 'ες'}`
  return `σε ${Math.max(1, Math.floor(diff / 60000))} λεπτά`
}

interface PanelProps {
  title: string
  subtitle: string
  campaign: Campaign | null
  days: string
  setDays: (v: string) => void
  onOpen: () => void
  onClose: () => void
  opening: boolean
  closing: boolean
}

function CampaignPanel({ title, subtitle, campaign, days, setDays, onOpen, onClose, opening, closing }: PanelProps) {
  const open = campaign?.status === 'OPEN'
  return (
    <Card className={open ? 'ring-1 ring-brand/30' : undefined}>
      <div className="flex flex-col gap-5">
        {/* Header + status */}
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className={'grid h-12 w-12 shrink-0 place-items-center rounded-xl border ' + (open ? 'border-brand/30 bg-brand/10 text-brand' : 'border-ink-muted/20 bg-ink-muted/10 text-ink-muted')}>
              <CalendarClock size={22} />
            </span>
            <div>
              <h2 className="m-0 text-base font-bold text-ink">{title}</h2>
              <p className="m-0 mt-0.5 text-xs text-ink-muted">{subtitle}</p>
            </div>
          </div>
          <span className={'inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-bold ' + (open ? 'border-brand/40 bg-brand/10 text-brand' : 'border-amber/40 bg-amber/10 text-amber')}>
            {open ? <><span className="relative flex h-2 w-2"><span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-brand/60" /><span className="relative inline-flex h-2 w-2 rounded-full bg-brand" /></span>ΑΝΟΙΧΤΗ</> : <><Lock size={12} />ΚΛΕΙΣΤΗ</>}
          </span>
        </div>

        {/* Deadline */}
        <div className="rounded-xl border border-[var(--border)] bg-white/[0.02] px-4 py-3">
          <div className="flex items-center gap-2 text-sm">
            <Timer size={15} className="text-ink-muted" />
            {campaign ? (
              <span className="text-ink">
                Προθεσμία: <strong>{fmtDeadline(campaign.deadline)}</strong>
                {open && <span className="ml-2 text-ink-muted">({relDeadline(campaign.deadline)})</span>}
              </span>
            ) : (
              <span className="text-ink-muted">Δεν υπάρχει ενεργή περίοδος.</span>
            )}
          </div>
        </div>

        {/* Actions */}
        {open ? (
          <div className="flex flex-wrap items-center gap-3">
            <Button variant="danger" icon={<Lock size={16} />} onClick={onClose} loading={closing}>
              Κλείσιμο περιόδου
            </Button>
            <span className="text-xs text-ink-muted">
              Κλείνει άμεσα (συνυπογραφή Υπουργείου) και ξεκινούν οι έλεγχοι. Διαφορετικά κλείνει
              αυτόματα μόλις παρέλθει η προθεσμία.
            </span>
          </div>
        ) : (
          <div className="flex flex-wrap items-end gap-3">
            <Input label="Διάρκεια (ημέρες)" type="number" min="1" value={days} onChange={(e) => setDays(e.target.value)} className="w-36" />
            <Button icon={<Unlock size={16} />} onClick={onOpen} loading={opening}>
              Άνοιγμα περιόδου
            </Button>
          </div>
        )}
      </div>
    </Card>
  )
}

// Compact 4-step flow explainer.
function FlowSteps() {
  const steps = [
    { icon: <Unlock size={15} />, label: 'Άνοιγμα' },
    { icon: <FileText size={15} />, label: 'Υποβολές & επεξεργασία' },
    { icon: <Lock size={15} />, label: 'Κλείσιμο' },
    { icon: <ShieldCheck size={15} />, label: 'Έλεγχοι & κατανομή' },
  ]
  return (
    <div className="flex flex-wrap items-center gap-2 rounded-2xl border border-[var(--border)] bg-white/[0.02] px-4 py-3">
      {steps.map((s, i) => (
        <div key={s.label} className="flex items-center gap-2">
          <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-ink-muted">
            <span className="grid h-6 w-6 place-items-center rounded-full border border-[var(--border)] text-brand">{s.icon}</span>
            {s.label}
          </span>
          {i < steps.length - 1 && <ArrowRight size={13} className="text-ink-faint" />}
        </div>
      ))}
    </div>
  )
}

export default function Campaigns() {
  const ent = useEntitlementCampaign()
  const sub = useSubsidyCampaign(CURRENT_YEAR)
  const openEnt = useOpenEntitlementCampaign()
  const forceCloseEnt = useForceCloseEntitlementCampaign()
  const openSub = useOpenSubsidyCampaign()
  const forceCloseSub = useForceCloseSubsidyCampaign()

  const [entDays, setEntDays] = useState('21')
  const [subDays, setSubDays] = useState('45')
  const [toast, setToast] = useState<{ type: 'success' | 'error'; msg: string } | null>(null)

  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      setToast({ type: 'success', msg: ok })
    } catch (e) {
      const err = e as { response?: { data?: { error?: string } }; message?: string }
      setToast({ type: 'error', msg: err?.response?.data?.error ?? err?.message ?? 'Η ενέργεια απέτυχε.' })
    }
  }

  if (ent.isLoading || sub.isLoading)
    return (
      <OrgLayout orgId="opekepe" pageTitle="Περίοδοι Υποβολής">
        <PageSpinner />
      </OrgLayout>
    )

  return (
    <OrgLayout
      orgId="opekepe"
      pageTitle="Περίοδοι Υποβολής"
      breadcrumb={[{ label: 'Πίνακας Ελέγχου', path: '/admin' }, { label: 'Περίοδοι Υποβολής' }]}
    >
      <div className="mx-auto max-w-3xl space-y-6">
        <div>
          <h1 className="m-0 text-2xl font-bold text-ink">Περίοδοι Υποβολής</h1>
          <p className="mt-1 text-sm text-ink-muted">
            Εντός της προθεσμίας οι αγρότες υποβάλλουν και επεξεργάζονται τις αιτήσεις τους. Μόλις κλείσει
            η περίοδος, ξεκινούν αυτόματα οι έλεγχοι (ΑΑΔΕ, Περιφέρεια, ΛΠΙΣ) και η εθνική κατανομή.
          </p>
        </div>

        <FlowSteps />

        {toast && (
          <Alert variant={toast.type === 'success' ? 'success' : 'error'} title={toast.type === 'success' ? 'Επιτυχία' : 'Σφάλμα'} onClose={() => setToast(null)}>
            {toast.msg}
          </Alert>
        )}

        <CampaignPanel
          title={`Αίτηση Δικαιωμάτων · ΚΑΠ ${KAP_PERIOD}`}
          subtitle="Άνοιγμα με συνυπογραφή Υπουργείου (dual-control)"
          campaign={ent.data ?? null}
          days={entDays}
          setDays={setEntDays}
          onOpen={() => run(openEnt.mutateAsync({ days: parseInt(entDays) || 21 }), 'Η περίοδος άνοιξε.')}
          onClose={() => run(forceCloseEnt.mutateAsync(), 'Η περίοδος έκλεισε — ξεκινούν οι έλεγχοι.')}
          opening={openEnt.isPending}
          closing={forceCloseEnt.isPending}
        />

        <CampaignPanel
          title={`Ενιαία Αίτηση Ενίσχυσης · Έτος ${CURRENT_YEAR}`}
          subtitle="Ετήσιο παράθυρο υποβολής ΕΑΕ"
          campaign={sub.data ?? null}
          days={subDays}
          setDays={setSubDays}
          onOpen={() => run(openSub.mutateAsync({ year: CURRENT_YEAR, days: parseInt(subDays) || 45 }), 'Η περίοδος ΕΑΕ άνοιξε.')}
          onClose={() => run(forceCloseSub.mutateAsync({ year: CURRENT_YEAR }), 'Η περίοδος ΕΑΕ έκλεισε.')}
          opening={openSub.isPending}
          closing={forceCloseSub.isPending}
        />

        <p className="text-center text-xs text-ink-faint">
          Το «Κλείσιμο περιόδου» είναι governance override (ΟΠΕΚΕΠΕ + Υπουργείο) που κλείνει άμεσα. Ο
          κανονικός τερματισμός στη λήξη της προθεσμίας γίνεται αυτόματα.
        </p>
      </div>
    </OrgLayout>
  )
}

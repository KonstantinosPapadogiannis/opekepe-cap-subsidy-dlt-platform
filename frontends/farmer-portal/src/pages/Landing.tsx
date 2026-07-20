import { useNavigate } from 'react-router-dom'
import { motion } from 'motion/react'
import {
  ShieldCheck,
  Eye,
  Lock,
  Link2,
  FileText,
  Sprout,
  Wallet,
  ArrowRight,
  Check,
} from 'lucide-react'
import { BrandLockup, BrandMark } from '../components/web3/Brand'
import { NetworkBackground } from '../components/web3/NetworkBackground'
import { VerificationBadge } from '../components/web3/Verification'
import { SiteFooter } from '../components/web3/Footer'
import { useAuthStore } from '../store/auth'
import { useSubsidyCampaign } from '../api/farmer'
import { fmtDeadline, fmtNum } from '../lib/format'

const SUBSIDY_YEAR = new Date().getFullYear()

const fadeUp = {
  hidden: { opacity: 0, y: 18 },
  show: (i: number) => ({
    opacity: 1,
    y: 0,
    transition: { delay: i * 0.08, duration: 0.6, ease: [0.16, 1, 0.3, 1] as const },
  }),
}

const PILLARS = [
  {
    icon: Eye,
    title: 'Ξέρετε πάντα πού βρίσκεται η αίτησή σας',
    text: 'Φορολογικός έλεγχος, έλεγχος αγροτεμαχίων, έγκριση, πληρωμή: κάθε βήμα καταγράφεται με ημερομηνία και ώρα. Δεν χρειάζεται να πάρετε τηλέφωνο για να μάθετε τι γίνεται.',
  },
  {
    icon: Lock,
    title: 'Υπογράφετε εσείς, με το δικό σας κλειδί',
    text: 'Η αίτηση υπογράφεται ψηφιακά από εσάς. Το κλειδί σας μένει στη συσκευή σας — δεν το βλέπει κανείς άλλος, ούτε ο ΟΠΕΚΕΠΕ.',
  },
  {
    icon: Link2,
    title: 'Ό,τι δηλώνετε, μένει καταγεγραμμένο',
    text: 'Οι εγγραφές δεν αλλάζουν εκ των υστέρων. Αν χρειαστεί ποτέ να δείξετε τι δηλώσατε και πότε, η καταγραφή είναι εκεί.',
  },
]

const STEPS = [
  { icon: Wallet, title: 'Ταυτοποίηση με Taxisnet', text: 'Συνδέεστε με τους κωδικούς σας και εκδίδετε ένα ψηφιακό πιστοποιητικό.' },
  { icon: FileText, title: 'Συμπλήρωση αίτησης', text: 'Δηλώνετε αγροτεμάχια και καθεστώτα και υπογράφετε ψηφιακά.' },
  { icon: ShieldCheck, title: 'Έλεγχοι από τις υπηρεσίες', text: 'ΑΑΔΕ και Περιφέρεια διασταυρώνουν τα στοιχεία σας αυτόματα.' },
  { icon: Sprout, title: 'Έγκριση και πληρωμή', text: 'Μετά την έγκριση, η ενίσχυση μπαίνει στον λογαριασμό σας.' },
]

export default function Landing() {
  const navigate = useNavigate()
  const { isEnrolled, sessionActive } = useAuthStore()
  const { data: subsidyCampaign } = useSubsidyCampaign()

  // The homepage's single primary action is driven entirely by the wallet's live
  // state (isEnrolled mirrors "keys present in the extension", see WalletSync):
  //   • signed in            → straight to the dashboard
  //   • keys present, out    → Είσοδος (unlock the wallet)
  //   • no keys in wallet    → Εγγραφή — Είσοδος is impossible without keys
  // so the page never shows Εγγραφή and Είσοδος at the same time.
  const primary = sessionActive
    ? { to: '/dashboard', navLabel: 'Πίνακας αγρότη', ctaLabel: 'Μετάβαση στον πίνακα' }
    : isEnrolled
      ? { to: '/login', navLabel: 'Είσοδος', ctaLabel: 'Είσοδος στην πλατφόρμα' }
      : { to: '/register', navLabel: 'Εγγραφή', ctaLabel: 'Εγγραφή νέου χρήστη' }

  const goPrimary = () => navigate(primary.to)

  return (
    <div className="relative min-h-screen overflow-x-clip bg-bg">
      <div className="mesh-bg" />

      {/* Nav */}
      <header className="relative z-20 mx-auto flex max-w-6xl items-center justify-between px-5 py-5 md:px-8">
        <BrandLockup />
        <div className="flex items-center gap-2">
          <button
            onClick={goPrimary}
            className="rounded-xl border border-[var(--border-strong)] bg-white/5 px-4 py-2 text-sm font-semibold text-ink transition-colors hover:bg-white/10"
          >
            {primary.navLabel}
          </button>
        </div>
      </header>

      {/* Hero */}
      <section className="relative">
        <div className="absolute inset-0 z-0">
          <NetworkBackground />
        </div>
        <div className="relative z-10 mx-auto grid max-w-6xl items-center gap-12 px-5 pt-10 pb-20 md:px-8 md:pt-16 lg:grid-cols-[1.1fr_0.9fr]">
          {/* Copy */}
          <div>
            <motion.div variants={fadeUp} custom={0} initial="hidden" animate="show">
              <VerificationBadge label="Ιδιωτικό δίκτυο blockchain · ΟΠΕΚΕΠΕ" tone="chain" />
            </motion.div>
            <motion.h1
              variants={fadeUp}
              custom={1}
              initial="hidden"
              animate="show"
              className="mt-5 text-balance text-4xl font-extrabold leading-[1.08] tracking-tight text-ink sm:text-5xl lg:text-6xl"
            >
              Η νέα γενιά{' '}
              <span className="bg-gradient-to-r from-brand-bright to-chain-bright bg-clip-text text-transparent">
                αγροτικών επιδοτήσεων
              </span>{' '}
              μέσω blockchain
            </motion.h1>
            <motion.p
              variants={fadeUp}
              custom={2}
              initial="hidden"
              animate="show"
              className="mt-5 max-w-xl text-lg leading-relaxed text-ink-muted"
            >
              Κάντε την Ενιαία Αίτηση Ενίσχυσης, δείτε σε ποιο στάδιο βρίσκεται και πότε μπαίνει η
              πληρωμή σας. Ό,τι δηλώνετε καταγράφεται μία φορά και μπορείτε να το ελέγξετε όποτε
              θέλετε.
            </motion.p>
            <motion.div
              variants={fadeUp}
              custom={3}
              initial="hidden"
              animate="show"
              className="mt-8 flex flex-wrap items-center gap-3"
            >
              <button
                onClick={goPrimary}
                className="inline-flex items-center gap-2 rounded-xl bg-brand px-6 py-3.5 text-base font-bold text-[#04150E] shadow-[0_0_0_1px_rgba(16,185,129,0.4),0_16px_40px_-12px_rgba(16,185,129,0.7)] transition-all hover:bg-brand-bright hover:shadow-[0_0_0_1px_rgba(52,211,153,0.5),0_20px_50px_-12px_rgba(16,185,129,0.85)]"
              >
                {primary.ctaLabel}
                <ArrowRight size={18} />
              </button>
            </motion.div>
            <motion.p
              variants={fadeUp}
              custom={4}
              initial="hidden"
              animate="show"
              className="mt-4 max-w-xl text-sm text-ink-faint"
            >
              {sessionActive ? (
                'Είστε συνδεδεμένος. Συνεχίστε στον πίνακα αγρότη.'
              ) : isEnrolled ? (
                'Η είσοδος γίνεται με ξεκλείδωμα του ΟΠΕΚΕΠΕ Wallet σας.'
              ) : (
                <>
                  Η εγγραφή γίνεται με τους προσωπικούς σας κωδικούς Taxisnet. Για να μπορείτε
                  να συνδέεστε (Είσοδος) αργότερα, θα δημιουργήσετε τα κλειδιά σας μέσα στο{' '}
                  <span className="text-ink-muted">ΟΠΕΚΕΠΕ Wallet</span> κατά την εγγραφή — χωρίς
                  κλειδιά στο wallet δεν είναι δυνατή η είσοδος.{' '}
                  <button
                    onClick={() => navigate('/recover')}
                    className="underline underline-offset-2 transition-colors hover:text-ink"
                  >
                    Χάσατε τη συσκευή σας;
                  </button>
                </>
              )}
            </motion.p>
          </div>

          {/* Glass identity card */}
          <motion.div
            initial={{ opacity: 0, y: 24, scale: 0.98 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            transition={{ delay: 0.25, duration: 0.7, ease: [0.16, 1, 0.3, 1] }}
            className="relative"
          >
            <div className="glass-strong animate-float-slow rounded-3xl p-6 shadow-[0_30px_80px_-30px_rgba(16,185,129,0.35)]">
              <div className="flex items-center justify-between">
                <BrandMark size={44} />
                <VerificationBadge label="Επαληθευμένο" tone="emerald" />
              </div>
              <p className="mt-5 text-xs font-medium uppercase tracking-wider text-ink-faint">
                Ψηφιακή ταυτότητα αγρότη
              </p>
              <p className="mt-1 font-mono text-lg font-bold text-ink">ΑΦΜ ••• ••• 916</p>

              <div className="mt-5 space-y-3 border-t border-[var(--border)] pt-5">
                {[
                  { label: 'Ενεργές αιτήσεις', value: '2' },
                  { label: 'Δικαιώματα ενίσχυσης', value: '45' },
                  { label: 'Εγγραφές στο μητρώο', value: '128' },
                ].map((row) => (
                  <div key={row.label} className="flex items-center justify-between">
                    <span className="text-sm text-ink-muted">{row.label}</span>
                    <span className="font-mono text-sm font-bold text-ink">{row.value}</span>
                  </div>
                ))}
              </div>

              <div className="mt-5 flex items-center gap-2 rounded-xl border border-brand/20 bg-brand/[0.07] px-3 py-2.5">
                <ShieldCheck size={16} className="shrink-0 text-brand" />
                <p className="m-0 text-xs text-ink-muted">
                  Οι εγγραφές σας είναι <span className="font-semibold text-ink">αμετάβλητες</span> και
                  επαληθεύσιμες.
                </p>
              </div>
            </div>
          </motion.div>
        </div>
      </section>

      {/* Stats strip */}
      <section className="relative z-10 border-y border-[var(--border)] bg-white/[0.02]">
        <div className="mx-auto grid max-w-6xl grid-cols-2 gap-px px-5 md:grid-cols-4 md:px-8">
          {[
            { value: `${fmtNum(850000)}+`, label: 'Εγγεγραμμένοι αγρότες' },
            { value: fmtNum(714000), label: `Αιτήσεις ενιαίας ενίσχυσης ${SUBSIDY_YEAR - 1}` },
            { value: '≈ 2,1 δισ. €', label: 'Ετήσιες ενισχύσεις ΚΑΠ' },
            { value: '100%', label: 'Επαληθεύσιμες εγγραφές' },
          ].map((s) => (
            <div key={s.label} className="py-8 text-center">
              <p className="m-0 font-mono text-2xl font-bold text-ink sm:text-3xl">{s.value}</p>
              <p className="m-0 mt-1 text-xs text-ink-muted sm:text-sm">{s.label}</p>
            </div>
          ))}
        </div>
      </section>

      {/* Pillars */}
      <section className="relative z-10 mx-auto max-w-6xl px-5 py-20 md:px-8">
        <div className="max-w-2xl">
          <h2 className="text-3xl font-bold tracking-tight text-ink">
            Τι σημαίνει «σε blockchain» για εσάς
          </h2>
          <p className="mt-3 text-ink-muted">
            Η υπηρεσία τρέχει σε ένα κοινό δίκτυο όπου ΟΠΕΚΕΠΕ, ΑΑΔΕ, Περιφέρειες και τράπεζες
            κρατούν το καθένα το δικό του αντίγραφο. Καμία εγγραφή δεν αλλάζει χωρίς να το δουν όλοι —
            και αυτό, στην πράξη, προστατεύει εσάς.
          </p>
        </div>
        <div className="mt-10 grid gap-5 md:grid-cols-3">
          {PILLARS.map((p) => {
            const Icon = p.icon
            return (
              <div key={p.title} className="glass rounded-2xl p-6">
                <span className="flex h-11 w-11 items-center justify-center rounded-xl border border-brand/25 bg-brand/10 text-brand shadow-[0_0_30px_-10px_rgba(16,185,129,0.6)]">
                  <Icon size={20} />
                </span>
                <h3 className="mt-4 text-lg font-bold text-ink">{p.title}</h3>
                <p className="mt-1.5 text-sm leading-relaxed text-ink-muted">{p.text}</p>
              </div>
            )
          })}
        </div>
      </section>

      {/* How it works */}
      <section className="relative z-10 border-t border-[var(--border)] bg-white/[0.015]">
        <div className="mx-auto max-w-6xl px-5 py-20 md:px-8">
          <h2 className="text-3xl font-bold tracking-tight text-ink">Πώς λειτουργεί</h2>
          <p className="mt-3 max-w-2xl text-ink-muted">
            Τέσσερα απλά βήματα — κάθε ενέργεια καταγράφεται με ασφάλεια στο δίκτυο.
          </p>
          <div className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            {STEPS.map((s, i) => {
              const Icon = s.icon
              return (
                <div key={s.title} className="glass relative rounded-2xl p-5">
                  <span className="absolute right-4 top-4 font-mono text-sm font-bold text-ink-faint">
                    0{i + 1}
                  </span>
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-chain/25 bg-chain/10 text-chain">
                    <Icon size={18} />
                  </span>
                  <h3 className="mt-4 text-base font-bold text-ink">{s.title}</h3>
                  <p className="mt-1 text-sm leading-relaxed text-ink-muted">{s.text}</p>
                </div>
              )
            })}
          </div>
        </div>
      </section>

      {/* CTA */}
      <section className="relative z-10 mx-auto max-w-6xl px-5 py-20 md:px-8">
        <div className="glass-strong relative overflow-hidden rounded-3xl px-8 py-12 text-center md:py-16">
          <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(40rem_20rem_at_50%_-20%,rgba(16,185,129,0.18),transparent)]" />
          <div className="relative">
            <h2 className="mx-auto max-w-2xl text-balance text-3xl font-bold tracking-tight text-ink sm:text-4xl">
              Υποβάλετε την Ενιαία Αίτηση Ενίσχυσης {SUBSIDY_YEAR}
            </h2>
            <p className="mx-auto mt-3 max-w-xl text-ink-muted">
              Χρειάζεστε τους κωδικούς Taxisnet και τα στοιχεία των αγροτεμαχίων σας. Δεν χρειάζεται
              να πάτε πουθενά.
            </p>
            <div className="mt-7 flex flex-wrap items-center justify-center gap-4">
              <button
                onClick={goPrimary}
                className="inline-flex items-center gap-2 rounded-xl bg-brand px-7 py-3.5 text-base font-bold text-[#04150E] shadow-[0_16px_40px_-12px_rgba(16,185,129,0.7)] transition-all hover:bg-brand-bright"
              >
                {primary.ctaLabel}
                <ArrowRight size={18} />
              </button>
              {subsidyCampaign?.deadline && (
                <div className="flex items-center gap-2 text-sm text-ink-muted">
                  <Check size={16} className="text-brand" /> Προθεσμία: {fmtDeadline(subsidyCampaign.deadline)}
                </div>
              )}
            </div>
          </div>
        </div>
      </section>

      <SiteFooter />
    </div>
  )
}

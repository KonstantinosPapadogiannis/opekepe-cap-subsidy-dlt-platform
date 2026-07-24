import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Lock,
  User as UserIcon,
  Eye,
  EyeOff,
  ShieldCheck,
  Fingerprint,
  AlertCircle,
  Building2,
} from 'lucide-react'
import { OrgLogo } from '../components/logos/OrgLogo'
import { EUFlag } from '../components/shared/EUFlag'
import { Button } from '../components/ui/Button'
import { ORG_CONFIGS } from '../theme/orgs'
import { PORTAL_ORG } from '../portal'
import { useAuthStore } from '../store/auth'
import { login, AuthError, getDemoCredentials } from '../api/auth'
import { KC_ENABLED, kcLogin } from '../api/keycloak'

const cfg = ORG_CONFIGS[PORTAL_ORG]
const demo = getDemoCredentials()
const MASTHEAD = cfg.masthead ?? cfg.dark
const STRIP = cfg.mastheadStrip ?? MASTHEAD
const supervisor = cfg.parentAuthority

export default function Login() {
  const navigate = useNavigate()
  const setSession = useAuthStore((s) => s.setSession)

  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)

    if (!username.trim() || !password) {
      setError('Συμπληρώστε όνομα χρήστη και κωδικό πρόσβασης.')
      return
    }

    setLoading(true)
    try {
      const { user, token } = await login(username, password)
      setSession(user, token)
      navigate(cfg.route, { replace: true })
    } catch (err) {
      if (err instanceof AuthError) setError(err.message)
      else setError('Αποτυχία σύνδεσης με το εσωτερικό δίκτυο. Δοκιμάστε ξανά.')
    } finally {
      setLoading(false)
    }
  }

  const fillDemo = () => {
    setUsername(demo.usernames[0] ?? '')
    setPassword(demo.password)
    setError(null)
  }

  return (
    // ── Κεντρική Πύλη Ασφαλείας — full deep institutional field, one official card ──
    <div
      className="min-h-screen flex items-center justify-center p-4 sm:p-6 relative overflow-hidden"
      style={{ background: `linear-gradient(160deg, ${STRIP} 0%, ${MASTHEAD} 60%, ${MASTHEAD} 100%)` }}
    >
      {/* Faint institutional dot texture */}
      <div
        className="absolute inset-0 opacity-[0.06] pointer-events-none"
        style={{
          backgroundImage:
            'radial-gradient(circle at 20% 30%, white 1.5px, transparent 1.5px), radial-gradient(circle at 70% 60%, white 1px, transparent 1px)',
          backgroundSize: '48px 48px, 32px 32px',
        }}
      />

      <div className="relative z-10 w-full max-w-md">
        {/* Official card */}
        <div className="bg-white rounded-2xl shadow-2xl border border-black/5 overflow-hidden">
          {/* Card header — seal + institutional identity, centered (no white frame) */}
          <div className="px-8 pt-9 pb-6 text-center border-b border-gray-100">
            <div className="flex justify-center mb-4">
              <OrgLogo orgId={PORTAL_ORG} size="lg" />
            </div>
            <p className="text-[11px] font-semibold tracking-[0.14em] uppercase text-gray-400">
              {supervisor}
            </p>
            <h1 className="mt-2 text-2xl font-extrabold tracking-tight" style={{ color: MASTHEAD }}>
              {cfg.nameShort}
            </h1>
            <p className="mt-1 text-sm text-gray-500">{cfg.systemName}</p>
          </div>

          {/* Card body */}
          <div className="px-8 py-7">
            <h2 className="text-base font-semibold text-gray-900 text-center">Σύνδεση Προσωπικού</h2>

            {/* Security notice */}
            <div
              className="mt-4 flex items-start gap-2.5 rounded-lg border px-3.5 py-3"
              style={{ backgroundColor: cfg.light, borderColor: 'rgba(0,0,0,0.06)' }}
            >
              <ShieldCheck size={16} className="shrink-0 mt-0.5" style={{ color: cfg.primary }} />
              <p className="text-xs text-gray-600 leading-relaxed">
                Ασφαλής πρόσβαση αποκλειστικά για εξουσιοδοτημένο προσωπικό του Οργανισμού.
              </p>
            </div>

            {cfg.readOnly && (
              <div
                className="mt-3 flex items-start gap-2.5 rounded-lg border px-3.5 py-3"
                style={{ backgroundColor: '#EEF4FF', borderColor: '#D5E2F7' }}
              >
                <ShieldCheck size={16} className="shrink-0 mt-0.5" style={{ color: cfg.primary }} />
                <p className="text-xs text-gray-600 leading-relaxed">
                  Πρόσβαση μόνο ανάγνωσης (read-only) στο αμετάβλητο ιστορικό του blockchain.
                </p>
              </div>
            )}

            {error && (
              <div className="mt-4 flex items-start gap-2.5 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
                <AlertCircle size={16} className="shrink-0 mt-0.5" />
                <span>{error}</span>
              </div>
            )}

            {KC_ENABLED ? (
              <div className="mt-5 space-y-4">
                <p className="text-sm text-gray-600 leading-relaxed text-center">
                  Η ταυτοποίηση γίνεται μέσω του κεντρικού συστήματος (Keycloak) του οργανισμού
                  σας — θα μεταφερθείτε στην ασφαλή σελίδα εισόδου και θα επιστρέψετε συνδεδεμένοι.
                </p>
                <Button
                  type="button"
                  fullWidth
                  size="lg"
                  loading={loading}
                  orgColor={cfg.primary}
                  icon={<Fingerprint size={16} />}
                  onClick={() => {
                    setLoading(true)
                    kcLogin(cfg.route)
                  }}
                >
                  Σύνδεση μέσω εσωτερικού δικτύου
                </Button>
                <p className="text-xs text-gray-400 flex items-center justify-center gap-1.5">
                  <Building2 size={13} /> Realm ταυτοποίησης:{' '}
                  <span className="font-mono text-gray-500">{PORTAL_ORG}</span>
                </p>
              </div>
            ) : (
              <>
                <form onSubmit={handleSubmit} className="mt-5 space-y-4" noValidate>
                  {/* Username */}
                  <div>
                    <label htmlFor="username" className="text-sm font-medium text-gray-700">
                      Όνομα χρήστη
                    </label>
                    <div className="relative mt-1">
                      <span className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 pointer-events-none">
                        <UserIcon size={16} />
                      </span>
                      <input
                        id="username"
                        type="text"
                        autoComplete="username"
                        value={username}
                        onChange={(e) => setUsername(e.target.value)}
                        placeholder={`π.χ. ${demo.usernames[1] ?? demo.usernames[0] ?? 'user'}`}
                        className="block w-full h-11 rounded-lg border border-gray-300 bg-white pl-9 pr-3 text-sm text-gray-900 placeholder-gray-400 focus:outline-none focus:border-gray-400 focus:ring-2 focus:ring-gray-200"
                      />
                    </div>
                  </div>

                  {/* Password */}
                  <div>
                    <label htmlFor="password" className="text-sm font-medium text-gray-700">
                      Κωδικός πρόσβασης
                    </label>
                    <div className="relative mt-1">
                      <span className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 pointer-events-none">
                        <Lock size={16} />
                      </span>
                      <input
                        id="password"
                        type={showPassword ? 'text' : 'password'}
                        autoComplete="current-password"
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder="••••••••"
                        className="block w-full h-11 rounded-lg border border-gray-300 bg-white pl-9 pr-10 text-sm text-gray-900 placeholder-gray-400 focus:outline-none focus:border-gray-400 focus:ring-2 focus:ring-gray-200"
                      />
                      <button
                        type="button"
                        onClick={() => setShowPassword((v) => !v)}
                        className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 cursor-pointer"
                        aria-label={showPassword ? 'Απόκρυψη κωδικού' : 'Εμφάνιση κωδικού'}
                      >
                        {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                      </button>
                    </div>
                  </div>

                  <Button
                    type="submit"
                    fullWidth
                    size="lg"
                    loading={loading}
                    orgColor={cfg.primary}
                    icon={<Lock size={16} />}
                  >
                    {loading ? 'Σύνδεση…' : 'Σύνδεση'}
                  </Button>
                </form>

                {/* Demo credentials hint */}
                <div className="mt-5 rounded-lg border border-dashed border-gray-300 bg-gray-50 p-4">
                  <p className="text-xs font-semibold text-gray-500 flex items-center gap-1.5">
                    <Building2 size={13} />
                    Δοκιμαστικά διαπιστευτήρια (demo)
                  </p>
                  <div className="mt-2 text-xs text-gray-600 space-y-0.5 font-mono">
                    <p>{demo.usernames.join(' · ')}</p>
                    <p className="text-gray-400">κωδικός: {demo.password}</p>
                  </div>
                  <button
                    onClick={fillDemo}
                    className="mt-2 text-xs font-semibold cursor-pointer hover:underline"
                    style={{ color: cfg.primary }}
                  >
                    Αυτόματη συμπλήρωση ({demo.usernames[0]})
                  </button>
                </div>
              </>
            )}
          </div>

          {/* Card footer — legal fine print */}
          <div className="px-8 py-4 bg-gray-50 border-t border-gray-100">
            <p className="text-[11px] text-gray-400 leading-relaxed flex items-center justify-center gap-1.5 text-center">
              <Lock size={11} className="shrink-0" />
              Η πρόσβαση καταγράφεται · Μη εξουσιοδοτημένη χρήση διώκεται (Ν. 4624/2019)
            </p>
          </div>
        </div>

        {/* Below-card footer, on the deep institutional field */}
        <div className="mt-6 text-center space-y-2">
          <p className="text-xs flex items-center justify-center gap-2" style={{ color: 'rgba(255,255,255,0.65)' }}>
            <EUFlag className="w-[22px] h-[15px] rounded-[2px] shrink-0" />
            Με τη συγχρηματοδότηση της Ευρωπαϊκής Ένωσης
          </p>
          <p className="text-[11px]" style={{ color: 'rgba(255,255,255,0.45)' }}>
            © {new Date().getFullYear()} {cfg.nameShort} — Εσωτερικό Πληροφοριακό Σύστημα
          </p>
        </div>
      </div>
    </div>
  )
}

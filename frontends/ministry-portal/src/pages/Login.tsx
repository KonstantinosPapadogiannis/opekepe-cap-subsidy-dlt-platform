import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Lock,
  User as UserIcon,
  Eye,
  EyeOff,
  ShieldCheck,
  Server,
  Fingerprint,
  AlertCircle,
  Building2,
} from 'lucide-react'
import { OrgLogo } from '../components/logos/OrgLogo'
import { Button } from '../components/ui/Button'
import { ORG_CONFIGS } from '../theme/orgs'
import { PORTAL_ORG } from '../portal'
import { useAuthStore } from '../store/auth'
import { login, AuthError, getDemoCredentials } from '../api/auth'
import { KC_ENABLED, kcLogin } from '../api/keycloak'

const cfg = ORG_CONFIGS[PORTAL_ORG]
const demo = getDemoCredentials()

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
    <div className="min-h-screen flex flex-col lg:flex-row">
      {/* ── Branding panel (αριστερά) ── */}
      <div
        className="relative lg:w-[46%] flex flex-col justify-between p-8 lg:p-12 text-white overflow-hidden"
        style={{ background: `linear-gradient(150deg, ${cfg.dark} 0%, ${cfg.primary} 100%)` }}
      >
        {/* Διακοσμητικό μοτίβο */}
        <div
          className="absolute inset-0 opacity-[0.07] pointer-events-none"
          style={{
            backgroundImage:
              'radial-gradient(circle at 20% 30%, white 1.5px, transparent 1.5px), radial-gradient(circle at 70% 60%, white 1px, transparent 1px)',
            backgroundSize: '48px 48px, 32px 32px',
          }}
        />

        {/* Top — λογότυπο & ταυτότητα */}
        <div className="relative z-10">
          <div className="flex items-center gap-3">
            <div className="bg-white/95 rounded-2xl p-2 shadow-lg">
              <OrgLogo orgId={PORTAL_ORG} size="lg" />
            </div>
            <div>
              <p className="text-2xl font-extrabold tracking-tight leading-none">{cfg.nameShort}</p>
              <p className="text-white/70 text-xs mt-1">{cfg.parentAuthority}</p>
            </div>
          </div>

          <div className="mt-10 max-w-md">
            <h1 className="text-3xl lg:text-4xl font-extrabold leading-tight">{cfg.systemName}</h1>
            <p className="mt-4 text-white/80 text-sm leading-relaxed">{cfg.loginTagline}</p>
          </div>
        </div>

        {/* Bottom — security & MSP info */}
        <div className="relative z-10 space-y-4 mt-12">
          <div className="flex items-start gap-3 bg-white/10 backdrop-blur-sm rounded-xl p-4 border border-white/15">
            <Fingerprint size={22} className="shrink-0 mt-0.5 text-white/90" />
            <div className="text-sm">
              <p className="font-semibold">Σύνδεση μέσω εσωτερικού δικτύου</p>
              <p className="text-white/70 text-xs mt-1 leading-relaxed">
                {cfg.readOnly ? (
                  <>
                    Πρόσβαση μόνο ανάγνωσης (read-only) στο blockchain με την ταυτότητα{' '}
                    <span className="font-mono font-semibold text-white">{cfg.mspId}</span>.
                  </>
                ) : (
                  <>
                    Οι ενέργειες υπογράφονται server-side με την ταυτότητα{' '}
                    <span className="font-mono font-semibold text-white">{cfg.mspId}</span> του
                    οργανισμού στο blockchain (Managed Gateway Identity).
                  </>
                )}
              </p>
            </div>
          </div>
          <p className="text-white/50 text-xs flex items-center gap-2">
            <ShieldCheck size={14} />
            Πρόσβαση αποκλειστικά για εξουσιοδοτημένο προσωπικό.
          </p>
        </div>
      </div>

      {/* ── Login form (δεξιά) ── */}
      <div className="flex-1 flex items-center justify-center p-6 lg:p-12 bg-gray-50">
        <div className="w-full max-w-sm">
          <div className="mb-8">
            <div
              className="inline-flex items-center gap-2 text-xs font-semibold px-3 py-1 rounded-full mb-4"
              style={{ backgroundColor: cfg.light, color: cfg.dark }}
            >
              <Server size={13} />
              INTRANET · v1.0
            </div>
            <h2 className="text-2xl font-bold text-gray-900">Σύνδεση Υπαλλήλου</h2>
            <p className="text-sm text-gray-500 mt-1">
              Εισάγετε τα διαπιστευτήρια του εσωτερικού σας λογαριασμού.
            </p>
          </div>

          {error && (
            <div className="mb-5 flex items-start gap-2.5 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
              <AlertCircle size={16} className="shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}

          {KC_ENABLED ? (
            <div className="space-y-5">
              <p className="text-sm text-gray-600 leading-relaxed">
                Η ταυτοποίηση γίνεται μέσω του κεντρικού συστήματος (Keycloak) του
                οργανισμού σας — θα μεταφερθείτε στην ασφαλή σελίδα εισόδου και θα
                επιστρέψετε συνδεδεμένοι.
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
              <p className="text-xs text-gray-400 flex items-center gap-1.5">
                <Building2 size={13} /> Realm ταυτοποίησης:{' '}
                <span className="font-mono text-gray-500">{PORTAL_ORG}</span>
              </p>
            </div>
          ) : (
            <>
          <form onSubmit={handleSubmit} className="space-y-4" noValidate>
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
                  className="block w-full h-11 rounded-lg border border-gray-300 bg-white pl-9 pr-3 text-sm text-gray-900 placeholder-gray-400 focus:outline-none focus:border-green-500 focus:ring-2 focus:ring-green-200"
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
                  className="block w-full h-11 rounded-lg border border-gray-300 bg-white pl-9 pr-10 text-sm text-gray-900 placeholder-gray-400 focus:outline-none focus:border-green-500 focus:ring-2 focus:ring-green-200"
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
          <div className="mt-6 rounded-lg border border-dashed border-gray-300 bg-white p-4">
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

          <p className="mt-8 text-center text-xs text-gray-400">
            © {new Date().getFullYear()} {cfg.nameShort} — Εσωτερικό Πληροφοριακό Σύστημα
          </p>
        </div>
      </div>
    </div>
  )
}

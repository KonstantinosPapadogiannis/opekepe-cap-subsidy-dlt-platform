import { useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { clearOAuthIntent, exchangeCode, fetchUserInfo, getOAuthIntent, validateOAuthState } from '../api/oauth'
import { useAuthStore } from '../store/auth'
import { AuthLayout } from '../components/layout/AuthLayout'
import { BrandMark } from '../components/web3/Brand'

export default function RegisterCallback() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const setTaxisnet = useAuthStore((s) => s.setTaxisnet)
  const [error, setError] = useState('')
  const [retryTo, setRetryTo] = useState<'/register' | '/recover'>('/register')
  // OAuth codes and the PKCE state are single-use: React StrictMode (and any
  // re-render of useSearchParams) would run this effect twice and consume them
  // on the first pass, so the second pass would spuriously fail. Guard to once.
  const ran = useRef(false)

  useEffect(() => {
    if (ran.current) return
    ran.current = true
    ;(async () => {
      const intent = getOAuthIntent()
      setRetryTo(intent === 'recover' ? '/recover' : '/register')
      const code = params.get('code')
      const state = params.get('state')
      if (!code || !validateOAuthState(state)) {
        // The PKCE state is single-use. A stale/replayed callback — reload, back
        // button, or a second concurrent attempt — finds it already consumed.
        // Instead of dead-ending, restart the flow once; only surface an error if a
        // fresh attempt still fails. The retry marker is written AND read back so a
        // blocked sessionStorage can never spin an infinite redirect loop.
        let canRetry = false
        try {
          if (!sessionStorage.getItem('oauth_retry')) {
            sessionStorage.setItem('oauth_retry', '1')
            canRetry = sessionStorage.getItem('oauth_retry') === '1'
          }
        } catch {
          canRetry = false
        }
        if (canRetry) {
          navigate(intent === 'recover' ? '/recover' : '/register', { replace: true })
          return
        }
        try { sessionStorage.removeItem('oauth_retry') } catch { /* ignore */ }
        clearOAuthIntent()
        setError('Η σύνδεση Taxisnet έληξε ή επαναλήφθηκε. Ξεκινήστε ξανά.')
        return
      }
      try { sessionStorage.removeItem('oauth_retry') } catch { /* ignore */ }
      try {
        clearOAuthIntent()
        const { token, expiresIn } = await exchangeCode(code)
        const user = await fetchUserInfo(token)
        setTaxisnet(token, user.afm, user.name, user.email, expiresIn)
        navigate(intent === 'recover' ? '/recover/confirm' : '/register/application', { replace: true })
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Σφάλμα σύνδεσης')
      }
    })()
  }, [params, navigate, setTaxisnet])

  if (error) {
    return (
      <AuthLayout pageTitle="Σφάλμα σύνδεσης">
        <div className="flex flex-col items-center gap-4 text-center">
          <BrandMark size={48} />
          <p className="m-0 max-w-md text-base font-bold text-ink">{error}</p>
          <button
            onClick={() => navigate(retryTo)}
            className="cursor-pointer rounded-xl bg-brand px-5 py-2.5 text-sm font-bold text-[#04150E] shadow-[0_8px_24px_-10px_rgba(16,185,129,0.7)] hover:bg-brand-bright"
          >
            Δοκιμάστε ξανά
          </button>
        </div>
      </AuthLayout>
    )
  }
  return (
    <AuthLayout pageTitle="Ολοκλήρωση σύνδεσης">
      <div className="flex flex-col items-center gap-4 text-center">
        <BrandMark size={48} className="animate-float-slow" />
        <p className="m-0 flex items-center gap-2 text-sm text-ink-muted" role="status">
          <span
            className="inline-block h-4 w-4 animate-spin rounded-full border-2 border-white/10 border-t-brand"
            aria-hidden="true"
          />
          Ολοκλήρωση ταυτοποίησης Taxisnet…
        </p>
      </div>
    </AuthLayout>
  )
}

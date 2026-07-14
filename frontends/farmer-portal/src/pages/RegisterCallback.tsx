import { useEffect, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { exchangeCode, fetchUserInfo, validateOAuthState } from '../api/oauth'
import { useAuthStore } from '../store/auth'

export default function RegisterCallback() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const setTaxisnet = useAuthStore((s) => s.setTaxisnet)
  const [error, setError] = useState('')

  useEffect(() => {
    const code = params.get('code')
    const state = params.get('state')
    if (!code || !validateOAuthState(state)) {
      setError('Μη έγκυρη απάντηση OAuth')
      return
    }
    ;(async () => {
      try {
        const token = await exchangeCode(code)
        const user = await fetchUserInfo(token)
        setTaxisnet(token, user.afm, user.name, user.email)
        navigate('/register/application', { replace: true })
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Σφάλμα σύνδεσης')
      }
    })()
  }, [params, navigate, setTaxisnet])

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <p className="text-red-600">{error}</p>
      </div>
    )
  }
  return (
    <div className="min-h-screen flex items-center justify-center bg-gray-50">
      <p className="text-gray-600">Ολοκλήρωση ταυτοποίησης Taxisnet…</p>
    </div>
  )
}

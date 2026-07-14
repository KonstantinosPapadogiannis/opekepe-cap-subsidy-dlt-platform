import { useEffect } from 'react'
import { startTaxisnetLogin } from '../api/oauth'

export default function Register() {
  useEffect(() => {
    startTaxisnetLogin().catch(console.error)
  }, [])
  return (
    <div className="min-h-screen flex items-center justify-center bg-gray-50">
      <p className="text-gray-600">Ανακατεύθυνση στο Taxisnet…</p>
    </div>
  )
}

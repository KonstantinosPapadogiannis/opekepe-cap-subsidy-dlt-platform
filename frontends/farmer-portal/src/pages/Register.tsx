import { useEffect } from 'react'
import { startTaxisnetLogin } from '../api/oauth'
import { BrandMark } from '../components/web3/Brand'

/** Μεταβατική σελίδα ανακατεύθυνσης προς την αυθεντικοποίηση Taxisnet. */
export default function Register() {
  useEffect(() => {
    startTaxisnetLogin().catch(console.error)
  }, [])
  return (
    <div className="relative flex min-h-screen flex-col items-center justify-center gap-4 bg-bg px-4 text-center">
      <div className="mesh-bg" />
      <div className="relative flex flex-col items-center gap-4">
        <BrandMark size={52} className="animate-float-slow" />
        <p className="m-0 text-lg font-bold text-ink">Ανακατεύθυνση στην αυθεντικοποίηση</p>
        <p className="m-0 flex items-center gap-2 text-sm text-ink-muted" role="status">
          <span className="h-4 w-4 animate-spin rounded-full border-2 border-white/10 border-t-brand" aria-hidden="true" />
          Μεταφέρεστε στο TaxisNet (ΑΑΔΕ)…
        </p>
      </div>
    </div>
  )
}

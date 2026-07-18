import { useEffect } from 'react'
import { setOAuthIntent, startTaxisnetLogin } from '../api/oauth'
import { AuthLayout } from '../components/layout/AuthLayout'
import { BrandMark } from '../components/web3/Brand'

/** Μεταβατική σελίδα ανακατεύθυνσης προς την αυθεντικοποίηση Taxisnet, για ανάκτηση πρόσβασης. */
export default function RecoverAccount() {
  useEffect(() => {
    setOAuthIntent('recover')
    startTaxisnetLogin().catch(console.error)
  }, [])
  return (
    <AuthLayout pageTitle="Ανακατεύθυνση">
      <div className="flex flex-col items-center gap-4 text-center">
        <BrandMark size={52} className="animate-float-slow" />
        <p className="m-0 text-lg font-bold text-ink">Ανακατεύθυνση στην αυθεντικοποίηση</p>
        <p className="m-0 flex items-center gap-2 text-sm text-ink-muted" role="status">
          <span className="h-4 w-4 animate-spin rounded-full border-2 border-white/10 border-t-brand" aria-hidden="true" />
          Μεταφέρεστε στο TaxisNet (ΑΑΔΕ)…
        </p>
      </div>
    </AuthLayout>
  )
}

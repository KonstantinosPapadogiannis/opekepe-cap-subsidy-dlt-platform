import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { wallet } from '../api/wallet'
import { useAuthStore } from '../store/auth'

export default function Login() {
  const navigate = useNavigate()
  const { isEnrolled, setUnlocked } = useAuthStore()
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const handleUnlock = async () => {
    setLoading(true)
    setError('')
    try {
      const status = await wallet.getStatus()
      if (!status.isEnrolled) {
        navigate('/register')
        return
      }
      await wallet.unlock(pin)
      setUnlocked(true)
      navigate('/dashboard')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Αποτυχία ξεκλειδώματος')
    } finally {
      setLoading(false)
    }
  }

  const handleWebAuthn = async () => {
    setLoading(true)
    setError('')
    try {
      await wallet.unlockWebAuthn()
      setUnlocked(true)
      navigate('/dashboard')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Αποτυχία βιομετρικής επαλήθευσης')
    } finally {
      setLoading(false)
    }
  }

  if (!isEnrolled) {
    return (
      <OrgLayout orgId="farmer" pageTitle="Είσοδος">
        <Alert variant="info">Δεν βρέθηκε εγγεγραμμένο wallet. Ξεκινήστε από την Εγγραφή.</Alert>
      </OrgLayout>
    )
  }

  return (
    <OrgLayout orgId="farmer" pageTitle="Είσοδος">
      <div className="max-w-md mx-auto">
        <Card>
          <h2 className="text-xl font-bold mb-2">Ξεκλείδωμα Wallet</h2>
          <p className="text-sm text-gray-500 mb-4">Εισάγετε PIN ή χρησιμοποιήστε βιομετρική επαλήθευση.</p>
          {error && <Alert variant="error" className="mb-4">{error}</Alert>}
          <Input label="PIN (6 ψηφία)" type="password" value={pin} onChange={(e) => setPin(e.target.value)} maxLength={6} />
          <div className="flex flex-col gap-2 mt-4">
            <Button orgColor="#33691E" loading={loading} onClick={handleUnlock}>Είσοδος με PIN</Button>
            <Button orgColor="#33691E" variant="outline" loading={loading} onClick={handleWebAuthn}>Είσοδος με βιομετρικά</Button>
          </div>
        </Card>
      </div>
    </OrgLayout>
  )
}

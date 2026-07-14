import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import { submitRegistration } from '../api/registration'

export default function RegisterApplication() {
  const navigate = useNavigate()
  const { taxisnetToken, taxisnetAfm, taxisnetName, taxisnetEmail, setTaxisnetEmail } = useAuthStore()
  const [phone, setPhone] = useState('')
  const [category, setCategory] = useState<'PROFESSIONAL' | 'YOUNG'>('PROFESSIONAL')
  const [birthYear, setBirthYear] = useState('1980')
  const [accepted, setAccepted] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  if (!taxisnetToken || !taxisnetAfm) {
    return (
      <OrgLayout orgId="farmer" pageTitle="Εγγραφή">
        <Alert variant="warning">Απαιτείται ταυτοποίηση Taxisnet. <Button orgColor="#33691E" onClick={() => navigate('/register')}>Σύνδεση Taxisnet</Button></Alert>
      </OrgLayout>
    )
  }

  const handleSubmit = async () => {
    if (!accepted) {
      setError('Αποδεχτείτε τους όρους χρήσης')
      return
    }
    setLoading(true)
    setError('')
    try {
      const res = await submitRegistration(taxisnetToken, {
        afm: taxisnetAfm,
        fullName: taxisnetName || '',
        email: taxisnetEmail || '',
        phone,
        category,
        birthYear: parseInt(birthYear, 10),
      })
      if (res.autoApproved) {
        navigate('/register/approved')
      } else {
        navigate('/register/pending')
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Αποτυχία υποβολής')
    } finally {
      setLoading(false)
    }
  }

  return (
    <OrgLayout orgId="farmer" pageTitle="Αίτηση Εγγραφής">
      <div className="max-w-xl mx-auto">
        <Card>
          <h2 className="text-xl font-bold mb-4">Αίτηση για κωδικό εγγραφής (OTP)</h2>
          <p className="text-sm text-gray-500 mb-4">
            Τα στοιχεία ταυτότητας προέρχονται από το Taxisnet και δεν μπορούν να αλλάξουν.
          </p>
          {error && <Alert variant="error" className="mb-4">{error}</Alert>}
          <div className="space-y-3">
            <Input label="ΑΦΜ" value={taxisnetAfm} readOnly />
            <Input label="Ονοματεπώνυμο" value={taxisnetName || ''} readOnly />
            <Input label="Email" value={taxisnetEmail || ''} onChange={(e) => setTaxisnetEmail(e.target.value)} />
            <Input label="Τηλέφωνο" value={phone} onChange={(e) => setPhone(e.target.value)} />
            <div>
              <label className="text-sm font-medium">Κατηγορία αγρότη</label>
              <select className="w-full border rounded-lg px-3 py-2 mt-1" value={category} onChange={(e) => setCategory(e.target.value as 'PROFESSIONAL' | 'YOUNG')}>
                <option value="PROFESSIONAL">Επαγγελματίας</option>
                <option value="YOUNG">Νέος αγρότης</option>
              </select>
            </div>
            <Input label="Έτος γέννησης" value={birthYear} onChange={(e) => setBirthYear(e.target.value)} />
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={accepted} onChange={(e) => setAccepted(e.target.checked)} />
              Αποδέχομαι τους όρους χρήσης της πύλης ΟΠΕΚΕΠΕ
            </label>
          </div>
          <Button className="mt-6 w-full" orgColor="#33691E" loading={loading} onClick={handleSubmit}>
            Υποβολή αίτησης
          </Button>
        </Card>
      </div>
    </OrgLayout>
  )
}

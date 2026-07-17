import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input, Select } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import { submitRegistration } from '../api/registration'

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] items-center gap-4 border-b border-[var(--border)] py-2.5 last:border-b-0">
      <dt className="text-sm text-ink-muted">{label}</dt>
      <dd className="m-0 font-mono text-sm text-ink">{value}</dd>
    </div>
  )
}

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
      <AuthLayout pageTitle="Εγγραφή">
        <div className="mx-auto max-w-lg space-y-6">
          <Alert variant="warning" title="Απαιτείται ταυτοποίηση Taxisnet">
            Για την εγγραφή απαιτείται πρώτα ταυτοποίηση με τους κωδικούς σας Taxisnet.
          </Alert>
          <Button onClick={() => navigate('/register')}>Σύνδεση με Taxisnet</Button>
        </div>
      </AuthLayout>
    )
  }

  const handleSubmit = async () => {
    if (!accepted) {
      setError('Για να συνεχίσετε, αποδεχθείτε τους όρους χρήσης')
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
      navigate(res.autoApproved ? '/register/approved' : '/register/pending')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Αποτυχία υποβολής')
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthLayout pageTitle="Αίτηση εγγραφής">
      <div className="mx-auto max-w-lg space-y-4">
        <div>
          <p className="m-0 text-sm text-ink-muted">Εγγραφή στην Πύλη Αγρότη</p>
          <h1 className="m-0 mt-0.5 text-xl font-bold text-ink">Αίτηση εγγραφής</h1>
        </div>

        {error && (
          <Alert variant="error" title="Υπάρχει πρόβλημα">
            {error}
          </Alert>
        )}

        <Card padding="sm" header={<CardHeader title="Στοιχεία ταυτοποίησης" subtitle="Από την ΑΑΔΕ — δεν τροποποιούνται" />}>
          <dl className="m-0">
            <Row label="ΑΦΜ" value={taxisnetAfm} />
            <Row label="Ονοματεπώνυμο" value={<span className="font-sans">{taxisnetName || '—'}</span>} />
          </dl>
        </Card>

        <Card padding="sm" header={<CardHeader title="Στοιχεία επικοινωνίας" />}>
          <div className="space-y-4">
            <Input
              label="Διεύθυνση email"
              helper="Στη διεύθυνση αυτή θα σταλεί ο κωδικός εγγραφής."
              type="email"
              value={taxisnetEmail || ''}
              onChange={(e) => setTaxisnetEmail(e.target.value)}
            />
            <Input label="Τηλέφωνο επικοινωνίας" type="tel" placeholder="6971234567" value={phone} onChange={(e) => setPhone(e.target.value)} />
            <Select label="Κατηγορία γεωργού" value={category} onChange={(e) => setCategory(e.target.value as 'PROFESSIONAL' | 'YOUNG')}>
              <option value="PROFESSIONAL">Επαγγελματίας γεωργός</option>
              <option value="YOUNG">Νέος γεωργός (έως 40 ετών)</option>
            </Select>
            <Input label="Έτος γέννησης" inputMode="numeric" value={birthYear} onChange={(e) => setBirthYear(e.target.value)} />
            <label className="flex cursor-pointer items-start gap-3 border-t border-[var(--border)] pt-4 text-sm text-ink-muted">
              <input
                type="checkbox"
                checked={accepted}
                onChange={(e) => setAccepted(e.target.checked)}
                className="mt-0.5 h-5 w-5 shrink-0 cursor-pointer accent-brand"
              />
              Αποδέχομαι τους όρους χρήσης της Πύλης Αγρότη ΟΠΕΚΕΠΕ και συναινώ στην επεξεργασία των
              στοιχείων μου.
            </label>
          </div>
        </Card>

        <Button size="lg" fullWidth loading={loading} onClick={handleSubmit}>
          Υποβολή αίτησης εγγραφής
        </Button>
      </div>
    </AuthLayout>
  )
}

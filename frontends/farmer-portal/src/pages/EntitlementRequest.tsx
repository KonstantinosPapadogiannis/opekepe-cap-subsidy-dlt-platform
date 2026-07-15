import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Plus, Trash2, Award, AlertCircle, Send, Info } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input, Select } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { Modal } from '../components/ui/Modal'
import { useAuthStore } from '../store/auth'
import { useFarmer, useSubmitEntitlementRequest } from '../api/farmer'

const KAP_PERIOD = '2023-2027'

const LAND_USE: { value: string; label: string }[] = [
  { value: 'AC', label: 'Αρόσιμη Γη (AC)' },
  { value: 'PC', label: 'Μόνιμες Καλλιέργειες (PC)' },
  { value: 'PG', label: 'Μόνιμοι Βοσκότοποι (PG)' },
]

interface ParcelForm {
  parcelId: string
  hectares: string
  landUseCode: string
}
const emptyParcel = (): ParcelForm => ({ parcelId: '', hectares: '', landUseCode: 'AC' })

export default function EntitlementRequest() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? ''
  const { data: farmer } = useFarmer(effectiveFarmerId)
  const submit = useSubmitEntitlementRequest()

  const [parcels, setParcels] = useState<ParcelForm[]>([emptyParcel()])
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [showConfirm, setShowConfirm] = useState(false)
  const [done, setDone] = useState(false)

  const update = (i: number, field: keyof ParcelForm, value: string) =>
    setParcels((prev) => prev.map((p, idx) => (idx === i ? { ...p, [field]: value } : p)))
  const add = () => setParcels((prev) => [...prev, emptyParcel()])
  const remove = (i: number) => setParcels((prev) => prev.filter((_, idx) => idx !== i))

  const totalHa = parcels.reduce((s, p) => s + (parseFloat(p.hectares) || 0), 0)

  const validate = (): boolean => {
    const e: Record<string, string> = {}
    parcels.forEach((p, i) => {
      if (!p.parcelId.trim()) e[`p-${i}-id`] = 'Απαιτείται κωδικός τεμαχίου'
      const ha = parseFloat(p.hectares)
      if (isNaN(ha) || ha <= 0) e[`p-${i}-ha`] = 'Εισάγετε έγκυρα εκτάρια'
    })
    setErrors(e)
    return Object.keys(e).length === 0
  }

  const onSubmit = () => {
    if (!validate()) return
    setShowConfirm(true)
  }

  const onConfirmed = async () => {
    setShowConfirm(false)
    try {
      await submit.mutateAsync({
        parcels: parcels.map((p) => ({
          parcelId: p.parcelId,
          hectares: parseFloat(p.hectares),
          landUseCode: p.landUseCode,
        })),
      })
      setDone(true)
    } catch {
      // surfaced via submit.isError
    }
  }

  if (done) {
    return (
      <OrgLayout orgId="farmer" pageTitle="Αίτηση Δικαιωμάτων">
        <div className="max-w-2xl mx-auto">
          <Card>
            <div className="text-center py-8 space-y-4">
              <div className="w-16 h-16 mx-auto bg-green-100 rounded-full flex items-center justify-center">
                <Award size={32} className="text-green-600" />
              </div>
              <h2 className="text-2xl font-bold text-gray-900">Η αίτηση δικαιωμάτων υποβλήθηκε!</h2>
              <p className="text-gray-500 text-sm max-w-md mx-auto">
                Η αίτησή σας καταχωρήθηκε στο blockchain, υπογεγραμμένη με το δικό σας πιστοποιητικό.
                Θα ελεγχθεί από ΑΑΔΕ, Περιφέρεια και ΛΠΙΣ και θα εγκριθεί το εθνικό απόθεμα από το
                Υπουργείο. <strong>Θα ενημερωθείτε με email</strong> για την έκδοση ή απόρριψη των
                δικαιωμάτων σας (αριθμός και αξία).
              </p>
              <div className="flex gap-3 justify-center">
                <Button variant="secondary" onClick={() => navigate('/')}>Πίνακάς μου</Button>
                <Button orgColor="#33691E" onClick={() => navigate('/entitlements')}>Τα Δικαιώματά μου</Button>
              </div>
            </div>
          </Card>
        </div>
      </OrgLayout>
    )
  }

  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Αίτηση Χορήγησης Δικαιωμάτων"
      breadcrumb={[{ label: 'Πίνακας μου', path: '/' }, { label: 'Αίτηση Δικαιωμάτων' }]}
    >
      <div className="max-w-3xl mx-auto space-y-6">
        <Alert variant="info" title="Δικαιώματα Βασικής Ενίσχυσης — μία φορά ανά περίοδο ΚΑΠ">
          Τα δικαιώματα χορηγούνται μία φορά για την περίοδο ΚΑΠ {KAP_PERIOD}, με βάση τα επιλέξιμα
          εκτάριά σας. Αφού εκδοθούν, τα ενεργοποιείτε κάθε έτος υποβάλλοντας ΕΑΕ.
        </Alert>

        {submit.isError && (
          <Alert variant="error" title="Σφάλμα υποβολής">
            {submit.error?.message ?? 'Δεν ήταν δυνατή η υποβολή. Δοκιμάστε ξανά.'}
          </Alert>
        )}

        {/* Farmer info */}
        <Card header={<CardHeader title="Στοιχεία Αγρότη" />}>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
            {[
              { label: 'ΑΦΜ', value: (farmer?.afm ?? effectiveFarmerId) || '—' },
              { label: 'Ονοματεπώνυμο', value: farmer ? `${farmer.firstName} ${farmer.lastName}` : '—' },
              { label: 'Κατηγορία', value: farmer?.category === 'YOUNG' ? 'Νέος Αγρότης' : 'Επαγγελματίας' },
              { label: 'Περίοδος ΚΑΠ', value: KAP_PERIOD },
            ].map(({ label, value }) => (
              <div key={label}>
                <p className="text-xs text-gray-500">{label}</p>
                <p className="text-sm font-semibold text-gray-900 mt-0.5">{value}</p>
              </div>
            ))}
          </div>
        </Card>

        {/* Parcels */}
        <Card
          header={
            <CardHeader
              title="Δηλωμένα Αγροτεμάχια"
              subtitle={`${parcels.length} τεμάχια · ${totalHa.toFixed(2)} ha σύνολο`}
              action={<Button variant="secondary" size="sm" onClick={add} icon={<Plus size={14} />}>Προσθήκη</Button>}
            />
          }
        >
          <div className="space-y-4">
            {parcels.map((parcel, i) => (
              <div key={i} className="p-4 bg-gray-50 rounded-xl border border-gray-200 space-y-3">
                <div className="flex items-center justify-between">
                  <p className="text-sm font-semibold text-gray-700">Αγροτεμάχιο {i + 1}</p>
                  {parcels.length > 1 && (
                    <Button variant="ghost" size="sm" onClick={() => remove(i)} icon={<Trash2 size={14} />}
                      className="text-red-500 hover:text-red-700 hover:bg-red-50" />
                  )}
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                  <Input
                    label="Κωδικός Τεμαχίου (ΛΠΙΣ)"
                    placeholder="π.χ. GR_LA_4101_0012_001"
                    value={parcel.parcelId}
                    onChange={(e) => update(i, 'parcelId', e.target.value)}
                    error={errors[`p-${i}-id`]}
                    required
                  />
                  <Input
                    label="Εκτάρια (ha)"
                    type="number"
                    step="0.01"
                    min="0.01"
                    placeholder="π.χ. 22.50"
                    value={parcel.hectares}
                    onChange={(e) => update(i, 'hectares', e.target.value)}
                    error={errors[`p-${i}-ha`]}
                    required
                  />
                  <Select label="Χρήση Γης" value={parcel.landUseCode} onChange={(e) => update(i, 'landUseCode', e.target.value)}>
                    {LAND_USE.map((lu) => <option key={lu.value} value={lu.value}>{lu.label}</option>)}
                  </Select>
                </div>
              </div>
            ))}
          </div>
          {errors.form && (
            <div className="flex items-center gap-2 text-red-600 text-sm mt-3">
              <AlertCircle size={14} /> {errors.form}
            </div>
          )}
        </Card>

        {/* Submit */}
        <Card>
          <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
            <div>
              <p className="text-sm text-gray-600"><strong>Σύνολο:</strong> {parcels.length} τεμάχια · {totalHa.toFixed(2)} ha</p>
              <p className="text-xs text-gray-400 mt-1 flex items-center gap-1">
                <Info size={12} /> Η αίτηση υπογράφεται ψηφιακά με το X.509 πιστοποιητικό σας (self-custody).
              </p>
            </div>
            <Button orgColor="#33691E" size="lg" onClick={onSubmit} loading={submit.isPending} icon={<Send size={16} />}>
              Υποβολή Αίτησης Δικαιωμάτων
            </Button>
          </div>
        </Card>
      </div>

      <Modal
        open={showConfirm}
        onClose={() => setShowConfirm(false)}
        title="Επιβεβαίωση Αίτησης Δικαιωμάτων"
        footer={
          <>
            <Button variant="secondary" onClick={() => setShowConfirm(false)}>Ακύρωση</Button>
            <Button orgColor="#33691E" onClick={onConfirmed} loading={submit.isPending}>Επιβεβαίωση & Υπογραφή</Button>
          </>
        }
      >
        <div className="space-y-4">
          <Alert variant="warning">
            Θα υπογράψετε την αίτηση <strong>δύο φορές</strong> με το wallet σας (πρόταση + συναλλαγή)
            και θα καταχωρηθεί <strong>αμετάβλητα</strong> στο blockchain.
          </Alert>
          <div className="space-y-2 text-sm">
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">ΑΦΜ:</span><span className="font-medium">{farmer?.afm ?? effectiveFarmerId}</span>
            </div>
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">Περίοδος ΚΑΠ:</span><span className="font-medium">{KAP_PERIOD}</span>
            </div>
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">Τεμάχια:</span><span className="font-medium">{parcels.length}</span>
            </div>
            <div className="flex justify-between py-1.5">
              <span className="text-gray-500">Σύνολο εκταρίων:</span><span className="font-medium">{totalHa.toFixed(2)} ha</span>
            </div>
          </div>
        </div>
      </Modal>
    </OrgLayout>
  )
}

import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Plus, Trash2, CheckSquare, Square, AlertCircle, Send } from 'lucide-react'
import { OrgLayout } from '../../components/layout/OrgLayout'
import { Card, CardHeader } from '../../components/ui/Card'
import { Button } from '../../components/ui/Button'
import { Input, Select } from '../../components/ui/Input'
import { Alert } from '../../components/ui/Alert'
import { Modal } from '../../components/ui/Modal'
import { useAuthStore } from '../../store/auth'
import { useFarmer, useSubmitApplication } from '../../api/farmer'
import { useWallet } from '../../hooks/useWallet'
import type { SubsidyScheme, LandType } from '../../types'

const SCHEMES: { id: SubsidyScheme; label: string; description: string }[] = [
  {
    id: 'BISS',
    label: 'Βασική Εισοδηματική Στήριξη (BISS)',
    description: 'Βασική ενίσχυση βιωσιμότητας για κάθε επιλέξιμο εκτάριο',
  },
  {
    id: 'CRISS',
    label: 'Συμπληρωματική Αναδιανεμητική (CRISS)',
    description: 'Επιπλέον ενίσχυση για τα πρώτα εκτάρια (μέχρι 30 Ha)',
  },
  {
    id: 'ECO-SCHEME',
    label: 'Οικολογικό Πρόγραμμα (Eco-Scheme)',
    description: 'Ενίσχυση για περιβαλλοντικές πρακτικές',
  },
  {
    id: 'CIS-YOUNG-FARMER',
    label: 'Συμπληρωματική Νέων Αγροτών (CIS)',
    description: 'Για αγρότες κάτω των 40 ετών (έως 5 χρόνια)',
  },
  {
    id: 'ORGANIC',
    label: 'Βιολογική Γεωργία',
    description: 'Ενίσχυση για βιολογική/μεταβατική γεωργία',
  },
]

const LAND_TYPES: { value: LandType; label: string }[] = [
  { value: 'ARABLE', label: 'Αρόσιμη Γη' },
  { value: 'PERMANENT_CROPS', label: 'Μόνιμες Καλλιέργειες' },
  { value: 'PASTURE', label: 'Βοσκότοποι' },
  { value: 'FALLOW', label: 'Αγρανάπαυση' },
]

interface ParcelForm {
  parcelId: string
  declaredHectares: string
  landType: LandType
  municipality: string
}

function emptyParcel(): ParcelForm {
  return { parcelId: '', declaredHectares: '', landType: 'ARABLE', municipality: '' }
}

export default function SubsidyForm() {
  const navigate = useNavigate()
  const { farmerId } = useAuthStore()
  const effectiveFarmerId = farmerId ?? 'FARMER-001'
  const { data: farmer } = useFarmer(effectiveFarmerId)
  const { sign } = useWallet()
  const submitMutation = useSubmitApplication()

  const [selectedSchemes, setSelectedSchemes] = useState<SubsidyScheme[]>(['BISS'])
  const [parcels, setParcels] = useState<ParcelForm[]>([emptyParcel()])
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [showConfirmModal, setShowConfirmModal] = useState(false)
  const [submitSuccess, setSubmitSuccess] = useState(false)

  const toggleScheme = (scheme: SubsidyScheme) => {
    setSelectedSchemes((prev) =>
      prev.includes(scheme) ? prev.filter((s) => s !== scheme) : [...prev, scheme]
    )
  }

  const updateParcel = (index: number, field: keyof ParcelForm, value: string) => {
    setParcels((prev) => prev.map((p, i) => i === index ? { ...p, [field]: value } : p))
  }

  const addParcel = () => setParcels((prev) => [...prev, emptyParcel()])
  const removeParcel = (index: number) => setParcels((prev) => prev.filter((_, i) => i !== index))

  const validate = (): boolean => {
    const newErrors: Record<string, string> = {}
    if (selectedSchemes.length === 0) {
      newErrors.schemes = 'Επιλέξτε τουλάχιστον ένα καθεστώς'
    }
    parcels.forEach((p, i) => {
      if (!p.parcelId.trim()) newErrors[`parcel-${i}-id`] = 'Απαιτείται κωδικός τεμαχίου'
      const ha = parseFloat(p.declaredHectares)
      if (isNaN(ha) || ha <= 0) newErrors[`parcel-${i}-ha`] = 'Εισάγετε έγκυρα εκτάρια'
      if (!p.municipality.trim()) newErrors[`parcel-${i}-mun`] = 'Απαιτείται δήμος/κοινότητα'
    })
    setErrors(newErrors)
    return Object.keys(newErrors).length === 0
  }

  const totalHectares = parcels.reduce((s, p) => s + (parseFloat(p.declaredHectares) || 0), 0)

  const handleSubmit = async () => {
    if (!validate()) return
    setShowConfirmModal(true)
  }

  const handleConfirmedSubmit = async () => {
    setShowConfirmModal(false)
    try {
      // Sign the payload
      const payload = JSON.stringify({
        farmerId: effectiveFarmerId,
        subsidyYear: 2025,
        schemes: selectedSchemes,
        totalHectares,
        timestamp: new Date().toISOString(),
      })
      await sign(payload)

      await submitMutation.mutateAsync({
        farmerId: effectiveFarmerId,
        subsidyYear: 2025,
        schemes: selectedSchemes,
        parcels: parcels.map((p) => ({
          parcelId: p.parcelId,
          declaredHectares: parseFloat(p.declaredHectares),
          landType: p.landType,
          municipality: p.municipality,
        })),
      })
      setSubmitSuccess(true)
    } catch {
      // error handled by mutation
    }
  }

  if (submitSuccess) {
    return (
      <OrgLayout orgId="farmer" pageTitle="Υποβολή ΕΑΕ">
        <div className="max-w-2xl mx-auto">
          <Card>
            <div className="text-center py-8 space-y-4">
              <div className="w-16 h-16 mx-auto bg-green-100 rounded-full flex items-center justify-center">
                <CheckSquare size={32} className="text-green-600" />
              </div>
              <h2 className="text-2xl font-bold text-gray-900">
                Η αίτησή σας υποβλήθηκε επιτυχώς!
              </h2>
              <p className="text-gray-500 text-sm">
                Η ΕΑΕ σας έχει καταχωρηθεί στο blockchain και βρίσκεται σε επεξεργασία.
              </p>
              <div className="flex gap-3 justify-center">
                <Button
                  variant="secondary"
                  onClick={() => navigate('/farmer')}
                >
                  Πίνακάς μου
                </Button>
                <Button orgColor="#33691E" onClick={() => navigate('/farmer/applications')}>
                  Οι Αιτήσεις μου
                </Button>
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
      pageTitle="Νέα Ενιαία Αίτηση Ενίσχυσης (ΕΑΕ)"
      breadcrumb={[
        { label: 'Πίνακας μου', path: '/farmer' },
        { label: 'Νέα ΕΑΕ' },
      ]}
    >
      <div className="max-w-3xl mx-auto space-y-6">
        {submitMutation.isError && (
          <Alert variant="error" title="Σφάλμα υποβολής">
            Δεν ήταν δυνατή η υποβολή της αίτησης. Παρακαλώ δοκιμάστε ξανά.
          </Alert>
        )}

        {/* Farmer info */}
        <Card header={<CardHeader title="Στοιχεία Αγρότη" />}>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
            {[
              { label: 'Farmer ID', value: effectiveFarmerId },
              { label: 'Ονοματεπώνυμο', value: farmer ? `${farmer.firstName} ${farmer.lastName}` : '—' },
              { label: 'ΑΦΜ', value: farmer?.afm ?? '—' },
              { label: 'Κατηγορία', value: farmer?.category === 'YOUNG' ? 'Νέος Αγρότης' : 'Επαγγελματίας' },
            ].map(({ label, value }) => (
              <div key={label}>
                <p className="text-xs text-gray-500">{label}</p>
                <p className="text-sm font-semibold text-gray-900 mt-0.5">{value}</p>
              </div>
            ))}
          </div>
          <div className="mt-3 p-3 bg-blue-50 rounded-lg border border-blue-100">
            <p className="text-xs text-blue-700">
              <strong>Επιδοτικό Έτος 2025</strong> — Η αίτηση θα υπογραφεί ψηφιακά με το X.509 πιστοποιητικό σας.
            </p>
          </div>
        </Card>

        {/* Schemes */}
        <Card header={<CardHeader title="Επιλογή Καθεστώτων Ενίσχυσης" />}>
          {errors.schemes && (
            <div className="flex items-center gap-2 text-red-600 text-sm mb-3">
              <AlertCircle size={14} />
              {errors.schemes}
            </div>
          )}
          <div className="space-y-3">
            {SCHEMES.map((scheme) => {
              const selected = selectedSchemes.includes(scheme.id)
              return (
                <div
                  key={scheme.id}
                  onClick={() => toggleScheme(scheme.id)}
                  className={`flex items-start gap-3 p-4 rounded-xl border-2 cursor-pointer transition-all ${
                    selected
                      ? 'border-green-500 bg-green-50'
                      : 'border-gray-200 hover:border-gray-300 bg-white'
                  }`}
                >
                  <div className="mt-0.5 shrink-0">
                    {selected ? (
                      <CheckSquare size={18} className="text-green-600" />
                    ) : (
                      <Square size={18} className="text-gray-400" />
                    )}
                  </div>
                  <div>
                    <p className={`text-sm font-semibold ${selected ? 'text-green-800' : 'text-gray-700'}`}>
                      {scheme.label}
                    </p>
                    <p className="text-xs text-gray-500 mt-0.5">{scheme.description}</p>
                  </div>
                </div>
              )
            })}
          </div>
        </Card>

        {/* Parcels */}
        <Card
          header={
            <CardHeader
              title="Αγροτεμάχια"
              subtitle={`${parcels.length} τεμάχια · ${totalHectares.toFixed(2)} ha σύνολο`}
              action={
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={addParcel}
                  icon={<Plus size={14} />}
                >
                  Προσθήκη
                </Button>
              }
            />
          }
        >
          <div className="space-y-4">
            {parcels.map((parcel, index) => (
              <div key={index} className="p-4 bg-gray-50 rounded-xl border border-gray-200 space-y-3">
                <div className="flex items-center justify-between">
                  <p className="text-sm font-semibold text-gray-700">
                    Αγροτεμάχιο {index + 1}
                  </p>
                  {parcels.length > 1 && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => removeParcel(index)}
                      icon={<Trash2 size={14} />}
                      className="text-red-500 hover:text-red-700 hover:bg-red-50"
                    />
                  )}
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <Input
                    label="Κωδικός Τεμαχίου"
                    placeholder="π.χ. GR-ATT-2025-001"
                    value={parcel.parcelId}
                    onChange={(e) => updateParcel(index, 'parcelId', e.target.value)}
                    error={errors[`parcel-${index}-id`]}
                    required
                  />
                  <Input
                    label="Δηλωθέντα Εκτάρια (ha)"
                    type="number"
                    step="0.01"
                    min="0.01"
                    placeholder="π.χ. 5.50"
                    value={parcel.declaredHectares}
                    onChange={(e) => updateParcel(index, 'declaredHectares', e.target.value)}
                    error={errors[`parcel-${index}-ha`]}
                    required
                  />
                  <Select
                    label="Κατηγορία Γης"
                    value={parcel.landType}
                    onChange={(e) => updateParcel(index, 'landType', e.target.value as LandType)}
                  >
                    {LAND_TYPES.map((lt) => (
                      <option key={lt.value} value={lt.value}>{lt.label}</option>
                    ))}
                  </Select>
                  <Input
                    label="Δήμος / Κοινότητα"
                    placeholder="π.χ. Χαλκίδα"
                    value={parcel.municipality}
                    onChange={(e) => updateParcel(index, 'municipality', e.target.value)}
                    error={errors[`parcel-${index}-mun`]}
                    required
                  />
                </div>
              </div>
            ))}
          </div>
        </Card>

        {/* Summary & submit */}
        <Card>
          <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
            <div>
              <p className="text-sm text-gray-600">
                <strong>Σύνολο:</strong> {parcels.length} τεμάχια · {totalHectares.toFixed(2)} ha ·{' '}
                {selectedSchemes.length} καθεστώτα
              </p>
              <p className="text-xs text-gray-400 mt-1">
                Η αίτηση θα υπογραφεί ψηφιακά και θα καταχωρηθεί αμετάβλητα στο blockchain.
              </p>
            </div>
            <Button
              orgColor="#33691E"
              size="lg"
              onClick={handleSubmit}
              loading={submitMutation.isPending}
              icon={<Send size={16} />}
            >
              Υποβολή ΕΑΕ
            </Button>
          </div>
        </Card>
      </div>

      {/* Confirm modal */}
      <Modal
        open={showConfirmModal}
        onClose={() => setShowConfirmModal(false)}
        title="Επιβεβαίωση Υποβολής ΕΑΕ"
        footer={
          <>
            <Button variant="secondary" onClick={() => setShowConfirmModal(false)}>
              Ακύρωση
            </Button>
            <Button orgColor="#33691E" onClick={handleConfirmedSubmit} loading={submitMutation.isPending}>
              Επιβεβαίωση & Υποβολή
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <Alert variant="warning">
            Η υποβολή της αίτησης είναι <strong>αμετάβλητη</strong> και θα καταχωρηθεί στο
            Hyperledger Fabric blockchain. Ελέγξτε τα στοιχεία σας πριν συνεχίσετε.
          </Alert>
          <div className="space-y-2 text-sm">
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">Αγρότης:</span>
              <span className="font-medium">{farmer ? `${farmer.firstName} ${farmer.lastName}` : effectiveFarmerId}</span>
            </div>
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">Έτος:</span>
              <span className="font-medium">2025</span>
            </div>
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">Τεμάχια:</span>
              <span className="font-medium">{parcels.length}</span>
            </div>
            <div className="flex justify-between py-1.5 border-b border-gray-100">
              <span className="text-gray-500">Σύνολο Ha:</span>
              <span className="font-medium">{totalHectares.toFixed(2)} ha</span>
            </div>
            <div className="flex justify-between py-1.5">
              <span className="text-gray-500">Καθεστώτα:</span>
              <span className="font-medium">{selectedSchemes.join(', ')}</span>
            </div>
          </div>
        </div>
      </Modal>
    </OrgLayout>
  )
}

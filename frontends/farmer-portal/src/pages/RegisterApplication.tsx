import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import axios from 'axios'
import { clsx } from 'clsx'
import { UploadCloud, FileCheck2 } from 'lucide-react'
import { AuthLayout } from '../components/layout/AuthLayout'
import { Card, CardHeader } from '../components/ui/Card'
import { Button } from '../components/ui/Button'
import { Input, Select } from '../components/ui/Input'
import { Alert } from '../components/ui/Alert'
import { useAuthStore } from '../store/auth'
import {
  getRegistrationEligibility,
  submitRegistration,
  uploadDiploma,
  type RegistrationEligibility,
} from '../api/registration'

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] items-center gap-4 border-b border-[var(--border)] py-2.5 last:border-b-0">
      <dt className="text-sm text-ink-muted">{label}</dt>
      <dd className="m-0 font-mono text-sm text-ink">{value}</dd>
    </div>
  )
}

// DiplomaField — young-farmer diploma upload, styled to match the dark-glass form
// (same radius/border/bg tokens as Input). A hidden native input behind a labelled
// button; all states designed (default / hover / selected / focus-visible / error).
function DiplomaField({
  file,
  error,
  onSelect,
}: {
  file: File | null
  error?: string
  onSelect: (f: File | null) => void
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-sm font-semibold text-ink">
        Πτυχίο / Τίτλος σπουδών
        <span className="ml-1 font-normal text-ink-faint">(υποχρεωτικό)</span>
      </span>
      <button
        type="button"
        onClick={() => inputRef.current?.click()}
        className={clsx(
          'group flex w-full items-center gap-3 rounded-xl border px-3.5 py-3 text-left transition-all duration-150',
          'bg-white/[0.03] hover:bg-white/[0.05]',
          'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand/30',
          file
            ? 'border-brand/50'
            : error
              ? 'border-rose/60'
              : 'border-[var(--border)] hover:border-brand/50',
        )}
      >
        <span
          className={clsx(
            'flex h-9 w-9 shrink-0 items-center justify-center rounded-lg transition-colors duration-150',
            file ? 'bg-brand/15 text-brand' : 'bg-white/[0.04] text-ink-faint group-hover:text-ink-muted',
          )}
        >
          {file ? <FileCheck2 size={18} /> : <UploadCloud size={18} />}
        </span>
        <span className="min-w-0 flex-1">
          {file ? (
            <>
              <span className="block truncate text-sm font-medium text-ink">{file.name}</span>
              <span className="block text-xs text-ink-muted">
                {(file.size / 1024 / 1024).toFixed(2)} MB · Πατήστε για αλλαγή
              </span>
            </>
          ) : (
            <>
              <span className="block text-sm font-medium text-ink">Επιλέξτε το αρχείο του πτυχίου</span>
              <span className="block text-xs text-ink-muted">Μόνο PDF, έως 10 MB</span>
            </>
          )}
        </span>
      </button>
      <input
        ref={inputRef}
        type="file"
        accept="application/pdf"
        className="sr-only"
        onChange={(e) => onSelect(e.target.files?.[0] ?? null)}
      />
      {error ? (
        <p className="m-0 text-xs font-semibold text-rose">{error}</p>
      ) : (
        <p className="m-0 text-xs text-ink-muted">
          Ως νέος γεωργός, επισυνάψτε το πτυχίο/τίτλο σπουδών σας — θα ελεγχθεί από υπάλληλο του ΟΠΕΚΕΠΕ.
        </p>
      )}
    </div>
  )
}

export default function RegisterApplication() {
  const navigate = useNavigate()
  const { taxisnetToken, taxisnetAfm, taxisnetName, taxisnetEmail, setTaxisnetEmail } = useAuthStore()
  // ΔΕΥΤΕΡΟ ΦΡΑΓΜΑ: εδώ, και μόνο εδώ, ξέρουμε επιτέλους ΠΟΙΟ ΑΦΜ ζητά εγγραφή —
  // το Taxisnet μόλις το πιστοποίησε. Ρωτάμε τον ΟΠΕΚΕΠΕ πριν δείξουμε φόρμα.
  //
  // Ο έλεγχος τρέχει ΚΑΙ στην υποβολή, στον server· αυτός εδώ δεν τον αντικαθιστά
  // και δεν είναι το μέτρο ασφαλείας. Είναι που ένας ήδη εγγεγραμμένος αγρότης δεν
  // πρέπει να συμπληρώσει τηλέφωνο, έτος γέννησης και να ΑΝΕΒΑΣΕΙ ΠΤΥΧΙΟ για να
  // μάθει στο τέλος ότι απαγορευόταν εξαρχής — το πτυχίο καρφιτσώνεται μόνιμα σε
  // δύο κόμβους IPFS και δεν ξεκαρφιτσώνεται επειδή η αίτηση απορρίφθηκε μετά.
  const [checking, setChecking] = useState(true)
  const [phone, setPhone] = useState('')
  const [category, setCategory] = useState<'PROFESSIONAL' | 'YOUNG'>('PROFESSIONAL')
  const [birthYear, setBirthYear] = useState('')
  const [accepted, setAccepted] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [diplomaFile, setDiplomaFile] = useState<File | null>(null)
  const [youngHintAck, setYoungHintAck] = useState(false)
  // Μόνιμος κανόνας: κάθε νέος γεωργός (YOUNG) υποχρεούται να ανεβάσει το πτυχίο του·
  // ο επαγγελματίας (PROFESSIONAL) ποτέ. Δεν υπάρχει feature flag — είναι πάγια πολιτική.
  const gated = category === 'YOUNG'

  // Καθήκον ενημέρωσης: όταν από το έτος γέννησης προκύπτει ηλικία ≤40 αλλά ο αγρότης
  // έχει αφήσει «Επαγγελματίας», ενδέχεται να χάνει την προσαύξηση 25% χωρίς να το ξέρει.
  // ΔΕΝ του επιβάλλουμε κατηγορία: η CIS-YF (Καν. (ΕΕ) 2021/2115 άρ. 30) είναι καθεστώς
  // που ζητά ο ίδιος, και η ηλικία είναι αναγκαία αλλά όχι επαρκής προϋπόθεση — χρειάζεται
  // και τίτλο σπουδών. Τον ενημερώνουμε και επιλέγει ο ίδιος, συνειδητά.
  const birthYearNum = /^\d{4}$/.test(birthYear.trim()) ? parseInt(birthYear, 10) : NaN
  const declaredAge = Number.isNaN(birthYearNum) ? NaN : new Date().getFullYear() - birthYearNum
  const mayBeYoung =
    category === 'PROFESSIONAL' && !Number.isNaN(declaredAge) && declaredAge >= 18 && declaredAge <= 40
  const showYoungHint = mayBeYoung && !youngHintAck

  useEffect(() => {
    // Χωρίς token δεν υπάρχει τι να ελεγχθεί — και δεν χρειάζεται να πειραχθεί το
    // `checking`: η επιστροφή «απαιτείται ταυτοποίηση» παρακάτω προηγείται του
    // spinner, οπότε αυτή η περίπτωση δεν φτάνει ποτέ να τον δει.
    if (!taxisnetToken) return
    let cancelled = false
    ;(async () => {
      try {
        const decision = await getRegistrationEligibility(taxisnetToken)
        if (cancelled) return
        if (!decision.allowed) {
          navigate('/register/blocked', { replace: true, state: { eligibility: decision } })
          return
        }
      } catch {
        // Ο έλεγχος είναι ΒΟΛΕΥΜΑ, όχι φύλακας: αν δεν απαντήσει (δίκτυο, παλιότερο
        // backend χωρίς τη διαδρομή), αφήνουμε τη φόρμα να ανοίξει. Ο πραγματικός
        // φύλακας τρέχει στην υποβολή και δεν παρακάμπτεται — το χειρότερο που
        // μπορεί να συμβεί εδώ είναι να δει ο αγρότης την άρνηση ένα βήμα αργότερα.
      }
      if (!cancelled) setChecking(false)
    })()
    return () => {
      cancelled = true
    }
  }, [taxisnetToken, navigate])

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

  if (checking) {
    return (
      <AuthLayout pageTitle="Έλεγχος στοιχείων">
        <div className="flex flex-col items-center gap-4 text-center">
          <span className="h-8 w-8 animate-spin rounded-full border-2 border-white/10 border-t-brand" aria-hidden="true" />
          <p className="m-0 text-sm text-ink-muted" role="status">
            Έλεγχος μητρώου για το ΑΦΜ σας…
          </p>
        </div>
      </AuthLayout>
    )
  }

  const handleSubmit = async () => {
    if (!accepted) {
      setError('Για να συνεχίσετε, αποδεχθείτε τους όρους χρήσης')
      return
    }
    // Έλεγχος εγκυρότητας έτους γέννησης — για ΚΑΘΕ αγρότη. Το πεδίο ξεκινά κενό, οπότε
    // πρέπει να δοθεί έγκυρο 4ψήφιο έτος που να αντιστοιχεί σε ενήλικο (≥18 ετών).
    const currentYear = new Date().getFullYear()
    const yearNum = parseInt(birthYear, 10)
    if (!/^\d{4}$/.test(birthYear.trim()) || Number.isNaN(yearNum) || yearNum < 1900 || currentYear - yearNum < 18) {
      setError('Συμπληρώστε έγκυρο έτος γέννησης (4 ψηφία· ο αγρότης πρέπει να είναι τουλάχιστον 18 ετών).')
      return
    }
    // Young-farmer age rule (CIS-YF ≤40) — check early so the farmer gets a clear
    // message here, instead of a cryptic on-chain rejection at staff approval.
    if (category === 'YOUNG') {
      const age = currentYear - yearNum
      if (age > 40) {
        setError(
          `Οι «Νέοι Γεωργοί» είναι έως 40 ετών — με έτος γέννησης ${birthYear} προκύπτει ηλικία ${age}. ` +
            'Διορθώστε το έτος γέννησης ή επιλέξτε «Επαγγελματίας γεωργός».',
        )
        return
      }
    }
    if (gated && !diplomaFile) {
      setError('Ως νέος γεωργός, απαιτείται η μεταφόρτωση του πτυχίου σας')
      return
    }
    // Η υποβολή μπλοκάρεται μία φορά μέχρι να απαντήσει στην ενημέρωση για τους νέους
    // γεωργούς — ώστε να μη χάσει την προσαύξηση επειδή απλώς δεν πρόσεξε το πεδίο.
    if (showYoungHint) {
      setError('Απαντήστε πρώτα στην ενημέρωση για την κατηγορία «Νέος Γεωργός» παραπάνω.')
      return
    }
    setLoading(true)
    setError('')
    try {
      // Young-farmer gate: pin the diploma first, then submit with its CID.
      let degreeIpfsCid: string | undefined
      if (gated && diplomaFile) {
        degreeIpfsCid = (await uploadDiploma(taxisnetToken, diplomaFile)).cid
      }
      const res = await submitRegistration(taxisnetToken, {
        afm: taxisnetAfm,
        fullName: taxisnetName || '',
        email: taxisnetEmail || '',
        phone,
        category,
        birthYear: parseInt(birthYear, 10),
        degreeIpfsCid,
      })
      navigate(res.autoApproved ? '/register/approved' : '/register/pending')
    } catch (e) {
      // ΤΡΙΤΟ ΦΡΑΓΜΑ, το μόνο αυθεντικό: η άρνηση του server. Το σώμα του 409 ΕΙΝΑΙ
      // ένα RegistrationEligibility, οπότε δείχνουμε την ίδια οθόνη με το δεύτερο
      // φράγμα και με ΤΟ ΙΔΙΟ κείμενο — ο αγρότης δεν βλέπει δύο διαφορετικές
      // εκδοχές του ίδιου κανόνα ανάλογα με το πού τον έπιασε.
      if (axios.isAxiosError(e) && e.response?.status === 409) {
        const decision = e.response.data as RegistrationEligibility | undefined
        if (decision?.title && decision?.message) {
          navigate('/register/blocked', { replace: true, state: { eligibility: decision } })
          return
        }
        setError(
          'Υπάρχει ήδη ενεργή αίτηση ή εγγραφή για το ΑΦΜ σας στην Πύλη Αγρότη — είτε εκκρεμεί ' +
            'προς εξέταση είτε έχει ήδη ολοκληρωθεί. Δεν χρειάζεται νέα υποβολή· αν πιστεύετε ότι ' +
            'πρόκειται για λάθος, επικοινωνήστε με τον ΟΠΕΚΕΠΕ.',
        )
      } else {
        setError(e instanceof Error ? e.message : 'Αποτυχία υποβολής')
      }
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
            <Select
              label="Κατηγορία γεωργού"
              value={category}
              onChange={(e) => {
                setCategory(e.target.value as 'PROFESSIONAL' | 'YOUNG')
                setYoungHintAck(false)
              }}
            >
              <option value="PROFESSIONAL">Επαγγελματίας γεωργός</option>
              <option value="YOUNG">Νέος γεωργός (έως 40 ετών)</option>
            </Select>
            <Input
              label="Έτος γέννησης"
              inputMode="numeric"
              placeholder="π.χ. 1985"
              maxLength={4}
              value={birthYear}
              onChange={(e) => {
                setBirthYear(e.target.value.replace(/\D/g, '').slice(0, 4))
                setYoungHintAck(false)
              }}
            />
            {showYoungHint && (
              <Alert variant="info" title="Ενδέχεται να δικαιούστε την κατηγορία «Νέος Γεωργός»">
                <p className="m-0">
                  Από το έτος γέννησης που δηλώσατε ({birthYear}) προκύπτει ηλικία {declaredAge} ετών.
                  Οι νέοι γεωργοί λαμβάνουν <strong>προσαύξηση 25%</strong> στη βασική ενίσχυση.
                  Απαιτείται τίτλος σπουδών και έλεγχος από υπάλληλο του ΟΠΕΚΕΠΕ.
                </p>
                <div className="mt-3 flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    onClick={() => {
                      setCategory('YOUNG')
                      setYoungHintAck(true)
                      setError('')
                    }}
                  >
                    Αλλαγή σε Νέο Γεωργό
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setYoungHintAck(true)
                      setError('')
                    }}
                  >
                    Συνέχεια ως Επαγγελματίας
                  </Button>
                </div>
              </Alert>
            )}
            {gated && (
              <DiplomaField
                file={diplomaFile}
                onSelect={(f) => {
                  setDiplomaFile(f)
                  if (f) setError('')
                }}
              />
            )}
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

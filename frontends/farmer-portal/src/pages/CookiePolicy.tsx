import { Cookie, CheckCircle2, XCircle } from 'lucide-react'
import { OrgLayout } from '../components/layout/OrgLayout'
import { PageHero } from '../components/content/PageHero'
import { LegalSection, LegalList } from '../components/content/LegalSection'

const LAST_UPDATED = '17 Ιουλίου 2026'

export default function CookiePolicy() {
  return (
    <OrgLayout
      orgId="farmer"
      pageTitle="Πολιτική cookies"
      breadcrumb={[{ label: 'Αρχική', path: '/' }, { label: 'Πολιτική cookies' }]}
    >
      <div className="space-y-8">
        <PageHero
          icon={Cookie}
          eyebrow="Νομικά"
          title="Πολιτική cookies"
          lede="Τι είδους τοπική αποθήκευση χρησιμοποιεί η Πύλη Αγρότη στη συσκευή σας και γιατί, σύμφωνα με τον Ν. 3471/2006 όπως ισχύει."
          tone="amber"
          meta={`Τελευταία ενημέρωση: ${LAST_UPDATED}`}
        />

        <div className="glass rounded-2xl p-6 md:p-10">
          <div className="space-y-7">
            <LegalSection n={1} title="Τι είναι τα cookies">
              <p>
                Τα cookies και οι αντίστοιχες τεχνολογίες τοπικής αποθήκευσης του browser είναι
                μικρά αρχεία δεδομένων που αποθηκεύονται στη συσκευή σας. Η χρήση τους διέπεται στην
                Ελλάδα από το άρθρο 4 παρ. 5 του Ν. 3471/2006, όπως τροποποιήθηκε σε εναρμόνιση με
                την Οδηγία 2009/136/ΕΚ, η οποία απαιτεί ρητή συναίνεση του χρήστη πριν από την
                αποθήκευση, εκτός από τεχνολογίες αυστηρά απαραίτητες για τη λειτουργία μιας
                υπηρεσίας που έχετε ζητήσει.
              </p>
            </LegalSection>

            <LegalSection n={2} title="Τι χρησιμοποιεί αυτή η πλατφόρμα">
              <p>
                Η Πύλη Αγρότη χρησιμοποιεί αποκλειστικά τοπική αποθήκευση του browser (local/session
                storage), όχι παραδοσιακά cookies τρίτων, και μόνο για λειτουργικούς σκοπούς: να
                σας διατηρεί συνδεδεμένο/η κατά τη διάρκεια της συνεδρίας σας και να θυμάται
                τοπικές, μη προσωπικές ρυθμίσεις εμφάνισης εντός της ίδιας συσκευής.
              </p>
            </LegalSection>

            <LegalSection n={3} title="Απολύτως απαραίτητα — η μόνη κατηγορία που χρησιμοποιούμε">
              <div className="flex items-start gap-2.5 rounded-xl border border-brand/20 bg-brand/5 p-4">
                <CheckCircle2 size={16} className="mt-0.5 shrink-0 text-brand" />
                <p className="m-0 text-sm leading-relaxed text-ink-muted">
                  Δεδομένα κατάστασης σύνδεσης (session) που σας κρατούν συνδεδεμένο/η όσο
                  χρησιμοποιείτε την υπηρεσία. Είναι τεχνικά απαραίτητα για τη λειτουργία της
                  πλατφόρμας που εσείς οι ίδιοι ζητήσατε (είσοδος στον λογαριασμό σας) και εξαιρούνται
                  από την υποχρέωση προηγούμενης συναίνεσης, σύμφωνα με το άρθρο 4 παρ. 5 του Ν.
                  3471/2006.
                </p>
              </div>
            </LegalSection>

            <LegalSection n={4} title="Τι ΔΕΝ χρησιμοποιούμε">
              <div className="flex items-start gap-2.5 rounded-xl border border-[var(--border)] bg-white/[0.02] p-4">
                <XCircle size={16} className="mt-0.5 shrink-0 text-ink-faint" />
                <div className="text-sm leading-relaxed text-ink-muted">
                  <p className="m-0">Η πλατφόρμα δεν χρησιμοποιεί:</p>
                  <LegalList
                    items={[
                      <>Cookies τρίτων ή διαφημιστικά cookies.</>,
                      <>Cookies στατιστικής ανάλυσης (analytics) ή παρακολούθησης συμπεριφοράς.</>,
                      <>Καμία τεχνολογία θα ενεργοποιηθεί χωρίς προηγούμενη ενημέρωση και, όπου απαιτείται, ρητή συναίνεσή σας.</>,
                    ]}
                  />
                </div>
              </div>
            </LegalSection>

            <LegalSection n={5} title="Πώς διαχειρίζεστε τα δεδομένα της συσκευής σας">
              <p>
                Μπορείτε ανά πάσα στιγμή να διαγράψετε τα τοπικά αποθηκευμένα δεδομένα μέσω των
                ρυθμίσεων του browser σας. Αυτό θα σας αποσυνδέσει αυτόματα από την τρέχουσα
                συνεδρία εργασίας, χωρίς να επηρεάσει τα στοιχεία της αίτησής σας που είναι ήδη
                καταγεγραμμένα στο μητρώο.
              </p>
            </LegalSection>

            <LegalSection n={6} title="Μεταβολές στην παρούσα πολιτική">
              <p>
                Εάν στο μέλλον προστεθεί οποιαδήποτε νέα τεχνολογία τοπικής αποθήκευσης πέραν των
                αυστηρά απαραίτητων, η παρούσα πολιτική θα επικαιροποιηθεί πριν από την ενεργοποίησή
                της και, όπου απαιτείται, θα ζητηθεί η συναίνεσή σας.
              </p>
            </LegalSection>
          </div>
        </div>
      </div>
    </OrgLayout>
  )
}

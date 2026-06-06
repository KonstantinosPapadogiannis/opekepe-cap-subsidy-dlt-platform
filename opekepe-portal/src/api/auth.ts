import type { StaffUser, StaffSession, StaffRole, OrgId } from '../types'
import { MOCK_MODE, apiClient } from './client'
import { PORTAL_ORG } from '../portal'
import { ORG_CONFIGS } from '../theme/orgs'

/**
 * Intranet authentication — Model B (Managed / Gateway identity).
 *
 * Ο υπάλληλος συνδέεται με τα εσωτερικά διαπιστευτήρια του οργανισμού του
 * (όπως με Active Directory / LDAP). Το blockchain signing ΔΕΝ γίνεται από τον
 * browser του υπαλλήλου — γίνεται server-side από το backend του οργανισμού, το
 * οποίο κρατάει την ταυτότητα MSP (π.χ. AAADEMSP) και υπογράφει εκ μέρους του.
 *
 * Σε MOCK_MODE η επαλήθευση γίνεται τοπικά. Όταν υλοποιηθεί το Plan 6, αρκεί να
 * αντικατασταθεί το mock branch με κλήση στο `/api/auth/login`.
 */

interface MockCredential {
  username: string
  password: string
  displayName: string
  role: StaffRole
  department: string
  email: string
}

// Προ-καταχωρημένοι υπάλληλοι ανά οργανισμό (intranet — δεν υπάρχει self-registration).
// Κάθε portal φορτώνει ΜΟΝΟ τους χρήστες του δικού του οργανισμού (PORTAL_ORG).
const STAFF_BY_ORG: Record<OrgId, MockCredential[]> = {
  opekepe: [
    { username: 'admin', password: 'opekepe2026', displayName: 'Αθανάσιος Οικονόμου', role: 'ADMIN', department: 'Διεύθυνση Πληροφορικής & Ψηφιακής Διακυβέρνησης', email: 'a.oikonomou@opekepe.gov.gr' },
    { username: 'm.papadaki', password: 'opekepe2026', displayName: 'Μαρία Παπαδάκη', role: 'OFFICER', department: 'Διεύθυνση Άμεσων Ενισχύσεων & Αγοράς', email: 'm.papadaki@opekepe.gov.gr' },
    { username: 'g.vasileiou', password: 'opekepe2026', displayName: 'Γεώργιος Βασιλείου', role: 'SUPERVISOR', department: 'Διεύθυνση Ελέγχων & Εποπτείας', email: 'g.vasileiou@opekepe.gov.gr' },
  ],
  aade: [
    { username: 'admin', password: 'aade2026', displayName: 'Κωνσταντίνος Σπυρόπουλος', role: 'ADMIN', department: 'Γενική Διεύθυνση Ηλεκτρονικής Διακυβέρνησης', email: 'k.spyropoulos@aade.gr' },
    { username: 'e.nikolaou', password: 'aade2026', displayName: 'Ελένη Νικολάου', role: 'OFFICER', department: 'Διεύθυνση Ελέγχων Φορολογίας Εισοδήματος', email: 'e.nikolaou@aade.gr' },
    { username: 's.georgiou', password: 'aade2026', displayName: 'Σταύρος Γεωργίου', role: 'SUPERVISOR', department: 'Διεύθυνση Φορολογικής Συμμόρφωσης', email: 's.georgiou@aade.gr' },
  ],
  regional: [
    { username: 'admin', password: 'regional2026', displayName: 'Παναγιώτα Αντωνίου', role: 'ADMIN', department: 'Διεύθυνση Πληροφορικής Αποκεντρωμένης Διοίκησης', email: 'p.antoniou@apd.gov.gr' },
    { username: 'd.makris', password: 'regional2026', displayName: 'Δημήτριος Μακρής', role: 'OFFICER', department: 'Τμήμα Κτηματολογίου & Χαρτογράφησης', email: 'd.makris@apd.gov.gr' },
    { username: 'c.alexandrou', password: 'regional2026', displayName: 'Χριστίνα Αλεξάνδρου', role: 'SUPERVISOR', department: 'Διεύθυνση Αγροτικής Οικονομίας & Κτηνιατρικής', email: 'c.alexandrou@apd.gov.gr' },
  ],
  ministry: [
    { username: 'admin', password: 'ministry2026', displayName: 'Ανδρέας Παπαδόπουλος', role: 'ADMIN', department: 'Διεύθυνση Ηλεκτρονικής Διακυβέρνησης ΥΠΑΑΤ', email: 'a.papadopoulos@minagric.gr' },
    { username: 'k.dimou', password: 'ministry2026', displayName: 'Καλλιόπη Δήμου', role: 'OFFICER', department: 'Διεύθυνση Άμεσων Ενισχύσεων & Βιοοικονομίας', email: 'k.dimou@minagric.gr' },
    { username: 'n.stergiou', password: 'ministry2026', displayName: 'Νικόλαος Στεργίου', role: 'SUPERVISOR', department: 'Γενική Γραμματεία Αγροτικής Πολιτικής & Διαχείρισης Πόρων', email: 'n.stergiou@minagric.gr' },
  ],
  bank: [
    { username: 'admin', password: 'bank2026', displayName: 'Ιωάννης Αλεξόπουλος', role: 'ADMIN', department: 'Διεύθυνση Πληροφοριακών Συστημάτων', email: 'i.alexopoulos@nbg.gr' },
    { username: 'v.theodorou', password: 'bank2026', displayName: 'Βασιλική Θεοδώρου', role: 'OFFICER', department: 'Διεύθυνση Πληρωμών Δημοσίου Τομέα', email: 'v.theodorou@nbg.gr' },
    { username: 'p.economou', password: 'bank2026', displayName: 'Παύλος Οικονόμου', role: 'SUPERVISOR', department: 'Τμήμα Συναλλαγών Μεγάλης Αξίας', email: 'p.economou@nbg.gr' },
  ],
  observer: [
    { username: 'admin', password: 'observer2026', displayName: 'Marie Bernard', role: 'AUDITOR', department: 'DG AGRI — Directorate-General for Agriculture', email: 'marie.bernard@ec.europa.eu' },
    { username: 'l.rossi', password: 'observer2026', displayName: 'Luca Rossi', role: 'AUDITOR', department: 'European Court of Auditors — Liaison', email: 'luca.rossi@eca.europa.eu' },
  ],
  farmer: [],
}

export const ROLE_LABELS: Record<StaffRole, string> = {
  ADMIN: 'Διαχειριστής Συστήματος',
  OFFICER: 'Χειριστής Αιτήσεων',
  SUPERVISOR: 'Επόπτης / Εγκρίνων',
  AUDITOR: 'Ελεγκτής',
}

export class AuthError extends Error {}

/** Διαπιστευτήρια demo για τη σελίδα σύνδεσης (usernames + κοινός κωδικός org). */
export function getDemoCredentials() {
  const staff = STAFF_BY_ORG[PORTAL_ORG] ?? []
  return {
    usernames: staff.map((s) => s.username),
    password: staff[0]?.password ?? '',
  }
}

/**
 * Επαληθεύει διαπιστευτήρια υπαλλήλου και επιστρέφει session.
 * @throws AuthError αν τα στοιχεία είναι λανθασμένα.
 */
export async function login(username: string, password: string): Promise<StaffSession> {
  if (!MOCK_MODE) {
    const { data } = await apiClient.post<StaffSession>('/api/auth/login', { username, password })
    return data
  }

  // Mock: προσομοίωση latency δικτύου
  await new Promise((r) => setTimeout(r, 650))

  const staff = STAFF_BY_ORG[PORTAL_ORG] ?? []
  const match = staff.find(
    (c) => c.username.toLowerCase() === username.trim().toLowerCase() && c.password === password,
  )

  if (!match) {
    throw new AuthError('Λανθασμένο όνομα χρήστη ή κωδικός πρόσβασης.')
  }

  const cfg = ORG_CONFIGS[PORTAL_ORG]
  const user: StaffUser = {
    username: match.username,
    displayName: match.displayName,
    role: match.role,
    department: match.department,
    email: match.email,
    orgId: PORTAL_ORG,
    orgMsp: cfg.mspId,
    lastLogin: new Date().toISOString(),
  }
  // Mock JWT-like token (στην πραγματικότητα εκδίδεται από το backend)
  const token = `mock.${btoa(user.username)}.${Date.now()}`

  return { user, token }
}

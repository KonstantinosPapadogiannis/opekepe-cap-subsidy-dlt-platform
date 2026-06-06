import type { StaffUser, StaffSession } from '../types'
import { MOCK_MODE, apiClient } from './client'

/**
 * Intranet authentication — Model B (Managed / Gateway identity).
 *
 * Ο υπάλληλος του ΟΠΕΚΕΠΕ συνδέεται με τα εσωτερικά του διαπιστευτήρια
 * (όπως θα συνέβαινε με Active Directory / LDAP του οργανισμού). Το blockchain
 * signing ΔΕΝ γίνεται από τον browser του υπαλλήλου — γίνεται server-side από
 * το OPEKEPE backend, το οποίο κρατάει την ταυτότητα `OpekepeMSP` και υπογράφει
 * τα transactions εκ μέρους του οργανισμού.
 *
 * Σε MOCK_MODE η επαλήθευση γίνεται τοπικά. Όταν υλοποιηθεί το Plan 6,
 * αρκεί να αντικατασταθεί το mock branch με κλήση στο `/api/auth/login`.
 */

const ORG_MSP = 'OpekepeMSP'

interface MockCredential {
  username: string
  password: string
  user: StaffUser
}

// Προ-καταχωρημένοι υπάλληλοι (intranet — δεν υπάρχει self-registration).
export const OPEKEPE_STAFF: MockCredential[] = [
  {
    username: 'admin',
    password: 'opekepe2026',
    user: {
      username: 'admin',
      displayName: 'Αθανάσιος Οικονόμου',
      role: 'ADMIN',
      orgId: 'opekepe',
      orgMsp: ORG_MSP,
      department: 'Διεύθυνση Πληροφορικής & Ψηφιακής Διακυβέρνησης',
      email: 'a.oikonomou@opekepe.gov.gr',
    },
  },
  {
    username: 'm.papadaki',
    password: 'opekepe2026',
    user: {
      username: 'm.papadaki',
      displayName: 'Μαρία Παπαδάκη',
      role: 'OFFICER',
      orgId: 'opekepe',
      orgMsp: ORG_MSP,
      department: 'Διεύθυνση Άμεσων Ενισχύσεων & Αγοράς',
      email: 'm.papadaki@opekepe.gov.gr',
    },
  },
  {
    username: 'g.vasileiou',
    password: 'opekepe2026',
    user: {
      username: 'g.vasileiou',
      displayName: 'Γεώργιος Βασιλείου',
      role: 'SUPERVISOR',
      orgId: 'opekepe',
      orgMsp: ORG_MSP,
      department: 'Διεύθυνση Ελέγχων & Εποπτείας',
      email: 'g.vasileiou@opekepe.gov.gr',
    },
  },
]

export const ROLE_LABELS: Record<StaffUser['role'], string> = {
  ADMIN: 'Διαχειριστής Συστήματος',
  OFFICER: 'Χειριστής Αιτήσεων',
  SUPERVISOR: 'Επόπτης / Εγκρίνων',
  AUDITOR: 'Ελεγκτής',
}

export class AuthError extends Error {}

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

  const match = OPEKEPE_STAFF.find(
    (c) => c.username.toLowerCase() === username.trim().toLowerCase() && c.password === password,
  )

  if (!match) {
    throw new AuthError('Λανθασμένο όνομα χρήστη ή κωδικός πρόσβασης.')
  }

  const user: StaffUser = { ...match.user, lastLogin: new Date().toISOString() }
  // Mock JWT-like token (στην πραγματικότητα εκδίδεται από το backend)
  const token = `mock.${btoa(unescape(encodeURIComponent(user.username)))}.${Date.now()}`

  return { user, token }
}

import { apiClient } from './client'

export interface RegistrationRequest {
  afm: string
  fullName: string
  email: string
  phone: string
  category: 'PROFESSIONAL' | 'YOUNG'
  birthYear: number
  degreeIpfsCid?: string // young-farmer diploma CID (from uploadDiploma), YOUNG only
}

export interface RegistrationRecord {
  id: string
  afm: string
  fullName: string
  email: string
  status: string
  // Συμπληρώνεται μόνο σε status === 'rejected' — η αιτιολογία που κατέγραψε ο υπάλληλος
  // του ΟΠΕΚΕΠΕ (π.χ. ο τίτλος σπουδών ανήκει σε άλλο πρόσωπο). Το backend το επιστρέφει
  // ήδη με omitempty, οπότε λείπει εντελώς όσο η αίτηση εκκρεμεί.
  rejectionReason?: string
}

/**
 * Η απόφαση του ΟΠΕΚΕΠΕ για το αν το ΑΦΜ του συνδεδεμένου πολίτη επιτρέπεται να
 * ανοίξει ΝΕΑ εγγραφή. Το ίδιο σχήμα επιστρέφει και η άρνηση της υποβολής, οπότε
 * η οθόνη που βλέπει ο αγρότης πριν τη φόρμα και το μήνυμα που θα έπαιρνε αν την
 * υπέβαλλε δεν μπορούν να αποκλίνουν — βλ. backends/opekepe/onboarding_guard.go.
 */
export interface RegistrationEligibility {
  allowed: boolean
  code:
    | 'MAY_REGISTER'
    | 'PENDING_REVIEW'
    | 'AWAITING_ENROLMENT'
    | 'ALREADY_ENROLLED'
    | 'PREVIOUSLY_REJECTED'
    | 'REGISTRY_UNAVAILABLE'
  status?: string
  title: string
  message: string
  action?: string
}

/**
 * Ρωτά ΠΡΙΝ ανοίξει η φόρμα. Το ΑΦΜ δεν στέλνεται: ο server το διαβάζει από το
 * Taxisnet token, γιατί μια διαδρομή που δέχεται ΑΦΜ ως παράμετρο θα ήταν oracle
 * απαρίθμησης πάνω σε εννιαψήφιους αριθμούς.
 */
export async function getRegistrationEligibility(token: string): Promise<RegistrationEligibility> {
  const { data } = await apiClient.get('/api/farmer/registration-eligibility', {
    headers: { Authorization: `Bearer ${token}` },
  })
  return data
}

export async function submitRegistration(
  token: string,
  body: RegistrationRequest,
): Promise<{ registration: RegistrationRecord; autoApproved: boolean }> {
  // Σημείωση για τον καλούντα: σε 409 το σώμα της απάντησης ΕΙΝΑΙ ένα
  // RegistrationEligibility (ίδιο σχήμα με το getRegistrationEligibility), όχι ένα
  // {error}. Ο καλών το διαβάζει και δείχνει το κείμενο του server αυτούσιο, αντί
  // να μαντεύει τον λόγο από τον κωδικό κατάστασης.
  const { data } = await apiClient.post('/api/farmer/registration-request', body, {
    headers: { Authorization: `Bearer ${token}` },
  })
  return data
}

// uploadDiploma pins the young-farmer degree PDF on the private IPFS/Kubo node via
// the backend and returns its CID (to be attached to the registration submit body).
export async function uploadDiploma(token: string, file: File): Promise<{ cid: string }> {
  const form = new FormData()
  form.append('file', file)
  const { data } = await apiClient.post('/api/farmer/registration-diploma', form, {
    // Content-Type undefined → the browser sets multipart/form-data with the correct
    // boundary. The client's default application/json header would corrupt the upload.
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': undefined },
  })
  return data
}

export async function getRegistrationStatus(
  token: string,
  afm: string,
): Promise<RegistrationRecord> {
  const { data } = await apiClient.get('/api/farmer/registration-status', {
    params: { afm },
    headers: { Authorization: `Bearer ${token}` },
  })
  return data
}

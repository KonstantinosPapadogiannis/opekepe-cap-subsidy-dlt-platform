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

export async function submitRegistration(
  token: string,
  body: RegistrationRequest,
): Promise<{ registration: RegistrationRecord; autoApproved: boolean }> {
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

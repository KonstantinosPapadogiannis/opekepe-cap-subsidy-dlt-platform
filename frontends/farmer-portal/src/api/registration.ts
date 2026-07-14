import { apiClient } from './client'

export interface RegistrationRequest {
  afm: string
  fullName: string
  email: string
  phone: string
  category: 'PROFESSIONAL' | 'YOUNG'
  birthYear: number
}

export interface RegistrationRecord {
  id: string
  afm: string
  fullName: string
  email: string
  status: string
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

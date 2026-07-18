import { apiClient } from './client'

export interface RecoveryRecord {
  result: string
  afm: string
}

export async function submitRecovery(token: string): Promise<RecoveryRecord> {
  const { data } = await apiClient.post(
    '/api/farmer/recovery-request',
    {},
    { headers: { Authorization: `Bearer ${token}` } },
  )
  return data
}

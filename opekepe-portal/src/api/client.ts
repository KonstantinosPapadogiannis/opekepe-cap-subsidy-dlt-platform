import axios from 'axios'
import { ORG_CONFIGS } from '../theme/orgs'

// Default: MOCK_MODE ενεργό (τα Go backends δεν έχουν υλοποιηθεί ακόμα — Plan 6).
// Για σύνδεση με πραγματικό backend: VITE_MOCK_MODE=false
const MOCK_MODE = import.meta.env.VITE_MOCK_MODE !== 'false'

const TOKEN_KEY = 'opekepe-portal-token'

export const apiClient = axios.create({
  baseURL: import.meta.env.VITE_API_BASE ?? ORG_CONFIGS.opekepe.apiBase,
  timeout: 15_000,
  headers: {
    'Content-Type': 'application/json',
  },
})

apiClient.interceptors.request.use((config) => {
  const token = localStorage.getItem(TOKEN_KEY)
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

apiClient.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401) {
      localStorage.removeItem(TOKEN_KEY)
    }
    return Promise.reject(error)
  },
)

export { MOCK_MODE, TOKEN_KEY }

import axios from 'axios'
import { PORTAL_ORG } from '../portal'
import { ORG_CONFIGS } from '../theme/orgs'
import { KC_ENABLED, keycloak } from './keycloak'

// Default: MOCK_MODE ενεργό (τα Go backends δεν έχουν υλοποιηθεί ακόμα — Plan 6).
// Για σύνδεση με πραγματικό backend: VITE_MOCK_MODE=false
const MOCK_MODE = import.meta.env.VITE_MOCK_MODE !== 'false'

// Token key μοναδικό ανά portal — ώστε να μπορούν να τρέχουν ταυτόχρονα στον ίδιο browser.
const TOKEN_KEY = `${PORTAL_ORG}-portal-token`

export const apiClient = axios.create({
  baseURL: import.meta.env.VITE_API_BASE ?? ORG_CONFIGS[PORTAL_ORG].apiBase,
  timeout: 15_000,
  headers: {
    'Content-Type': 'application/json',
  },
})

apiClient.interceptors.request.use(async (config) => {
  if (KC_ENABLED) {
    // Real mode: refresh if near expiry, then attach the Keycloak access token.
    try {
      await keycloak.updateToken(30)
    } catch {
      /* refresh failed → request will 401 and the guard redirects to login */
    }
    if (keycloak.token) config.headers.Authorization = `Bearer ${keycloak.token}`
    return config
  }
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

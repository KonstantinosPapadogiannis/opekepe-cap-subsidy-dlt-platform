import axios from 'axios'

const MOCK_MODE = import.meta.env.VITE_MOCK_MODE === 'true'

// Every request path in this app already begins with `/api` (they mirror the nginx
// proxy location + the backend routes). So a SAME-ORIGIN deployment needs an EMPTY
// base — if the build passes `/api` (the same-origin proxy prefix) we drop it,
// otherwise every call becomes `/api/api/…`, which misses the `/api/farmer/*` auth
// exemption and fails with 401 "missing bearer token".
//   • dev (unset)        → http://localhost:8090 + /api/… → :8090/api/…
//   • docker/prod (/api) → ''                     + /api/… → same-origin /api/… (nginx)
//   • other origin       → used as-is
const RAW_API_BASE = import.meta.env.VITE_API_BASE ?? 'http://localhost:8090'
const API_BASE = RAW_API_BASE === '/api' || RAW_API_BASE === '/api/' ? '' : RAW_API_BASE

export const apiClient = axios.create({
  baseURL: API_BASE,
  timeout: 15_000,
  headers: {
    'Content-Type': 'application/json',
  },
})

apiClient.interceptors.request.use((config) => {
  const token = localStorage.getItem('opekepe-auth-token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

apiClient.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401) {
      localStorage.removeItem('opekepe-auth-token')
      localStorage.removeItem('opekepe-farmer-id')
    }
    return Promise.reject(error)
  },
)

export function createOrgClient(baseURL: string) {
  const client = axios.create({
    baseURL,
    timeout: 15_000,
    headers: { 'Content-Type': 'application/json' },
  })
  client.interceptors.request.use((config) => {
    const token = localStorage.getItem('opekepe-auth-token')
    if (token) config.headers.Authorization = `Bearer ${token}`
    return config
  })
  client.interceptors.response.use(
    (res) => res,
    (err) => {
      if (err.response?.status === 401) {
        localStorage.removeItem('opekepe-auth-token')
      }
      return Promise.reject(err)
    },
  )
  return client
}

export { MOCK_MODE }

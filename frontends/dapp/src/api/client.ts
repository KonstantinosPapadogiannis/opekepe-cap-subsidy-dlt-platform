import axios from 'axios'

const MOCK_MODE = import.meta.env.VITE_MOCK_MODE === 'true'

// Same-origin `/api` by default: in dev Vite proxies it (see vite.config.ts), in
// docker/prod nginx reverse-proxies it → the OPEKEPE backend. Override with
// VITE_API_BASE only when talking to a backend on another origin.
export const apiClient = axios.create({
  baseURL: import.meta.env.VITE_API_BASE ?? 'http://localhost:8090',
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

import axios from 'axios'
import { ensureSession, clearSession } from './session'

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

// ΠΟΙΑ ΑΠΟΔΕΙΞΗ ΤΑΞΙΔΕΥΕΙ ΜΕ ΚΑΘΕ ΑΙΤΗΜΑ
//
// Ο αγρότης έχει δύο, και είναι διαδοχικές στον χρόνο:
//
//   · Taxisnet token — από τη σύνδεση στην ΑΑΔΕ κατά την ΕΓΓΡΑΦΗ. Ζει μία ώρα.
//   · farmer session — υπογραφή με το κλειδί του wallet. Είναι αυτή που έχει ο
//     εγγεγραμμένος αγρότης κάθε επόμενη μέρα, γιατί μπαίνει ξεκλειδώνοντας το
//     wallet και ΔΕΝ ξανακάνει Taxisnet.
//
// Προτεραιότητα στο session: αν υπάρχει, είναι το φρέσκο. Αλλιώς το Taxisnet,
// που καλύπτει την πρώτη ώρα — ακριβώς το παράθυρο όπου ο αγρότης μόλις
// εγγράφηκε και δεν έχει ακόμη πιστοποιητικό.
//
// ΕΞΑΙΡΕΣΗ, ΠΡΩΤΗ ΑΠΟ ΟΛΑ: registration-request/-diploma/-status και recovery-
// request ΘΕΛΟΥΝ ΠΑΝΤΑ φρέσκο Taxisnet, ό,τι κι αν λέει το wallet — ο caller τους
// (registration.ts/recovery.ts) βάζει ήδη το δικό του Authorization ρητά, ΠΡΙΝ
// φτάσει εδώ. Αν αυτό ο interceptor το προσπερνούσε επειδή η επέκταση έτυχε να
// έχει ΟΠΟΙΟΔΗΠΟΤΕ ενεργό farmer session (π.χ. από άλλον αγρότη που δοκιμάστηκε
// νωρίτερα στο ίδιο browser), το session αυτό θα ταξίδευε σε endpoints που ο
// server ελέγχει ΑΠΟΚΛΕΙΣΤΙΚΑ ως Taxisnet JWT (backends/opekepe/registration.go,
// recovery.go) — μορφή ασύμβατη, 401 βέβαιο, «διορθωμένο» μόνο τυχαία επειδή το
// clearSession() του response interceptor παρακάτω σβήνει το λάθος session πριν
// την επόμενη προσπάθεια. Γι' αυτό: ένα ρητό Authorization από τον caller ΠΑΝΤΑ
// κερδίζει — ο interceptor δεν ξανααποφασίζει κάτι που αποφάσισε ήδη ο caller.
apiClient.interceptors.request.use(async (config) => {
  if (config.headers?.Authorization) {
    return config
  }
  const url = config.url ?? ''
  if (url.startsWith('/api/farmer/')) {
    const s = await ensureSession(API_BASE)
    if (s) {
      config.headers.Authorization = `Bearer ${s}`
      return config
    }
  }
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
      // Ένα ληγμένο session δεν είναι αποσύνδεση: το επόμενο αίτημα ανοίγει νέο
      // με το wallet. Σβήνουμε ΜΟΝΟ αυτό.
      clearSession()
      // Την ταυτότητα του αγρότη τη σβήνουμε μόνο όταν το αίτημα κουβαλούσε το
      // Taxisnet token — εκεί το 401 όντως σημαίνει «η σύνδεσή σου έληξε».
      //
      // Παλιότερα σβηνόταν σε ΚΑΘΕ 401, οπότε μία αποτυχία αυθεντικοποίησης
      // εξαφάνιζε το ΑΦΜ από το localStorage, οι σελίδες έπεφταν σε placeholder
      // και έδειχναν «δεν υπάρχει αίτηση» ενώ η αίτηση ήταν στο ledger.
      const sentTaxisnet = !error.config?.url?.startsWith('/api/farmer/')
      if (sentTaxisnet) {
        localStorage.removeItem('opekepe-auth-token')
        localStorage.removeItem('opekepe-farmer-id')
      }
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

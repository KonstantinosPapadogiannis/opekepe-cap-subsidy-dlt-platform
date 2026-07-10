import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import './index.css'
import App from './App.tsx'
import { initKeycloak, sessionFromToken, keycloak, KC_ENABLED } from './api/keycloak'
import { useAuthStore } from './store/auth'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
    },
  },
})

function render() {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <BrowserRouter>
        <QueryClientProvider client={queryClient}>
          <App />
        </QueryClientProvider>
      </BrowserRouter>
    </StrictMode>,
  )
}

// Real mode: restore any existing Keycloak SSO session BEFORE first render, so
// the route guard sees the correct auth state. Mock mode: initKeycloak is a
// no-op and the store hydrates from its persisted value.
initKeycloak()
  .then((authed) => {
    if (!KC_ENABLED) return
    const user = authed ? sessionFromToken() : null
    if (user && keycloak.token) {
      useAuthStore.getState().setSession(user, keycloak.token)
    } else {
      // Reconcile a stale persisted session with reality (no redirect here).
      useAuthStore.getState().clearSession()
    }
  })
  .catch(() => {
    /* Keycloak unreachable → fall through to the login screen */
  })
  .finally(render)

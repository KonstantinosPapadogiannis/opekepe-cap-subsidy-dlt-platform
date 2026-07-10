import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { StaffUser } from '../types'
import { PORTAL_ORG } from '../portal'
import { TOKEN_KEY } from '../api/client'
import { KC_ENABLED, kcLogout } from '../api/keycloak'

interface AuthState {
  user: StaffUser | null
  token: string | null
  isAuthenticated: boolean
  setSession: (user: StaffUser, token: string) => void
  clearSession: () => void
  logout: () => void
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      user: null,
      token: null,
      isAuthenticated: false,

      setSession: (user, token) => {
        // Το token διαβάζεται και από τον axios interceptor (api/client.ts)
        localStorage.setItem(TOKEN_KEY, token)
        set({ user, token, isAuthenticated: true })
      },

      // Local-only reset (no Keycloak redirect) — used on startup to reconcile
      // the persisted state with the actual SSO session.
      clearSession: () => {
        localStorage.removeItem(TOKEN_KEY)
        set({ user: null, token: null, isAuthenticated: false })
      },

      logout: () => {
        localStorage.removeItem(TOKEN_KEY)
        set({ user: null, token: null, isAuthenticated: false })
        // Real mode: also end the Keycloak SSO session (redirects to /login).
        if (KC_ENABLED) kcLogout('/login')
      },
    }),
    {
      // persist key μοναδικό ανά portal
      name: `${PORTAL_ORG}-portal-auth`,
      partialize: (state) => ({
        user: state.user,
        token: state.token,
        isAuthenticated: state.isAuthenticated,
      }),
    },
  ),
)

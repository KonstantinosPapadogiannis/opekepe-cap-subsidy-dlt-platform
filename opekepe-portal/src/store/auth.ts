import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { StaffUser } from '../types'
import { PORTAL_ORG } from '../portal'
import { TOKEN_KEY } from '../api/client'

interface AuthState {
  user: StaffUser | null
  token: string | null
  isAuthenticated: boolean
  setSession: (user: StaffUser, token: string) => void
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

      logout: () => {
        localStorage.removeItem(TOKEN_KEY)
        set({ user: null, token: null, isAuthenticated: false })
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

import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { OrgId } from '../types'

interface AuthState {
  farmerId: string | null
  afm: string | null
  cert: string | null
  isEnrolled: boolean
  orgPortal: OrgId | null
  setFarmer: (id: string, afm: string) => void
  setCert: (cert: string) => void
  setOrgPortal: (org: OrgId) => void
  logout: () => void
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      farmerId: null,
      afm: null,
      cert: null,
      isEnrolled: false,
      orgPortal: null,

      setFarmer: (id, afm) =>
        set({ farmerId: id, afm, isEnrolled: true }),

      setCert: (cert) =>
        set({ cert, isEnrolled: true }),

      setOrgPortal: (org) =>
        set({ orgPortal: org }),

      logout: () =>
        set({
          farmerId: null,
          afm: null,
          cert: null,
          isEnrolled: false,
          orgPortal: null,
        }),
    }),
    {
      name: 'opekepe-auth',
      partialize: (state) => ({
        farmerId: state.farmerId,
        afm: state.afm,
        cert: state.cert,
        isEnrolled: state.isEnrolled,
        orgPortal: state.orgPortal,
      }),
    },
  ),
)

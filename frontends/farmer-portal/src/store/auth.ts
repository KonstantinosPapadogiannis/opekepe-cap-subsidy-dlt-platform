import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { OrgId } from '../types'

interface AuthState {
  farmerId: string | null
  afm: string | null
  cert: string | null
  isEnrolled: boolean
  isUnlocked: boolean
  orgPortal: OrgId | null
  taxisnetToken: string | null
  taxisnetAfm: string | null
  taxisnetName: string | null
  taxisnetEmail: string | null
  registrationStatus: 'none' | 'pending' | 'approved' | 'enrolled'
  setFarmer: (id: string, afm: string) => void
  setCert: (cert: string) => void
  setOrgPortal: (org: OrgId) => void
  setUnlocked: (v: boolean) => void
  setTaxisnet: (token: string, afm: string, name: string, email: string) => void
  setTaxisnetEmail: (email: string) => void
  clearTaxisnet: () => void
  logout: () => void
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      farmerId: null,
      afm: null,
      cert: null,
      isEnrolled: false,
      isUnlocked: false,
      orgPortal: null,
      taxisnetToken: null,
      taxisnetAfm: null,
      taxisnetName: null,
      taxisnetEmail: null,
      registrationStatus: 'none',

      setFarmer: (id, afm) =>
        set({ farmerId: id, afm, isEnrolled: true }),

      setCert: (cert) =>
        set({ cert, isEnrolled: true }),

      setOrgPortal: (org) =>
        set({ orgPortal: org }),

      setUnlocked: (v) => set({ isUnlocked: v }),

      setTaxisnet: (token, afm, name, email) =>
        set({ taxisnetToken: token, taxisnetAfm: afm, taxisnetName: name, taxisnetEmail: email }),

      setTaxisnetEmail: (email) => set({ taxisnetEmail: email }),

      clearTaxisnet: () =>
        set({ taxisnetToken: null, taxisnetAfm: null, taxisnetName: null, taxisnetEmail: null }),

      logout: () =>
        set({
          farmerId: null,
          afm: null,
          cert: null,
          isEnrolled: false,
          isUnlocked: false,
          orgPortal: null,
          taxisnetToken: null,
          taxisnetAfm: null,
          taxisnetName: null,
          taxisnetEmail: null,
          registrationStatus: 'none',
        }),
    }),
    {
      name: 'opekepe-auth',
      partialize: (state) => ({
        farmerId: state.farmerId,
        afm: state.afm,
        cert: state.cert,
        isEnrolled: state.isEnrolled,
        isUnlocked: state.isUnlocked,
        orgPortal: state.orgPortal,
        registrationStatus: state.registrationStatus,
      }),
    },
  ),
)

import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { OrgId } from '../types'
import { clearSession } from '../api/session'

interface AuthState {
  farmerId: string | null
  afm: string | null
  cert: string | null
  isEnrolled: boolean
  /** Live mirror of the extension's signing session (owned by the wallet). */
  isUnlocked: boolean
  /** True once WalletSync has read the extension at least once (transient). */
  walletChecked: boolean
  /**
   * Portal-level session: the farmer explicitly signed in (Είσοδος) and has not
   * signed out (Αποσύνδεση). Decoupled from the wallet lock — locking/unlocking is
   * the extension's job, this is just "am I logged into the portal".
   */
  sessionActive: boolean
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
  setWalletChecked: (v: boolean) => void
  /** Begin a portal session (called after the wallet is confirmed unlocked). */
  startSession: () => void
  /** End the portal session. Does NOT lock the wallet — that is done in the extension. */
  endSession: () => void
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
      walletChecked: false,
      sessionActive: false,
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

      setWalletChecked: (v) => set({ walletChecked: v }),

      startSession: () => set({ sessionActive: true }),

      endSession: () => set({ sessionActive: false }),

      setTaxisnet: (token, afm, name, email) =>
        set({ taxisnetToken: token, taxisnetAfm: afm, taxisnetName: name, taxisnetEmail: email }),

      setTaxisnetEmail: (email) => set({ taxisnetEmail: email }),

      clearTaxisnet: () =>
        set({ taxisnetToken: null, taxisnetAfm: null, taxisnetName: null, taxisnetEmail: null }),

      logout: () => {
        // Το wallet-session token (api/session.ts) ζει σε ΔΙΚΟ ΤΟΥ localStorage key,
        // έξω από αυτό το store — ένα logout που το προσπερνούσε άφηνε το παλιό
        // bearer token έγκυρο έως 30 λεπτά. Ο επόμενος αγρότης που θα έμπαινε στο
        // ίδιο browser (π.χ. μετά από «Διαγραφή ταυτότητας» στην επέκταση) θα
        // εξακολουθούσε να αυθεντικοποιείται ως ο ΠΡΟΗΓΟΥΜΕΝΟΣ — το backend εμπιστεύεται
        // το token, όχι το ΑΦΜ που δείχνει η σελίδα. Το logout πρέπει να σβήνει και τα δύο.
        clearSession()
        set({
          farmerId: null,
          afm: null,
          cert: null,
          isEnrolled: false,
          isUnlocked: false,
          sessionActive: false,
          orgPortal: null,
          taxisnetToken: null,
          taxisnetAfm: null,
          taxisnetName: null,
          taxisnetEmail: null,
          registrationStatus: 'none',
        })
      },
    }),
    {
      name: 'opekepe-auth',
      // NOTE: isUnlocked is intentionally NOT persisted. The wallet extension owns
      // the lock state; the app derives it live (see WalletSync in App.tsx) so a
      // lock done in the extension is reflected on the page instead of a stale
      // localStorage flag keeping the portal "unlocked" after the wallet locked.
      partialize: (state) => ({
        farmerId: state.farmerId,
        afm: state.afm,
        cert: state.cert,
        isEnrolled: state.isEnrolled,
        sessionActive: state.sessionActive,
        orgPortal: state.orgPortal,
        registrationStatus: state.registrationStatus,
      }),
    },
  ),
)

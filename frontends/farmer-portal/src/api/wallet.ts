// wallet.ts — typed bridge from the portal to the ΟΠΕΚΕΠΕ Wallet extension.
//
// The extension is the farmer's self-custody keystore (FarmersMSP): the private
// key never leaves it. The page talks to it only through window.postMessage; the
// extension's content script relays to the background service worker and posts a
// `${type}_RESPONSE` back with a matching requestId. Every call here is a Promise
// over one such round-trip.

export interface WalletStatus {
  success: boolean
  isEnrolled: boolean
  isLocked?: boolean
  /** Whether the farmer still needs to set a wallet password inside the extension. */
  needsSetup?: boolean
  farmerId?: string | null
  mspId?: string | null
  certStoredAt?: string | null
  /** Έκδοση της φορτωμένης επέκτασης (από το manifest). */
  version?: string
  /** Τι ξέρει να κάνει αυτό το build — π.χ. 'SIGN_SESSION'. Λείπει σε παλιά builds. */
  capabilities?: string[]
}

export interface CSRResult {
  success: boolean
  csrPEM: string
  fabricId: string
  publicKeyPEM: string
}

export interface SignResult {
  success: boolean
  signature: string
  decoded: { channelId?: string; txId?: string; fn?: string; farmerId?: string }
}

/** True when the ΟΠΕΚΕΠΕ Wallet extension is present in this browser. */
export function isWalletInstalled(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof (window as unknown as Record<string, unknown>).opekepeWallet !== 'undefined'
  )
}

function call<T>(type: string, payload?: unknown, timeoutMs = 30_000): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    if (!isWalletInstalled()) {
      reject(new Error('Το ΟΠΕΚΕΠΕ Wallet extension δεν είναι εγκατεστημένο'))
      return
    }
    const requestId =
      (crypto as { randomUUID?: () => string }).randomUUID?.() ?? String(Math.random())

    const handler = (event: MessageEvent) => {
      if (event.source !== window) return
      const d = event.data as { type?: string; requestId?: string; payload?: T & { success?: boolean; error?: string }; error?: string }
      if (d?.type !== `${type}_RESPONSE` || d.requestId !== requestId) return
      window.removeEventListener('message', handler)
      if (d.error) {
        reject(new Error(d.error))
      } else if (d.payload && (d.payload as { success?: boolean }).success === false) {
        reject(new Error((d.payload as { error?: string }).error ?? 'Σφάλμα wallet'))
      } else {
        resolve(d.payload as T)
      }
    }

    window.addEventListener('message', handler)
    window.postMessage({ type, payload, requestId }, '*')
    setTimeout(() => {
      window.removeEventListener('message', handler)
      reject(
        new Error(
          'Το wallet δεν αποκρίθηκε. Ανοίξτε το εικονίδιο της επέκτασης ΟΠΕΚΕΠΕ Wallet (για να «ξυπνήσει») και δοκιμάστε ξανά.',
        ),
      )
    }, timeoutMs)
  })
}

// NOTE: password setup / unlock / lock deliberately live ONLY inside the extension
// popup — the page must never own the wallet's lock state, only read it. So this
// bridge exposes enrollment + signing + read-only status, but no lock controls.
export const wallet = {
  isInstalled: isWalletInstalled,
  getStatus: () => call<WalletStatus>('OPEKEPE_GET_STATUS'),
  /** Generate a fresh non-extractable key + PKCS#10 CSR for this ΑΦΜ. */
  buildCSR: (afm: string) => call<CSRResult>('OPEKEPE_BUILD_CSR', { afm }),
  /** Persist the X.509 cert the FarmersMSP CA issued for the enrolled key. */
  storeCert: (cert: string, farmerId: string, mspId = 'FarmersMSP') =>
    call<{ success: boolean }>('OPEKEPE_STORE_CERT', { cert, farmerId, mspId }),
  getCert: () => call<{ success: boolean; cert: string; farmerId: string; mspId: string }>('OPEKEPE_GET_CERT'),
  /**
   * Decode + VERIFY + sign one offline-signing step. `kind` selects proposal vs
   * transaction; `expected` lets the wallet refuse anything that doesn't match the
   * farmer's identity/intent.
   */
  signFabric: (
    signBytes: string,
    kind: 'proposal' | 'transaction',
    expected?: { afm?: string; fn?: string; txId?: string },
  ) => call<SignResult>('OPEKEPE_SIGN_FABRIC', { signBytes, kind, expected }),
  /**
   * Υπογράφει ΜΟΝΟ ένα challenge σύνδεσης (nonce του server), για να αποδείξει
   * στον connector ποιο ΑΦΜ κρατά αυτό το wallet. Ξεχωριστό από το signFabric
   * επίτηδες: το wallet υπογράφει σταθερό, αναγνωρίσιμο σχήμα και αρνείται
   * οτιδήποτε άλλο — δεν γίνεται μηχανή τυφλών υπογραφών.
   */
  signSession: (nonce: string) =>
    call<{ success: boolean; signature: string; cert: string; farmerId: string | null }>(
      'OPEKEPE_SIGN_SESSION',
      { nonce },
    ),
  /** Read-only: is the extension's signing session currently unlocked? */
  isUnlocked: () => call<{ success: boolean; unlocked: boolean }>('OPEKEPE_IS_UNLOCKED'),
}

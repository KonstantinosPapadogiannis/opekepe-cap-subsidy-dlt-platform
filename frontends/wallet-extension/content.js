/**
 * OPEKEPE Wallet — Content Script (ISOLATED world)
 *
 * Bridge between the dApp (page) and the extension background service worker.
 * The page sends messages via window.postMessage, this script forwards them via
 * chrome.runtime.sendMessage and posts the response back.
 *
 * NOTE: the presence flag `window.opekepeWallet` and the `opekepe-wallet-ready`
 * event are NOT set here — a content script's `window` is in Chrome's isolated
 * world and the page could never see them. They live in inject.js, which the
 * manifest runs in the MAIN world. `window.postMessage` (used below) is the one
 * channel that crosses the two worlds, so the bridge still works end-to-end.
 */

// ─── Message bridge ───────────────────────────────────────────────

/**
 * Listen for messages from the dApp page (window.postMessage).
 * Forward them to the background service worker.
 */
window.addEventListener('message', async (event) => {
  // Only accept messages from our origin
  if (event.source !== window) return
  if (!event.data || typeof event.data !== 'object') return

  const { type, payload, requestId } = event.data

  // Only handle known message types from the dApp
  const HANDLED_TYPES = [
    'OPEKEPE_BUILD_CSR',
    'OPEKEPE_STORE_CERT',
    'OPEKEPE_SIGN_FABRIC',
    'OPEKEPE_GET_CERT',
    'OPEKEPE_GET_STATUS',
    'OPEKEPE_CLEAR',
    'OPEKEPE_SET_PIN',
    'OPEKEPE_UNLOCK',
    'OPEKEPE_UNLOCK_WEBAUTHN',
    'OPEKEPE_IS_UNLOCKED',
    'OPEKEPE_LOCK',
    'OPEKEPE_REGISTER_WEBAUTHN',
  ]

  if (!HANDLED_TYPES.includes(type)) return

  try {
    let response
    if (type === 'OPEKEPE_REGISTER_WEBAUTHN' || type === 'OPEKEPE_UNLOCK_WEBAUTHN') {
      response = await handleWebAuthnMessage(type, payload)
    } else {
      const backgroundMessage = mapDAppMessage(type, payload)
      response = await sendToBackground(backgroundMessage)
    }

    // Send response back to dApp
    window.postMessage(
      {
        type: `${type}_RESPONSE`,
        requestId,
        payload: response,
        error: response?.success === false ? response.error : null,
      },
      '*',
    )
  } catch (err) {
    window.postMessage(
      {
        type: `${type}_RESPONSE`,
        requestId,
        payload: null,
        error: err.message ?? 'Extension communication error',
      },
      '*',
    )
  }
})

/**
 * Map dApp message types to background message types.
 * @param {string} dAppType
 * @param {any} payload
 * @returns {{ type: string, payload: any }}
 */
function mapDAppMessage(dAppType, payload) {
  switch (dAppType) {
    case 'OPEKEPE_BUILD_CSR':
      // dApp sends { afm } → background generates a key + returns { csrPEM, fabricId }
      return { type: 'BUILD_CSR', payload: { afm: payload?.afm } }

    case 'OPEKEPE_STORE_CERT':
      // dApp sends { cert, farmerId, mspId? } after the enrollment proxy responds
      return { type: 'STORE_CERT', payload }

    case 'OPEKEPE_SIGN_FABRIC':
      // dApp sends { signBytes, kind, expected } — background decodes+verifies+signs
      return { type: 'SIGN_FABRIC', payload }

    case 'OPEKEPE_GET_CERT':
      return { type: 'GET_CERT', payload: null }

    case 'OPEKEPE_GET_STATUS':
      return { type: 'GET_STATUS', payload: null }

    case 'OPEKEPE_CLEAR':
      return { type: 'CLEAR_WALLET', payload: null }

    case 'OPEKEPE_SET_PIN':
      return { type: 'SET_PIN', payload }

    case 'OPEKEPE_UNLOCK':
      return { type: 'UNLOCK_WALLET', payload }

    case 'OPEKEPE_IS_UNLOCKED':
      return { type: 'IS_UNLOCKED', payload: null }

    case 'OPEKEPE_LOCK':
      return { type: 'LOCK_WALLET', payload: null }

    default:
      throw new Error(`Unknown dApp message type: ${dAppType}`)
  }
}

/**
 * Send a message to the background service worker, tolerant of MV3 worker
 * eviction. When the worker has been idle-terminated, the FIRST message that
 * wakes it can be dropped — the send never resolves — which surfaced to the page
 * as "Λήξη χρόνου επικοινωνίας με το wallet" (e.g. the PIN step after a pause).
 * We bound each attempt and retry once; the retry lands on an already-awake
 * worker. All wallet ops here are idempotent, so a re-send is safe.
 */
function sendToBackground(msg, perTryMs = 8000, tries = 2) {
  const once = () =>
    new Promise((resolve, reject) => {
      let settled = false
      const timer = setTimeout(() => {
        if (!settled) {
          settled = true
          reject(new Error('__sw_wake_timeout__'))
        }
      }, perTryMs)
      chrome.runtime.sendMessage(msg).then(
        (res) => { if (!settled) { settled = true; clearTimeout(timer); resolve(res) } },
        (err) => { if (!settled) { settled = true; clearTimeout(timer); reject(err) } },
      )
    })

  return (async () => {
    let lastErr
    for (let i = 0; i < tries; i++) {
      try {
        return await once()
      } catch (err) {
        lastErr = err
        const m = String(err?.message ?? err)
        const transient =
          m.includes('__sw_wake_timeout__') ||
          m.includes('Could not establish connection') ||
          m.includes('message port closed')
        if (!transient) throw err
      }
    }
    throw new Error(
      lastErr && String(lastErr.message).includes('__sw_wake_timeout__')
        ? 'Το wallet δεν αποκρίθηκε — ανοίξτε το εικονίδιο της επέκτασης και δοκιμάστε ξανά'
        : (lastErr?.message ?? 'Extension communication error'),
    )
  })()
}

async function handleWebAuthnMessage(dAppType, payload) {
  if (!window.PublicKeyCredential || !navigator.credentials) {
    return { success: false, error: 'Ο browser δεν υποστηρίζει βιομετρικά (WebAuthn)' }
  }
  const challenge = crypto.getRandomValues(new Uint8Array(32))
  const rpId = window.location.hostname || 'localhost'

  if (dAppType === 'OPEKEPE_REGISTER_WEBAUTHN') {
    // Only offer the built-in PLATFORM authenticator (Touch ID / Windows Hello /
    // Android fingerprint). On a machine without one (typical Linux dev box) we
    // skip cleanly and fast — otherwise Chrome pops a security-key / phone dialog
    // that just hangs the enrollment PIN step. Biometrics are optional here: the
    // PIN is always the primary unlock, so a false return is a no-op upstream.
    let available = false
    try {
      available = await PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable()
    } catch {
      available = false
    }
    if (!available) {
      return { success: false, error: 'no-platform-authenticator' }
    }
    const cred = await navigator.credentials.create({
      publicKey: {
        challenge,
        rp: { name: 'OPEKEPE Wallet', id: rpId },
        user: {
          id: crypto.getRandomValues(new Uint8Array(16)),
          name: payload?.afm || 'farmer',
          displayName: 'Αγρότης',
        },
        pubKeyCredParams: [
          { alg: -7, type: 'public-key' },
          { alg: -257, type: 'public-key' },
        ],
        authenticatorSelection: {
          authenticatorAttachment: 'platform',
          userVerification: 'required',
          residentKey: 'preferred',
        },
        timeout: 15000,
      },
    })
    const id = btoa(String.fromCharCode(...new Uint8Array(cred.rawId)))
    return sendToBackground({ type: 'STORE_WEBAUTHN_ID', payload: { credentialId: id } })
  }

  const allowId = payload?.credentialId
  const ids = allowId ? [Uint8Array.from(atob(allowId), (c) => c.charCodeAt(0))] : undefined
  const assertion = await navigator.credentials.get({
    publicKey: {
      challenge,
      rpId,
      allowCredentials: ids?.map((id) => ({ id, type: 'public-key' })),
      userVerification: 'required',
      timeout: 15000,
    },
  })
  const credId = btoa(String.fromCharCode(...new Uint8Array(assertion.rawId)))
  return sendToBackground({ type: 'UNLOCK_WALLET', payload: { credentialId: credId } })
}

// ─── Popup communication ─────────────────────────────────────────

/**
 * Listen for messages from the extension popup
 * (e.g., to trigger actions from the popup UI).
 */
chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  if (message.type === 'POPUP_PING') {
    sendResponse({ type: 'CONTENT_PONG', url: window.location.href })
    return false
  }
  // Push από το background: η κατάσταση κλειδώματος άλλαξε (unlock/lock/…).
  // Το προωθούμε στη σελίδα ώστε το portal να συγχρονιστεί ΑΜΕΣΑ, χωρίς polling.
  if (message.type === 'WALLET_STATE_CHANGED') {
    window.postMessage(
      { type: 'OPEKEPE_WALLET_EVENT', event: 'state-changed', status: message.status },
      '*',
    )
    return false
  }
  return false
})

console.log('[OPEKEPE Wallet] Content script loaded on', window.location.origin)

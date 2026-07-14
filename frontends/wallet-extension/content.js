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
      response = await chrome.runtime.sendMessage(backgroundMessage)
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

async function handleWebAuthnMessage(dAppType, payload) {
  const challenge = crypto.getRandomValues(new Uint8Array(32))
  const rpId = window.location.hostname || 'localhost'
  if (dAppType === 'OPEKEPE_REGISTER_WEBAUTHN') {
    const cred = await navigator.credentials.create({
      publicKey: {
        challenge,
        rp: { name: 'OPEKEPE Wallet', id: rpId },
        user: {
          id: crypto.getRandomValues(new Uint8Array(16)),
          name: payload?.afm || 'farmer',
          displayName: 'Αγρότης',
        },
        pubKeyCredParams: [{ alg: -7, type: 'public-key' }],
        authenticatorSelection: { userVerification: 'required', residentKey: 'preferred' },
      },
    })
    const id = btoa(String.fromCharCode(...new Uint8Array(cred.rawId)))
    return chrome.runtime.sendMessage({ type: 'STORE_WEBAUTHN_ID', payload: { credentialId: id } })
  }
  const allowId = payload?.credentialId
  const ids = allowId ? [Uint8Array.from(atob(allowId), (c) => c.charCodeAt(0))] : undefined
  const assertion = await navigator.credentials.get({
    publicKey: {
      challenge,
      rpId,
      allowCredentials: ids?.map((id) => ({ id, type: 'public-key' })),
      userVerification: 'required',
    },
  })
  const credId = btoa(String.fromCharCode(...new Uint8Array(assertion.rawId)))
  return chrome.runtime.sendMessage({ type: 'UNLOCK_WALLET', payload: { credentialId: credId } })
}

// ─── Popup communication ─────────────────────────────────────────

/**
 * Listen for messages from the extension popup
 * (e.g., to trigger actions from the popup UI).
 */
chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  if (message.type === 'POPUP_PING') {
    sendResponse({ type: 'CONTENT_PONG', url: window.location.href })
  }
  return false
})

console.log('[OPEKEPE Wallet] Content script loaded on', window.location.origin)

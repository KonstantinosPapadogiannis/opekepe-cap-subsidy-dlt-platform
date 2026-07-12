/**
 * OPEKEPE Wallet — Content Script
 *
 * Bridge between the dApp (window) and the extension background service worker.
 * The dApp sends messages via window.postMessage, this script forwards them
 * via chrome.runtime.sendMessage and returns the response.
 */

// Signal to the dApp that the extension is installed
window.opekepeWallet = { version: '1.0.0', provider: 'OPEKEPE-Wallet-Extension' }

// Also set a custom event to allow React to detect the extension synchronously
const walletReadyEvent = new CustomEvent('opekepe-wallet-ready', {
  detail: { version: '1.0.0' },
})
window.dispatchEvent(walletReadyEvent)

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
  ]

  if (!HANDLED_TYPES.includes(type)) return

  try {
    const backgroundMessage = mapDAppMessage(type, payload)
    const response = await chrome.runtime.sendMessage(backgroundMessage)

    // Send response back to dApp
    window.postMessage(
      {
        type: `${type}_RESPONSE`,
        requestId,
        payload: response,
        error: response.success ? null : response.error,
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

    default:
      throw new Error(`Unknown dApp message type: ${dAppType}`)
  }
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

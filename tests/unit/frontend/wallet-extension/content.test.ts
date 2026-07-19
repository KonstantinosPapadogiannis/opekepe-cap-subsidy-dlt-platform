// content.js is the ISOLATED-world bridge: dApp page (window.postMessage) <-> background
// service worker (chrome.runtime.sendMessage) <-> back to the page. Nothing here was ever
// tested. The riskiest piece is sendToBackground()'s retry-on-SW-eviction logic (a real,
// documented bug it was written to fix — "Λήξη χρόνου επικοινωνίας" on the PIN step after
// a pause) and mapDAppMessage()'s type allow-list, which is the ONLY thing standing between
// an arbitrary page script and direct access to the wallet's message surface.
//
// content.js has no exports (plain side-effect script, registers listeners at import time)
// and is imported ONCE at module scope below — exactly like sign-gate.test.ts imports the
// real background.js once. `import()`'s argument must be a string LITERAL for Vite/Vitest to
// statically rebase the relative path, so it cannot live behind a shared path constant.

import { describe, it, expect, beforeEach, vi } from 'vitest'

let sendMessageMock: ReturnType<typeof vi.fn>
const onMessageListeners: Array<(m: any, s: any, r: (v: any) => void) => void> = []

;(globalThis as any).chrome = {
  runtime: {
    sendMessage: (...args: any[]) => sendMessageMock(...args),
    onMessage: { addListener: (fn: any) => onMessageListeners.push(fn) },
  },
}

// Import the REAL content script once (registers its window 'message' listener + the
// chrome.runtime.onMessage listener), exactly like the browser loads it once per page.
await import('../../../../frontends/wallet-extension/content.js')

/**
 * Post a message as the PAGE (same-window, same-origin) would via window.postMessage.
 * Dispatched manually with an explicit `source: window` rather than via the real
 * window.postMessage() API — jsdom's self-postMessage does not reliably set
 * event.source === window the way a real browser does, which content.js's
 * `event.source !== window` guard depends on.
 */
function postFromPage(data: any) {
  window.dispatchEvent(new MessageEvent('message', { data, source: window }))
}

/** Wait for content.js's async 'message' handler to run and postMessage its response. */
function waitForResponse(type: string): Promise<any> {
  return new Promise((resolve) => {
    const handler = (event: MessageEvent) => {
      if (event.data?.type === `${type}_RESPONSE`) {
        window.removeEventListener('message', handler)
        resolve(event.data)
      }
    }
    window.addEventListener('message', handler)
  })
}

beforeEach(() => {
  vi.useRealTimers()
  sendMessageMock = vi.fn()
})

describe('content.js — dApp message allow-list', () => {
  it('ignores messages from a different source (not window itself)', async () => {
    window.dispatchEvent(new MessageEvent('message', { data: { type: 'OPEKEPE_GET_STATUS' }, source: null }))
    await new Promise((r) => setTimeout(r, 0))
    expect(sendMessageMock).not.toHaveBeenCalled()
  })

  it('ignores an unknown/unlisted message type — never forwards it to the background', async () => {
    postFromPage({ type: 'NOT_A_REAL_OPEKEPE_TYPE', payload: {} })
    await new Promise((r) => setTimeout(r, 0))
    expect(sendMessageMock).not.toHaveBeenCalled()
  })

  it('ignores malformed event.data (non-object, missing type)', async () => {
    postFromPage('a plain string, not an object')
    postFromPage(null)
    await new Promise((r) => setTimeout(r, 0))
    expect(sendMessageMock).not.toHaveBeenCalled()
  })
})

describe('content.js — mapDAppMessage translates every allow-listed dApp type', () => {
  const cases: Array<[string, any, string, any]> = [
    ['OPEKEPE_BUILD_CSR', { afm: '800000123' }, 'BUILD_CSR', { afm: '800000123' }],
    ['OPEKEPE_STORE_CERT', { cert: 'PEM', farmerId: '800000123' }, 'STORE_CERT', { cert: 'PEM', farmerId: '800000123' }],
    ['OPEKEPE_SIGN_FABRIC', { signBytes: 'AA==', kind: 'proposal' }, 'SIGN_FABRIC', { signBytes: 'AA==', kind: 'proposal' }],
    ['OPEKEPE_GET_CERT', undefined, 'GET_CERT', null],
    ['OPEKEPE_GET_STATUS', undefined, 'GET_STATUS', null],
    ['OPEKEPE_CLEAR', undefined, 'CLEAR_WALLET', null],
    ['OPEKEPE_SET_PASSWORD', { password: 'x' }, 'SET_PASSWORD', { password: 'x' }],
    ['OPEKEPE_UNLOCK', { password: 'x' }, 'UNLOCK', { password: 'x' }],
    ['OPEKEPE_IS_UNLOCKED', undefined, 'IS_UNLOCKED', null],
    ['OPEKEPE_LOCK', undefined, 'LOCK_WALLET', null],
  ]

  it.each(cases)('%s -> background %s', async (dAppType, payload, bgType, bgPayload) => {
    sendMessageMock.mockResolvedValue({ success: true })
    const responsePromise = waitForResponse(dAppType)
    postFromPage({ type: dAppType, payload, requestId: 'req-1' })
    await responsePromise

    expect(sendMessageMock).toHaveBeenCalledWith({ type: bgType, payload: bgPayload })
  })
})

describe('content.js — round-trips background responses back to the page', () => {
  it('forwards a successful background response with the matching requestId', async () => {
    sendMessageMock.mockResolvedValue({ success: true, isEnrolled: true })
    const responsePromise = waitForResponse('OPEKEPE_GET_STATUS')
    postFromPage({ type: 'OPEKEPE_GET_STATUS', requestId: 'abc-123' })
    const res = await responsePromise

    expect(res).toMatchObject({
      type: 'OPEKEPE_GET_STATUS_RESPONSE',
      requestId: 'abc-123',
      payload: { success: true, isEnrolled: true },
      error: null,
    })
  })

  it('surfaces a background {success:false, error} as the RESPONSE error field', async () => {
    sendMessageMock.mockResolvedValue({ success: false, error: 'wallet locked' })
    const responsePromise = waitForResponse('OPEKEPE_UNLOCK')
    postFromPage({ type: 'OPEKEPE_UNLOCK', payload: { password: 'wrong' }, requestId: 'r2' })
    const res = await responsePromise

    expect(res.error).toBe('wallet locked')
    expect(res.payload).toMatchObject({ success: false })
  })

  it('surfaces a thrown/rejected sendMessage as the RESPONSE error, with null payload', async () => {
    sendMessageMock.mockRejectedValue(new Error('Extension context invalidated'))
    const responsePromise = waitForResponse('OPEKEPE_GET_CERT')
    postFromPage({ type: 'OPEKEPE_GET_CERT', requestId: 'r3' })
    const res = await responsePromise

    expect(res.payload).toBeNull()
    expect(res.error).toBe('Extension context invalidated')
  })
})

describe('content.js — sendToBackground retries once on service-worker wake timeout', () => {
  it('retries a transient "Could not establish connection" and succeeds on the second try', async () => {
    sendMessageMock
      .mockRejectedValueOnce(new Error('Could not establish connection. Receiving end does not exist.'))
      .mockResolvedValueOnce({ success: true })

    const responsePromise = waitForResponse('OPEKEPE_GET_STATUS')
    postFromPage({ type: 'OPEKEPE_GET_STATUS', requestId: 'retry-1' })
    const res = await responsePromise

    expect(sendMessageMock).toHaveBeenCalledTimes(2)
    expect(res.payload).toEqual({ success: true })
    expect(res.error).toBeNull()
  })

  it('does NOT retry a non-transient error — surfaces it immediately', async () => {
    sendMessageMock.mockRejectedValueOnce(new Error('Unknown message type: BOGUS'))

    const responsePromise = waitForResponse('OPEKEPE_GET_STATUS')
    postFromPage({ type: 'OPEKEPE_GET_STATUS', requestId: 'no-retry' })
    const res = await responsePromise

    expect(sendMessageMock).toHaveBeenCalledTimes(1)
    expect(res.error).toBe('Unknown message type: BOGUS')
  })

  it('gives a Greek, user-facing error after both attempts time out (real SW-wake timeout path)', async () => {
    vi.useFakeTimers()
    // Never resolves/rejects -> exercises the internal 8s-per-try timeout, twice.
    sendMessageMock.mockReturnValue(new Promise(() => {}))

    let captured: any = null
    const handler = (event: MessageEvent) => {
      if (event.data?.type === 'OPEKEPE_GET_STATUS_RESPONSE') captured = event.data
    }
    window.addEventListener('message', handler)
    postFromPage({ type: 'OPEKEPE_GET_STATUS', requestId: 'timeout-1' })

    // Flush both 8s per-try timeouts (16s worst case) while letting microtasks settle.
    for (let i = 0; i < 20 && !captured; i++) {
      await vi.advanceTimersByTimeAsync(1000)
    }
    window.removeEventListener('message', handler)

    expect(sendMessageMock).toHaveBeenCalledTimes(2)
    expect(captured.error).toMatch(/Το wallet δεν αποκρίθηκε/)
    vi.useRealTimers()
  }, 15000)
})

describe('content.js — popup/background push handling', () => {
  it('answers POPUP_PING synchronously with CONTENT_PONG and this frame\'s URL', () => {
    const sendResponse = vi.fn()
    const result = onMessageListeners[0]({ type: 'POPUP_PING' }, {}, sendResponse)
    expect(sendResponse).toHaveBeenCalledWith({ type: 'CONTENT_PONG', url: window.location.href })
    expect(result).toBe(false) // synchronous — does not keep the message channel open
  })

  it('relays a WALLET_STATE_CHANGED push from the background into the page via postMessage', async () => {
    const responsePromise = new Promise<any>((resolve) => {
      const handler = (event: MessageEvent) => {
        if (event.data?.type === 'OPEKEPE_WALLET_EVENT') {
          window.removeEventListener('message', handler)
          resolve(event.data)
        }
      }
      window.addEventListener('message', handler)
    })

    const status = { success: true, isEnrolled: true, isLocked: false }
    onMessageListeners[0]({ type: 'WALLET_STATE_CHANGED', status }, {}, vi.fn())
    const res = await responsePromise

    expect(res).toMatchObject({ type: 'OPEKEPE_WALLET_EVENT', event: 'state-changed', status })
  })

  it('ignores unrecognised push message types', () => {
    const sendResponse = vi.fn()
    const result = onMessageListeners[0]({ type: 'SOMETHING_ELSE' }, {}, sendResponse)
    expect(result).toBe(false)
    expect(sendResponse).not.toHaveBeenCalled()
  })
})

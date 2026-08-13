// popup.js is the SINGLE home for the wallet's lock lifecycle UI (first-time password
// setup, unlock, lock) plus keystore export/backup/restore/reset — none of it previously
// tested. Manifest V3's CSP forbids inline handlers, so every behaviour lives in this file
// and is wired up after DOMContentLoaded; this suite drives the REAL popup.html markup +
// the REAL popup.js against a mocked chrome.runtime.sendMessage, exactly like the browser
// popup does, and asserts on the resulting DOM (which screen shows, error text, chip state).
//
// popup.js is a plain (non-module) script that registers its listeners once, at
// DOMContentLoaded, directly on the global `document`. Re-importing it as an ES module
// between tests does NOT give a clean slate — the outer jsdom `document` persists across
// tests in one file, so each re-import would pile up ANOTHER full set of listeners on top
// of the previous test's, and one dispatchEvent would fire all of them. To get true
// per-test isolation this suite builds a brand-new JSDOM window for every test and
// `eval`s the real popup.js source directly into it (it's a vanilla script — no
// import/export — so this is exactly how the browser loads it via <script src>).

import { describe, it, expect, vi } from 'vitest'
import { JSDOM } from 'jsdom'
import { readFileSync } from 'node:fs'
import path from 'node:path'

const POPUP_HTML_PATH = path.resolve(process.cwd(), '../frontends/wallet-extension/popup.html')
const POPUP_JS_PATH = path.resolve(process.cwd(), '../frontends/wallet-extension/popup.js')
const rawHtml = readFileSync(POPUP_HTML_PATH, 'utf-8').replace(
  /<script[^>]*src="popup\.js"[^>]*><\/script>/i,
  '', // the real script is eval'd directly below, against a mocked chrome.*
)
const popupJsSource = readFileSync(POPUP_JS_PATH, 'utf-8')

interface Loaded {
  win: any
  doc: Document
  $: (id: string) => HTMLElement
  sendMessageMock: ReturnType<typeof vi.fn>
  tabsCreateMock: ReturnType<typeof vi.fn>
  tabsQueryMock: ReturnType<typeof vi.fn>
  tabsUpdateMock: ReturnType<typeof vi.fn>
  windowCloseSpy: ReturnType<typeof vi.fn>
  visibleScreen: () => string | null
  flush: (times?: number) => Promise<void>
}

/** Fresh window + fresh chrome.* mocks + a fresh run of the real popup.js, like a popup open. */
async function loadPopup(sendMessageImpl: (msg: any) => any, url = 'http://localhost/popup.html'): Promise<Loaded> {
  const dom = new JSDOM(rawHtml, { url, pretendToBeVisual: true, runScripts: 'dangerously' })
  const win: any = dom.window
  const doc: Document = win.document

  const sendMessageMock = vi.fn(sendMessageImpl)
  const tabsCreateMock = vi.fn()
  // Real chrome.tabs.query/update return promises under MV3; openRestoreTab() reads the
  // active tab's id (to come back to it) and returnToPortal() re-activates it.
  const tabsQueryMock = vi.fn(async () => [{ id: 42 }])
  const tabsUpdateMock = vi.fn(async () => ({ id: 42 }))
  const windowCloseSpy = vi.fn()
  win.close = windowCloseSpy
  win.chrome = {
    runtime: {
      sendMessage: sendMessageMock,
      getURL: (p: string) => `chrome-extension://fake-id/${p}`,
      // popup.js reads the portal origin OUT OF THE MANIFEST (content_scripts.matches)
      // so there is no second place to configure it. The mock therefore has to carry
      // the real shape — without it every call rejected with "getManifest is not a
      // function", 26 unhandled rejections that vitest reported as errors while every
      // assertion still passed: a suite that was green and broken at the same time.
      //
      // The values mirror frontends/wallet-extension/manifest.json: the wildcard
      // pattern is deliberately included, because the code's job is to SKIP it (it is
      // a pattern, not an address) and land on the concrete https origin.
      getManifest: () => ({
        content_scripts: [
          { matches: ['http://localhost/*', 'https://*.opekepe.gr/*', 'https://opekepe-agro.duckdns.org/*'] },
        ],
      }),
    },
    tabs: { create: tabsCreateMock, query: tabsQueryMock, update: tabsUpdateMock },
  }
  win.URL.createObjectURL = vi.fn(() => 'blob:mock-url')
  win.URL.revokeObjectURL = vi.fn()

  win.eval(popupJsSource)
  // `runScripts: 'dangerously'` (needed above so window.eval shares doc's realm — see
  // module doc-comment) also makes jsdom run its own real document-loading lifecycle,
  // which fires a genuine 'DOMContentLoaded' once parsing settles. Dispatching a second,
  // synthetic one here would double-invoke every listener registered in popup.js's
  // DOMContentLoaded handler (double init(), double-wired form handlers) — so wait for
  // the real one instead of dispatching our own.
  if (doc.readyState === 'loading') {
    await new Promise<void>((resolve) => doc.addEventListener('DOMContentLoaded', () => resolve(), { once: true }))
  } else {
    doc.dispatchEvent(new win.Event('DOMContentLoaded'))
  }

  const $ = (id: string) => doc.getElementById(id) as HTMLElement
  // Chained handlers (e.g. SET_PASSWORD → GET_STATUS → route) await two mocked
  // sendMessage round-trips back to back; each round-trip costs more than one
  // microtask tick, so this needs real headroom, not just enough for one hop.
  const flush = async (times = 10) => { for (let i = 0; i < times; i++) await Promise.resolve() }
  await flush()

  const visibleScreen = () => {
    for (const name of ['loading', 'not-enrolled', 'setup', 'locked', 'unlocked']) {
      if (!$(`screen-${name}`).hidden) return name
    }
    return null
  }

  return { win, doc, $, sendMessageMock, tabsCreateMock, tabsQueryMock, tabsUpdateMock, windowCloseSpy, visibleScreen, flush }
}

describe('popup.js — init() routing by GET_STATUS', () => {
  it('shows "not-enrolled" when the wallet has no certificate', async () => {
    const p = await loadPopup(async () => ({ success: true, isEnrolled: false }))
    expect(p.visibleScreen()).toBe('not-enrolled')
    expect(p.$('state-chip').hidden).toBe(true)
  })

  it('shows "setup" (with chip=locked) when enrolled but no password set yet', async () => {
    const p = await loadPopup(async () => ({ success: true, isEnrolled: true, needsSetup: true, isLocked: true }))
    expect(p.visibleScreen()).toBe('setup')
    expect(p.$('state-chip').hidden).toBe(false)
    expect(p.$('state-chip').classList.contains('is-locked')).toBe(true)
  })

  it('shows "locked" (with the farmer\'s ΑΦΜ) when enrolled, password set, but session locked', async () => {
    const p = await loadPopup(async () => ({
      success: true, isEnrolled: true, needsSetup: false, isLocked: true, farmerId: '800000123',
    }))
    expect(p.visibleScreen()).toBe('locked')
    expect(p.$('locked-afm').textContent).toContain('800000123')
  })

  it('shows "unlocked" with populated identity fields when fully unlocked', async () => {
    const p = await loadPopup(async () => ({
      success: true, isEnrolled: true, needsSetup: false, isLocked: false,
      farmerId: '800000123', mspId: 'FarmersMSP', certStoredAt: '2026-01-01T00:00:00.000Z',
    }))
    expect(p.visibleScreen()).toBe('unlocked')
    expect(p.$('state-chip').classList.contains('is-locked')).toBe(false)
    expect(p.$('v-farmer').textContent).toBe('800000123')
    expect(p.$('v-msp').textContent).toBe('FarmersMSP')
  })

  it('shows a Greek error message in the loading screen when GET_STATUS itself fails', async () => {
    const p = await loadPopup(async () => { throw new Error('disconnected') })
    expect(p.visibleScreen()).toBe('loading')
    expect(p.$('screen-loading').innerHTML).toMatch(/Σφάλμα επικοινωνίας/)
  })
})

describe('popup.js — first-time password setup', () => {
  async function setupScreen() {
    return loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') return { success: true, isEnrolled: true, needsSetup: true, isLocked: true }
      if (msg.type === 'SET_PASSWORD') return { success: true }
      throw new Error(`unexpected message ${msg.type}`)
    })
  }

  it('rejects a password shorter than 8 characters without calling the background', async () => {
    const p = await setupScreen()
    ;(p.$('setup-pass') as HTMLInputElement).value = 'short'
    ;(p.$('setup-pass2') as HTMLInputElement).value = 'short'
    p.$('setup-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('setup-error').hidden).toBe(false)
    expect(p.$('setup-error').textContent).toMatch(/τουλάχιστον 8 χαρακτήρες/)
    expect(p.sendMessageMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: 'SET_PASSWORD' }))
  })

  it('rejects mismatched password confirmation', async () => {
    const p = await setupScreen()
    ;(p.$('setup-pass') as HTMLInputElement).value = 'a very long password'
    ;(p.$('setup-pass2') as HTMLInputElement).value = 'a totally different one'
    p.$('setup-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('setup-error').hidden).toBe(false)
    expect(p.$('setup-error').textContent).toMatch(/δεν ταιριάζουν/)
    expect(p.sendMessageMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: 'SET_PASSWORD' }))
  })

  it('on success, SET_PASSWORDs then re-routes via a fresh GET_STATUS', async () => {
    let afterSetup = false
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return afterSetup
          ? { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
          : { success: true, isEnrolled: true, needsSetup: true, isLocked: true }
      }
      if (msg.type === 'SET_PASSWORD') {
        expect(msg.payload).toEqual({ password: 'a very long password' })
        afterSetup = true
        return { success: true }
      }
      throw new Error(`unexpected message ${msg.type}`)
    })

    ;(p.$('setup-pass') as HTMLInputElement).value = 'a very long password'
    ;(p.$('setup-pass2') as HTMLInputElement).value = 'a very long password'
    p.$('setup-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.visibleScreen()).toBe('unlocked')
    expect(p.$('v-farmer').textContent).toBe('800000123')
  })

  it('shows the background error and re-enables the button on SET_PASSWORD failure', async () => {
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') return { success: true, isEnrolled: true, needsSetup: true, isLocked: true }
      if (msg.type === 'SET_PASSWORD') return { success: false, error: 'Κάτι πήγε στραβά' }
      throw new Error(`unexpected message ${msg.type}`)
    })

    ;(p.$('setup-pass') as HTMLInputElement).value = 'a very long password'
    ;(p.$('setup-pass2') as HTMLInputElement).value = 'a very long password'
    p.$('setup-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect((p.$('btn-setup') as HTMLButtonElement).disabled).toBe(false)
    expect(p.$('setup-error').textContent).toBe('Κάτι πήγε στραβά')
  })
})

describe('popup.js — unlock', () => {
  it('unlocks successfully and re-routes to the unlocked screen', async () => {
    let unlocked = false
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return unlocked
          ? { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
          : { success: true, isEnrolled: true, needsSetup: false, isLocked: true, farmerId: '800000123' }
      }
      if (msg.type === 'UNLOCK') {
        expect(msg.payload).toEqual({ password: 'correct horse battery staple' })
        unlocked = true
        return { success: true }
      }
      throw new Error(`unexpected message ${msg.type}`)
    })

    ;(p.$('unlock-pass') as HTMLInputElement).value = 'correct horse battery staple'
    p.$('unlock-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.visibleScreen()).toBe('unlocked')
  })

  it('on a wrong password, shows the error, clears the field, and shakes the form', async () => {
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return { success: true, isEnrolled: true, needsSetup: false, isLocked: true, farmerId: '800000123' }
      }
      if (msg.type === 'UNLOCK') return { success: false, error: 'Λάθος κωδικός πρόσβασης ή κατεστραμμένο αρχείο' }
      throw new Error(`unexpected message ${msg.type}`)
    })

    ;(p.$('unlock-pass') as HTMLInputElement).value = 'wrong password'
    p.$('unlock-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('unlock-error').hidden).toBe(false)
    expect(p.$('unlock-error').textContent).toMatch(/Λάθος κωδικός/)
    expect((p.$('unlock-pass') as HTMLInputElement).value).toBe('')
    expect(p.$('unlock-form').classList.contains('shake')).toBe(true)
    expect((p.$('btn-unlock') as HTMLButtonElement).disabled).toBe(false)
  })
})

describe('popup.js — lock', () => {
  it('locks and re-routes back to the locked screen', async () => {
    let locked = false
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return locked
          ? { success: true, isEnrolled: true, needsSetup: false, isLocked: true, farmerId: '800000123' }
          : { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
      }
      if (msg.type === 'LOCK_WALLET') { locked = true; return { success: true } }
      throw new Error(`unexpected message ${msg.type}`)
    })
    expect(p.visibleScreen()).toBe('unlocked')

    p.$('btn-lock').dispatchEvent(new p.win.Event('click'))
    await p.flush()

    expect(p.visibleScreen()).toBe('locked')
  })
})

describe('popup.js — export public keystore', () => {
  it('downloads a JSON blob named after the farmerId on EXPORT_KEYSTORE success', async () => {
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
      }
      if (msg.type === 'EXPORT_KEYSTORE') {
        return { success: true, keystore: { type: 'OPEKEPE-Wallet-Public-Keystore', farmerId: '800000123' } }
      }
      throw new Error(`unexpected message ${msg.type}`)
    })

    const clickSpy = vi.spyOn(p.win.HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    p.$('btn-export').dispatchEvent(new p.win.Event('click'))
    await p.flush()

    expect(clickSpy).toHaveBeenCalledTimes(1)
    expect(p.win.URL.createObjectURL).toHaveBeenCalledTimes(1)
    expect(p.win.URL.revokeObjectURL).toHaveBeenCalledWith('blob:mock-url')
    clickSpy.mockRestore()
  })
})

describe('popup.js — full encrypted backup export', () => {
  async function unlockedScreen(sendMessageImpl: (msg: any) => any) {
    return loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
      }
      return sendMessageImpl(msg)
    })
  }

  it('toggling reveals the form', async () => {
    const p = await unlockedScreen(async () => { throw new Error('not reached') })
    expect(p.$('backup-export-form').hidden).toBe(true)
    p.$('btn-backup-toggle').dispatchEvent(new p.win.Event('click'))
    expect(p.$('backup-export-form').hidden).toBe(false)
  })

  it('rejects submitting without a password, without calling the background', async () => {
    const p = await unlockedScreen(async () => { throw new Error('not reached') })
    p.$('backup-export-form').hidden = false
    p.$('backup-export-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('backup-export-error').hidden).toBe(false)
    expect(p.sendMessageMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: 'EXPORT_FULL_BACKUP' }))
  })

  it('on success, downloads the bundle and clears the password field', async () => {
    const p = await unlockedScreen(async (msg) => {
      if (msg.type === 'EXPORT_FULL_BACKUP') {
        expect(msg.payload).toEqual({ password: 'correct horse battery staple' })
        return { success: true, bundle: { type: 'OPEKEPE-Wallet-Full-Backup', farmerId: '800000123' } }
      }
      throw new Error(`unexpected message ${msg.type}`)
    })

    const clickSpy = vi.spyOn(p.win.HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    p.$('backup-export-form').hidden = false
    ;(p.$('backup-export-pass') as HTMLInputElement).value = 'correct horse battery staple'
    p.$('backup-export-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(clickSpy).toHaveBeenCalledTimes(1)
    expect((p.$('backup-export-pass') as HTMLInputElement).value).toBe('')
    clickSpy.mockRestore()
  })

  it('shows the background error on a wrong password without downloading anything', async () => {
    const p = await unlockedScreen(async (msg) => {
      if (msg.type === 'EXPORT_FULL_BACKUP') return { success: false, error: 'Λάθος κωδικός πρόσβασης ή κατεστραμμένο αρχείο' }
      throw new Error(`unexpected message ${msg.type}`)
    })

    const clickSpy = vi.spyOn(p.win.HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    p.$('backup-export-form').hidden = false
    ;(p.$('backup-export-pass') as HTMLInputElement).value = 'wrong'
    p.$('backup-export-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('backup-export-error').hidden).toBe(false)
    expect(p.$('backup-export-error').textContent).toMatch(/Λάθος κωδικός/)
    expect(clickSpy).not.toHaveBeenCalled()
    clickSpy.mockRestore()
  })
})

describe('popup.js — restore (import full backup)', () => {
  it('outside tab mode, the toggle button always opens a dedicated tab (never inline)', async () => {
    // Documented reason (popup.js top): native file-picker dialogs steal window focus and
    // Chrome auto-closes the small action-popup window on focus loss, so restore can only
    // complete inline when the popup is opened as a regular tab.
    const p = await loadPopup(async () => ({ success: true, isEnrolled: false }))
    p.$('btn-restore-toggle').dispatchEvent(new p.win.Event('click'))
    await p.flush()

    // ?back=42 = the portal tab the farmer was on, so the restore tab can return them there.
    expect(p.tabsCreateMock).toHaveBeenCalledWith({
      url: 'chrome-extension://fake-id/popup.html?ctx=tab&view=restore&back=42',
    })
    expect(p.windowCloseSpy).toHaveBeenCalledTimes(1)
    // The inline form must NOT have been toggled open — restore always happens in the tab.
    expect(p.$('restore-form').hidden).toBe(true)
  })

  it('rejects submitting the restore form with no file selected', async () => {
    const p = await loadPopup(async () => ({ success: true, isEnrolled: false }))
    p.$('restore-form').hidden = false
    ;(p.$('restore-pass') as HTMLInputElement).value = 'some password'
    p.$('restore-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('restore-error').hidden).toBe(false)
    expect(p.$('restore-error').textContent).toMatch(/Επιλέξτε πρώτα το αρχείο/)
    expect(p.sendMessageMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: 'IMPORT_FULL_BACKUP' }))
  })

  it('rejects submitting with a file but no password', async () => {
    const p = await loadPopup(async () => ({ success: true, isEnrolled: false }))
    p.$('restore-form').hidden = false
    const file = new p.win.File(['{}'], 'backup.json', { type: 'application/json' })
    Object.defineProperty(p.$('restore-file'), 'files', { value: [file], configurable: true })
    p.$('restore-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('restore-error').hidden).toBe(false)
    expect(p.$('restore-error').textContent).toMatch(/Εισάγετε τον κωδικό/)
    expect(p.sendMessageMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: 'IMPORT_FULL_BACKUP' }))
  })

  it('on a syntactically-invalid JSON file, shows a clear "not valid JSON" error', async () => {
    const p = await loadPopup(async () => ({ success: true, isEnrolled: false }))
    p.$('restore-form').hidden = false
    const file = new p.win.File(['not json at all'], 'backup.json', { type: 'application/json' })
    Object.defineProperty(p.$('restore-file'), 'files', { value: [file], configurable: true })
    ;(p.$('restore-pass') as HTMLInputElement).value = 'some password'
    p.$('restore-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.$('restore-error').textContent).toMatch(/δεν είναι έγκυρο JSON/)
  })

  it('on success, imports the parsed bundle and re-routes to the unlocked screen', async () => {
    const bundle = { type: 'OPEKEPE-Wallet-Full-Backup', farmerId: '800000123' }
    let imported = false
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return imported
          ? { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
          : { success: true, isEnrolled: false }
      }
      if (msg.type === 'IMPORT_FULL_BACKUP') {
        expect(msg.payload).toEqual({ bundle, passphrase: 'correct horse battery staple' })
        imported = true
        return { success: true, farmerId: '800000123', mspId: 'FarmersMSP' }
      }
      throw new Error(`unexpected message ${msg.type}`)
    })

    p.$('restore-form').hidden = false
    const file = new p.win.File([JSON.stringify(bundle)], 'backup.json', { type: 'application/json' })
    Object.defineProperty(p.$('restore-file'), 'files', { value: [file], configurable: true })
    ;(p.$('restore-pass') as HTMLInputElement).value = 'correct horse battery staple'
    p.$('restore-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()

    expect(p.visibleScreen()).toBe('unlocked')
  })

  /** Drives a full successful restore inside a restore tab opened with the given query string. */
  async function restoreInTab(search: string) {
    const bundle = { type: 'OPEKEPE-Wallet-Full-Backup', farmerId: '800000123' }
    let imported = false
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return imported
          ? { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
          : { success: true, isEnrolled: false }
      }
      if (msg.type === 'IMPORT_FULL_BACKUP') {
        imported = true
        return { success: true, farmerId: '800000123', mspId: 'FarmersMSP' }
      }
      throw new Error(`unexpected message ${msg.type}`)
    }, `http://localhost/popup.html${search}`)

    expect(p.doc.body.classList.contains('tab-mode')).toBe(true)
    const file = new p.win.File([JSON.stringify(bundle)], 'backup.json', { type: 'application/json' })
    Object.defineProperty(p.$('restore-file'), 'files', { value: [file], configurable: true })
    ;(p.$('restore-pass') as HTMLInputElement).value = 'correct horse battery staple'
    p.$('restore-form').dispatchEvent(new p.win.Event('submit', { cancelable: true }))
    await p.flush()
    return p
  }

  it('in tab mode, hands the farmer back to the portal tab they came from, then drops the restore tab', async () => {
    // Regression: the tab used to blindly window.close() after a successful restore, which
    // dumped the farmer on whatever tab Chrome happened to focus next — so they had to find
    // (or retype) the portal URL. Now it re-activates the exact ?back= tab first, and only
    // gives itself up once the farmer has somewhere to land.
    const p = await restoreInTab('?ctx=tab&view=restore&back=42')
    expect(p.visibleScreen()).toBe('unlocked')

    await new Promise((resolve) => setTimeout(resolve, 600))
    expect(p.tabsUpdateMock).toHaveBeenCalledWith(42, { active: true })
    expect(p.windowCloseSpy).toHaveBeenCalledTimes(1)
  })

  it('if the portal tab is gone, the restore tab stays open instead of closing into nowhere', async () => {
    const p = await restoreInTab('?ctx=tab&view=restore&back=42')
    p.tabsUpdateMock.mockRejectedValue(new Error('No tab with id: 42.'))
    await new Promise((resolve) => setTimeout(resolve, 600))

    expect(p.windowCloseSpy).not.toHaveBeenCalled()
    expect(p.visibleScreen()).toBe('unlocked')
  })

  it('with no ?back= tab recorded, the restore tab neither jumps anywhere nor closes', async () => {
    const p = await restoreInTab('?ctx=tab&view=restore')
    await new Promise((resolve) => setTimeout(resolve, 600))

    expect(p.tabsUpdateMock).not.toHaveBeenCalled()
    expect(p.windowCloseSpy).not.toHaveBeenCalled()
    expect(p.visibleScreen()).toBe('unlocked')
  })
})

describe('popup.js — reset (delete identity)', () => {
  it('requires a second click to actually clear the wallet (arms, then confirms)', async () => {
    const p = await loadPopup(async (msg) => {
      if (msg.type === 'GET_STATUS') {
        return { success: true, isEnrolled: true, needsSetup: false, isLocked: false, farmerId: '800000123' }
      }
      if (msg.type === 'CLEAR_WALLET') return { success: true }
      throw new Error(`unexpected message ${msg.type}`)
    })

    p.$('btn-reset').dispatchEvent(new p.win.Event('click'))
    expect(p.sendMessageMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: 'CLEAR_WALLET' }))
    expect(p.$('btn-reset').textContent).toMatch(/Πατήστε ξανά/)

    p.$('btn-reset').dispatchEvent(new p.win.Event('click'))
    await p.flush()

    expect(p.sendMessageMock).toHaveBeenCalledWith({ type: 'CLEAR_WALLET' })
    expect(p.visibleScreen()).toBe('not-enrolled')
  })
})

/**
 * Wallet lock — PIN hash (chrome.storage.local) + a session-unlock window that
 * SURVIVES service-worker restarts.
 *
 * WHY THIS IS NOT AN IN-MEMORY VARIABLE
 * -------------------------------------
 * MV3 evicts the background service worker after ~30s of inactivity, wiping every
 * module-level variable. Keeping the unlock deadline only in memory meant the
 * 30-minute session silently died the moment the worker slept: signing suddenly
 * demanded the PIN again, and "Κλείδωμα" looked like it did nothing (the state was
 * already gone). We persist the deadline in chrome.storage.session — kept in
 * memory for the whole browser session but shared across worker restarts — so the
 * unlock window is real and lock/unlock behave predictably.
 */

const PIN_KEY = 'wallet_pin_hash'
const WEBAUTHN_ID_KEY = 'wallet_webauthn_id'
const SESSION_KEY = 'wallet_unlocked_until'
const UNLOCK_MS = 30 * 60 * 1000

export async function isSessionUnlocked() {
  const data = await chrome.storage.session.get(SESSION_KEY)
  return Date.now() < Number(data[SESSION_KEY] || 0)
}

export async function touchSession() {
  await chrome.storage.session.set({ [SESSION_KEY]: Date.now() + UNLOCK_MS })
}

export async function lockSession() {
  await chrome.storage.session.remove(SESSION_KEY)
}

async function sha256(text) {
  const data = new TextEncoder().encode(text)
  const buf = await crypto.subtle.digest('SHA-256', data)
  return Array.from(new Uint8Array(buf)).map((b) => b.toString(16).padStart(2, '0')).join('')
}

export async function hasPin() {
  const data = await chrome.storage.local.get(PIN_KEY)
  return !!data[PIN_KEY]
}

export async function setPin(pin) {
  if (!pin || pin.length < 4) throw new Error('PIN must be at least 4 digits')
  const hash = await sha256(pin)
  await chrome.storage.local.set({ [PIN_KEY]: hash })
}

export async function verifyPin(pin) {
  const data = await chrome.storage.local.get(PIN_KEY)
  if (!data[PIN_KEY]) {
    await touchSession()
    return true
  }
  const hash = await sha256(pin || '')
  if (hash !== data[PIN_KEY]) throw new Error('Λάθος PIN')
  await touchSession()
  return true
}

export async function storeWebAuthnId(id) {
  await chrome.storage.local.set({ [WEBAUTHN_ID_KEY]: id })
}

export async function getWebAuthnId() {
  const data = await chrome.storage.local.get(WEBAUTHN_ID_KEY)
  return data[WEBAUTHN_ID_KEY] || null
}

export async function requireUnlocked() {
  if (!(await isSessionUnlocked())) {
    throw new Error('Το wallet είναι κλειδωμένο — εισάγετε PIN ή βιομετρικά')
  }
}

/** Allow crypto ops when unlocked, or during first-time setup before a PIN exists. */
export async function requireUnlockedOrNoPin() {
  if (await isSessionUnlocked()) return
  if (!(await hasPin())) {
    await touchSession()
    return
  }
  await requireUnlocked()
}

/**
 * Wallet lock — PIN hash (chrome.storage) + in-memory session unlock.
 */

const PIN_KEY = 'wallet_pin_hash'
const WEBAUTHN_ID_KEY = 'wallet_webauthn_id'
const UNLOCK_MS = 30 * 60 * 1000

let unlockedUntil = 0

export function isSessionUnlocked() {
  return Date.now() < unlockedUntil
}

export function touchSession() {
  unlockedUntil = Date.now() + UNLOCK_MS
}

export function lockSession() {
  unlockedUntil = 0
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
    touchSession()
    return true
  }
  const hash = await sha256(pin || '')
  if (hash !== data[PIN_KEY]) throw new Error('Λάθος PIN')
  touchSession()
  return true
}

export async function storeWebAuthnId(id) {
  await chrome.storage.local.set({ [WEBAUTHN_ID_KEY]: id })
}

export async function getWebAuthnId() {
  const data = await chrome.storage.local.get(WEBAUTHN_ID_KEY)
  return data[WEBAUTHN_ID_KEY] || null
}

export function requireUnlocked() {
  if (!isSessionUnlocked()) {
    throw new Error('Το wallet είναι κλειδωμένο — εισάγετε PIN ή βιομετρικά')
  }
}

/** Allow crypto ops when unlocked, or during first-time setup before a PIN exists. */
export async function requireUnlockedOrNoPin() {
  if (isSessionUnlocked()) return
  if (!(await hasPin())) {
    touchSession()
    return
  }
  requireUnlocked()
}

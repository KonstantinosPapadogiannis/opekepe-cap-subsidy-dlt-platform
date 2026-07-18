/**
 * Wallet lock — one password, one decrypted-key cache, a session-unlock window that
 * SURVIVES service-worker restarts, and a proactive chrome.alarms-driven auto-lock.
 *
 * WHY THIS IS NOT AN IN-MEMORY VARIABLE
 * -------------------------------------
 * MV3 evicts the background service worker after ~30s of inactivity, wiping every
 * module-level variable. Keeping the unlock deadline and the decrypted key only in
 * memory meant the 30-minute session silently died the moment the worker slept. We
 * persist both in chrome.storage.session — kept in memory for the whole browser
 * session but shared across worker restarts, and wiped on browser close, exactly
 * like MetaMask's in-memory memStore — so the unlock window is real.
 *
 * WHY chrome.alarms
 * ------------------
 * Checking the deadline lazily (only when a gated call happens) means a decrypted
 * key can sit in memory past its nominal expiry until something notices. chrome.alarms
 * is the only MV3-idiomatic way to wake an evicted service worker at a specific future
 * time, so touchSession() schedules one and the alarm handler (in background.js) locks
 * proactively when it fires.
 */

const SESSION_KEY = 'wallet_unlocked_until'
const CACHED_KEY_KEY = 'wallet_cached_pkcs8'
const UNLOCK_MS = 30 * 60 * 1000
export const AUTO_LOCK_ALARM = 'wallet-auto-lock'

export async function isSessionUnlocked() {
  const data = await chrome.storage.session.get(SESSION_KEY)
  return Date.now() < Number(data[SESSION_KEY] || 0)
}

/** Extends the unlock window and (re)schedules the proactive auto-lock alarm. */
export async function touchSession() {
  await chrome.storage.session.set({ [SESSION_KEY]: Date.now() + UNLOCK_MS })
  chrome.alarms.create(AUTO_LOCK_ALARM, { when: Date.now() + UNLOCK_MS })
}

/**
 * Locks the wallet: ends the unlock window, forgets the decrypted key, and clears the
 * pending auto-lock alarm. This is the single lock path used whether the trigger was
 * an explicit "Κλείδωμα" click, the auto-lock alarm firing, or a browser restart
 * (where the session simply never existed in the first place).
 */
export async function lockSession() {
  await chrome.storage.session.remove(SESSION_KEY)
  await clearCachedKey()
  chrome.alarms.clear(AUTO_LOCK_ALARM)
}

/**
 * Decrypted-private-key session cache — base64 raw PKCS8 bytes, kept in
 * chrome.storage.session (memory-only, cleared when the browser/profile closes or
 * when lockSession() runs). Populated once per unlock by SET_PASSWORD or UNLOCK, so
 * signing doesn't repeat the PBKDF2 derivation on every call.
 */
export async function hasCachedKey() {
  const data = await chrome.storage.session.get(CACHED_KEY_KEY)
  return !!data[CACHED_KEY_KEY]
}

export async function cacheKey(pkcs8B64) {
  await chrome.storage.session.set({ [CACHED_KEY_KEY]: pkcs8B64 })
}

export async function getCachedKey() {
  const data = await chrome.storage.session.get(CACHED_KEY_KEY)
  return data[CACHED_KEY_KEY] || null
}

export async function clearCachedKey() {
  await chrome.storage.session.remove(CACHED_KEY_KEY)
}

export async function requireUnlocked() {
  if (!(await isSessionUnlocked())) {
    throw new Error('Το wallet είναι κλειδωμένο — εισάγετε τον κωδικό πορτοφολιού')
  }
}

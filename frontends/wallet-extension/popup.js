/**
 * ΟΠΕΚΕΠΕ Wallet — Popup logic (external, CSP-safe)
 *
 * The popup is the SINGLE home for the whole lock lifecycle of the self-custody
 * wallet: first-time PIN setup, unlock (PIN), and lock. The farmer portal (page)
 * never collects a PIN — it only reflects the lock state the extension reports.
 *
 * Manifest V3 forbids inline <script>/handlers under the extension CSP, so every
 * behaviour lives here and is wired with addEventListener() after DOMContentLoaded.
 */

const $ = (id) => document.getElementById(id)

const SCREENS = ['loading', 'not-enrolled', 'setup', 'locked', 'unlocked']
function show(name) {
  for (const s of SCREENS) $(`screen-${s}`).hidden = s !== name
}

// Header state chip (unlocked / locked). Hidden until we know the state.
function setChip(state) {
  const chip = $('state-chip')
  if (!state) { chip.hidden = true; return }
  chip.hidden = false
  chip.classList.toggle('is-locked', state === 'locked')
  $('state-chip-label').textContent = state === 'locked' ? 'Κλειδωμένο' : 'Ξεκλείδωτο'
}

// ─── Routing ─────────────────────────────────────────────────────────
async function init() {
  try {
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
  } catch (err) {
    console.error('[ΟΠΕΚΕΠΕ Wallet] init failed:', err)
    show('loading')
    $('screen-loading').innerHTML =
      '<p class="form-error" style="margin:8px 0">Σφάλμα επικοινωνίας με το πορτοφόλι. Κλείστε και ανοίξτε ξανά το εικονίδιο.</p>'
  }
}

function route(status) {
  if (!status || !status.isEnrolled) {
    setChip(null)
    show('not-enrolled')
    return
  }
  if (!status.hasPin) {
    // Enrolled but no PIN yet → finish setup here (moved out of the portal page).
    setChip('locked')
    show('setup')
    setTimeout(() => $('setup-pin').focus(), 30)
    return
  }
  if (status.isLocked) {
    setChip('locked')
    if (status.farmerId) $('locked-afm').textContent = `ΑΦΜ ${status.farmerId} — εισάγετε το PIN.`
    show('locked')
    setTimeout(() => $('unlock-pin').focus(), 30)
    return
  }
  populateUnlocked(status)
  setChip('unlocked')
  show('unlocked')
}

function populateUnlocked(status) {
  $('v-farmer').textContent = status.farmerId ?? '—'
  $('v-msp').textContent = status.mspId ?? 'FarmersMSP'
  if (status.certStoredAt) {
    $('v-date').textContent = new Date(status.certStoredAt).toLocaleDateString('el-GR')
  }
}

// ─── Setup PIN (first time) ──────────────────────────────────────────
async function handleSetup(e) {
  e.preventDefault()
  const pin = $('setup-pin').value
  const pin2 = $('setup-pin2').value
  const err = $('setup-error')
  const showErr = (m) => { err.textContent = m; err.hidden = false; $('setup-form').classList.remove('shake'); void err.offsetWidth; $('setup-form').classList.add('shake') }

  if (pin.length < 4) return showErr('Το PIN πρέπει να έχει τουλάχιστον 4 ψηφία.')
  if (pin !== pin2) return showErr('Τα PIN δεν ταιριάζουν.')
  err.hidden = true

  const btn = $('btn-setup')
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Αποθήκευση…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'SET_PIN', payload: { pin } })
    if (!res || res.success === false) throw new Error(res?.error ?? 'set pin failed')
    // SET_PIN also unlocks the session → land on the identity screen.
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
  } catch (e2) {
    btn.disabled = false
    btn.textContent = 'Αποθήκευση PIN'
    showErr(e2.message ?? 'Αποτυχία αποθήκευσης PIN.')
  }
}

// ─── Unlock ──────────────────────────────────────────────────────────
async function handleUnlock(e) {
  e.preventDefault()
  const pin = $('unlock-pin').value
  const err = $('unlock-error')
  const btn = $('btn-unlock')
  err.hidden = true
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Ξεκλείδωμα…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'UNLOCK_WALLET', payload: { pin } })
    if (!res || res.success === false) throw new Error(res?.error ?? 'unlock failed')
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
  } catch (e2) {
    btn.disabled = false
    btn.textContent = 'Ξεκλείδωμα'
    $('unlock-pin').value = ''
    $('unlock-pin').focus()
    err.textContent = e2.message ?? 'Λάθος PIN.'
    err.hidden = false
    $('unlock-form').classList.remove('shake'); void err.offsetWidth; $('unlock-form').classList.add('shake')
  }
}

// ─── Lock ────────────────────────────────────────────────────────────
// Ends the unlocked window; the identity stays intact. The next signing action
// (or reopening the popup) will ask for the PIN again.
async function handleLock() {
  const btn = $('btn-lock')
  btn.disabled = true
  btn.innerHTML = '<span class="spinner" style="border-color:var(--green-100);border-top-color:var(--green-700)"></span> Κλείδωμα…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'LOCK_WALLET' })
    if (!res || res.success === false) throw new Error(res?.error ?? 'lock failed')
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
  } catch (err) {
    console.error('[ΟΠΕΚΕΠΕ Wallet] lock failed:', err)
    btn.disabled = false
    btn.textContent = 'Κλείδωμα πορτοφολιού'
  }
}

// ─── Export (public keystore) ────────────────────────────────────────
async function handleExport() {
  const btn = $('btn-export')
  const original = btn.innerHTML
  btn.disabled = true
  btn.innerHTML = '<span class="spinner" style="border-color:var(--green-100);border-top-color:var(--green-700)"></span> Εξαγωγή…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'EXPORT_KEYSTORE' })
    if (!res || !res.success) throw new Error(res?.error ?? 'export failed')
    const blob = new Blob([JSON.stringify(res.keystore, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `opekepe-wallet-${res.keystore.farmerId}-${Date.now()}.json`
    a.click()
    URL.revokeObjectURL(url)
    btn.innerHTML = 'Ολοκληρώθηκε ✓'
    setTimeout(() => { btn.disabled = false; btn.innerHTML = original }, 1600)
  } catch (err) {
    console.error('[ΟΠΕΚΕΠΕ Wallet] export failed:', err)
    btn.disabled = false
    btn.innerHTML = original
  }
}

// ─── Reset (delete identity) ─────────────────────────────────────────
// Two-click confirm (no modal: confirm()/alert() can dismiss the popup).
let resetArmed = false
async function handleReset() {
  const btn = $('btn-reset')
  if (!resetArmed) {
    resetArmed = true
    btn.classList.add('btn-danger')
    btn.textContent = 'Πατήστε ξανά για οριστική διαγραφή'
    setTimeout(() => {
      if (resetArmed) { resetArmed = false; renderResetLabel(btn) }
    }, 4000)
    return
  }
  resetArmed = false
  btn.disabled = true
  btn.innerHTML = '<span class="spinner" style="border-color:var(--danger-line);border-top-color:var(--danger)"></span> Διαγραφή…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'CLEAR_WALLET' })
    if (!res || res.success === false) throw new Error(res?.error ?? 'clear failed')
    setChip(null)
    show('not-enrolled')
  } catch (err) {
    console.error('[ΟΠΕΚΕΠΕ Wallet] reset failed:', err)
    btn.disabled = false
    renderResetLabel(btn)
  }
}
function renderResetLabel(btn) {
  btn.innerHTML =
    '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2"/><path d="M6 6v14a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V6"/></svg> Διαγραφή ταυτότητας'
}

// ─── Wire up ─────────────────────────────────────────────────────────
document.addEventListener('DOMContentLoaded', () => {
  $('setup-form').addEventListener('submit', handleSetup)
  $('unlock-form').addEventListener('submit', handleUnlock)
  $('btn-lock').addEventListener('click', handleLock)
  $('btn-export').addEventListener('click', handleExport)
  $('btn-reset').addEventListener('click', handleReset)
  init()
})

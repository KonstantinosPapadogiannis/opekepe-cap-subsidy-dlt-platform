/**
 * ΟΠΕΚΕΠΕ Wallet — Popup logic (external, CSP-safe)
 *
 * The popup is the SINGLE home for the whole lock lifecycle of the self-custody
 * wallet: first-time password setup, unlock, and lock. The farmer portal (page)
 * never collects the password — it only reflects the lock state the extension
 * reports.
 *
 * Manifest V3 forbids inline <script>/handlers under the extension CSP, so every
 * behaviour lives here and is wired with addEventListener() after DOMContentLoaded.
 */

const $ = (id) => document.getElementById(id)

// ─── Tab mode ──────────────────────────────────────────────────────────
// Native OS file-picker dialogs steal window focus, and Chrome auto-closes the
// small "action popup" window on focus loss — so a file-based restore can
// never complete inline in the real popup. Opening this same page as a normal
// tab sidesteps that entirely: a regular tab is not the special popup window
// type and survives the dialog. See openRestoreTab() below.
const urlParams = new URLSearchParams(location.search)
const isTabMode = urlParams.get('ctx') === 'tab'
if (isTabMode) document.body.classList.add('tab-mode')

async function openRestoreTab() {
  // Remember the tab the farmer is standing on right now — the portal — and carry
  // its id into the restore tab, so that when the restore finishes we can put them
  // back on exactly that page instead of some arbitrary neighbour. See returnToPortal().
  let back = ''
  try {
    const [current] = await chrome.tabs.query({ active: true, currentWindow: true })
    if (typeof current?.id === 'number') back = `&back=${current.id}`
  } catch {
    /* no readable active tab — the restore tab will simply stay open at the end */
  }
  chrome.tabs.create({ url: chrome.runtime.getURL('popup.html') + '?ctx=tab&view=restore' + back })
  window.close()
}

/**
 * The restore tab is a throw-away detour: it only exists because a native file
 * picker cannot run inside the small action popup. Once the identity is back,
 * the farmer belongs where they started — on the portal page — not stranded on a
 * chrome-extension:// page. So re-activate the exact tab recorded in ?back= and
 * only then drop this tab behind them.
 *
 * The portal needs no reload and no retyped URL: background.js broadcasts the new
 * wallet state the moment the import lands, and the portal re-syncs on focus too
 * (App.tsx WalletSync) — so it is already showing the restored identity by the
 * time it comes to the front.
 *
 * If that tab is gone (the farmer closed it meanwhile), we stay put rather than
 * close into nowhere — never give up this tab without a known place to land.
 */
function returnToPortal() {
  const backTabId = Number(urlParams.get('back'))
  if (!Number.isInteger(backTabId) || backTabId <= 0) return
  chrome.tabs
    .update(backTabId, { active: true })
    .then(() => window.close())
    .catch(() => { /* portal tab no longer exists — keep this one open */ })
}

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
    // Deep-linked from openRestoreTab(): land straight in the not-enrolled
    // screen with the restore form already open, ready for the file picker.
    if (isTabMode && urlParams.get('view') === 'restore' && $('screen-not-enrolled').hidden === false) {
      toggleRestoreForm()
      setTimeout(() => $('restore-file-wrap')?.scrollIntoView({ block: 'center' }), 50)
    }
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
  if (status.needsSetup) {
    // Enrolled but no wallet password yet → finish setup here.
    setChip('locked')
    show('setup')
    setTimeout(() => $('setup-pass').focus(), 30)
    return
  }
  if (status.isLocked) {
    setChip('locked')
    if (status.farmerId) $('locked-afm').textContent = `ΑΦΜ ${status.farmerId} — εισάγετε τον κωδικό πορτοφολιού.`
    show('locked')
    setTimeout(() => $('unlock-pass').focus(), 30)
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

// ─── Setup password (first time) ──────────────────────────────────────
async function handleSetup(e) {
  e.preventDefault()
  const pass = $('setup-pass').value
  const pass2 = $('setup-pass2').value
  const err = $('setup-error')
  const showErr = (m) => { err.textContent = m; err.hidden = false; $('setup-form').classList.remove('shake'); void err.offsetWidth; $('setup-form').classList.add('shake') }

  if (pass.length < 8) return showErr('Ο κωδικός πρόσβασης πρέπει να έχει τουλάχιστον 8 χαρακτήρες.')
  if (pass !== pass2) return showErr('Οι κωδικοί πρόσβασης δεν ταιριάζουν.')
  err.hidden = true

  const btn = $('btn-setup')
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Αποθήκευση…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'SET_PASSWORD', payload: { password: pass } })
    if (!res || res.success === false) throw new Error(res?.error ?? 'set password failed')
    // SET_PASSWORD also unlocks + caches the key → land on the identity screen.
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
  } catch (e2) {
    btn.disabled = false
    btn.textContent = 'Αποθήκευση'
    showErr(e2.message ?? 'Αποτυχία αποθήκευσης.')
  }
}

// ─── Unlock ────────────────────────────────────────────────────────────
async function handleUnlock(e) {
  e.preventDefault()
  const pass = $('unlock-pass').value
  const err = $('unlock-error')
  const btn = $('btn-unlock')
  err.hidden = true
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Ξεκλείδωμα…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'UNLOCK', payload: { password: pass } })
    if (!res || res.success === false) throw new Error(res?.error ?? 'unlock failed')
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
  } catch (e2) {
    btn.disabled = false
    btn.textContent = 'Ξεκλείδωμα'
    $('unlock-pass').value = ''
    $('unlock-pass').focus()
    err.textContent = e2.message ?? 'Λάθος κωδικός πρόσβασης.'
    err.hidden = false
    $('unlock-form').classList.remove('shake'); void err.offsetWidth; $('unlock-form').classList.add('shake')
  }
}

// ─── Lock ────────────────────────────────────────────────────────────
// Ends the unlocked window; the identity stays intact. The next signing action
// (or reopening the popup) will ask for the wallet password again.
async function handleLock() {
  const btn = $('btn-lock')
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Κλείδωμα…'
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
  btn.innerHTML = '<span class="spinner"></span> Εξαγωγή…'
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
    btn.innerHTML =
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg> Ολοκληρώθηκε'
    setTimeout(() => { btn.disabled = false; btn.innerHTML = original }, 1600)
  } catch (err) {
    console.error('[ΟΠΕΚΕΠΕ Wallet] export failed:', err)
    btn.disabled = false
    btn.innerHTML = original
  }
}

// ─── Full encrypted backup: export ────────────────────────────────────
function toggleBackupExportForm() {
  const form = $('backup-export-form')
  form.hidden = !form.hidden
  if (!form.hidden) setTimeout(() => $('backup-export-pass').focus(), 30)
}

async function handleBackupExport(e) {
  e.preventDefault()
  const pass = $('backup-export-pass').value
  const err = $('backup-export-error')
  const showErr = (m) => { err.textContent = m; err.hidden = false }

  if (!pass) return showErr('Εισάγετε τον κωδικό πρόσβασης του πορτοφολιού.')
  err.hidden = true

  const btn = $('btn-backup-export')
  const original = btn.innerHTML
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Κρυπτογράφηση…'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'EXPORT_FULL_BACKUP', payload: { password: pass } })
    if (!res || !res.success) throw new Error(res?.error ?? 'export failed')
    const blob = new Blob([JSON.stringify(res.bundle, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `opekepe-wallet-backup-${res.bundle.farmerId}-${Date.now()}.json`
    a.click()
    URL.revokeObjectURL(url)
    $('backup-export-pass').value = ''
    btn.innerHTML =
      '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg> Ολοκληρώθηκε'
    setTimeout(() => { btn.disabled = false; btn.innerHTML = original; toggleBackupExportForm() }, 1600)
  } catch (e2) {
    btn.disabled = false
    btn.innerHTML = original
    showErr(e2.message ?? 'Αποτυχία δημιουργίας αντιγράφου.')
  }
}

// ─── Full encrypted backup: import (restore/migrate) ──────────────────
function toggleRestoreForm() {
  const form = $('restore-form')
  form.hidden = !form.hidden
}

function handleRestoreFileChange() {
  const file = $('restore-file').files?.[0]
  const label = $('restore-file-name')
  if (file) {
    label.textContent = file.name
    label.classList.add('has-file')
  } else {
    label.textContent = 'Επιλέξτε αρχείο .json…'
    label.classList.remove('has-file')
  }
}

async function readFileAsJSON(file) {
  const text = await file.text()
  return JSON.parse(text)
}

async function handleRestore(e) {
  e.preventDefault()
  const fileInput = $('restore-file')
  const pass = $('restore-pass').value
  const err = $('restore-error')
  const showErr = (m) => { err.textContent = m; err.hidden = false }

  const file = fileInput.files?.[0]
  if (!file) return showErr('Επιλέξτε πρώτα το αρχείο αντιγράφου.')
  if (!pass) return showErr('Εισάγετε τον κωδικό πρόσβασης του πορτοφολιού.')
  err.hidden = true

  const btn = $('btn-restore')
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Επαναφορά…'
  try {
    const bundle = await readFileAsJSON(file)
    const res = await chrome.runtime.sendMessage({ type: 'IMPORT_FULL_BACKUP', payload: { bundle, passphrase: pass } })
    if (!res || !res.success) throw new Error(res?.error ?? 'import failed')
    const s = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    route(s)
    // A short beat so the restored identity actually paints — the farmer sees their
    // ΑΦΜ come back — then hand them straight to the portal tab they started from.
    if (isTabMode) setTimeout(returnToPortal, 400)
  } catch (e2) {
    btn.disabled = false
    btn.textContent = 'Επαναφορά ταυτότητας'
    showErr(e2 instanceof SyntaxError ? 'Το αρχείο δεν είναι έγκυρο JSON.' : (e2.message ?? 'Αποτυχία επαναφοράς.'))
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
  btn.innerHTML = '<span class="spinner"></span> Διαγραφή…'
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
  $('btn-backup-toggle').addEventListener('click', toggleBackupExportForm)
  $('backup-export-form').addEventListener('submit', handleBackupExport)
  // Outside tab mode, "restore" always opens a dedicated tab first (see
  // openRestoreTab doc-comment) — inside tab mode the form is already
  // pre-expanded by init(), so the toggle just behaves normally.
  $('btn-restore-toggle').addEventListener('click', () => {
    if (isTabMode) { toggleRestoreForm(); return }
    openRestoreTab()
  })
  $('restore-file').addEventListener('change', handleRestoreFileChange)
  $('restore-form').addEventListener('submit', handleRestore)
  init()
})

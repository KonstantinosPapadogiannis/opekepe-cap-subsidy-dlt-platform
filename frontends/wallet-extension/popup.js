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

// ─── Πού ζει η πύλη του αγρότη ─────────────────────────────────────────
// Το κουμπί «Μετάβαση στην πύλη εγγραφής» είχε καρφωμένο http://localhost:8181 —
// τη διεύθυνση του dev. Σε παραγωγή η πύλη ζει στον satellite, οπότε το πορτοφόλι
// έστελνε τον αγρότη σε μηχάνημα που δεν υπάρχει· και το βλέπει ΜΟΝΟ όποιος δεν
// έχει ακόμη ταυτότητα, δηλαδή ακριβώς ο νέος χρήστης που δεν ξέρει πού να πάει.
//
// Δεν το ξανακαρφώνουμε σε άλλη τιμή. Τρεις πηγές, με σειρά αξιοπιστίας:
//   1. το origin που ΑΠΟΔΕΔΕΙΓΜΕΝΑ μίλησε στο πορτοφόλι (content.js) — ισχύει για
//      οποιαδήποτε ανάπτυξη, ακόμη και domain που δεν ξέρουμε σήμερα·
//   2. το πρώτο ΣΥΓΚΕΚΡΙΜΕΝΟ https origin του manifest — αυτό καλύπτει το καθαρό
//      πορτοφόλι σε παραγωγή, που δεν έχει προλάβει να δει την πύλη·
//   3. το dev default.
// Το manifest είναι ήδη η μοναδική πηγή αλήθειας για το πού τρέχει το πορτοφόλι
// (content_scripts.matches), οπότε δεν προστίθεται δεύτερο σημείο ρύθμισης που
// θα μπορούσε να αποκλίνει.
const DEV_PORTAL = 'http://localhost:8181'

function manifestPortalOrigin() {
  const cs = chrome.runtime.getManifest().content_scripts ?? []
  for (const pat of cs.flatMap((c) => c.matches ?? [])) {
    // Μόνο συγκεκριμένα https origins: το «https://*.opekepe.gr/*» είναι μοτίβο,
    // όχι διεύθυνση — δεν οδηγεί πουθενά.
    const m = /^https:\/\/([^*/]+)\/\*?$/.exec(pat)
    if (m) return `https://${m[1]}`
  }
  return ''
}

async function portalBase() {
  try {
    const { portalOrigin } = await chrome.storage.local.get('portalOrigin')
    if (portalOrigin) return portalOrigin
  } catch {
    /* το storage δεν διαβάζεται — πέφτουμε στα fallbacks, ποτέ σε σπασμένο link */
  }
  return manifestPortalOrigin() || DEV_PORTAL
}

async function setRegisterLink() {
  const a = $('link-register')
  if (!a) return
  a.href = `${await portalBase()}/register`
}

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
//
// Το κουμπί υπήρχε ΜΟΝΟ στην ξεκλείδωτη οθόνη — δηλαδή ήταν διαθέσιμο μόνο σε
// όποιον δεν το χρειαζόταν. Οι δύο καταστάσεις όπου κάποιος όντως κολλάει είναι
// «κλειδωμένο» (ξεχασμένος κωδικός: το κρυπτογραφημένο κλειδί είναι οριστικά
// άχρηστο, δεν υπάρχει υπενθύμιση εξ ορισμού) και «ορισμός κωδικού». Από καμία
// από τις δύο δεν υπήρχε διαδρομή πίσω, οπότε το πορτοφόλι έμοιαζε «να μη
// δουλεύει το reset» ενώ στην πραγματικότητα το reset ήταν απλησίαστο.
//
// Ο χειριστής δουλεύει πλέον με ΟΠΟΙΟΔΗΠΟΤΕ κουμπί τον καλεί, και επαναφέρει την
// αρχική ετικέτα/κλάση του συγκεκριμένου κουμπιού — τα τρία σημεία δεν έχουν την
// ίδια όψη ούτε το ίδιο κείμενο.
const resetLabels = new WeakMap()
let armedResetBtn = null

async function handleReset(ev) {
  const btn = ev.currentTarget
  if (armedResetBtn !== btn) {
    if (armedResetBtn) restoreResetLabel(armedResetBtn)
    armedResetBtn = btn
    btn.classList.add('btn-danger')
    btn.textContent = 'Πατήστε ξανά για οριστική διαγραφή'
    setTimeout(() => {
      if (armedResetBtn === btn) { armedResetBtn = null; restoreResetLabel(btn) }
    }, 4000)
    return
  }
  armedResetBtn = null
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
    restoreResetLabel(btn)
  }
}

function restoreResetLabel(btn) {
  const orig = resetLabels.get(btn)
  if (!orig) return
  btn.innerHTML = orig.html
  btn.className = orig.className
  btn.disabled = false
}

function wireReset(id) {
  const btn = $(id)
  if (!btn) return
  resetLabels.set(btn, { html: btn.innerHTML, className: btn.className })
  btn.addEventListener('click', handleReset)
}

// ─── Wire up ─────────────────────────────────────────────────────────
document.addEventListener('DOMContentLoaded', () => {
  $('setup-form').addEventListener('submit', handleSetup)
  $('unlock-form').addEventListener('submit', handleUnlock)
  $('btn-lock').addEventListener('click', handleLock)
  $('btn-export').addEventListener('click', handleExport)
  wireReset('btn-reset')          // ξεκλείδωτο
  wireReset('btn-reset-locked')   // ξεχασμένος κωδικός
  wireReset('btn-reset-setup')    // κολλημένος στον ορισμό κωδικού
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
  setRegisterLink()
  init()
})

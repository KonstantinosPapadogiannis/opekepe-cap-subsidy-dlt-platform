/**
 * OPEKEPE Wallet — Popup logic (external, CSP-safe)
 *
 * Manifest V3 forbids inline <script> and inline event handlers (onclick=…) under
 * the extension Content Security Policy. So ALL popup behaviour lives here and the
 * buttons are wired with addEventListener() after DOMContentLoaded.
 */

const $ = (id) => document.getElementById(id)

// ─── Init ────────────────────────────────────────────────────────────
async function init() {
  try {
    const response = await chrome.runtime.sendMessage({ type: 'GET_STATUS' })
    $('loading-state').style.display = 'none'

    if (response && response.isEnrolled) {
      showEnrolledState(response)
    } else {
      showNotEnrolledState()
    }
  } catch (err) {
    $('loading-state').innerHTML =
      '<p style="color:#dc2626;">Σφάλμα επικοινωνίας με το wallet.</p>'
    console.error('[OPEKEPE Wallet popup] init failed:', err)
  }
}

function showEnrolledState(status) {
  $('enrolled-state').style.display = 'block'
  $('status-dot').classList.remove('inactive')
  if (status.isLocked) {
    $('status-dot').title = 'Κλειδωμένο — ξεκλειδώστε από την πύλη'
    $('status-dot').style.background = '#f59e0b'
  } else {
    $('status-dot').title = 'Ξεκλειδωμένο'
    $('status-dot').style.background = '#22c55e'
  }

  $('farmer-id').textContent = status.farmerId ?? '—'
  $('msp-id').textContent = status.mspId ?? 'FarmersMSP'

  if (status.certStoredAt) {
    const date = new Date(status.certStoredAt)
    $('enrolled-at').textContent = date.toLocaleDateString('el-GR')
  }
}

function showNotEnrolledState() {
  $('not-enrolled-state').style.display = 'block'
}

// ─── Export (public keystore) ────────────────────────────────────────
async function handleExport() {
  const btn = $('btn-export')
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Εξαγωγή...'

  try {
    const response = await chrome.runtime.sendMessage({ type: 'EXPORT_KEYSTORE' })
    if (!response || !response.success) throw new Error(response?.error ?? 'export failed')

    const blob = new Blob([JSON.stringify(response.keystore, null, 2)], {
      type: 'application/json',
    })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `opekepe-wallet-${response.keystore.farmerId}-${Date.now()}.json`
    a.click()
    URL.revokeObjectURL(url)

    btn.innerHTML = '✓ Εξαγωγή Ολοκληρώθηκε'
    setTimeout(() => {
      btn.disabled = false
      btn.innerHTML = '<span>💾</span> Εξαγωγή Keystore (Public)'
    }, 2000)
  } catch (err) {
    console.error('[OPEKEPE Wallet popup] export failed:', err)
    btn.disabled = false
    btn.innerHTML = '⚠️ Σφάλμα Εξαγωγής'
    setTimeout(() => {
      btn.innerHTML = '<span>💾</span> Εξαγωγή Keystore (Public)'
    }, 2000)
  }
}

// ─── Lock the signing session ─────────────────────────────────────────
// "Κλείδωμα Wallet" ends the 30-minute unlocked window: the private key stays
// safely in the extension, but the next on-chain action needs a PIN/biometric
// unlock again (done from the farmer portal). It does NOT delete the identity —
// that is "Εκκαθάριση" only. Feedback is inline (a popup alert() can dismiss the
// popup and look like nothing happened).
async function handleLogout() {
  const btn = $('btn-logout')
  const original = btn.innerHTML
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Κλείδωμα...'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'LOCK_WALLET' })
    if (!res || res.success === false) throw new Error(res?.error ?? 'lock failed')
    $('status-dot').style.background = '#f59e0b'
    $('status-dot').title = 'Κλειδωμένο — ξεκλειδώστε από την πύλη'
    btn.innerHTML = '✓ Κλειδώθηκε'
    setTimeout(() => {
      btn.disabled = false
      btn.innerHTML = original
    }, 1800)
  } catch (err) {
    console.error('[OPEKEPE Wallet popup] lock failed:', err)
    btn.innerHTML = '⚠️ Σφάλμα'
    setTimeout(() => {
      btn.disabled = false
      btn.innerHTML = original
    }, 1800)
  }
}

// ─── Reset (delete identity) ──────────────────────────────────────────
// "Εκκαθάριση" wipes the key + certificate + PIN from this browser — the farmer
// must re-enroll with a fresh registration secret afterwards. Two-click confirm
// (no modal: confirm()/alert() can dismiss the popup and look broken).
let resetArmed = false
async function handleReset() {
  const btn = $('btn-reset')
  if (!resetArmed) {
    resetArmed = true
    btn.innerHTML = '<span>⚠️</span> Πατήστε ξανά για διαγραφή'
    setTimeout(() => {
      if (resetArmed) {
        resetArmed = false
        btn.innerHTML = '<span>🗑️</span> Εκκαθάριση Wallet'
      }
    }, 4000)
    return
  }
  resetArmed = false
  btn.disabled = true
  btn.innerHTML = '<span class="spinner"></span> Εκκαθάριση...'
  try {
    const res = await chrome.runtime.sendMessage({ type: 'CLEAR_WALLET' })
    if (!res || res.success === false) throw new Error(res?.error ?? 'clear failed')
    $('enrolled-state').style.display = 'none'
    $('status-dot').classList.add('inactive')
    $('status-dot').style.background = ''
    $('status-dot').title = 'Χωρίς wallet'
    showNotEnrolledState()
  } catch (err) {
    console.error('[OPEKEPE Wallet popup] reset failed:', err)
    btn.disabled = false
    btn.innerHTML = '⚠️ Σφάλμα'
    setTimeout(() => { btn.innerHTML = '<span>🗑️</span> Εκκαθάριση Wallet' }, 1800)
  }
}

// ─── Wire up (no inline handlers — CSP-safe) ─────────────────────────
document.addEventListener('DOMContentLoaded', () => {
  const exportBtn = $('btn-export')
  const logoutBtn = $('btn-logout')
  const resetBtn = $('btn-reset')
  if (exportBtn) exportBtn.addEventListener('click', handleExport)
  if (logoutBtn) logoutBtn.addEventListener('click', handleLogout)
  if (resetBtn) resetBtn.addEventListener('click', handleReset)
  init()
})

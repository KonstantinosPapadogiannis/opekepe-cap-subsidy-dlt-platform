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

// ─── Logout / lock ───────────────────────────────────────────────────
async function handleLogout() {
  try {
    await chrome.runtime.sendMessage({ type: 'LOCK_WALLET' })
    $('status-dot').style.background = '#f59e0b'
    $('status-dot').title = 'Κλειδωμένο'
    alert('Το wallet κλειδώθηκε. Ξεκλειδώστε από την πύλη αγρότη.')
  } catch (err) {
    alert('Σφάλμα: ' + (err?.message ?? err))
  }
}

// ─── Wire up (no inline handlers — CSP-safe) ─────────────────────────
document.addEventListener('DOMContentLoaded', () => {
  const exportBtn = $('btn-export')
  const logoutBtn = $('btn-logout')
  if (exportBtn) exportBtn.addEventListener('click', handleExport)
  if (logoutBtn) logoutBtn.addEventListener('click', handleLogout)
  init()
})

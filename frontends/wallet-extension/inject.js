/**
 * OPEKEPE Wallet — Main-World Provider (injected script)
 *
 * WHY THIS FILE EXISTS
 * --------------------
 * A content script runs in Chrome's *isolated world*: it shares the page's DOM but
 * has its OWN `window` object. So a `window.opekepeWallet = …` set inside content.js
 * is INVISIBLE to the page (the React portal in the "main world" sees `undefined`),
 * and the portal stays stuck on "Βήμα 1: Εγκατάσταση Wallet".
 *
 * This file is declared in manifest.json with `"world": "MAIN"`, so it executes in
 * the SAME JS context as the page. Here we expose the presence flag + fire the
 * readiness event that `farmer-portal/src/api/wallet.ts` and `hooks/useWallet.ts`
 * look for. The actual message plumbing stays in content.js (isolated world), and
 * the two halves talk over `window.postMessage`, which DOES cross worlds.
 */

;(() => {
  // Idempotent: never clobber an existing provider (e.g. on SPA re-injection).
  if (window.opekepeWallet) return

  window.opekepeWallet = Object.freeze({
    version: '1.0.0',
    provider: 'OPEKEPE-Wallet-Extension',
  })

  // Let a portal that mounted before us detect the wallet without a reload.
  window.dispatchEvent(
    new CustomEvent('opekepe-wallet-ready', { detail: { version: '1.0.0' } }),
  )
})()

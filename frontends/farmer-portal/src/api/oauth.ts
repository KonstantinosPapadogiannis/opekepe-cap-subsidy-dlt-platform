// Where the Taxisnet IdP lives. This is a BROWSER redirect, not a server call: the
// farmer is sent there to type ΑΦΜ + password, so whatever this resolves to must be
// reachable from the citizen's own machine.
//
// The fallback below — same host, one port over — holds ONLY in dev, where portal
// and IdP sit on one box. Deriving it from the live origin rather than baking in
// "localhost" is what lets the flow survive being opened from a phone on the LAN
// (http://192.168.1.14:8181 must go to :8182 on that SAME machine, not the phone's
// own localhost).
//
// In production it is neither: the portal is served by the Oracle satellite and the
// Taxisnet IdP runs on the ΑΑΔΕ's machine at a 10.10.0.x overlay address, which no
// citizen can reach and which must never be handed to a public browser. The Oracle
// reverse-proxies it under its own domain, so VITE_TAXISNET_URL is set at build time
// to something like https://farmers.opekepe.gr/taxisnet and the browser only ever
// talks to the Oracle. Build the prod bundle without it and every farmer login is
// redirected to a host that does not exist.
const TAXISNET_BASE =
  import.meta.env.VITE_TAXISNET_URL || `${window.location.protocol}//${window.location.hostname}:8182`
const CLIENT_ID = 'farmer-portal'
const REDIRECT_URI =
  import.meta.env.VITE_OAUTH_REDIRECT_URI ||
  `${window.location.origin}/register/callback`

function b64url(bytes: ArrayBuffer): string {
  const bin = String.fromCharCode(...new Uint8Array(bytes))
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

async function sha256(input: string): Promise<ArrayBuffer> {
  const data = new TextEncoder().encode(input)
  return crypto.subtle.digest('SHA-256', data)
}

export async function startTaxisnetLogin(): Promise<void> {
  const verifierBytes = crypto.getRandomValues(new Uint8Array(32))
  const verifier = b64url(verifierBytes.buffer)
  const challenge = b64url(await sha256(verifier))
  const state = b64url(crypto.getRandomValues(new Uint8Array(16)).buffer)
  sessionStorage.setItem('oauth_verifier', verifier)
  sessionStorage.setItem('oauth_state', state)
  const params = new URLSearchParams({
    response_type: 'code',
    client_id: CLIENT_ID,
    redirect_uri: REDIRECT_URI,
    state,
    code_challenge: challenge,
    code_challenge_method: 'S256',
  })
  window.location.href = `${TAXISNET_BASE}/oauth/authorize?${params}`
}

/**
 * Το token ΚΑΙ πότε λήγει. Η ΑΑΔΕ επιστρέφει `expires_in` (external/aade-taxis/
 * oauth) και το κρατάμε, γιατί χωρίς αυτό η πύλη δεν ξέρει ποτέ πως έληξε: μαθαίνει
 * μόνο από ένα 401, δηλαδή αφού έχει ήδη στείλει άκυρο διαπιστευτήριο και έχει ήδη
 * γκρεμίσει την οθόνη. Δες store/auth.ts::taxisnetExpiresAt.
 */
export async function exchangeCode(code: string): Promise<{ token: string; expiresIn: number }> {
  const verifier = sessionStorage.getItem('oauth_verifier')
  if (!verifier) throw new Error('Λείπει το PKCE verifier')
  const body = new URLSearchParams({
    grant_type: 'authorization_code',
    code,
    client_id: CLIENT_ID,
    redirect_uri: REDIRECT_URI,
    code_verifier: verifier,
  })
  const res = await fetch(`${TAXISNET_BASE}/oauth/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body,
  })
  if (!res.ok) throw new Error('Αποτυχία token exchange')
  const data = (await res.json()) as { access_token: string; expires_in?: number }
  sessionStorage.removeItem('oauth_verifier')
  // 3600 ως εφεδρεία: είναι το TokenTTL του IdP. Αν λείψει το πεδίο, καλύτερα να
  // υποθέσουμε τη σωστή διάρκεια παρά «άπειρη».
  return { token: data.access_token, expiresIn: data.expires_in ?? 3600 }
}

export async function fetchUserInfo(token: string): Promise<{ afm: string; name: string; email: string }> {
  const res = await fetch(`${TAXISNET_BASE}/oauth/userinfo`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (!res.ok) throw new Error('Αποτυχία userinfo')
  return res.json()
}

export function validateOAuthState(received: string | null): boolean {
  const expected = sessionStorage.getItem('oauth_state')
  sessionStorage.removeItem('oauth_state')
  return !!expected && expected === received
}

// The Taxisnet-mock IdP whitelists a single, fixed redirect_uri per environment
// (backends/internal/oauth/oauth.go) — adding a second one for the recovery flow
// would mean touching that server-side allowlist. Instead both /register and
// /recover share the ONE registered redirect_uri (/register/callback), and this
// flag (set right before startTaxisnetLogin(), read back after the token
// exchange) tells the shared callback page which flow to resume into.
export type OAuthIntent = 'register' | 'recover'

export function setOAuthIntent(intent: OAuthIntent): void {
  sessionStorage.setItem('oauth_intent', intent)
}

export function getOAuthIntent(): OAuthIntent {
  return sessionStorage.getItem('oauth_intent') === 'recover' ? 'recover' : 'register'
}

export function clearOAuthIntent(): void {
  sessionStorage.removeItem('oauth_intent')
}

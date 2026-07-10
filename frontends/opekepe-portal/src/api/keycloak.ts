import Keycloak from 'keycloak-js'
import { PORTAL_ORG } from '../portal'
import type { StaffUser, StaffRole, OrgId } from '../types'

// OIDC (Keycloak) authentication — Model B (managed / gateway identity).
//
// The employee authenticates against THIS org's Keycloak realm (realm-per-org:
// the realm name equals PORTAL_ORG). Keycloak — not the portal — verifies the
// password and issues a signed JWT. The portal never sees the password; it only
// receives the token, whose claims (roles, org, msp) drive the UI, and forwards
// it as `Bearer` to the org backend, which re-verifies it server-side.
//
// Disabled in MOCK_MODE (dev without Keycloak) — see api/auth.ts for that path.

const MOCK_MODE = import.meta.env.VITE_MOCK_MODE !== 'false'

// Reachable identically by the browser AND the backends (stable issuer):
// add `127.0.0.1 keycloak` to /etc/hosts. Override per-env with VITE_KEYCLOAK_URL.
const KC_URL = import.meta.env.VITE_KEYCLOAK_URL ?? 'http://keycloak:8080'

export const KC_ENABLED = !MOCK_MODE

export const keycloak = new Keycloak({
  url: KC_URL,
  realm: PORTAL_ORG,               // realm-per-org
  clientId: `${PORTAL_ORG}-portal`,
})

let initPromise: Promise<boolean> | null = null

/**
 * Initialise OIDC once (check-sso: silently restore an existing session without
 * forcing a login). Returns whether a valid session exists. No-op in MOCK_MODE.
 */
export function initKeycloak(): Promise<boolean> {
  if (!KC_ENABLED) return Promise.resolve(false)
  if (initPromise) return initPromise
  initPromise = keycloak
    .init({ onLoad: 'check-sso', pkceMethod: 'S256', checkLoginIframe: false })
    .then((authed) => {
      if (authed) {
        // Keep the access token fresh (refresh ~60s before expiry).
        setInterval(() => {
          keycloak.updateToken(60).catch(() => keycloak.login())
        }, 30_000)
      }
      return authed
    })
  return initPromise
}

/** Redirect to the Keycloak login page, returning to `path` afterwards. */
export function kcLogin(path = '/') {
  return keycloak.login({ redirectUri: window.location.origin + path })
}

/** End the Keycloak SSO session and return to the login page. */
export function kcLogout(path = '/login') {
  return keycloak.logout({ redirectUri: window.location.origin + path })
}

const KNOWN_ROLES: StaffRole[] = ['ADMIN', 'SUPERVISOR', 'OFFICER', 'AUDITOR']

/** Build a StaffUser from the parsed access-token claims (or null if no token). */
export function sessionFromToken(): StaffUser | null {
  const t = keycloak.tokenParsed as
    | (Record<string, unknown> & { realm_access?: { roles?: string[] } })
    | undefined
  if (!t) return null
  const roles = t.realm_access?.roles ?? []
  const role = KNOWN_ROLES.find((r) => roles.includes(r)) ?? 'OFFICER'
  return {
    username: String(t.preferred_username ?? ''),
    displayName: String(t.name ?? t.preferred_username ?? ''),
    role,
    department: String(t.department ?? ''),
    email: String(t.email ?? ''),
    orgId: String(t.org ?? PORTAL_ORG) as OrgId,
    orgMsp: String(t.msp ?? ''),
    lastLogin: new Date().toISOString(),
  }
}

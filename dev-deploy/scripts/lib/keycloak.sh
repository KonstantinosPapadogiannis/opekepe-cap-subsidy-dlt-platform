# shellcheck shell=bash
# lib/keycloak.sh — shared Keycloak helpers for the dev scripts.
#
# ONE source of truth for the identity provider the backends verify tokens
# against. Both run-backends.sh (bring it up + gate on readiness) and
# seed-backends.sh (mint a token for the seed calls) source this file, so the
# realm/client/credentials/URL live in exactly one place.
#
# This file is meant to be SOURCED, not executed.
#
# Overridable via env (defaults suit dev / the opekepe realm):
#   KEYCLOAK_BASE_URL      host-reachable base            (default http://localhost:8080)
#   KEYCLOAK_REALM         realm for token minting        (default opekepe)
#   KEYCLOAK_CLIENT_ID     public client (Direct Grant)   (default opekepe-portal)
#   KEYCLOAK_USER          seed user                      (default admin)
#   KEYCLOAK_PASSWORD      seed password                  (default opekepe2026)
#   KEYCLOAK_READY_TIMEOUT seconds to wait for readiness  (default 90)

# Guard against double-sourcing (safe under `set -e`).
if [[ -n "${_KEYCLOAK_LIB_LOADED:-}" ]]; then return 0; fi
_KEYCLOAK_LIB_LOADED=1

# Resolve dev-deploy paths from THIS file so the lib is self-contained no matter
# who sources it (dev-deploy/scripts/lib/keycloak.sh → dev-deploy/ is two up).
_KC_LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # dev-deploy/scripts/lib
_KC_NETWORK_DIR="$(cd "${_KC_LIB_DIR}/../.." && pwd)"          # dev-deploy
_KC_COMPOSE="${_KC_NETWORK_DIR}/compose/keycloak.yaml"
_KC_ENV="${_KC_NETWORK_DIR}/.env"

KEYCLOAK_BASE_URL="${KEYCLOAK_BASE_URL:-http://localhost:8080}"
KEYCLOAK_REALM="${KEYCLOAK_REALM:-opekepe}"
KEYCLOAK_CLIENT_ID="${KEYCLOAK_CLIENT_ID:-opekepe-portal}"
KEYCLOAK_USER="${KEYCLOAK_USER:-admin}"
KEYCLOAK_PASSWORD="${KEYCLOAK_PASSWORD:-opekepe2026}"
KEYCLOAK_READY_TIMEOUT="${KEYCLOAK_READY_TIMEOUT:-90}"

# dc_keycloak: drive the shared Keycloak compose project (mirrors network.sh's
# per-org projects). Same -p/-f/--env-file as before, but paths are lib-relative.
dc_keycloak() {
  docker compose -p keycloak --project-directory "${_KC_NETWORK_DIR}" \
    --env-file "${_KC_ENV}" -f "${_KC_COMPOSE}" "$@"
}

# keycloak_up: start Keycloak (idempotent). Needs the shared fabric-public net.
# Returns non-zero if the net is missing or compose fails, so callers can react.
keycloak_up() {
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    echo "⚠  fabric-public net missing — run ./network.sh up first." >&2
    return 1
  fi
  dc_keycloak up -d
}

# keycloak_down: stop the shared Keycloak project.
keycloak_down() {
  dc_keycloak down 2>/dev/null
}

# keycloak_wait_ready [realm]: block until the realm's OIDC discovery answers 200
# — the exact signal the backends need (JWKS). A readiness gate, not a blind
# sleep: it returns the moment Keycloak is usable and gives up after the timeout.
keycloak_wait_ready() {
  local realm="${1:-${KEYCLOAK_REALM}}"
  local url="${KEYCLOAK_BASE_URL}/realms/${realm}/.well-known/openid-configuration"
  local deadline=$(( SECONDS + KEYCLOAK_READY_TIMEOUT ))
  while (( SECONDS < deadline )); do
    if curl -sf --connect-timeout 2 "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  return 1
}

# keycloak_token [realm] [client] [user] [pass]: mint an access token via the
# Direct Access Grant (password) flow and echo the raw access_token. The client
# is public (no secret). Empty output + non-zero on failure.
keycloak_token() {
  local realm="${1:-${KEYCLOAK_REALM}}"
  local client="${2:-${KEYCLOAK_CLIENT_ID}}"
  local user="${3:-${KEYCLOAK_USER}}"
  local pass="${4:-${KEYCLOAK_PASSWORD}}"
  local url="${KEYCLOAK_BASE_URL}/realms/${realm}/protocol/openid-connect/token"
  local resp
  resp=$(curl -sf --connect-timeout 5 -X POST "${url}" \
    -H "Content-Type: application/x-www-form-urlencoded" \
    --data-urlencode "grant_type=password" \
    --data-urlencode "client_id=${client}" \
    --data-urlencode "username=${user}" \
    --data-urlencode "password=${pass}") || return 1
  # Extract access_token without depending on jq (python3 is already a hard dep).
  printf '%s' "${resp}" \
    | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])' 2>/dev/null
}

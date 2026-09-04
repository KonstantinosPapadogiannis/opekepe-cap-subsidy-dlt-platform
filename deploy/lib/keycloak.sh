# shellcheck shell=bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/keycloak.sh — shared Keycloak helpers (dev).
#
# ONE source of truth for the identity provider the backends verify tokens
# against. Sourced by deploy/ctl through steps/external.sh (up + readiness gate)
# and the seed-*.sh scripts (mint a token for the seed calls). Meant to be
# SOURCED, not executed.
#
# Dev runs ONE Keycloak instance hosting every org realm (compose project
# `keycloak`, from compose/shared/keycloak.dev.yaml, realms imported from
# ./keycloak/realms). Requires utils.sh already sourced (for DEPLOY_DIR).
#
# Overridable via env (defaults suit dev / the opekepe realm):
#   KEYCLOAK_BASE_URL      host-reachable base            (default http://localhost:8080)
#   KEYCLOAK_REALM         realm for token minting        (default opekepe)
#   KEYCLOAK_CLIENT_ID     public client (Direct Grant)   (default opekepe-portal)
#   KEYCLOAK_USER          seed user                      (default admin)
#   KEYCLOAK_PASSWORD      seed password                  (default opekepe2026)
#   KEYCLOAK_READY_TIMEOUT seconds to wait for readiness  (default 90)
# ═══════════════════════════════════════════════════════════════════════════════

# Guard against double-sourcing (safe under `set -e`).
if [[ -n "${_KEYCLOAK_LIB_LOADED:-}" ]]; then return 0; fi
_KEYCLOAK_LIB_LOADED=1

_KC_DEPLOY_DIR="${DEPLOY_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
_KC_COMPOSE="${_KC_DEPLOY_DIR}/compose/shared/keycloak.dev.yaml"

KEYCLOAK_BASE_URL="${KEYCLOAK_BASE_URL:-http://localhost:8080}"
KEYCLOAK_REALM="${KEYCLOAK_REALM:-opekepe}"
KEYCLOAK_CLIENT_ID="${KEYCLOAK_CLIENT_ID:-opekepe-portal}"
KEYCLOAK_USER="${KEYCLOAK_USER:-admin}"
KEYCLOAK_PASSWORD="${KEYCLOAK_PASSWORD:-opekepe2026}"
KEYCLOAK_READY_TIMEOUT="${KEYCLOAK_READY_TIMEOUT:-90}"

# dc_keycloak — drive the shared Keycloak compose project. --project-directory
# pins DEPLOY_DIR so keycloak.dev.yaml's ./keycloak/realms mount resolves there.
#
# ΤΟ versions.env ΠΑΝΤΑ. Οι κοινές υπηρεσίες δεν ανήκουν σε φορέα, οπότε δεν
# περνούν από το dc() του lib/compose.sh — και έτσι ήταν οι μόνες που δεν έβλεπαν
# τις κοινές τιμές. Το αποτέλεσμα ήταν σιωπηλό: τα ${LIMIT_*} έβγαιναν κενά και
# η υπηρεσία ξεκινούσε ΧΩΡΙΣ ταβάνι πόρων ενώ το compose αρχείο της έλεγε ότι έχει.
dc_keycloak() {
  docker compose -p keycloak --project-directory "${_KC_DEPLOY_DIR}" \
    --env-file "${_KC_DEPLOY_DIR}/versions.env" -f "${_KC_COMPOSE}" "$@"
}

# keycloak_up — start Keycloak (idempotent). Needs the shared fabric-public net.
keycloak_up() {
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    echo "⚠  fabric-public net missing — run ./network.sh up first." >&2
    return 1
  fi
  # shellcheck disable=SC2046  # ένα image ανά γραμμή, χωρίς κενά
  ensureImages $(dc_keycloak config --images 2>/dev/null)
  dc_keycloak up -d
}

keycloak_down() { dc_keycloak down 2>/dev/null; }

# _kc_tls_opt — «-k» ΜΟΝΟ όταν το άκρο είναι https.
#
# Σε παραγωγή το Keycloak κάθεται πίσω από το nginx του φορέα, με πιστοποιητικό
# που παράγει το ΙΔΙΟ το μηχάνημα στο `org.sh init` (self-signed, ενότητα 10.6).
# Κανένα trust store δεν το αναγνωρίζει, και δεν πρέπει: η εμπιστοσύνη εδώ δεν
# στηρίζεται στο πιστοποιητικό αλλά στη διαδρομή — το tunnel του WireGuard προς
# τη ΔΙΚΗ του /32 διεύθυνση, που ο πυρήνας επιβάλλει κρυπτογραφικά πριν από κάθε
# firewall. Σε http το flag δεν έχει νόημα και δεν μπαίνει.
_kc_tls_opt() {
  case "${KEYCLOAK_BASE_URL:-}" in https://*) printf -- '-k' ;; esac
}

# keycloak_wait_ready [realm] — block until the realm's OIDC discovery answers 200.
keycloak_wait_ready() {
  local realm="${1:-${KEYCLOAK_REALM}}"
  local url="${KEYCLOAK_BASE_URL}/realms/${realm}/.well-known/openid-configuration"
  local deadline=$(( SECONDS + KEYCLOAK_READY_TIMEOUT ))
  while (( SECONDS < deadline )); do
    curl -sf $(_kc_tls_opt) --connect-timeout 2 "${url}" >/dev/null 2>&1 && return 0
    sleep 2
  done
  return 1
}

# keycloak_token [realm] [client] [user] [pass] — mint an access token via the
# Direct Access Grant (password) flow; echo the raw access_token.
keycloak_token() {
  local realm="${1:-${KEYCLOAK_REALM}}"
  local client="${2:-${KEYCLOAK_CLIENT_ID}}"
  local user="${3:-${KEYCLOAK_USER}}"
  local pass="${4:-${KEYCLOAK_PASSWORD}}"
  local url="${KEYCLOAK_BASE_URL}/realms/${realm}/protocol/openid-connect/token"
  local resp
  resp=$(curl -sf $(_kc_tls_opt) --connect-timeout 5 -X POST "${url}" \
    -H "Content-Type: application/x-www-form-urlencoded" \
    --data-urlencode "grant_type=password" \
    --data-urlencode "client_id=${client}" \
    --data-urlencode "username=${user}" \
    --data-urlencode "password=${pass}") || return 1
  printf '%s' "${resp}" \
    | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])' 2>/dev/null
}

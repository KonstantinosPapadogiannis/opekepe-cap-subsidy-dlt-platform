#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# stack.sh — lifecycle wrapper για τα Integration/E2E/Smoke/Regression suites.
#
# ΔΕΝ επανεφευρίσκει τίποτα: καλεί το deploy/ctl — τον ΙΔΙΟ orchestrator που
# τρέχει ο χειριστής, με την ίδια σειρά βημάτων και τις ίδιες πύλες.
#
#   ./stack.sh up          idempotent: αν το stack ήδη τρέχει (π.χ. dev session
#                           του χρήστη στο :8181) το ΞΑΝΑΧΡΗΣΙΜΟΠΟΙΕΙ χωρίς να
#                           κάνει teardown/rebuild. Αλλιώς το ανεβάζει από το 0.
#   ./stack.sh wait-ready   περιμένει να απαντήσουν όλα τα backend health endpoints
#   ./stack.sh down         ΡΗΤΟ teardown (ctl reset) — καταστρέφει postgres
#                           volumes + crypto. ΠΟΤΕ δεν καλείται αυτόματα.
#   ./stack.sh is-up        exit 0/1, χωρίς side effects — για CI-style guards
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
DEPLOY_DIR="${ROOT_DIR}/deploy"

# Dev-mode port map (RUNBOOK.md §Φάση 2-3) — org row order: opekepe,aade,regional,
# ministry,bank,observer(euobserver). Overridable via env for non-default setups.
BACKEND_PORTS=(8090 8091 8092 8093 8094 8095)
# Documented port map; only backend ports are health-checked here (frontends are
# covered by the E2E suite), so this array is intentionally reference-only.
# shellcheck disable=SC2034
FRONTEND_PORTS=(8175 8176 8177 8178 8179 8180 8181 8182)
KEYCLOAK_URL="${KEYCLOAK_URL:-http://localhost:8080}"
SEED_COUNT="${SEED_COUNT:-30}"
READY_TIMEOUT="${READY_TIMEOUT:-600}"

log()  { printf '[stack] %s\n' "$*"; }
warn() { printf '[stack] WARN: %s\n' "$*" >&2; }
die()  { printf '[stack] ERROR: %s\n' "$*" >&2; exit 1; }

_backend_up() { curl -sf --connect-timeout 2 "http://localhost:$1/health" >/dev/null 2>&1; }

# is-up — true αν ΟΛΑ τα backends ήδη απαντάνε (καλή ένδειξη ότι το stack τρέχει).
is_up() {
  local p
  for p in "${BACKEND_PORTS[@]}"; do
    _backend_up "$p" || return 1
  done
  return 0
}

wait_ready() {
  log "waiting για backend health endpoints (timeout ${READY_TIMEOUT}s)…"
  local deadline=$((SECONDS + READY_TIMEOUT))
  while (( SECONDS < deadline )); do
    is_up && { log "όλα τα backends απαντάνε."; return 0; }
    sleep 3
  done
  die "backends δεν έγιναν ready μέσα σε ${READY_TIMEOUT}s"
}

up() {
  if is_up; then
    log "το stack ήδη τρέχει (health endpoints OK) — reuse, καμία αλλαγή."
    return 0
  fi

  log "το stack δεν τρέχει πλήρως — full bring-up μέσω deploy/ctl…"
  cd "${DEPLOY_DIR}"

  # ONE orchestrator, the same one an operator uses, in the same order it runs in
  # production: platform → external → identity → ordering → ledger → contracts →
  # connectors → portals → seed. Each step gates on a real readiness check, so
  # this call returns only when every gate is green — the wait_ready below is a
  # belt-and-braces check on the ports this harness itself will use.
  #
  # It used to call three scripts by hand (network.sh → run-stack.sh →
  # seed-all.sh). That made this file a SECOND definition of the boot order, and
  # a second definition is one that drifts: when the split between registry data
  # and on-chain data moved, this copy did not move with it.
  log "ctl up (external → identity → ordering → ledger → contracts → connectors → portals → seed)…"
  SEED_COUNT="${SEED_COUNT}" ./ctl up

  wait_ready

  # `ctl up` loads the registries and the on-chain policy, but registers NO farmer
  # on-chain (that is the farmer's own self-custody wallet flow).
  # drive-showcase.sh injects one full lifecycle
  # via OPEKEPE's demo-seed endpoints + the backends' own automation, so the org
  # portals and the integration/E2E suites have real, deterministic on-chain data
  # (farmer 449470347 → 54 entitlements → paid ΕΑΕ). Idempotent.
  log "drive-showcase.sh (one full farmer lifecycle → real portal data)…"
  KEYCLOAK_URL="${KEYCLOAK_URL}" "${SCRIPT_DIR}/drive-showcase.sh" || warn "drive-showcase: μη μηδενική έξοδος (portals θα δείχνουν άδεια)"

  log "stack up ✓"
}

down() {
  cd "${DEPLOY_DIR}"
  # `reset` = containers + volumes + crypto, in reverse step order. Destructive on
  # purpose and never called automatically (see the header).
  log "ctl reset (containers → volumes → crypto)…"
  ./ctl reset || warn "ctl reset: μη μηδενική έξοδος"
  log "stack down ✓"
}

case "${1:-}" in
  up)         up ;;
  down)       down ;;
  wait-ready) wait_ready ;;
  is-up)      is_up && { log "up"; exit 0; } || { log "down"; exit 1; } ;;
  *)          die "usage: $0 {up|down|wait-ready|is-up}" ;;
esac

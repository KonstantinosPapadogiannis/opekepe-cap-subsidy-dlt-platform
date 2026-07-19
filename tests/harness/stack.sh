#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# stack.sh — lifecycle wrapper για τα Integration/E2E/Smoke/Regression suites.
#
# ΔΕΝ επανεφευρίσκει τίποτα: καλεί τα ήδη υπάρχοντα deploy/scripts/{network,
# run-stack,seed-all}.sh με την ΙΔΙΑ σειρά που περιγράφει το RUNBOOK.md.
#
#   ./stack.sh up          idempotent: αν το stack ήδη τρέχει (π.χ. dev session
#                           του χρήστη στο :8181) το ΞΑΝΑΧΡΗΣΙΜΟΠΟΙΕΙ χωρίς να
#                           κάνει teardown/rebuild. Αλλιώς το ανεβάζει από το 0.
#   ./stack.sh wait-ready   περιμένει να απαντήσουν όλα τα backend health endpoints
#   ./stack.sh down         ΡΗΤΟ teardown (network.sh down --clean) — καταστρέφει
#                           postgres volumes + crypto. ΠΟΤΕ δεν καλείται αυτόματα.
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

  log "το stack δεν τρέχει πλήρως — full bring-up από deploy/scripts/…"
  cd "${DEPLOY_DIR}"

  [ -d "env/dev" ] || { log "gen-env.sh (πρώτη φορά)…"; ./scripts/gen-env.sh; }

  log "network.sh up (Fabric: crypto → genesis → κανάλι → chaincodes)…"
  ./scripts/network.sh up

  log "run-stack.sh (backends + Keycloak/Mailpit → frontends)…"
  ./scripts/run-stack.sh

  wait_ready

  log "seed-all.sh ${SEED_COUNT} (policy → πολίτες → registries)…"
  ./scripts/seed-all.sh "${SEED_COUNT}"

  # seed-all.sh loads registries but registers NO farmer on-chain (that is the
  # farmer's self-custody wallet flow). drive-showcase.sh injects one full lifecycle
  # via OPEKEPE's demo-seed endpoints + the backends' own automation, so the org
  # portals and the integration/E2E suites have real, deterministic on-chain data
  # (farmer 449470347 → 54 entitlements → paid ΕΑΕ). Idempotent.
  log "drive-showcase.sh (one full farmer lifecycle → real portal data)…"
  KEYCLOAK_URL="${KEYCLOAK_URL}" "${SCRIPT_DIR}/drive-showcase.sh" || warn "drive-showcase: μη μηδενική έξοδος (portals θα δείχνουν άδεια)"

  log "stack up ✓"
}

down() {
  cd "${DEPLOY_DIR}"
  log "run-stack.sh stop (frontends → backends)…"
  ./scripts/run-stack.sh stop || warn "run-stack stop: μη μηδενική έξοδος"
  log "network.sh down --clean (Fabric + crypto + volumes)…"
  ./scripts/network.sh down --clean || warn "network down: μη μηδενική έξοδος"
  log "stack down ✓"
}

case "${1:-}" in
  up)         up ;;
  down)       down ;;
  wait-ready) wait_ready ;;
  is-up)      is_up && { log "up"; exit 0; } || { log "down"; exit 1; } ;;
  *)          die "usage: $0 {up|down|wait-ready|is-up}" ;;
esac

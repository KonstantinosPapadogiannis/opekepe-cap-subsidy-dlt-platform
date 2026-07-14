#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# run-backends.sh — manage the consortium backend services (dev, unified tree).
#
# Each org's backend is a PER-ORG image (opekepe-hlf-backend-<org>:latest, built
# from backends/<org>/Dockerfile) that runs as the `backend` service inside that
# org's compose project — additive to the fabric network network.sh brought up.
# The shared dev Keycloak is brought up WITH the backends (they verify JWTs) and
# torn down on a full stop.
#
# Docker mode (default — matches the compose tree):
#   ./run-backends.sh                     build + start all backend containers (+ Keycloak)
#   ./run-backends.sh <org>               build + start one org's backend
#   ./run-backends.sh stop [<org>]        stop all / one backend container (+ Keycloak on full stop)
#   ./run-backends.sh logs <org>          tail one backend's logs
#   ./run-backends.sh build [<org>]       (re)build image(s) only
#
# Local mode (run the Go binaries on the host, no containers):
#   ./run-backends.sh local [<org>]       CTRL-C stops all
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=dev
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
ROOT_DIR="$(cd "${DEPLOY_DIR}/.." && pwd)"
BACKENDS_DIR="${ROOT_DIR}/backends"

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/keycloak.sh"
source "${DEPLOY_DIR}/lib/mailpit.sh"

# _hasDB <org> — true if this org ships an external-registry database compose file.
_hasDB() { [ -f "${DEPLOY_DIR}/compose/${1}/database.yaml" ]; }

# dc_be <org> … — the backend service (+ its external DB, if any) in this org's
# compose project. database.yaml is merged in when present so `up -d backend`
# starts the DB first (depends_on: db healthy).
dc_be() {
  local org="$1"; shift
  local files=( -f "${DEPLOY_DIR}/compose/${org}/backend.yaml" )
  _hasDB "${org}" && files+=( -f "${DEPLOY_DIR}/compose/${org}/database.yaml" )
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    --env-file "${DEPLOY_DIR}/versions.env" --env-file "${DEPLOY_DIR}/env/dev/${org}.env" \
    "${files[@]}" "$@"
}

_resolveOrgs() {
  local arg="${1:-}"
  if [ -z "${arg}" ]; then
    # citizen orgs (role=citizen, e.g. farmers) are CA-only — no backend exists.
    local o
    for o in $(topo_orgs); do
      topo_is_citizen "${o}" && continue
      echo "${o}"
    done
  else
    _orgKnown "${arg}" || die "unknown org '${arg}' (valid: $(topo_orgs | tr '\n' ' '))"
    topo_is_citizen "${arg}" && die "org '${arg}' is citizen-only (no backend)"
    echo "${arg}"
  fi
}
_orgKnown() { local o; for o in $(topo_orgs); do [ "$o" = "$1" ] && return 0; done; return 1; }

# _buildOrg <org> — per-org image. --network=host so buildkit reaches the Go proxy.
_buildOrg() {
  local org="$1"
  section "Building backend image opekepe-hlf-backend-${org}"
  docker build --network=host -t "opekepe-hlf-backend-${org}:latest" \
    -f "${BACKENDS_DIR}/${org}/Dockerfile" "${BACKENDS_DIR}" || die "build failed: ${org}"
  ok "opekepe-hlf-backend-${org}:latest built"
}

# ─── Keycloak (shared dev identity provider) ──────────────────────────────────
STARTED_KEYCLOAK=0
STARTED_MAILPIT=0
kc_up_and_wait() {
  section "Keycloak (identity provider)"
  keycloak_up || { warn "keycloak not started — backends will retry OIDC discovery"; return 0; }
  STARTED_KEYCLOAK=1
  echo -ne "    waiting for realms… "
  if keycloak_wait_ready; then echo "ready"; ok "keycloak up → http://keycloak:8080 (admin/admin)"
  else echo "timeout"; warn "keycloak not ready in ${KEYCLOAK_READY_TIMEOUT}s — backends will retry"; fi
  echo "    browser login needs '127.0.0.1 keycloak' in /etc/hosts"
}
kc_down() { section "Stopping Keycloak"; keycloak_down && ok "keycloak stopped" || warn "keycloak not running"; }

mp_up() {
  section "Mailpit (dev SMTP)"
  mailpit_up && { STARTED_MAILPIT=1; ok "mailpit up → UI http://localhost:8025 · SMTP mailpit:1025"; } \
    || warn "mailpit not started — registration emails will fail"
}
mp_down() { section "Stopping Mailpit"; mailpit_down && ok "mailpit stopped" || true; }

# ─── dispatch ─────────────────────────────────────────────────────────────────
CMD="${1:-}"
case "${CMD}" in
  build)
    for org in $(_resolveOrgs "${2:-}"); do _buildOrg "${org}"; done ;;

  stop)
    section "Stopping backend containers"
    for org in $(_resolveOrgs "${2:-}"); do
      dc_be "${org}" stop backend 2>/dev/null && ok "backend.${org} stopped" || warn "backend.${org} not running"
      _hasDB "${org}" && dc_be "${org}" stop db 2>/dev/null && ok "external DB ${org} stopped" || true
    done
    [ -z "${2:-}" ] && kc_down
    [ -z "${2:-}" ] && mp_down
    ;;

  logs)
    org="${2:-}"; [ -n "${org}" ] || die "usage: run-backends.sh logs <org>"
    dc_be "${org}" logs -f backend ;;

  local)
    # run the Go binaries directly on the host (dev convenience).
    export OPEKEPE_NETWORK_DIR="${OPEKEPE_NETWORK_DIR:-${DEPLOY_DIR}}"
    mapfile -t TARGETS < <(_resolveOrgs "${2:-}")
    [ -z "${2:-}" ] && kc_up_and_wait
    [ -z "${2:-}" ] && mp_up
    section "Starting Go backends on the host"
    declare -A PORT DBPORT
    local_i=0
    for org in $(topo_orgs); do PORT[$org]=$((8090 + local_i)); DBPORT[$org]=$((5432 + local_i)); local_i=$((local_i+1)); done
    PIDS=()
    cleanup() { section "Shutting down"; for p in "${PIDS[@]:-}"; do kill "$p" 2>/dev/null || true; done; wait 2>/dev/null || true; [ ${STARTED_KEYCLOAK} -eq 1 ] && kc_down; }
    trap cleanup INT TERM EXIT
    for org in "${TARGETS[@]}"; do
      ( cd "${BACKENDS_DIR}" && go build -o "bin/${org}" "./${org}" ) || die "build failed: ${org}"
      # Bring up this org's external-registry DB (container) and point the host
      # binary at it via the published port. Orgs without a database.yaml run on
      # the mock fixtures (DATABASE_URL empty).
      dburl=""
      if _hasDB "${org}"; then
        dc_be "${org}" up -d db >/dev/null 2>&1 && ok "external DB ${org} up (localhost:${DBPORT[$org]})" \
          || warn "external DB ${org} not started — backend will use fixtures"
        dburl="postgres://opekepe:opekepe2026@localhost:${DBPORT[$org]}/${org}?sslmode=disable"
      fi
      API_PORT="${PORT[$org]}" DATABASE_URL="${dburl}" "${BACKENDS_DIR}/bin/${org}" &
      PIDS+=($!); ok "${org} started (API_PORT=${PORT[$org]}, pid $!)"
    done
    echo "  CTRL-C to stop all."; wait ;;

  ""|*)
    # default (or bare <org>): build + start backend container(s)
    ARG="${CMD}"
    mapfile -t TARGETS < <(_resolveOrgs "${ARG}")
    for org in "${TARGETS[@]}"; do _buildOrg "${org}"; done
    [ -z "${ARG}" ] && kc_up_and_wait
    [ -z "${ARG}" ] && mp_up
    section "Starting backend containers"
    for org in "${TARGETS[@]}"; do dc_be "${org}" up -d backend && ok "backend.${org} started"; done
    echo ""; ok "Done — curl http://localhost:8090/health  ·  ./run-backends.sh logs opekepe"
    ;;
esac

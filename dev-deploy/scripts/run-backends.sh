#!/usr/bin/env bash
# run-backends.sh — manage OPEKEPE consortium backend services.
#
# Keycloak (the shared identity provider the backends verify tokens against) is
# brought UP with a full start and DOWN with a full stop — both modes. A
# single-org start/stop leaves the shared Keycloak untouched.
#
# Usage:
#   ./run-backends.sh                    # start all locally (+ Keycloak); CTRL-C stops all
#   ./run-backends.sh <org>              # start only one org locally (Keycloak untouched)
#   ./run-backends.sh stop               # kill all locally-started backends (+ Keycloak)
#
#   ./run-backends.sh docker-build       # build image + start all backend containers
#   ./run-backends.sh docker             # start backend containers (image must exist)
#   ./run-backends.sh docker-build <org> # build image + start one org's backend container
#   ./run-backends.sh docker <org>       # start one org's backend container
#   ./run-backends.sh docker-stop        # stop all backend containers
#   ./run-backends.sh docker-stop <org>  # stop one org's backend container
#   ./run-backends.sh docker-logs <org>  # tail logs for one org's backend container
#
# Environment overrides (local mode):
#   OPEKEPE_NETWORK_DIR  — absolute path to network/ (auto-detected if omitted)
#   OPEKEPE_START_BLOCK  — replay events from this block (default: 0)
#   OPEKEPE_API_PORT     — HTTP port for the OPEKEPE REST API (default: 8090)
#   OPEKEPE_BANK_MODE    — "auto" (default) or "record-failure"

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # dev-deploy/scripts
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"                 # dev-deploy
ROOT_DIR="$(cd "${NETWORK_DIR}/.." && pwd)"                   # repo root
BACKENDS_DIR="${ROOT_DIR}/backends"                          # Go source + Dockerfile (build context)
COMPOSE_DIR="${NETWORK_DIR}/compose"
ENV_FILE="${NETWORK_DIR}/.env"
BIN_DIR="${BACKENDS_DIR}/bin"
LOGDIR="${BACKENDS_DIR}/.backend-logs"

mkdir -p "${LOGDIR}"

# ── colour helpers ────────────────────────────────────────────────────────────
BOLD='\033[1m'; RESET='\033[0m'
GREEN='\033[0;32m'; YELLOW='\033[1;33m'; CYAN='\033[0;36m'; RED='\033[0;31m'

banner() { echo -e "\n${BOLD}${CYAN}══ $* ══${RESET}"; }
ok()     { echo -e "${GREEN}✓${RESET}  $*"; }
warn()   { echo -e "${YELLOW}⚠${RESET}  $*"; }
die()    { echo -e "${RED}✗${RESET}  $*" >&2; exit 1; }

ALL_ORGS=(opekepe aade regional ministry bank euobserver)

# ─── dc_org: mirrors network.sh's helper exactly ──────────────────────────────
# Every backend lives in its org's compose project (profile: backend).
# --project-directory keeps ./organizations & ../backends paths resolving from
# NETWORK_DIR, identical to how network.sh drives the per-org stacks.
dc_org() {
  local org="$1"; shift
  docker compose \
    -p "${org}" \
    --project-directory "${NETWORK_DIR}" \
    --env-file "${ENV_FILE}" \
    -f "${COMPOSE_DIR}/${org}.yaml" \
    --profile backend \
    "$@"
}

# ─── resolve target orgs from optional arg ────────────────────────────────────
resolve_orgs() {
  local arg="${1:-}"
  if [[ -z "${arg}" ]]; then
    echo "${ALL_ORGS[@]}"
  else
    # validate
    local valid=false
    for o in "${ALL_ORGS[@]}"; do [[ "${o}" == "${arg}" ]] && valid=true; done
    ${valid} || die "Unknown org '${arg}'. Valid: ${ALL_ORGS[*]}"
    echo "${arg}"
  fi
}

# ─── Keycloak — shared identity provider, brought up WITH the backends ─────────
# The backends verify every request's JWT against Keycloak, so it must be up AND
# already serving OIDC discovery before they start (otherwise the seed/login
# window fails). All Keycloak mechanics — compose up/down, readiness poll, token
# minting — live in the shared lib so seed-backends.sh reuses the exact same
# source of truth (realm/client/creds/URL).
source "${SCRIPT_DIR}/lib/keycloak.sh"
STARTED_KEYCLOAK=0

# kc_up_and_wait: start Keycloak, then BLOCK until a realm actually answers OIDC
# discovery — a readiness gate, not a blind sleep (no under- or over-waiting).
kc_up_and_wait() {
  banner "Keycloak (identity provider)"
  if ! keycloak_up; then
    warn "keycloak not started — backends will retry OIDC discovery"
    return 0
  fi
  STARTED_KEYCLOAK=1
  echo -ne "    waiting for realms to be ready… "
  if keycloak_wait_ready; then
    echo -e "${GREEN}ready${RESET}"
    ok "keycloak up → http://keycloak:8080  (admin/admin)"
  else
    echo -e "${YELLOW}timeout${RESET}"
    warn "keycloak not ready within ${KEYCLOAK_READY_TIMEOUT}s — backends will retry OIDC discovery"
  fi
  echo "    browser login needs '127.0.0.1 keycloak' in /etc/hosts"
}

kc_down() {
  banner "Stopping Keycloak"
  keycloak_down && ok "keycloak stopped" || warn "keycloak not running"
}

# ─── DOCKER MODE ─────────────────────────────────────────────────────────────

CMD="${1:-}"

if [[ "${CMD}" == "docker-build" || "${CMD}" == "docker" ]]; then
  TARGET_ORG="${2:-}"
  read -ra TARGETS <<< "$(resolve_orgs "${TARGET_ORG}")"

  if [[ "${CMD}" == "docker-build" ]]; then
    banner "Building backend image"
    # Image is shared — build once from backends/Dockerfile.
    # --network=host: buildkit's default bridge can't reach the Go module proxy
    # here (same constraint as the portal builds); host networking fixes it.
    docker build --network=host -t opekepe-hlf-backends:latest "${BACKENDS_DIR}"
    ok "opekepe-hlf-backends:latest built"
  fi

  # Bring Keycloak up first (only on a full start) and WAIT until it's ready
  # before the backends verify tokens against it.
  [[ -z "${TARGET_ORG}" ]] && kc_up_and_wait

  banner "Starting backend containers"
  for org in "${TARGETS[@]}"; do
    dc_org "${org}" up -d "backend.${org}"
    ok "backend.${org} started"
  done

  echo ""
  ok "Done. Useful commands:"
  echo "  curl http://localhost:8090/health"
  echo "  ./run-backends.sh docker-logs opekepe"
  echo "  ./run-backends.sh docker-stop"
  exit 0
fi

if [[ "${CMD}" == "docker-stop" ]]; then
  TARGET_ORG="${2:-}"
  read -ra TARGETS <<< "$(resolve_orgs "${TARGET_ORG}")"

  banner "Stopping backend containers"
  for org in "${TARGETS[@]}"; do
    dc_org "${org}" stop "backend.${org}" 2>/dev/null && ok "backend.${org} stopped" \
      || warn "backend.${org} not running"
  done
  # Tear down the shared Keycloak too (only on a full stop).
  [[ -z "${TARGET_ORG}" ]] && kc_down
  exit 0
fi

if [[ "${CMD}" == "docker-logs" ]]; then
  TARGET_ORG="${2:-}"
  [[ -z "${TARGET_ORG}" ]] && die "Usage: $0 docker-logs <org>"
  dc_org "${TARGET_ORG}" logs -f "backend.${TARGET_ORG}"
  exit 0
fi

# ─── LOCAL MODE ──────────────────────────────────────────────────────────────

if [[ "${CMD}" == "stop" ]]; then
  banner "Stopping local backend services"
  for svc in "${ALL_ORGS[@]}"; do
    pid_file="${LOGDIR}/${svc}.pid"
    if [[ -f "${pid_file}" ]]; then
      pid=$(<"${pid_file}")
      if kill -0 "${pid}" 2>/dev/null; then
        kill "${pid}" && ok "stopped ${svc} (pid ${pid})" || warn "could not stop ${svc}"
      else
        warn "${svc}: stale pid ${pid} (not running)"
      fi
      rm -f "${pid_file}"
    else
      warn "${svc}: no pid file"
    fi
  done
  kc_down
  exit 0
fi

# Default / single-org local start
LOCAL_TARGETS=("${ALL_ORGS[@]}")
if [[ -n "${CMD}" ]]; then
  read -ra LOCAL_TARGETS <<< "$(resolve_orgs "${CMD}")"
fi

banner "OPEKEPE Backend Services — local mode"

# Build any missing binaries
for svc in "${LOCAL_TARGETS[@]}"; do
  bin="${BIN_DIR}/${svc}"
  if [[ ! -x "${bin}" ]]; then
    warn "${svc} binary not found — building..."
    (cd "${BACKENDS_DIR}" && go build -o "bin/${svc}" "./${svc}") \
      || die "build failed for ${svc}"
    ok "built ${svc}"
  fi
done

# Shared Keycloak up with the stack (only on a full start, not a single org).
[[ -z "${CMD}" ]] && kc_up_and_wait

echo ""
banner "Starting services  (logs → ${LOGDIR}/)"
echo ""

export OPEKEPE_NETWORK_DIR="${OPEKEPE_NETWORK_DIR:-${NETWORK_DIR}}"

# REST API port per service (each org's portal talks to its own backend port)
declare -A ORG_PORT=(
  [opekepe]=8090
  [aade]=8091
  [regional]=8092
  [ministry]=8093
  [bank]=8094
  [euobserver]=8095
)

PIDS=()
cleanup() {
  echo ""
  banner "Shutting down all services"
  for pid in "${PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
  wait
  ok "All services stopped."
  [[ ${STARTED_KEYCLOAK} -eq 1 ]] && kc_down
}
trap cleanup INT TERM EXIT

for svc in "${LOCAL_TARGETS[@]}"; do
  bin="${BIN_DIR}/${svc}"
  logfile="${LOGDIR}/${svc}.log"
  API_PORT="${ORG_PORT[${svc}]}" "${bin}" > >(tee "${logfile}") 2>&1 &
  pid=$!
  PIDS+=("${pid}")
  echo "${pid}" > "${LOGDIR}/${svc}.pid"
  ok "${svc} started  (pid ${pid})  → ${logfile}"
done

echo ""
if [[ " ${LOCAL_TARGETS[*]} " =~ " opekepe " ]]; then
  echo -e "  ${CYAN}REST API:${RESET}  http://localhost:${ORG_PORT[opekepe]}/health"
  echo -e "  ${CYAN}Overview:${RESET}  http://localhost:${ORG_PORT[opekepe]}/api/admin/overview"
  echo ""
fi
echo -e "  Press ${BOLD}CTRL-C${RESET} to stop all services."
echo ""

wait

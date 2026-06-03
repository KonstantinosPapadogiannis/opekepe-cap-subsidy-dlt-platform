#!/usr/bin/env bash
# run-backends.sh — start all five OPEKEPE consortium backend services.
#
# Usage:
#   ./run-backends.sh                 # start all 5 locally (foreground, CTRL-C kills all)
#   ./run-backends.sh opekepe         # start only opekepe locally
#   ./run-backends.sh stop            # kill all locally started backends
#   ./run-backends.sh docker-build    # build image + start containers (docker compose)
#   ./run-backends.sh docker          # start containers (image must exist)
#   ./run-backends.sh docker-stop     # stop backend containers
#
# Environment overrides (optional):
#   OPEKEPE_NETWORK_DIR  — absolute path to network/ (auto-detected if omitted)
#   OPEKEPE_START_BLOCK  — replay events from this block (default: 0)
#   OPEKEPE_CHECKPOINT   — set to "1" to enable file checkpointing
#   OPEKEPE_API_PORT     — HTTP port for the OPEKEPE REST API (default: 8090)
#   OPEKEPE_BANK_MODE    — "auto" (default) or "record-failure"

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="${SCRIPT_DIR}/bin"
LOGDIR="${SCRIPT_DIR}/../backends/.backend-logs"

mkdir -p "${LOGDIR}"

# ── colour helpers ────────────────────────────────────────────────────────────
BOLD='\033[1m'; RESET='\033[0m'
GREEN='\033[0;32m'; YELLOW='\033[1;33m'; CYAN='\033[0;36m'; RED='\033[0;31m'

banner() { echo -e "${BOLD}${CYAN}$*${RESET}"; }
ok()     { echo -e "${GREEN}✓${RESET} $*"; }
warn()   { echo -e "${YELLOW}⚠${RESET}  $*"; }
die()    { echo -e "${RED}✗${RESET}  $*" >&2; exit 1; }

# ── docker mode ──────────────────────────────────────────────────────────────
COMPOSE_FILE="${SCRIPT_DIR}/../network/docker-compose.yaml"

if [[ "${1:-}" == "docker-build" ]]; then
  banner "Building + starting backend containers …"
  docker compose -f "${COMPOSE_FILE}" --profile chaincode --profile backend up -d --build \
    backend.opekepe backend.aade backend.regional backend.ministry backend.bank
  echo ""
  ok "All backend containers started.  Logs: docker compose -f network/docker-compose.yaml logs -f backend.opekepe"
  exit 0
fi

if [[ "${1:-}" == "docker" ]]; then
  banner "Starting backend containers …"
  docker compose -f "${COMPOSE_FILE}" --profile chaincode --profile backend up -d \
    backend.opekepe backend.aade backend.regional backend.ministry backend.bank
  echo ""
  ok "All backend containers started.  Logs: docker compose -f network/docker-compose.yaml logs -f backend.opekepe"
  exit 0
fi

if [[ "${1:-}" == "docker-stop" ]]; then
  banner "Stopping backend containers …"
  docker compose -f "${COMPOSE_FILE}" --profile backend stop \
    backend.opekepe backend.aade backend.regional backend.ministry backend.bank
  ok "All backend containers stopped."
  exit 0
fi

# ── stop (local processes) ───────────────────────────────────────────────────
if [[ "${1:-}" == "stop" ]]; then
  banner "Stopping all backend services …"
  for svc in opekepe aade regional ministry bank; do
    pid_file="${LOGDIR}/${svc}.pid"
    if [[ -f "${pid_file}" ]]; then
      pid=$(<"${pid_file}")
      if kill -0 "${pid}" 2>/dev/null; then
        kill "${pid}" && ok "stopped ${svc} (pid ${pid})" || warn "could not stop ${svc}"
      else
        warn "${svc} not running (stale pid ${pid})"
      fi
      rm -f "${pid_file}"
    else
      warn "${svc}: no pid file found"
    fi
  done
  exit 0
fi

# ── build check ──────────────────────────────────────────────────────────────
banner "=== OPEKEPE Backend Services ==="
echo ""

SERVICES=("opekepe" "aade" "regional" "ministry" "bank")
if [[ $# -gt 0 && "${1}" != "stop" ]]; then
  SERVICES=("$@")
fi

for svc in "${SERVICES[@]}"; do
  bin="${BIN_DIR}/${svc}"
  if [[ ! -x "${bin}" ]]; then
    warn "${svc} binary not found — building…"
    (cd "${SCRIPT_DIR}" && go build -o "bin/${svc}" "./${svc}") || die "build failed for ${svc}"
    ok "built ${svc}"
  fi
done

echo ""
banner "Starting services (logs → ${LOGDIR}/)…"
echo ""

# Export network dir if not set
export OPEKEPE_NETWORK_DIR="${OPEKEPE_NETWORK_DIR:-${SCRIPT_DIR}/../network}"

PIDS=()
cleanup() {
  echo ""
  banner "Shutting down all services…"
  for pid in "${PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
  wait
  echo ""
  ok "All services stopped."
}
trap cleanup INT TERM EXIT

for svc in "${SERVICES[@]}"; do
  bin="${BIN_DIR}/${svc}"
  logfile="${LOGDIR}/${svc}.log"

  "${bin}" > >(tee "${logfile}") 2>&1 &
  pid=$!
  PIDS+=("${pid}")
  echo "${pid}" > "${LOGDIR}/${svc}.pid"
  ok "${svc} started (pid ${pid}) → log: ${logfile}"
done

echo ""
if [[ " ${SERVICES[*]} " =~ " opekepe " ]]; then
  echo -e "  ${CYAN}REST API:${RESET} http://localhost:${OPEKEPE_API_PORT:-8090}/health"
  echo -e "  ${CYAN}Overview:${RESET} http://localhost:${OPEKEPE_API_PORT:-8090}/api/admin/overview"
  echo ""
fi
echo -e "  Press ${BOLD}CTRL-C${RESET} to stop all services."
echo ""

wait

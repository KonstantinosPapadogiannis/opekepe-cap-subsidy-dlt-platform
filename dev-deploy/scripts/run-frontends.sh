#!/usr/bin/env bash
# run-frontends.sh — manage the OPEKEPE consortium frontends (8 SPAs).
#
# Mirrors run-backends.sh: a LOCAL mode (Vite dev servers) and a DOCKER mode
# (nginx containers). Every app serves its SPA and reverse-proxies /api → its
# org's backend, so the browser stays same-origin and there is NO CORS.
#
# Apps → dev port → backend:
#   opekepe  5175 → opekepe (8090)     ministry 5178 → ministry  (8093)
#   aade     5176 → aade    (8091)     bank     5179 → bank      (8094)
#   regional 5177 → regional(8092)     observer 5180 → euobserver(8095)
#   farmer   5174 → opekepe (8090)     dapp     5173 → opekepe   (8090)
#
# Usage:
#   ./run-frontends.sh                    # start all 8 locally (foreground, CTRL-C stops all)
#   ./run-frontends.sh <app>              # start only one app locally (e.g. opekepe)
#   ./run-frontends.sh stop               # kill all locally-started dev servers
#
#   ./run-frontends.sh docker-build       # build images + start all portal containers
#   ./run-frontends.sh docker             # start portal containers (images must exist)
#   ./run-frontends.sh docker-build <app> # build image + start one app's container
#   ./run-frontends.sh docker <app>       # start one app's container
#   ./run-frontends.sh docker-stop        # stop & remove all portal containers
#   ./run-frontends.sh docker-stop <app>  # stop & remove one app's container
#   ./run-frontends.sh docker-logs <app>  # tail logs for one app's container
#
# Backend pairing:
#   LOCAL frontends  ↔  LOCAL backends   (./run-backends.sh)         — proxies to
#                        localhost:8090-8095 (all orgs on host).
#   DOCKER frontends ↔  DOCKER backends  (./run-backends.sh docker)  — each portal
#                        joins its org's <org>-internal net and reaches
#                        backend.<org>:8090. The org stacks must be up (./network.sh up).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # dev-deploy/scripts
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"                 # dev-deploy
ROOT_DIR="$(cd "${NETWORK_DIR}/.." && pwd)"                   # repo root
FRONTENDS_DIR="${ROOT_DIR}/frontends"                        # Vite apps (build contexts)
COMPOSE_DIR="${NETWORK_DIR}/compose"
ENV_FILE="${NETWORK_DIR}/.env"
LOGDIR="${FRONTENDS_DIR}/.frontend-logs"

mkdir -p "${LOGDIR}"

# ── colour helpers ────────────────────────────────────────────────────────────
BOLD='\033[1m'; RESET='\033[0m'
GREEN='\033[0;32m'; YELLOW='\033[1;33m'; CYAN='\033[0;36m'; RED='\033[0;31m'

banner() { echo -e "\n${BOLD}${CYAN}══ $* ══${RESET}"; }
ok()     { echo -e "${GREEN}✓${RESET}  $*"; }
warn()   { echo -e "${YELLOW}⚠${RESET}  $*"; }
die()    { echo -e "${RED}✗${RESET}  $*" >&2; exit 1; }

ALL_APPS=(opekepe aade regional ministry bank observer farmer dapp)

# app → Vite project directory (under frontends/)
declare -A APP_DIR=(
  [opekepe]=opekepe-portal   [aade]=aade-portal       [regional]=regional-portal
  [ministry]=ministry-portal [bank]=bank-portal       [observer]=observer-portal
  [farmer]=farmer-portal     [dapp]=dapp
)
# app → Vite dev-server port (matches each package.json "dev" script)
declare -A DEV_PORT=(
  [opekepe]=5175 [aade]=5176 [regional]=5177 [ministry]=5178
  [bank]=5179    [observer]=5180 [farmer]=5174 [dapp]=5173
)
# app → LOCAL backend REST port that Vite proxies /api to (see run-backends.sh)
declare -A PROXY_PORT=(
  [opekepe]=8090 [aade]=8091 [regional]=8092 [ministry]=8093
  [bank]=8094    [observer]=8095 [farmer]=8090 [dapp]=8090
)
# app → published host port in DOCKER mode (container listens on :80)
declare -A HOST_PORT=(
  [opekepe]=8175 [aade]=8176 [regional]=8177 [ministry]=8178
  [bank]=8179    [observer]=8180 [farmer]=8181 [dapp]=8182
)

# ─── dc_front: single `frontends` compose project (mirrors dc_org) ────────────
# --project-directory keeps ../frontends build contexts & the ./compose/nginx.dev
# .conf mount resolving from NETWORK_DIR, identical to how run-backends.sh works.
dc_front() {
  docker compose \
    -p frontends \
    --project-directory "${NETWORK_DIR}" \
    --env-file "${ENV_FILE}" \
    -f "${COMPOSE_DIR}/frontends.yaml" \
    "$@"
}

# ─── resolve target apps from optional arg ────────────────────────────────────
resolve_apps() {
  local arg="${1:-}"
  if [[ -z "${arg}" ]]; then
    echo "${ALL_APPS[@]}"
  else
    local valid=false
    for a in "${ALL_APPS[@]}"; do [[ "${a}" == "${arg}" ]] && valid=true; done
    ${valid} || die "Unknown app '${arg}'. Valid: ${ALL_APPS[*]}"
    echo "${arg}"
  fi
}

# ─── DOCKER MODE ─────────────────────────────────────────────────────────────

CMD="${1:-}"

if [[ "${CMD}" == "docker-build" || "${CMD}" == "docker" ]]; then
  TARGET_APP="${2:-}"
  read -ra TARGETS <<< "$(resolve_apps "${TARGET_APP}")"
  SERVICES=(); for a in "${TARGETS[@]}"; do SERVICES+=("portal.${a}"); done

  if [[ "${CMD}" == "docker-build" ]]; then
    banner "Building portal images"
    dc_front build "${SERVICES[@]}"
    ok "images built"
  fi

  banner "Starting portal containers"
  dc_front up -d "${SERVICES[@]}"
  echo ""
  ok "Done. Portals (HTTP):"
  for a in "${TARGETS[@]}"; do echo "    ${a}:  http://localhost:${HOST_PORT[${a}]}"; done
  echo ""
  echo "  (the matching org stack + backend must be up: ./network.sh up && ./run-backends.sh docker)"
  echo "  ./run-frontends.sh docker-logs opekepe"
  echo "  ./run-frontends.sh docker-stop"
  exit 0
fi

if [[ "${CMD}" == "docker-stop" ]]; then
  TARGET_APP="${2:-}"
  if [[ -z "${TARGET_APP}" ]]; then
    banner "Stopping all portal containers"
    dc_front down
    ok "all portals stopped"
  else
    read -ra TARGETS <<< "$(resolve_apps "${TARGET_APP}")"
    banner "Stopping portal container"
    dc_front rm -sf "portal.${TARGET_APP}" && ok "portal.${TARGET_APP} stopped" \
      || warn "portal.${TARGET_APP} not running"
  fi
  exit 0
fi

if [[ "${CMD}" == "docker-logs" ]]; then
  TARGET_APP="${2:-}"
  [[ -z "${TARGET_APP}" ]] && die "Usage: $0 docker-logs <app>"
  read -ra TARGETS <<< "$(resolve_apps "${TARGET_APP}")"
  dc_front logs -f "portal.${TARGET_APP}"
  exit 0
fi

# ─── LOCAL MODE ──────────────────────────────────────────────────────────────

if [[ "${CMD}" == "stop" ]]; then
  banner "Stopping local dev servers"
  for app in "${ALL_APPS[@]}"; do
    pid_file="${LOGDIR}/${app}.pid"
    if [[ -f "${pid_file}" ]]; then
      pid=$(<"${pid_file}")
      if kill -0 "${pid}" 2>/dev/null; then
        # kill the whole process group — Vite spawns children (esbuild, …)
        kill -- "-${pid}" 2>/dev/null || kill "${pid}" 2>/dev/null
        ok "stopped ${app} (pid ${pid})"
      else
        warn "${app}: stale pid ${pid} (not running)"
      fi
      rm -f "${pid_file}"
    else
      warn "${app}: no pid file"
    fi
  done
  exit 0
fi

# Default / single-app local start
LOCAL_TARGETS=("${ALL_APPS[@]}")
if [[ -n "${CMD}" ]]; then
  read -ra LOCAL_TARGETS <<< "$(resolve_apps "${CMD}")"
fi

banner "OPEKEPE Frontends — local mode (Vite dev servers)"

# Install any missing node_modules
for app in "${LOCAL_TARGETS[@]}"; do
  dir="${FRONTENDS_DIR}/${APP_DIR[${app}]}"
  [[ -d "${dir}" ]] || die "missing app dir: ${dir}"
  if [[ ! -d "${dir}/node_modules" ]]; then
    warn "${app}: node_modules missing — running npm install..."
    (cd "${dir}" && npm install) || die "npm install failed for ${app}"
    ok "installed ${app} deps"
  fi
done

echo ""
banner "Starting dev servers  (logs → ${LOGDIR}/)"
echo ""

PIDS=()
cleanup() {
  echo ""
  banner "Shutting down all dev servers"
  for pid in "${PIDS[@]}"; do
    kill -- "-${pid}" 2>/dev/null || kill "${pid}" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  ok "All dev servers stopped."
}
trap cleanup INT TERM EXIT

for app in "${LOCAL_TARGETS[@]}"; do
  dir="${FRONTENDS_DIR}/${APP_DIR[${app}]}"
  logfile="${LOGDIR}/${app}.log"
  # setsid → own process group so `stop`/cleanup can group-kill Vite + children.
  # VITE_API_BASE=/api → axios calls same-origin; VITE_DEV_PROXY → Vite forwards
  # /api to this org's LOCAL backend (no CORS).
  setsid env \
    VITE_API_BASE=/api \
    VITE_MOCK_MODE=false \
    VITE_DEV_PROXY="http://localhost:${PROXY_PORT[${app}]}" \
    bash -c "cd '${dir}' && exec npm run dev" > >(tee "${logfile}") 2>&1 &
  pid=$!
  PIDS+=("${pid}")
  echo "${pid}" > "${LOGDIR}/${app}.pid"
  ok "${app} started  (pid ${pid})  → http://localhost:${DEV_PORT[${app}]}   [api→:${PROXY_PORT[${app}]}]"
done

echo ""
echo -e "  ${CYAN}Open:${RESET}"
for app in "${LOCAL_TARGETS[@]}"; do
  echo -e "    ${app}:  http://localhost:${DEV_PORT[${app}]}"
done
echo ""
echo -e "  Backends must be running locally (./run-backends.sh)."
echo -e "  Press ${BOLD}CTRL-C${RESET} to stop all dev servers."
echo ""

wait

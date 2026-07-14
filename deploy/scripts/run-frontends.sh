#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# run-frontends.sh — manage the consortium frontends (7 SPAs, unified tree, dev).
#
# In the unified tree each org owns its portal(s) inside its OWN compose project:
#   orchestrator (opekepe): portal (opekepe-portal) + portal-farmer
#   every other org:        portal (<org>-portal / observer-portal)
# The dev overlay (overlays/dev/<org>.frontend.yaml) mounts nginx.dev.conf so the
# same portal images serve plain HTTP on the dev host. Each portal proxies /api →
# its org's backend, so the browser is same-origin (no CORS).
#
# Docker mode (default):
#   ./run-frontends.sh                 build + start every org's portal(s)
#   ./run-frontends.sh <app>           build + start one app (opekepe|aade|…|farmer|observer)
#   ./run-frontends.sh stop [<app>]    stop all / one app's portal
#   ./run-frontends.sh logs <app>      tail one app's portal
#
# Local mode (Vite dev servers on the host):
#   ./run-frontends.sh local [<app>]   CTRL-C stops all
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=dev
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
ROOT_DIR="$(cd "${DEPLOY_DIR}/.." && pwd)"
FRONTENDS_DIR="${ROOT_DIR}/frontends"

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"

# app → owning org · compose service · Vite dir · dev-port · proxy backend port
#   (proxy ports mirror run-backends.sh local mode: 8090 + org row index)
declare -A APP_ORG=( [opekepe]=opekepe [aade]=aade [regional]=regional [ministry]=ministry
                     [bank]=bank [observer]=euobserver [farmer]=opekepe [taxisnet]=aade )
declare -A APP_SVC=( [opekepe]=portal [aade]=portal [regional]=portal [ministry]=portal
                     [bank]=portal [observer]=portal [farmer]=portal-farmer [taxisnet]=portal-taxisnet )
declare -A APP_DIR=( [opekepe]=opekepe-portal [aade]=aade-portal [regional]=regional-portal
                     [ministry]=ministry-portal [bank]=bank-portal [observer]=observer-portal
                     [farmer]=farmer-portal [taxisnet]=taxisnet-mock-portal )
declare -A DEV_PORT=( [farmer]=5174 [opekepe]=5175 [aade]=5176 [regional]=5177
                      [ministry]=5178 [bank]=5179 [observer]=5180 [taxisnet]=5182 )
declare -A PROXY_PORT=( [opekepe]=8090 [aade]=8091 [regional]=8092 [ministry]=8093
                        [bank]=8094 [observer]=8095 [farmer]=8090 [taxisnet]=8091 )

ALL_APPS=(opekepe aade regional ministry bank observer farmer taxisnet)

# dc_front <org> … — this org's frontend services + dev (HTTP) overlay.
dc_front() {
  local org="$1"; shift
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    --env-file "${DEPLOY_DIR}/versions.env" --env-file "${DEPLOY_DIR}/env/dev/${org}.env" \
    -f "${DEPLOY_DIR}/compose/${org}/frontend.yaml" \
    -f "${DEPLOY_DIR}/overlays/dev/${org}.frontend.yaml" "$@"
}

_resolveApps() {
  local arg="${1:-}"
  if [ -z "${arg}" ]; then printf '%s\n' "${ALL_APPS[@]}"; else
    local a; for a in "${ALL_APPS[@]}"; do [ "$a" = "${arg}" ] && { echo "${arg}"; return 0; }; done
    die "unknown app '${arg}' (valid: ${ALL_APPS[*]})"
  fi
}

# ─── dispatch ─────────────────────────────────────────────────────────────────
CMD="${1:-}"
case "${CMD}" in
  stop)
    section "Stopping portal containers"
    for app in $(_resolveApps "${2:-}"); do
      dc_front "${APP_ORG[$app]}" rm -sf "${APP_SVC[$app]}" 2>/dev/null && ok "${app} stopped" || warn "${app} not running"
    done ;;

  logs)
    app="${2:-}"; [ -n "${app}" ] || die "usage: run-frontends.sh logs <app>"
    _resolveApps "${app}" >/dev/null
    dc_front "${APP_ORG[$app]}" logs -f "${APP_SVC[$app]}" ;;

  local)
    mapfile -t TARGETS < <(_resolveApps "${2:-}")
    section "Frontends — local mode (Vite dev servers)"
    for app in "${TARGETS[@]}"; do
      dir="${FRONTENDS_DIR}/${APP_DIR[$app]}"
      [ -d "${dir}/node_modules" ] || { warn "${app}: npm install…"; ( cd "${dir}" && npm install ) || die "npm install failed: ${app}"; }
    done
    PIDS=()
    cleanup() { section "Shutting down dev servers"; for p in "${PIDS[@]:-}"; do kill -- "-${p}" 2>/dev/null || kill "${p}" 2>/dev/null || true; done; wait 2>/dev/null || true; }
    trap cleanup INT TERM EXIT
    for app in "${TARGETS[@]}"; do
      dir="${FRONTENDS_DIR}/${APP_DIR[$app]}"
      setsid env VITE_API_BASE=/api VITE_MOCK_MODE=false \
        VITE_DEV_PROXY="http://localhost:${PROXY_PORT[$app]}" \
        bash -c "cd '${dir}' && exec npm run dev" &
      PIDS+=($!); ok "${app} → http://localhost:${DEV_PORT[$app]}  [api→:${PROXY_PORT[$app]}] (pid $!)"
    done
    echo "  CTRL-C to stop all."; wait ;;

  ""|*)
    # default (or bare <app>): build + start portal container(s)
    ARG="${CMD}"
    mapfile -t TARGETS < <(_resolveApps "${ARG}")
    section "Building + starting portal containers"
    for app in "${TARGETS[@]}"; do
      dc_front "${APP_ORG[$app]}" up -d --build "${APP_SVC[$app]}" && ok "${app} started"
    done
    echo ""
    ok "Portals (HTTP) — the matching org stack + backend must be up (./network.sh up)."
    echo "  e.g. opekepe → http://localhost:8175   ·   ./run-frontends.sh logs opekepe"
    ;;
esac

# shellcheck shell=bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/monitoring.sh — Prometheus + Grafana helpers (dev Fabric metrics).
# Sourced by scripts/run-stack.sh.
# ═══════════════════════════════════════════════════════════════════════════════

if [[ -n "${_MONITORING_LIB_LOADED:-}" ]]; then return 0; fi
_MONITORING_LIB_LOADED=1

_MON_DEPLOY_DIR="${DEPLOY_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
_MON_COMPOSE="${_MON_DEPLOY_DIR}/compose/shared/monitoring.dev.yaml"

dc_monitoring() {
  docker compose -p monitoring --project-directory "${_MON_DEPLOY_DIR}" \
    -f "${_MON_COMPOSE}" "$@"
}

monitoring_up() {
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    echo "⚠  fabric-public net missing — run ./network.sh up first." >&2
    return 1
  fi
  dc_monitoring up -d
}

monitoring_down() { dc_monitoring down 2>/dev/null; }

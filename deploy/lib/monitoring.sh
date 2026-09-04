# shellcheck shell=bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/monitoring.sh — Prometheus + Grafana helpers (dev Fabric metrics).
# Sourced by deploy/ctl through steps/external.sh (dev support services).
# ═══════════════════════════════════════════════════════════════════════════════

if [[ -n "${_MONITORING_LIB_LOADED:-}" ]]; then return 0; fi
_MONITORING_LIB_LOADED=1

_MON_DEPLOY_DIR="${DEPLOY_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
_MON_COMPOSE="${_MON_DEPLOY_DIR}/compose/shared/monitoring.dev.yaml"
# ΤΟ versions.env ΠΑΝΤΑ. Οι κοινές υπηρεσίες δεν ανήκουν σε φορέα, οπότε δεν
# περνούν από το dc() του lib/compose.sh — και έτσι ήταν οι μόνες που δεν έβλεπαν
# τις κοινές τιμές. Το αποτέλεσμα ήταν σιωπηλό: τα ${LIMIT_*} έβγαιναν κενά και
# η υπηρεσία ξεκινούσε ΧΩΡΙΣ ταβάνι πόρων ενώ το compose αρχείο της έλεγε ότι έχει.

dc_monitoring() {
  docker compose -p monitoring --project-directory "${_MON_DEPLOY_DIR}" \
    --env-file "${_MON_DEPLOY_DIR}/versions.env" -f "${_MON_COMPOSE}" "$@"
}

monitoring_up() {
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    echo "⚠  fabric-public net missing — run ./network.sh up first." >&2
    return 1
  fi
  # Ίδιος κανόνας με το prod ταμπλό (steps/platform.sh): λίγες προσπάθειες και
  # ποτέ τερματισμός — το dev stack δεν σταματά επειδή λείπει μια εικόνα Grafana.
  # shellcheck disable=SC2046  # ένα image ανά γραμμή, χωρίς κενά
  ( PULL_TRIES="${PULL_TRIES:-2}" ensureImages $(dc_monitoring config --images 2>/dev/null) ) || true
  dc_monitoring up -d
}

monitoring_down() { dc_monitoring down 2>/dev/null; }

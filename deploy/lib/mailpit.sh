# shellcheck shell=bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/mailpit.sh — Mailpit helpers (dev SMTP sink for registration emails).
# Sourced by deploy/ctl through steps/external.sh (dev support services).
# ═══════════════════════════════════════════════════════════════════════════════

if [[ -n "${_MAILPIT_LIB_LOADED:-}" ]]; then return 0; fi
_MAILPIT_LIB_LOADED=1

_MP_DEPLOY_DIR="${DEPLOY_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
_MP_COMPOSE="${_MP_DEPLOY_DIR}/compose/shared/mailpit.dev.yaml"
# ΤΟ versions.env ΠΑΝΤΑ. Οι κοινές υπηρεσίες δεν ανήκουν σε φορέα, οπότε δεν
# περνούν από το dc() του lib/compose.sh — και έτσι ήταν οι μόνες που δεν έβλεπαν
# τις κοινές τιμές. Το αποτέλεσμα ήταν σιωπηλό: τα ${LIMIT_*} έβγαιναν κενά και
# η υπηρεσία ξεκινούσε ΧΩΡΙΣ ταβάνι πόρων ενώ το compose αρχείο της έλεγε ότι έχει.

dc_mailpit() {
  docker compose -p mailpit --project-directory "${_MP_DEPLOY_DIR}" \
    --env-file "${_MP_DEPLOY_DIR}/versions.env" -f "${_MP_COMPOSE}" "$@"
}

mailpit_up() {
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    echo "⚠  fabric-public net missing — run ./network.sh up first." >&2
    return 1
  fi
  dc_mailpit up -d
}

mailpit_down() { dc_mailpit down 2>/dev/null; }


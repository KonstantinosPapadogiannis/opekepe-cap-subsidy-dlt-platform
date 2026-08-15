#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: portals — ΟΙ ΜΠΡΟΣΤΙΝΕΣ ΠΟΡΤΕΣ.
#
# Κάθε φορέας έχει τη δική του πύλη, που κάνει proxy το /api στον ΔΙΚΟ ΤΟΥ
# connector — ίδιο origin, άρα κανένα CORS. Στην παραγωγή η nginx τερματίζει TLS
# και σερβίρει και το /auth του Keycloak, ώστε ο browser να βλέπει ΕΝΑ origin ανά
# φορέα.
#
# Το depends_on προς τον connector είναι σκόπιμα service_STARTED, όχι healthy: η
# πύλη οφείλει να σερβίρει τη σελίδα σύνδεσης ακόμα κι όταν το API είναι
# υποβαθμισμένο. Μια πύλη που αρνείται να ανοίξει επειδή το backend της είναι
# πεσμένο μετατρέπει μια μερική βλάβη σε ολική, και αφήνει τον χρήστη χωρίς
# καμία ένδειξη για το τι συμβαίνει.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="nginx front doors (each proxies /api to its own connector)"

step_portals_up() {
  local org
  for org in $(step_orgs_with portal); do
    info "── ${org} ──"
    dc "${org}" up -d --build
  done
  for org in $(step_orgs_with portal); do
    wait_portal "$(portal_url "${org}")" 90 \
      || { gate_fail; warn "the ${org} portal did not answer — './ctl logs ${org} portal'"; }
    ok "${org} portal at $(portal_url "${org}")"
  done
}

step_portals_gate() {
  local org
  for org in $(step_orgs_with portal); do
    wait_portal "$(portal_url "${org}")" 3 || return 1
  done
  return 0
}

step_portals_down() {
  local org
  for org in $(step_orgs_with portal); do dc "${org}" stop 2>/dev/null || true; done
}

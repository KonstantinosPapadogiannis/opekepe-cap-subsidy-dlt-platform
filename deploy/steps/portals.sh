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

# _portal_dockerfiles <org> — τα Dockerfiles που θα χτίσει το compose για αυτόν
# τον φορέα. Δεν τα ονομάζουμε εδώ: τα διαβάζουμε από το env του φορέα, ΤΟ ΙΔΙΟ
# που διαβάζει και το compose, ώστε η λίστα να μην μπορεί να ξεφύγει από αυτό που
# πραγματικά χτίζεται (ο ΟΠΕΚΕΠΕ έχει και τη δημόσια πύλη αγρότη, η ΑΑΔΕ το
# taxisnet-mock — και τα δύο έρχονται ως PORTAL_CONTEXT_*).
_portal_dockerfiles() {
  local envf="${DEPLOY_DIR}/env/${MODE}/$1.env" ctx
  [ -f "${envf}" ] || return 0
  sed -n 's/^PORTAL_CONTEXT[A-Z_]*=\([^ #]*\).*/\1/p' "${envf}" | while IFS= read -r ctx; do
    [ -n "${ctx}" ] && echo "${DEPLOY_DIR}/${ctx}/Dockerfile"
  done
}

step_portals_up() {
  local org
  for org in $(step_orgs_with portal); do
    info "── ${org} ──"
    # node + nginx στο τοπικό store πριν το build (βλ. ensureBaseImages): αλλιώς
    # κάθε `up --build` κρέμεται από ζωντανό DNS για να λύσει τα tags.
    # shellcheck disable=SC2046  # διαδρομές του repo, χωρίς κενά
    ensureBaseImages $(_portal_dockerfiles "${org}")
    # ΟΛΟΚΛΗΡΟ το project, χωρίς όνομα υπηρεσίας: αυτό το `up` δεν σηκώνει μόνο
    # τις πύλες αλλά ΚΑΘΕ υπηρεσία του φορέα — στην παραγωγή και το Keycloak του,
    # που δεν το ζητά κανένα προηγούμενο βήμα και άρα δεν το έχει προλάβει καμία
    # προηγούμενη ensure.
    ensureServiceImages "${org}"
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

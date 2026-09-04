# shellcheck shell=bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/mailpit.sh — Mailpit: ο παραλήπτης των email που στέλνει ο connector
# του ΟΠΕΚΕΠΕ στους αγρότες (έγκριση εγγραφής, επαναφορά PIN, εκβάσεις).
#
# ΔΕΝ ΕΙΝΑΙ ΕΡΓΑΛΕΙΟ ΤΟΥ DEV. Η κοινοπραξία δεν έχει mail relay, οπότε αν δεν
# ακούει κάτι στο SMTP_HOST τότε η έγκριση περνά on-chain και ο κωδικός μιας
# χρήσης —το μόνο πράγμα με το οποίο μπορεί ο αγρότης να εγγραφεί— δεν φεύγει
# ποτέ. Και ο connector το γράφει ως Warn, οπότε η ροή μοιάζει επιτυχημένη.
#
# Sourced by deploy/ctl· ο ΕΝΑΣ δρόμος και για τα δύο modes και για τα δύο entry
# points (ctl και org/org.sh) — αυτό το αρχείο υπήρχε ήδη, και το org.sh κρατούσε
# δεύτερο αντίγραφο που δεν περνούσε το versions.env.
# ═══════════════════════════════════════════════════════════════════════════════

if [[ -n "${_MAILPIT_LIB_LOADED:-}" ]]; then return 0; fi
_MAILPIT_LIB_LOADED=1

_MP_DEPLOY_DIR="${DEPLOY_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
_MP_COMPOSE="${_MP_DEPLOY_DIR}/compose/shared/mailpit.yaml"
# ΤΟ versions.env ΠΑΝΤΑ. Οι κοινές υπηρεσίες δεν ανήκουν σε φορέα, οπότε δεν
# περνούν από το dc() του lib/compose.sh — και έτσι ήταν οι μόνες που δεν έβλεπαν
# τις κοινές τιμές. Το αποτέλεσμα ήταν σιωπηλό: τα ${LIMIT_*} έβγαιναν κενά και
# η υπηρεσία ξεκινούσε ΧΩΡΙΣ ταβάνι πόρων ενώ το compose αρχείο της έλεγε ότι έχει.

# ── ΠΟΥ ΔΗΜΟΣΙΕΥΕΤΑΙ ─────────────────────────────────────────────────────────
# Στο dev, σε κάθε διεπαφή: το μηχάνημα είναι ένα και τα e2e tests χτυπούν το
# localhost:8025.
#
# Στην ΠΑΡΑΓΩΓΗ, loopback και μόνο. Το UI δείχνει σε καθαρό κείμενο τον κωδικό
# μιας χρήσης κάθε αγρότη που εγκρίθηκε, και ο SMTP δέχεται οποιοδήποτε auth
# (MP_SMTP_AUTH_ACCEPT_ANY=1) — δηλαδή στο 0.0.0.0 είναι ταυτόχρονα ανοιχτό
# relay και δημόσιο αρχείο κωδικών, ορατό σε ό,τι μοιράζεται το WiFi του
# ΟΠΕΚΕΠΕ. Ο connector δεν το χρειάζεται δημοσιευμένο καθόλου: του μιλά ως
# `mailpit:1025` μέσα από το fabric-public, container σε container.
_mp_publish() {
  if [ "${MODE:-dev}" = prod ]; then
    export MAILPIT_UI_PUBLISH="127.0.0.1:8025:8025"
    export MAILPIT_SMTP_PUBLISH="127.0.0.1:1025:1025"
  else
    export MAILPIT_UI_PUBLISH="8025:8025"
    export MAILPIT_SMTP_PUBLISH="1025:1025"
  fi
}

dc_mailpit() {
  _mp_publish
  docker compose -p mailpit --project-directory "${_MP_DEPLOY_DIR}" \
    --env-file "${_MP_DEPLOY_DIR}/versions.env" -f "${_MP_COMPOSE}" "$@"
}

mailpit_up() {
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    echo "⚠  fabric-public net missing — run ./network.sh up first." >&2
    return 1
  fi
  # shellcheck disable=SC2046  # ένα image ανά γραμμή, χωρίς κενά
  ensureImages $(dc_mailpit config --images 2>/dev/null)
  dc_mailpit up -d
}

mailpit_down() { dc_mailpit down 2>/dev/null; }

# mailpit_running — ακούει ο SMTP; Η πύλη ρωτά ΤΗ ΘΥΡΑ και όχι το docker ps,
# γιατί το ερώτημα είναι «θα παραδοθεί το email», όχι «υπάρχει container».
mailpit_running() {
  docker compose -p mailpit ps --status running --quiet 2>/dev/null | grep -q . || return 1
  (exec 3<>/dev/tcp/127.0.0.1/1025) 2>/dev/null || return 1
  exec 3<&- 3>&-
  return 0
}

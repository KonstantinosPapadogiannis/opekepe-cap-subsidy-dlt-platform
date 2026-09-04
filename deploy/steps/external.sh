#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: external — ΤΑ ΜΗΤΡΩΑ ΤΩΝ ΦΟΡΕΩΝ. Το πρώτο βήμα που σηκώνει υπηρεσίες.
#
#   ΑΑΔΕ       φορολογικό μητρώο + Taxisnet
#   Περιφέρεια κτηματολόγιο
#   Τράπεζα    core banking
#   Υπουργείο  Εθνικό Απόθεμα Δικαιωμάτων
#   ΟΠΕΚΕΠΕ    ΛΠΙΣ + μητρώο εγγραφών
#
# ── ΓΙΑΤΙ ΠΡΩΤΟ ─────────────────────────────────────────────────────────────
#
# Επειδή έτσι είναι στον πραγματικό κόσμο. Η ΑΑΔΕ τηρεί φορολογικό μητρώο επί
# δεκαετίες· η Τράπεζα είχε core banking πριν γεννηθεί το Fabric. Το consortium
# ΕΡΧΕΤΑΙ ΚΑΙ ΣΥΝΔΕΕΤΑΙ σε συστήματα που ήδη δουλεύουν — δεν τα δημιουργεί.
#
# Η απόδειξη ότι ο διαχωρισμός είναι αληθινός βρίσκεται σε αυτό το βήμα: τρέχει
# ΟΛΟΚΛΗΡΟ χωρίς να υπάρχει ούτε ένα peer, ούτε κανάλι, ούτε chaincode. Αν
# κάποτε πάψει να τρέχει μόνο του, ο διαχωρισμός έχει σπάσει.
#
# Το βήμα καλύπτει και τις κοινές υπηρεσίες υποστήριξης (Keycloak, Mailpit,
# monitoring): ένας connector χρειάζεται τον identity provider του πριν
# αυθεντικοποιήσει έστω ένα αίτημα από πύλη.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="each organisation's own registry + database (no Fabric involved)"

step_external_up() {
  local org
  for org in $(step_orgs_with registry); do
    info "── ${org} ──"
    _external_build "${org}"
    # `up -d registry` pulls its database along the depends_on chain, gated on
    # pg_isready. The registry's own healthcheck then gates on /v1/ready, which
    # means "database reachable AND schema applied" — not merely "listening".
    # Η βάση ονομάζεται ΡΗΤΑ: το `config --images registry` επιστρέφει την εικόνα
    # ΤΗΣ registry και μόνο, ενώ το `up -d registry` σηκώνει και την postgres από
    # το depends_on. Ό,τι σηκώνει η γραμμή, το ζητά και η από πάνω.
    ensureServiceImages "${org}" registry db
    dc "${org}" up -d registry
  done
  for org in $(step_orgs_with registry); do
    wait_registry "${org}" 180 || { gate_fail; die "the ${org} registry never became ready"; }
    ok "${org} registry serving at $(registry_url "${org}")"
  done

  _support_up
  ok "the organisations' own systems are up — no consortium exists yet"

  # Load their data too. It belongs to this step for the same reason the services
  # do: it is the organisations' own record of the world, not the consortium's.
  # SEED_COUNT=0 skips it (a machine restoring from a real backup, not a demo).
  [ "${SEED_COUNT:-100}" = "0" ] || step_external_seed "${SEED_COUNT:-100}"
}

step_external_gate() {
  local org
  for org in $(step_orgs_with registry); do
    wait_registry "${org}" 3 || return 1
  done
  # Ο SMTP είναι μέρος του αποτελέσματος αυτού του βήματος, όχι βοήθημα: χωρίς
  # αυτόν κανένας αγρότης δεν παίρνει τον κωδικό του. Ελέγχεται μόνο εκεί όπου
  # ζει (ο orchestrator), για τον ίδιο λόγο που ελέγχεται εκεί και η CA αγροτών.
  if [ "${MODE}" = prod ] && hosts_farmers_ca; then
    mailpit_running || return 1
  fi
  return 0
}

step_external_down() {
  local org
  for org in $(step_orgs_with registry); do
    dc "${org}" stop 2>/dev/null || true
  done
  _support_down
  ok "external systems stopped"
}

# _external_build <org> — build this org's registry image from external/.
#
# The build CONTEXT is external/, never the repository root. That is not tidiness:
# a repo-root context would tar deploy/organizations/ (every private key on this
# machine) and deploy/org/secrets/ into an image layer.
_external_build() {
  local org="$1" dir
  dir="$(_registry_dir "${org}")" || return 0
  ensureBaseImages "${ROOT_DIR}/external/${dir}/Dockerfile"
  docker build --network=host -q -t "opekepe-hlf-registry-${org}:latest" \
    -f "${ROOT_DIR}/external/${dir}/Dockerfile" "${ROOT_DIR}/external" >/dev/null \
    || die "could not build the ${org} registry image"
}

# _registry_dir <org> — which external/ binary is this org's registry?
# Read from the org's own compose file so there is exactly one place that says so.
_registry_dir() {
  local f="${DEPLOY_DIR}/compose/$1/registry.yaml"
  [ -f "${f}" ] || return 1
  sed -n 's|^[[:space:]]*dockerfile:[[:space:]]*\([^/]*\)/Dockerfile[[:space:]]*$|\1|p' "${f}" | head -1
}

# _support_up — Keycloak, Mailpit, monitoring.
#
# Not owned by any organisation, but they belong to this step: a connector cannot
# authenticate a portal request without its identity provider. In prod each org
# runs its own Keycloak inside its compose project (merged by lib/compose.sh), and
# monitoring is not deployed at all — so those two are dev-only concerns.
#
# ── ΤΟ MAILPIT ΟΜΩΣ ΟΧΙ ──────────────────────────────────────────────────────
#
# Αυτή η συνάρτηση έκανε `return 0` σε ΟΛΟ το prod, με σχόλιο που έλεγε «στο prod
# δεν υπάρχει Mailpit». Δεν ίσχυε: το org.sh το σήκωνε στον orchestrator, με το
# σκεπτικό γραμμένο δίπλα του, και το env/prod/opekepe.env δηλώνει SMTP_HOST=
# mailpit. Δύο entry points, δύο διαφορετικές απαντήσεις — και όποιος ακολούθησε
# τον οδηγό του ctl δεν απέκτησε ποτέ SMTP.
#
# Το κόστος δεν φαινόταν πουθενά: ο αγρότης εγκρίνεται on-chain, το email με τον
# ΜΟΝΑΔΙΚΟ κωδικό εγγραφής του αποτυγχάνει, ο connector το γράφει Warn, και η
# εγγραφή μοιάζει επιτυχημένη ενώ ο άνθρωπος δεν μπορεί να μπει ποτέ.
_support_up() {
  if [ "${MODE}" = prod ]; then
    hosts_farmers_ca || return 0     # μόνο ο orchestrator στέλνει email σε αγρότες
    mailpit_up >/dev/null 2>&1 || { warn "mailpit did not start — farmers will never receive their enrolment code"; return 0; }
    ok "mailpit up (SMTP mailpit:1025 · UI 127.0.0.1:8025)"
    return 0
  fi
  keycloak_up >/dev/null 2>&1 || warn "keycloak did not start — logins will fail"
  if keycloak_wait_ready; then ok "keycloak ready (realms loaded)"
  else warn "keycloak not ready in ${KEYCLOAK_READY_TIMEOUT}s — connectors will retry discovery"; fi
  mailpit_up    >/dev/null 2>&1 && ok "mailpit up (SMTP mailpit:1025 · UI :8025)" || true
  monitoring_up >/dev/null 2>&1 && ok "monitoring up (Prometheus :9090 · Grafana :3000)" || true
}

_support_down() {
  [ "${MODE}" = prod ] && return 0
  monitoring_down >/dev/null 2>&1 || true
  mailpit_down    >/dev/null 2>&1 || true
  keycloak_down   >/dev/null 2>&1 || true
}

# ══════════════════════════════════════════════════════════════════════════════
# SEEDING THE REGISTRIES — owned by THIS step, because the data is.
#
# This used to live in a separate seed-all.sh that knew the phase split itself
# and was called by two different steps with two different flags. That made the
# answer to "which data belongs to which step" exist in two places, and two
# places is one too many: they drift, and the one that drifts is the one nobody
# is reading at the time.
#
# The data here is the organisations' OWN. The ΑΑΔΕ knew about these taxpayers
# before the consortium existed, and the path proves it: straight to /v1 with the
# service token — no connector, no Fabric, no Keycloak anywhere in the call.
# ══════════════════════════════════════════════════════════════════════════════

# _registry_token <org> — the service token from that org's rendered env.
_registry_token() {
  local f="${DEPLOY_DIR}/env/${MODE}/$1.env"
  [ -f "${f}" ] && sed -n 's/^REGISTRY_TOKEN=//p' "${f}" | tail -1 | sed "s/^'//; s/'$//"
}

# _reg_if_ready <label> <org> — the registry URL if this host can seed it, else "".
# Both generators skip a target whose URL is empty, so this one answer decides the
# scope of the whole seeding phase.
#
# ── ΓΙΑΤΙ Ο ΕΛΕΓΧΟΣ ΙΔΙΟΚΤΗΣΙΑΣ ΕΙΝΑΙ ΠΡΩΤΟΣ ────────────────────────────────
#
# Το μητρώο ενός φορέα είναι ΔΙΚΟ ΤΟΥ και ζει στο ΔΙΚΟ ΤΟΥ μηχάνημα. Στην
# παραγωγή όμως το registry_url() επιστρέφει πάντα 127.0.0.1:8100 (κάθε μηχάνημα
# ρωτά τον εαυτό του), και το _registry_token διαβάζει env/prod/<org>.env — που
# για ΑΛΛΟΝ φορέα δεν υπάρχει εδώ. Οπότε ένα `ctl up external` στον ΟΠΕΚΕΠΕ
# έστελνε τα φορολογικά μητρώα της ΑΑΔΕ στο ΔΙΚΟ ΤΟΥ registry, με κενό token:
#
#     [302/302] 900002011 tax-record FAIL (401): invalid service token
#
# 302 αποτυχίες που έμοιαζαν με πρόβλημα δικαιωμάτων, ενώ ήταν λάθος παραλήπτης.
# Και αν ποτέ το token ΤΑΙΡΙΑΖΕ, το λάθος θα ήταν σιωπηλό και χειρότερο: τα
# φορολογικά της ΑΑΔΕ γραμμένα στο ΛΠΙΣ του ΟΠΕΚΕΠΕ.
#
# Στο dev όλοι οι φορείς είναι αυτού του host, οπότε δεν αλλάζει τίποτα εκεί.
_reg_if_ready() {
  local label="$1" org="$2" url
  if ! step_orgs_with registry | grep -qx "${org}"; then
    info "το μητρώο ${label} σπέρνεται στο μηχάνημα του φορέα του — όχι εδώ" >&2
    echo ""; return 0
  fi
  url="$(registry_url "${org}")"
  if curl -fsS --connect-timeout 3 "${url}/v1/ready" >/dev/null 2>&1; then echo "${url}"
  else warn "the ${label} registry is not answering at ${url} — skipping it"; echo ""; fi
}

# ── ΓΙΑΤΙ ΚΑΘΕ ΓΕΝΝΗΤΡΙΑ ΚΑΛΕΙΤΑΙ ΜΕ `|| rc=` ΚΑΙ ΟΧΙ ΣΚΕΤΗ ─────────────────
#
# Και οι δύο γεννήτριες τελειώνουν με αριθμητικό status — `(( ok > 0 && fail == 0 ))`
# — δηλαδή γυρίζουν 1 όταν έστω μία εγγραφή απέτυχε. Το ctl τρέχει με `set -e`.
# Άρα μια σκέτη κλήση ΔΕΝ «απέτυχε και συνέχισε»: σκότωνε ΟΛΟΚΛΗΡΟ το ctl στη
# μέση του βήματος, και ό,τι ακολουθούσε δεν έτρεχε ποτέ.
#
# Αυτό ακριβώς είχε συμβεί σε ΚΑΘΕ μηχάνημα: η σπορά πολιτών χτυπούσε λάθος
# μητρώο (βλ. _reg_if_ready), γύριζε 302 αποτυχίες, το ctl πέθαινε — και η
# _seed_registries, που σπέρνει ΓΗ, ΛΠΙΣ, ΤΡΑΠΕΖΑ και ΕΘΝΙΚΟ ΑΠΟΘΕΜΑ, δεν
# καλέστηκε ποτέ. Κανένα μήνυμα: η τελευταία γραμμή ήταν «✓ credentials → …»,
# που διαβάζεται ως επιτυχία. Και το `status` έμενε ✓ external, γιατί η πύλη
# ρωτά «απαντά το μητρώο;» και όχι «έχει μέσα δεδομένα;».
#
# Οι δύο γεννήτριες είναι ΑΝΕΞΑΡΤΗΤΕΣ, οπότε τρέχουν και οι δύο και ο απολογισμός
# δίνεται στο τέλος: ο χειριστής βλέπει ΟΛΑ όσα χάλασαν σε ένα πέρασμα.
step_external_seed() {
  local count="${1:-100}" org failed=""
  for org in $(step_orgs_with registry); do
    wait_registry "${org}" 60 || { gate_fail; die "the ${org} registry is not serving — cannot seed it"; }
  done

  _seed_clean
  _seed_citizens   "${count}" || failed="${failed} πολίτες(ΑΑΔΕ)"
  _seed_registries "${count}" || failed="${failed} μητρώα(γη/ΛΠΙΣ/τράπεζα/απόθεμα)"
  echo ""
  [ -z "${failed}" ] || { gate_fail; die "η σπορά απέτυχε:${failed} — δες τα FAIL παραπάνω (κωδικός HTTP: 401 λάθος token · 404 λάθος διαδρομή · 000 δεν απάντησε)"; }
  ok "the organisations' registries hold ${count} citizens — and no consortium exists yet"
}

# _seed_clean — empty the generator-owned tables before re-seeding.
#
# Without this a re-seed leaves a MIXTURE of the previous ΑΦΜ set and the current
# one, because every write is an upsert keyed by ΑΦΜ: nothing removes the rows the
# new run no longer generates. That is the seed-drift that makes a "clean" demo
# contain farmers from three generations of test data. Opt out with SEED_CLEAN=0.
_seed_clean() {
  [ "${SEED_CLEAN:-1}" = "0" ] && { warn "SEED_CLEAN=0 — upsert only, leftovers stay"; return 0; }
  local org tables t c u d
  section "Clearing the generator-owned tables"
  for org in $(step_orgs_with registry); do
    case "${org}" in
      aade)     tables="taxisnet_accounts tax_records" ;;
      regional) tables="land_parcels land_holdings" ;;
      opekepe)  tables="lpis_holdings registration_requests" ;;
      bank)     tables="bank_accounts" ;;
      ministry) tables="national_reserve" ;;
      *) continue ;;
    esac
    c="$(docker ps -q --filter "label=com.docker.compose.project=${org}" --filter "label=com.docker.compose.service=db" | head -1)"
    [ -n "${c}" ] || { warn "  ${org}: database not running — skipped"; continue; }
    u="$(docker exec "${c}" printenv POSTGRES_USER 2>/dev/null || echo opekepe)"
    d="$(docker exec "${c}" printenv POSTGRES_DB   2>/dev/null || echo "${org}")"
    for t in ${tables}; do
      docker exec "${c}" psql -U "${u}" -d "${d}" -c "TRUNCATE TABLE ${t} RESTART IDENTITY CASCADE;" >/dev/null 2>&1         && info "  ${org}: ${t}" || true
    done
  done
  ok "a re-seed will now produce EXACTLY the current set"
}

# _seed_citizens — the ΑΑΔΕ's tax register and Taxisnet accounts.
_seed_citizens() {
  local count="$1" url
  url="$(_reg_if_ready 'ΑΑΔΕ' aade)"; [ -n "${url}" ] || return 0
  section "ΑΑΔΕ · ${count} πολίτες (ΑΦΜ + φορολογικό + κωδικός Taxisnet)"
  local rc=0
  AADE_TOKEN="$(_registry_token aade)"   TAX_PATH=/v1/tax/records TAXISNET_PATH=/v1/taxisnet/accounts     "${DEPLOY_DIR}/gen/citizens.sh"       --count "${count}" --aade-url "${url}"       --creds-file "${DEPLOY_DIR}/.taxisnet-citizens" || rc=$?
  [ -f "${DEPLOY_DIR}/.taxisnet-citizens" ] && chmod 600 "${DEPLOY_DIR}/.taxisnet-citizens"
  [ "${rc}" -eq 0 ] || error "η σπορά πολιτών της ΑΑΔΕ απέτυχε (${rc})"
  return "${rc}"
}

# _seed_registries — land, ΛΠΙΣ, bank accounts, national reserve.
#
# The SAME deterministic seed as the citizens above, so the ΑΦΜ sets match across
# authorities — which is what makes a farmer's end-to-end flow work at all.
_seed_registries() {
  local count="$1" regional opekepe ministry bank
  regional="$(_reg_if_ready 'Περιφέρειας' regional)"
  opekepe="$(_reg_if_ready  'ΛΠΙΣ'        opekepe)"
  ministry="$(_reg_if_ready 'Αποθέματος'  ministry)"
  bank="$(_reg_if_ready     'Τράπεζας'    bank)"
  [ -n "${regional}${opekepe}${ministry}${bank}" ] || { warn "no registry answered — nothing seeded"; return 0; }

  section "Μητρώα · γη · ΛΠΙΣ · τράπεζα · Εθνικό Απόθεμα (ίδιοι ${count} πολίτες)"
  local rc=0
  REGIONAL_TOKEN="$(_registry_token regional)" OPEKEPE_TOKEN="$(_registry_token opekepe)"   BANK_TOKEN="$(_registry_token bank)"         MINISTRY_TOKEN="$(_registry_token ministry)"   REGIONAL_PATH=/v1/land/parcels LPIS_PATH=/v1/lpis BANK_PATH=/v1/accounts   MINISTRY_PATH="/v1/reserve/${KAP_PERIOD:-2023-2027}"     "${DEPLOY_DIR}/gen/registries.sh"       --count "${count}" --kap-period "${KAP_PERIOD:-2023-2027}"       --regional-url "${regional}" --opekepe-url "${opekepe}"       --bank-url "${bank}" --ministry-url "${ministry}"       --scenarios-file "${DEPLOY_DIR}/.showcase-scenarios" || rc=$?
  [ -f "${DEPLOY_DIR}/.showcase-scenarios" ] && chmod 600 "${DEPLOY_DIR}/.showcase-scenarios"
  [ "${rc}" -eq 0 ] || error "η σπορά των μητρώων απέτυχε (${rc})"
  return "${rc}"
}

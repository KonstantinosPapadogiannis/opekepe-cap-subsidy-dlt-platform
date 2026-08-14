#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# compose.sh — Η ΜΙΑ ΚΑΙ ΜΟΝΗ κλήση του docker compose. Mode-aware.
#
# Πριν από αυτό το αρχείο υπήρχαν ΤΕΣΣΕΡΙΣ παραλλαγές της ίδιας κλήσης, σε τρία
# διαφορετικά scripts: dc_net/dc_org (network.sh), dc_be/dc_reg/dc_front
# (run-stack.sh), compose()/composeFarmers() (org.sh). Καθεμιά ήξερε λίγο
# διαφορετικά πράγματα για env-files, profiles και σειρά merge — και όποτε
# προστέθηκε ένα αρχείο compose, κάποια από τις τέσσερις το έμαθε και κάποια όχι.
# Αυτό ακριβώς είχε ήδη συμβεί μία φορά (database.yaml: το dev το πήρε, το prod
# όχι, και κάθε backend στην παραγωγή ξεκινούσε χωρίς τη βάση του).
#
# Εδώ υπάρχει ΜΙΑ υλοποίηση. Το mode αλλάζει ΜΟΝΟ τρία πράγματα:
#   · ποιο env αρχείο διαβάζεται            env/<mode>/<org>.env
#   · αν μπαίνει ο χάρτης ονομάτων          env/prod/<org>.hosts.yaml (prod μόνο)
#   · ποια profiles ενεργοποιούνται          keycloak/farmer-local (prod μόνο)
#
# Ό,τι άλλο —ποια yaml, με ποια σειρά— είναι ΙΔΙΟ, γιατί είναι το ίδιο σύστημα.
# ═══════════════════════════════════════════════════════════════════════════════

# _envFileFor <org> — the rendered env for this org in the current mode.
_envFileFor() { echo "${DEPLOY_DIR}/env/${MODE}/$1.env"; }

# ─── ΠΟΙΟΣ ΤΡΕΧΕΙ ΤΟΝ CONNECTOR ───────────────────────────────────────────────
#
# Ο connector διαβάζει το ιδιωτικό κλειδί του backend@<org> από ένα keystore που
# είναι —σωστά— 0700 και ανήκει στον ΧΕΙΡΙΣΤΗ που έτρεξε το org.sh (το
# steps/identity.sh::_assert_crypto_writable το επιβάλλει κιόλας). Τα Dockerfile
# όμως φτιάχνουν έναν χρήστη με ΚΑΡΦΩΤΟ uid 1000. Οπότε ο connector ξεκινούσε
# μόνο εκεί όπου ο λογαριασμός του χειριστή ΤΥΧΑΙΝΕ να είναι ο 1000 — δηλαδή στα
# πέντε από τα έξι μηχανήματα, κατά σύμπτωση. Στο έκτο:
#
#     panic: private key not found for backend@regional:
#       open /network/organizations/.../keystore: permission denied
#
# Και επειδή το compose δηλώνει `restart: unless-stopped`, ο κύκλος πανικού →
# επανεκκίνησης κρατούσε το container ζωντανό-και-άχρηστο για πάντα: το βήμα
# `connectors` περίμενε 180 δευτερόλεπτα κάτι που δεν επρόκειτο να συμβεί.
#
# Η ταυτότητα με την οποία τρέχει ο connector ΠΡΕΠΕΙ να είναι αυτή που κατέχει το
# υλικό που του δίνουμε — και αυτή είναι ιδιότητα ΤΟΥ ΜΗΧΑΝΗΜΑΤΟΣ, όχι της
# εικόνας. Άρα υπολογίζεται εδώ, μία φορά, και τα compose αρχεία τη διαβάζουν.
# Το `:-` κρατά τη συμπεριφορά για όποιον καλέσει docker compose με το χέρι.
export CRYPTO_UID="${CRYPTO_UID:-$(id -u)}"
export CRYPTO_GID="${CRYPTO_GID:-$(id -g)}"

# dc <org> [args…] — run docker compose for ONE ORGANISATION'S WHOLE PROJECT.
#
#   dc aade up -d registry        the org's registry (and its db, via depends_on)
#   dc aade up -d peer0           the org's peer
#   dc bank logs -f backend       one service's logs
#
# ── ΓΙΑΤΙ ΠΑΝΤΑ ΟΛΑ ΤΑ ΑΡΧΕΙΑ, ΚΑΙ ΕΠΙΛΟΓΗ ΜΕ ΟΝΟΜΑ ΥΠΗΡΕΣΙΑΣ ───────────────
#
# Ένας οργανισμός είναι ΕΝΑ compose project. Αν του δώσεις υποσύνολο των αρχείων
# του, το compose νομίζει ότι οι υπόλοιπες υπηρεσίες είναι ΟΡΦΑΝΕΣ — το λέει σε
# κάθε κλήση, και με ένα `--remove-orphans` κάπου στη διαδρομή ΤΙΣ ΣΒΗΝΕΙ. Αυτό
# ακριβώς είχε ήδη συμβεί μία φορά με τον κόμβο IPFS.
#
# Άρα: πάντα ολόκληρο το project, και επιλογή με ΟΝΟΜΑ ΥΠΗΡΕΣΙΑΣ. Έτσι το compose
# ξέρει πάντα το πλήρες σύνολο, τα depends_on λύνονται σωστά, και το «τι σηκώνω
# τώρα» το λέει ο caller — που είναι και ο μόνος που το ξέρει.
dc() {
  local org="$1"; shift
  local envs=(--env-file "${DEPLOY_DIR}/versions.env" --env-file "$(_envFileFor "${org}")")

  # The chaincode package ids, once they exist. Fed as the LAST --env-file so the
  # CCaaS services get their real id instead of the ':pending' placeholder the
  # compose files fall back to. (In prod these must NOT be written into the org's
  # own env file: docker compose lets the shell environment win over --env-file,
  # so a stale placeholder exported by `set -a` would outrank the real one.)
  local pkg="${DEPLOY_DIR}/exchange/chaincode/package-ids.env"
  [ -f "${pkg}" ] && envs+=(--env-file "${pkg}")

  local fs=() f
  while IFS= read -r f; do [ -n "${f}" ] && fs+=(-f "${f}"); done < <(org_compose_files "${org}" "${MODE}")
  [ ${#fs[@]} -gt 0 ] || return 0    # nothing defined for this org

  local profiles="${COMPOSE_PROFILES:-}"
  [ "${MODE}" = prod ] && profiles="${profiles:-keycloak}"

  # The farmer portal is behind a profile because in PRODUCTION it belongs on the
  # Oracle satellite, not on the orchestrator's own machine. The switch is the
  # presence of its publish spec — an operator who wants a local copy sets it.
  #
  # That test used to sit inside `if MODE = prod`, so in dev the profile was
  # never enabled and the citizen-facing portal simply did not exist — while
  # env/dev/opekepe.env had said PORTAL_PUBLISH_FARMER=8181:80 all along. The
  # switch belongs to the VARIABLE, not to the mode; reading it in one mode only
  # is how a setting comes to mean two different things.
  if [ -n "${PORTAL_PUBLISH_FARMER:-}" ] || grep -q '^PORTAL_PUBLISH_FARMER=' "$(_envFileFor "${org}")" 2>/dev/null; then
    profiles="${profiles:+${profiles},}farmer-local"
  fi

  # ── ΣΥΝΘΕΤΟΝΤΑΣ ΕΝΑ ΕΡΓΟ ΠΟΥ ΔΕΝ ΕΙΝΑΙ ΑΥΤΟΥ ΤΟΥ ΜΗΧΑΝΗΜΑΤΟΣ ─────────────────
  #
  # Στην παραγωγή το ctl κάνει ήδη `source env/prod/<ΕΓΩ>.env` κάτω από `set -a`,
  # δηλαδή έχει ΕΞΑΓΕΙ τα CA_PUBLISH / CRYPTO_DIR / … του ΔΙΚΟΥ ΤΟΥ φορέα. Και το
  # docker compose αφήνει το περιβάλλον του shell να ΝΙΚΗΣΕΙ το --env-file.
  #
  # Άρα ένα `dc farmers` — το συστεγασμένο CA των αγροτών, που είναι ΞΕΧΩΡΙΣΤΟ
  # compose project με δικό του env — έπαιρνε το CA_PUBLISH του ΟΠΕΚΕΠΕ
  # (127.0.0.1:7054) αντί για το δικό του (127.0.0.1:7154) και διεκδικούσε τη
  # θύρα από το CA που μόλις είχε σηκωθεί:
  #
  #     Bind for 127.0.0.1:7054 failed: port is already allocated
  #
  # Το org.sh::composeFarmers είχε ήδη ακριβώς αυτή τη θεραπεία, με το ίδιο
  # σκεπτικό γραμμένο δίπλα του· δεν είχε μεταφερθεί εδώ, που είναι ο δρόμος του
  # ctl. Ίδια κλάση με το ':pending' των package IDs (σχόλιο παραπάνω): όποτε το
  # shell env και το --env-file λένε διαφορετικά πράγματα, κερδίζει το shell.
  #
  # Το ξανα-source γίνεται ΜΟΝΟ όταν χρειάζεται — σε prod και για ΑΛΛΟ φορέα από
  # αυτόν του μηχανήματος. Στο dev το ctl δεν εξάγει τίποτα, οπότε δεν υπάρχει τι
  # να νικήσει και δεν αγγίζουμε τη διαδρομή που ήδη δουλεύει.
  if [ "${MODE}" = prod ] && [ -n "${ORG:-}" ] && [ "${org}" != "${ORG}" ]; then
    (
      set -a
      # shellcheck disable=SC1091
      source "${DEPLOY_DIR}/versions.env"
      # shellcheck disable=SC1090
      [ -f "$(_envFileFor "${org}")" ] && source "$(_envFileFor "${org}")"
      set +a
      COMPOSE_PROFILES="${profiles}" \
        docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" "${envs[@]}" "${fs[@]}" "$@"
    )
    return $?
  fi

  COMPOSE_PROFILES="${profiles}" \
    docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" "${envs[@]}" "${fs[@]}" "$@"
}

# dc_net / dc_org — compatibility aliases.
#
# lib/observability.sh and lib/farmer.sh were written against the dev driver's
# own compose helpers. Aliasing them onto the single mode-aware `dc` keeps those
# libraries working in BOTH modes without leaving a second compose implementation
# alive to drift — which is the failure this file exists to prevent.
dc_net() { local org="$1"; shift; dc "${org}" "$@"; }
dc_org() { local org="$1"; shift; dc "${org}" "$@"; }

# has_service <org> <service> — is this service part of the org's project?
# Lets a step ask "does this org have an ipfs node?" without hardcoding a list.
has_service() {
  local org="$1" svc="$2" f
  while IFS= read -r f; do
    [ -n "${f}" ] && grep -qE "^  ${svc}:" "${f}" && return 0
  done < <(org_compose_files "${org}" "${MODE}")
  return 1
}

# ─── which orgs does this host answer for? ────────────────────────────────────
#
# THE one mode branch that the steps themselves need. Everything else in a step is
# identical between dev and prod, which is the point: the same code path that is
# exercised a hundred times on a laptop is the one that runs on six machines.
#
#   dev  — every org in topology.conf lives on this host
#   prod — exactly one, identified by the single env/prod/<org>.env present
step_orgs() {
  if [ "${MODE}" = prod ]; then
    echo "${ORG:-$(prod_this_org)}"
  else
    topo_orgs
  fi
}

# identity_orgs — the orgs whose identities THIS host mints.
#
# step_orgs, plus the citizen org when this host is the one hosting it. In dev
# topology.conf already lists farmers, so this adds nothing; in prod it is the
# difference between a channel config that can be assembled and one that cannot.
identity_orgs() {
  step_orgs
  if hosts_farmers_ca && ! step_orgs | grep -qx farmers; then echo farmers; fi
}

# hosts_farmers_ca — does this host run ca.farmers?
#
# FarmersMSP has no machine of its own (topology gives it 10.10.0.70, an address
# no node owns). The ORCHESTRATOR hosts it, because ΟΠΕΚΕΠΕ is the authority that
# registers farmers; its connector reaches ca.farmers over the shared
# fabric-public network, with no published port and no /etc/hosts entry.
hosts_farmers_ca() {
  [ "${MODE}" != prod ] && return 0
  topo_is_orch "$(step_orgs)"
}

# step_orgs_with <what> — the subset of this host's orgs that actually have <what>.
#   registry   an external registry service (euobserver has none: it is an auditor)
#   peer       a Fabric peer (citizen orgs are CA-only)
#   orderer    a SmartBFT consenter
#   portal     a web front door
#   chaincode  runs the contracts (observers and citizens do not)
step_orgs_with() {
  local what="$1" org
  for org in $(step_orgs); do
    case "${what}" in
      registry)  [ -f "${DEPLOY_DIR}/compose/${org}/registry.yaml" ] || continue ;;
      peer)      topo_is_citizen "${org}" && continue ;;
      orderer)   topo_has_orderer "${org}" || continue ;;
      portal)    [ -f "${DEPLOY_DIR}/compose/${org}/frontend.yaml" ] || continue ;;
      chaincode)
        topo_is_citizen "${org}" && continue
        [ "$(topo_role "${org}")" = observer ] && continue
        ;;
      *) die "unknown capability '${what}'" ;;
    esac
    echo "${org}"
  done
}

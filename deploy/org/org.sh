#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# org.sh — PROD lifecycle for ONE organisation, run on that org's own VM (MODE=prod).
#
# Each consortium member runs THIS on its own VM in isolation. It owns only this
# org's crypto, containers and channel-join; it never touches another org's private
# material. Uses the SAME per-org compose recipes as dev (compose/<org>/{network,
# backend,frontend}.yaml) — only the rendered env/prod/<org>.env differs (publishes
# bound to this VM's IP at role-standard ports; TLS overlay instead of the HTTP one).
#
# SELF-DEPLOYABLE (same model as infra/wg/): this machine holds the whole repo
# (git clone) and builds its own images — nothing is SSH-pushed to it from a
# central laptop. Public artifacts (MSP bundles, genesis, chaincode packages)
# travel over the mesh through org/exchange.sh; everything else is built here.
#
# Typical order (on each org's machine, mesh already up — infra/wg/join-mesh.sh):
#   ./org.sh init <org>    render env/prod/<org>.env + secrets + portal TLS + hosts
#   ./org.sh hosts         install the consortium /etc/hosts fragment (needs sudo)
#   ./org.sh sparse        drop the other orgs' code from this checkout
#   ./deploy/ctl up        THE BRING-UP — every step, in order, each gated
#   ./deploy/ctl status    where am I?
#
# The bring-up moved to ./deploy/ctl, which runs the SAME named steps the dev
# host runs (external → identity → ordering → ledger → contracts → connectors →
# portals → seed). enroll/genesis/join/up still work and forward to it; the cc-*
# commands do NOT — they are the lifecycle's four articulations, one at a time.
# What stays here is what only THIS machine can do: render its own env and
# secrets, install its own hosts map, prune its own checkout, build its images.
#
# Between enroll and up the consortium has to exchange public material — see
# org/exchange.sh (hub-up · collect · publish · pull).
#
# Ο κύκλος ζωής του chaincode, όταν χρειάζεται άρθρωση-άρθρωση αντί για ένα βήμα:
#   [orch]  ./org.sh cc-package    build · package · publish IDs  (ΜΟΝΟ ο orchestrator)
#   [όλοι]  ./org.sh cc-install    το πακέτο στο δικό σου peer
#   [όλοι]  ./org.sh cc-approve    η δική σου υπογραφή στον ορισμό
#   [orch]  ./org.sh cc-commit     ο ορισμός ενεργός στο κανάλι (μία φορά)
#           ./org.sh cc-status     installed vs approved vs committed
#   ./org.sh cc-deploy = cc-install + cc-approve, και σηκώνει τα CCaaS containers.
#   ./org.sh contracts = και τα τέσσερα ως ένα βήμα (== ./deploy/ctl up contracts).
#
# Management:  ./org.sh status | logs [-f|--tail N] <svc> | down [--clean] | restart [svc]
#              ./org.sh diploma-sync — pin on the replica machine every diploma
#              this node already holds (catch-up after any window where the two
#              Kubo nodes were apart; uploads replicate by themselves).
#   sudo ./org.sh autostart   το stack ανεβαίνει μόνο του σε κάθε boot (systemd unit)
#        ./org.sh autostart status | sudo ./org.sh autostart remove
#              ./org.sh reset — wipe derived state (crypto/bundles/genesis) so the
#              machine can be initialised cleanly; needed once on a machine that
#              previously ran the dev stack.
#              ./org.sh sparse [org] — drop the other orgs' backends/portals from
#              this checkout (see docs/22).
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=prod

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"; export DEPLOY_DIR   # deploy/
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
export FABRIC_CFG_PATH="${DEPLOY_DIR}"

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"

SECRETS_DIR="${SCRIPT_DIR}/secrets"

# ─── root guard ───────────────────────────────────────────────────────────────
# Only `hosts` touches a root-owned file (/etc/hosts). Every other command writes
# into the repo — env/prod/<org>.env, org/secrets/*, deploy/tls/, organizations/ —
# and those must belong to the operator. Run under sudo once and the next
# non-sudo command cannot even read its own 0600 env file, which surfaces as a
# baffling "no env/prod/*.env" on a machine that plainly has one.
#
# If docker here needs root, the fix is `sudo usermod -aG docker $USER` (log out
# and back in), not sudo on this script. OPEKEPE_ALLOW_ROOT=1 overrides for the
# rare machine where that is genuinely impossible.
_guardRoot() {
  [ "${EUID:-$(id -u)}" -eq 0 ] || return 0
  # 'hosts' γράφει στο /etc/hosts και 'autostart' στο /etc/systemd/system — τα δύο
  # μόνα που ακουμπούν το σύστημα αντί για το repo. Το unit που εγκαθιστά το
  # autostart τρέχει ΤΟΝ ΙΔΙΟ κανόνα: User=<κάτοχος του repo>, ποτέ root.
  { [ "$1" = hosts ] || [ "$1" = autostart ]; } && return 0
  if [ "${OPEKEPE_ALLOW_ROOT:-0}" = 1 ]; then
    warn "running '$1' as root (OPEKEPE_ALLOW_ROOT=1) — every file it writes will be root-owned"
    return 0
  fi
  error "Do not run './org.sh $1' with sudo."
  error "Only 'hosts' needs root; everything else writes into the repo and must"
  error "stay owned by you, or later non-sudo commands cannot read it back."
  error "If docker needs root here:  sudo usermod -aG docker \$USER  (then re-login)"
  die "refusing to run as root"
}

# Fabric binaries on PATH — ΜΙΑ υλοποίηση, στο utils.sh, κοινή με το ctl.
#
# Ήταν αντιγραμμένος βρόχος εδώ, και η αντιγραφή δεν ήταν αθώα: το ctl ήξερε
# μόνο το fabric-samples/bin, αυτό εδώ και τις τρεις διαδρομές. Σε μηχάνημα
# παραγωγής (όπου το install-fabric.sh αφήνει bin/ στη ρίζα) το org.sh έβρισκε
# τα binaries και το ctl δήλωνε ότι λείπουν — για το ίδιο μηχάνημα.
ensureFabricPath

# ─── env / compose helpers ────────────────────────────────────────────────────
_envFile() { echo "${DEPLOY_DIR}/env/prod/${1}.env"; }

_load_env() {
  local f; f="$(_envFile "${ORG:-}")"
  [ -n "${ORG:-}" ] && [ -f "${f}" ] || _resolveOrgEnv
}

# _resolveOrgEnv — identify this machine's org (utils.sh::prod_this_org, shared
# with exchange.sh so the two can never disagree) and source its env.
#
# The package-ids overlay is NOT optional decoration. Sourcing under `set -a`
# exports every name in the org env — including the `…:pending` package-ID
# placeholders — and docker compose lets the shell environment win over
# --env-file (same trap documented in composeFarmers below). So the real IDs
# handed out by cc-package lost to the placeholder, every CCaaS container came
# up as `<name>_1.0:pending`, and the peer refused its own chaincode with
# "will not accept external chaincode connection … :pending" — surfacing as
# queries that hang until the gateway times out, on a channel where the
# definitions are committed and everything else looks healthy.
#
# Overlaying the file HERE, inside the same `set -a`, puts the real IDs in the
# shell where they outrank the placeholder. Absent (before cc-package) the
# compose files' own `:-…:pending` default still applies.
_resolveOrgEnv() {
  local org; org="$(prod_this_org)"
  set -a; # shellcheck disable=SC1090
  source "$(_envFile "${org}")"
  local pkg="${DEPLOY_DIR}/exchange/chaincode/package-ids.env"
  # shellcheck disable=SC1090
  [ -f "${pkg}" ] && source "${pkg}"
  set +a
}

# compose() — this org's full stack, prod recipe set + keycloak profile.
# --project-directory pins DEPLOY_DIR so every relative path (./organizations,
# ./mock-data, ../backends, ../frontends, ./tls, ./keycloak) resolves the same as
# the lib scripts. The recipe list comes from utils.sh::org_compose_files, shared
# with the dev driver so the two modes cannot drift apart again.
compose() {
  local envs=(--env-file "${DEPLOY_DIR}/versions.env" --env-file "$(_envFile "${ORG}")")
  local pkg="${DEPLOY_DIR}/exchange/chaincode/package-ids.env"
  [ -f "${pkg}" ] && envs+=(--env-file "${pkg}")

  local fs=() f
  while IFS= read -r f; do fs+=(-f "${f}"); done < <(org_compose_files "${ORG}" prod)

  # The farmer portal is profile-gated: in production it belongs on the Oracle
  # satellite, not on the orchestrator (see cmd_init). Its env variables exist only
  # when the operator asked for the local demo copy, so that presence IS the switch.
  local profiles="${COMPOSE_PROFILES:-keycloak}"
  [ -n "${PORTAL_PUBLISH_FARMER:-}" ] && profiles="${profiles},farmer-local"

  COMPOSE_PROFILES="${profiles}" \
    docker compose -p "${ORG}" --project-directory "${DEPLOY_DIR}" "${envs[@]}" "${fs[@]}" "$@"
}

# composeFarmers() — FarmersMSP is role=citizen: a CA and nothing else, and it has
# no machine of its own in the mesh (topology gives it 10.10.0.70, an address no
# node owns). The orchestrator hosts it, because OPEKEPE is the authority that
# registers farmers; its backend reaches ca.farmers over the shared fabric-public
# network, so no /etc/hosts entry and no published port are involved.
composeFarmers() {
  local fs=() f
  while IFS= read -r f; do fs+=(-f "${f}"); done < <(org_compose_files farmers prod)
  # Sourced in a SUBSHELL rather than passed as --env-file: by then _load_env has
  # already exported this org's own CA_PUBLISH/CRYPTO_DIR/… into the environment,
  # and docker compose lets the shell environment win over --env-file. The farmers
  # CA would then inherit the orchestrator's publish spec and fight it for port
  # 7054. Re-sourcing inside the subshell makes farmers' own values the ones in
  # scope, whichever way compose resolves them.
  (
    set -a
    # shellcheck disable=SC1091
    source "${DEPLOY_DIR}/versions.env"
    # shellcheck disable=SC1090
    source "$(_envFile farmers)"
    set +a
    docker compose -p farmers --project-directory "${DEPLOY_DIR}" "${fs[@]}" "$@"
  )
}

# composeMailpit() — the SMTP sink the OPEKEPE backend delivers farmer emails to
# (registration approval, PIN reset). It runs in prod for the same reason it runs
# in dev: this consortium has no external mail relay, and without a listener on
# SMTP_HOST the registration flow fails at the last step. Swap SMTP_HOST in
# env/prod/opekepe.env for a real relay if one ever exists.
#
# ΔΕΝ ΞΑΝΑΓΡΑΦΕΤΑΙ ΕΔΩ. Το lib/mailpit.sh είναι η μία υλοποίηση — και ήταν η μόνη
# σωστή: αυτό εδώ δεν περνούσε το versions.env, οπότε τα ${LIMIT_*} έβγαιναν κενά
# και η υπηρεσία σηκωνόταν χωρίς ταβάνι πόρων ενώ το compose της έλεγε ότι έχει.
# Δύο αντίγραφα της ίδιας κλήσης είναι ακριβώς η κλάση σφάλματος που έκρυψε το
# Mailpit από την παραγωγή (βλ. steps/external.sh::_support_up).
# shellcheck disable=SC1091
source "${DEPLOY_DIR}/lib/mailpit.sh"
composeMailpit() { dc_mailpit "$@"; }

# ensurePublicNet — fabric-public is declared `external` by every compose file, so
# it must exist before anything comes up. In prod it carries only this machine's
# own containers (cross-org traffic goes over the mesh), but the declaration is
# mode-neutral so the network still has to be there.
ensurePublicNet() {
  docker network inspect fabric-public >/dev/null 2>&1 && return 0
  info "creating shared external network 'fabric-public'"
  docker network create fabric-public >/dev/null
}

# _diplomaReplica — which org keeps the SECOND copy of every young-farmer diploma.
#
# DERIVED, never named: the primary is the orchestrator (its backend is the only
# one that writes a diploma), so the replica is the other org that ships a Kubo
# node. Moving the replica is therefore one file — compose/<org>/ipfs.yaml — and
# not a hunt for the string "ministry" through env renders, firewall rules and a
# Go client. Prints nothing when no replica is configured, which is a legitimate
# deployment: one node, no second copy.
_diplomaReplica() {
  local o
  for o in $(topo_orgs); do
    topo_is_orch "${o}" && continue
    if [ -f "${DEPLOY_DIR}/compose/${o}/ipfs.yaml" ]; then echo "${o}"; return 0; fi
  done
  return 0
}

# ─── init: render env/prod/<org>.env, secrets, portal TLS, hosts fragment ──────
_gen_secret() { openssl rand -base64 24 | tr -d '/+=' | head -c 28; }

# The rendered env file is read TWO ways: bash `source` (by this script) and the
# dotenv parser (by docker compose --env-file). A value carrying a shell
# metacharacter breaks the first — an operator who pasted a placeholder containing
# '<' turned the whole file into a syntax error, and the failure surfaced three
# commands later as an unreadable env rather than a bad secret.
#
# So: secrets are emitted single-quoted, and any secret this script did not
# generate itself is checked against a charset both readers treat literally. That
# is stricter than necessary for a random key and much simpler than getting two
# different escaping dialects to agree.
_SAFE_SECRET_RE='^[A-Za-z0-9._~+/=-]+$'

_checkSharedSecret() {
  local val="$1" name="$2"
  [ -n "${val}" ] || die "${name} is empty"
  if ! printf '%s' "${val}" | grep -qE "${_SAFE_SECRET_RE}"; then
    error "${name} contains characters that cannot travel through the env file."
    error "Allowed: letters, digits and . _ ~ + / = -   (no spaces, quotes or <>\$)."
    error "If you pasted the placeholder from the runbook, use the REAL value:"
    error "  the OPEKEPE operator reads it with"
    error "    cat deploy/org/secrets/oauth-jwt.secret"
    die "invalid ${name}"
  fi
  [ "${#val}" -ge 16 ] || die "${name} is too short (${#val} chars, need ≥16)"
}

# Single-quote for the env file. Safe because _checkSharedSecret has already
# excluded the quote character itself.
_q() { printf "'%s'" "$1"; }

# ─── mode stamp: dev and prod must never inherit each other's state ───────────
# organizations/, exchange/ and channel-artifacts/ are DERIVED state and are shared
# by both modes (a prod machine holds only one, so it never noticed). On a machine
# that has also run the dev stack they are already full — of dev crypto issued by
# dev CAs, and of a dev genesis block. Nothing downstream would complain: 'join'
# would happily bootstrap a peer from a July dev genesis and the failure would
# surface much later as an unexplained identity mismatch. So the tree records
# which mode produced it, and init refuses to build on top of the other one.
MODE_STAMP="${DEPLOY_DIR}/.deploy-mode"

# An empty directory is not state — cleanCrypto removes what is inside
# organizations/ but leaves the directory itself, and that must not read as
# "a previous run is still here".
_derivedState() {
  local p found=()
  for p in organizations exchange channel-artifacts configtx.yaml; do
    [ -f "${DEPLOY_DIR}/${p}" ] && { found+=("${p}"); continue; }
    [ -d "${DEPLOY_DIR}/${p}" ] && [ -n "$(find "${DEPLOY_DIR}/${p}" -mindepth 1 -print -quit 2>/dev/null)" ] \
      && found+=("${p}")
  done
  echo "${found[*]:-}"
}

cmd_reset() {
  section "Clearing derived state (crypto · bundles · genesis)"

  # Stop anything still holding organizations/ open BEFORE deleting it. A running
  # container keeps the inode of a bind-mounted directory that is removed from
  # under it: the CA happily writes its new certificate into the deleted tree
  # while the host sees an empty one, and the next enrol fails with "CA cert not
  # produced" pointing at a CA that is running and looks perfectly healthy.
  # Wrapped in a subshell so a machine with no rendered env yet (nothing to stop)
  # passes straight through.
  info "stopping this org's containers first"
  (
    _load_env
    compose down --remove-orphans
    if topo_is_orch "${ORG}"; then
      composeFarmers down --remove-orphans || true
      composeMailpit down --remove-orphans || true
    fi
  ) >/dev/null 2>&1 || true

  warn "This removes organizations/, exchange/, channel-artifacts/ and configtx.yaml."
  warn "Ledger volumes are NOT touched — use './org.sh down --clean' for those."
  # Same teardown the dev driver uses; it already knows about root-owned CA output.
  source "${DEPLOY_DIR}/lib/crypto.sh"
  cleanCrypto
  rm -f "${MODE_STAMP}"
  ok "derived state cleared — './org.sh init <org>' can start clean"
}

cmd_init() {
  local org="${1:-}"; [ -n "${org}" ] || die "usage: org.sh init <org>"
  topo_field "${org}" ip >/dev/null   # validates org exists

  local existing; existing="$(_derivedState)"
  if [ -n "${existing}" ] && [ "$(cat "${MODE_STAMP}" 2>/dev/null || echo dev)" != prod ]; then
    error "This deploy/ tree already holds derived state from a NON-prod run:"
    error "    ${existing}"
    error "Prod crypto is issued by different CAs with different credentials, and a"
    error "dev genesis block would silently bootstrap the peer onto the wrong chain."
    error "Clear it first (dev regenerates all of it on the next 'network.sh up'):"
    error "    ./org.sh reset"
    die "refusing to initialise prod on top of dev state"
  fi
  echo prod > "${MODE_STAMP}"

  section "Initialising org '${org}' (prod)"
  mkdir -p "${SECRETS_DIR}" "${DEPLOY_DIR}/organizations" "${DEPLOY_DIR}/exchange" \
           "${DEPLOY_DIR}/tls" "${DEPLOY_DIR}/assets" "${DEPLOY_DIR}/build" \
           "${DEPLOY_DIR}/env/prod" "${DEPLOY_DIR}/keycloak"
  chmod 700 "${SECRETS_DIR}"
  # Machine-local secrets: generated here, never leave this machine.
  [ -f "${SECRETS_DIR}/ca-bootstrap.pass" ] || _gen_secret > "${SECRETS_DIR}/ca-bootstrap.pass"
  [ -f "${SECRETS_DIR}/couchdb.pass" ]      || _gen_secret > "${SECRETS_DIR}/couchdb.pass"
  [ -f "${SECRETS_DIR}/keycloak.pass" ]     || _gen_secret > "${SECRETS_DIR}/keycloak.pass"
  # Το Grafana του dev τρέχει με admin/admin· σε μηχάνημα παραγωγής αυτό είναι
  # λογαριασμός διαχειριστή με γνωστό κωδικό, έστω και σε loopback. Παράγεται
  # όπως κάθε άλλο μυστικό εδώ, και μένει ΤΟΠΙΚΟ στο μηχάνημα του φορέα.
  [ -f "${SECRETS_DIR}/grafana.pass" ]      || _gen_secret > "${SECRETS_DIR}/grafana.pass"
  [ -f "${SECRETS_DIR}/db.pass" ]           || _gen_secret > "${SECRETS_DIR}/db.pass"
  # The connector↔registry service token. MACHINE-LOCAL, exactly like db.pass:
  # it authenticates two containers to each other on this org's private network
  # and never crosses a machine boundary, so it is generated here and never
  # exchanged. Both containers read it from this same rendered env file, so they
  # cannot disagree about it.
  [ -f "${SECRETS_DIR}/registry.token" ]    || _gen_secret > "${SECRETS_DIR}/registry.token"

  # OAUTH_JWT_SECRET is the ONE secret that is NOT machine-local: AADE signs the
  # Taxisnet citizen token with it and OPEKEPE verifies that signature, so the two
  # machines must hold the SAME bytes. It is a secret, so it does NOT travel over
  # the exchange hub (public material only) — the OPEKEPE operator generates it and
  # hands it to the AADE operator over a private channel. Refusing to invent one on
  # AADE is deliberate: a silently mismatched secret would surface much later as an
  # opaque "signature is invalid" in the middle of farmer registration.
  # Carry forward what this machine was ALREADY told.
  #
  # `init` rewrites env/prod/<org>.env wholesale, and two of its inputs cannot be
  # derived from anything: the shared OAuth secret and the farmer portal's public
  # address. Both are handed over by a human, once. Without this, re-running init
  # — which is required whenever the rendered file gains a new variable, as it
  # just did for REGISTRY_* — fails on the ΑΑΔΕ machine demanding values the
  # operator already supplied and reasonably assumed were stored.
  #
  # Reading them back from the file about to be replaced turns a re-render into a
  # re-render, instead of a scavenger hunt through another operator's terminal
  # history. An explicitly supplied value still wins.
  local _prev="${DEPLOY_DIR}/env/prod/${org}.env"
  if [ -f "${_prev}" ]; then
    _carry() {
      local var="$1" cur="${!1:-}" old
      [ -n "${cur}" ] && return 0
      old="$(sed -n "s/^${var}=//p" "${_prev}" | tail -1 | sed "s/^'//; s/'$//")"
      [ -n "${old}" ] && { export "${var}=${old}"; info "carried ${var} forward from the previous env"; }
      return 0
    }
    _carry OAUTH_JWT_SECRET
    _carry FARMER_PORTAL_URL
    _carry OAUTH_REDIRECT_URIS
  fi

  if topo_is_orch "${org}"; then
    [ -f "${SECRETS_DIR}/oauth-jwt.secret" ] || _gen_secret > "${SECRETS_DIR}/oauth-jwt.secret"
  elif [ "${org}" = aade ]; then
    if [ -n "${OAUTH_JWT_SECRET:-}" ]; then
      printf '%s' "${OAUTH_JWT_SECRET}" > "${SECRETS_DIR}/oauth-jwt.secret"
    elif [ ! -f "${SECRETS_DIR}/oauth-jwt.secret" ]; then
      error "AADE needs the SHARED Taxisnet signing secret that OPEKEPE generated."
      error "The OPEKEPE operator reads it with:  cat deploy/org/secrets/oauth-jwt.secret"
      error "Then, with the REAL value (not a placeholder):"
      error "  OAUTH_JWT_SECRET='<paste-it-here>' ./org.sh init aade"
      die "cannot render aade env without the shared OAuth secret"
    fi

    # Το ΔΕΥΤΕΡΟ πράγμα που η ΑΑΔΕ δεν μπορεί να μαντέψει: πού ζει η πύλη αγρότη.
    # Είναι ο ΕΚΔΟΤΗΣ του OAuth, άρα το allowlist των callback είναι ΑΚΡΙΒΩΣ ό,τι
    # δηλωθεί εδώ (oauth.go). Είχε default 'https://farmers.opekepe.gr' — domain
    # που δεν ελέγχουμε, και το ίδιο επιχείρημα που το αφαίρεσε από το
    # setup-nginx-ssl.sh ισχύει και εδώ, μόνο που η αποτυχία είναι χειρότερη: το
    # backend ξεκινάει κανονικά (η μεταβλητή ΔΕΝ είναι κενή) και απορρίπτει κάθε
    # πραγματικό login με σφάλμα που δείχνει στον αγρότη, όχι στη ρύθμιση.
    if [ -z "${FARMER_PORTAL_URL:-}" ]; then
      error "AADE needs the PUBLIC address of the farmer portal (Oracle satellite)."
      error "Είναι ο εκδότης του OAuth: το allowlist των callback είναι ΑΚΡΙΒΩΣ αυτό."
      error "Το ίδιο URL που δόθηκε στα scripts του satellite:"
      error "  FARMER_PORTAL_URL=https://<satellite-domain> ./org.sh init aade"
      die "cannot render aade env without FARMER_PORTAL_URL"
    fi
    # Validated on every run, not just when supplied: a bad value written earlier
    # would otherwise sit in the file and keep producing a broken env.
    _checkSharedSecret "$(cat "${SECRETS_DIR}/oauth-jwt.secret")" OAUTH_JWT_SECRET
  fi
  chmod 600 "${SECRETS_DIR}"/* 2>/dev/null || true

  # The IPFS private-swarm PSK is the SECOND shared secret, and it behaves exactly
  # like the one above: the two Kubo nodes (opekepe = primary, ministry = durable
  # replica) form one private swarm only if they mount the SAME bytes. Generating it
  # per host would produce two swarms that can never see each other — and the failure
  # is silent, because each node starts happily on its own.
  #
  # It does NOT travel over the exchange hub. The hub carries public material to all
  # six orgs; this key gates access to young farmers' diplomas, and only two machines
  # have any business holding it.
  #
  # Its PRESENCE is what switches the node on (utils.sh::org_compose_files), so
  # generating it here is what makes the diploma store survive a redeploy: without
  # this block the key existed only as long as the operator who typed it remembered
  # to, and the young-farmer registration silently 502'd on the next clean deploy.
  if [ -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" ]; then
    local psk="${DEPLOY_DIR}/compose/shared/swarm.key"
    if topo_is_orch "${org}"; then
      if [ ! -f "${psk}" ]; then
        { printf '/key/swarm/psk/1.0.0/\n/base16/\n'; openssl rand -hex 32; } > "${psk}"
        chmod 600 "${psk}"
        ok "compose/shared/swarm.key generated (private diploma swarm PSK)"
      fi
    elif [ -n "${IPFS_SWARM_KEY:-}" ]; then
      printf '%s\n' "${IPFS_SWARM_KEY}" > "${psk}"
      chmod 600 "${psk}"
      # Checked here rather than left to the daemon: Kubo refuses a malformed PSK with
      # a message about the repo, not about the key, and it does so in a restart loop.
      if [ "$(head -1 "${psk}")" != '/key/swarm/psk/1.0.0/' ] || [ "$(wc -l < "${psk}")" -ne 3 ]; then
        rm -f "${psk}"
        error "IPFS_SWARM_KEY is not a Kubo swarm key. Expected the 3-line file verbatim:"
        error "    /key/swarm/psk/1.0.0/"
        error "    /base16/"
        error "    <64 hex chars>"
        die "refusing to write a malformed swarm key"
      fi
      ok "compose/shared/swarm.key written from IPFS_SWARM_KEY"
    elif [ ! -f "${psk}" ]; then
      # A warning, not a die: this org's whole stack must still come up. What is lost
      # is the SECOND copy of each diploma, and saying so here is the difference
      # between a known gap and one discovered when the primary node is gone.
      warn "no compose/shared/swarm.key — this org's Kubo node stays OFF (no diploma replica)"
      warn "  the OPEKEPE operator reads it with:  cat deploy/compose/shared/swarm.key"
      warn "  then, with the REAL value:  IPFS_SWARM_KEY=\"\$(cat swarm.key)\" ./org.sh init ${org}"
    fi
  fi

  local ip msp_id msp_dir role portal realm
  ip="$(topo_ip "${org}")"; msp_id="$(topo_msp_id "${org}")"; msp_dir="$(topo_msp_dir "${org}")"
  role="$(topo_role "${org}")"; portal="$(topo_portal "${org}")"; realm="${portal%-portal}"

  local env_file; env_file="$(_envFile "${org}")"
  {
    echo "# Rendered by org.sh init on $(date -u +%FT%TZ) — DO NOT COMMIT (holds secrets)."
    echo "# prod mode: every publish is bound to THIS machine's mesh IP at role-standard"
    echo "# ports. Build contexts point INTO THE REPO — this machine is self-deployable"
    echo "# (git clone + docker build here), nothing is shipped to it from elsewhere."
    echo ""
    echo "# ── identity (from topology.conf) ──"
    echo "ORG=${org}"
    echo "MSP_ID=${msp_id}"
    echo "MSP_DIR=${msp_dir}"
    echo "ROLE=${role}"
    echo "REALM=${realm}"
    echo "VM_IP=${ip}"
    echo ""
    echo "# ── versions / channel ──"
    echo "FABRIC_VERSION=${FABRIC_VERSION}"
    echo "CA_VERSION=${CA_VERSION}"
    echo "CHANNEL_NAME=${CHANNEL_NAME}"
    echo ""
    echo "# ── credentials (from org/secrets/) ──"
    echo "CA_BOOTSTRAP_USER=admin"
    echo "CA_BOOTSTRAP_PASS=$(_q "$(cat "${SECRETS_DIR}/ca-bootstrap.pass")")"
    echo "COUCHDB_USER=admin"
    echo "COUCHDB_PASSWORD=$(_q "$(cat "${SECRETS_DIR}/couchdb.pass")")"
    echo ""
    echo "# ── paths / build contexts (relative to --project-directory = deploy/) ──"
    echo "CRYPTO_DIR=./organizations"
    echo "NETWORK_ASSETS=./mock-data"
    echo "BACKENDS_CONTEXT=../backends"   # connector plane (Fabric, never pgx)
    echo "EXTERNAL_CONTEXT=../external"   # external plane (pgx, never Fabric)
    echo "PORTAL_CONTEXT=../frontends/${portal}"
    echo "TLS_DIR=./tls"
    echo ""
    echo "# ── host publish specs (mesh IP : role port). CouchDB and the sovereign"
    echo "#    registry DB stay on loopback — they are this org's private state and"
    echo "#    must not be reachable from the consortium overlay. ──"
    echo "# The CA answers only to this machine (see utils.sh::ca_endpoint) — no"
    echo "# other org ever dials it, so it stays off the consortium overlay."
    echo "CA_PUBLISH=127.0.0.1:${CA_PORT}:${CA_PORT}"
    echo "COUCH_PUBLISH=127.0.0.1:${COUCHDB_PORT}:${COUCHDB_PORT}"
    echo "PEER_PUBLISH=${ip}:${PEER_PORT}:${PEER_PORT}"
    echo "# Το operations endpoint (μετρικές + /healthz + /logspec) μένει σε loopback."
    echo "# Δεν είναι θύρα της κοινοπραξίας: το Prometheus του φορέα το φτάνει"
    echo "# container-to-container πάνω στο ${org}-net, και το /logspec δέχεται PUT"
    echo "# χωρίς TLS και χωρίς έλεγχο ταυτότητας — δημοσιευμένο στο πλέγμα θα"
    echo "# σήμαινε ότι κάθε άλλος φορέας μπορεί να αλλάξει το log level του peer μας."
    echo "PEER_OPS_PUBLISH=127.0.0.1:${PEER_OPS_PORT}:${PEER_OPS_PORT}"
    echo "BACKEND_PUBLISH=${ip}:${BACKEND_PORT}:${BACKEND_PORT}"
    echo "PORTAL_PUBLISH=${ip}:${PORTAL_PORT}:${PORTAL_PORT}"
    if topo_has_orderer "${org}"; then
      echo "ORDERER_PUBLISH=${ip}:${ORDERER_PORT}:${ORDERER_PORT}"
      echo "ORDERER_ADMIN_PUBLISH=${ip}:${ORDERER_ADMIN_PORT}:${ORDERER_ADMIN_PORT}"
      echo "ORDERER_OPS_PUBLISH=127.0.0.1:${ORDERER_OPS_PORT}:${ORDERER_OPS_PORT}"
    fi
    if [ -f "${DEPLOY_DIR}/compose/${org}/database.yaml" ]; then
      echo ""
      echo "# ── external registry database (this org's SOVEREIGN Postgres) ──"
      echo "DB_USER=${org}"
      echo "DB_NAME=${org}"
      echo "DB_PASSWORD=$(_q "$(cat "${SECRETS_DIR}/db.pass")")"
      echo "DB_PUBLISH=127.0.0.1:5432:5432"
    fi
    if [ -f "${DEPLOY_DIR}/compose/${org}/registry.yaml" ]; then
      echo ""
      echo "# ── external registry SERVICE (this org's own system) ──"
      echo "# The process that OWNS the database above: the tax register, the"
      echo "# cadastre, core banking, the national reserve, the ΛΠΙΣ. It predates the"
      echo "# consortium and knows nothing about it — its Go module cannot even"
      echo "# import the Fabric SDK."
      echo "#"
      echo "# Published on LOOPBACK ONLY, like CouchDB and Postgres: it is this org's"
      echo "# private state and must never be reachable from the consortium overlay."
      echo "# The connector reaches it by docker network alias, not by this port."
      echo "REGISTRY_PUBLISH=127.0.0.1:8100:8100"
      echo "REGISTRY_URL=http://registry.${org}:8100"
      echo "REGISTRY_TOKEN=$(_q "$(cat "${SECRETS_DIR}/registry.token")")"
    fi
    if [ -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" ]; then
      local replica; replica="$(_diplomaReplica)"
      echo ""
      echo "# ── young-farmer diploma store (private IPFS/Kubo) ──"
      echo "# The node runs in this org's own compose project, so the container alias is"
      echo "# the address of its own node — in-cluster, exactly as in dev."
      echo "IPFS_API_URL=http://ipfs.${org}:${IPFS_API_PORT}"
      if [ -n "${replica}" ] && [ "${org}" = "${replica}" ]; then
        echo "#"
        echo "# THIS MACHINE IS THE REPLICA. Its node exists to hold a second copy of a"
        echo "# document produced on ANOTHER machine, so — alone among the Kubo nodes —"
        echo "# both its ports face the mesh:"
        echo "#   4001  libp2p swarm: the primary dials it to hand over the blocks."
        echo "#   5001  RPC API: the primary drives 'pin add' on it. Kubo takes no"
        echo "#         credentials, so this port is gated by infra/harden-mesh.sh"
        echo "#         (orchestrator only) and by nothing else. Publishing it without"
        echo "#         those rules in force offers every org in the consortium the"
        echo "#         diplomas of every young farmer — ./org.sh up says so out loud."
        echo "IPFS_SWARM_PUBLISH=${ip}:${IPFS_SWARM_PORT}:${IPFS_SWARM_PORT}"
        echo "IPFS_API_PUBLISH=${ip}:${IPFS_API_PORT}:${IPFS_API_PORT}"
        echo "# A replica does not replicate onward — it is the end of the chain."
        echo "IPFS_REPLICA_API_URL="
      else
        echo "#"
        echo "# Loopback publish: nothing off this machine writes to this node — the"
        echo "# backend reaches it by alias. The ports are here for the operator"
        echo "# (curl -X POST 127.0.0.1:${IPFS_API_PORT}/api/v0/id) and for ./org.sh diploma-sync."
        echo "IPFS_SWARM_PUBLISH=127.0.0.1:${IPFS_SWARM_PORT}:${IPFS_SWARM_PORT}"
        echo "IPFS_API_PUBLISH=127.0.0.1:${IPFS_API_PORT}:${IPFS_API_PORT}"
        if [ -n "${replica}" ]; then
          echo "# The durable SECOND copy: another MACHINE across the mesh (${replica})."
          echo "# Every upload pins there too; if it is unreachable the upload still"
          echo "# succeeds and the backend logs the missed replica — a diploma is never"
          echo "# lost because the second custodian is down."
          echo "IPFS_REPLICA_API_URL=http://$(topo_ip "${replica}"):${IPFS_API_PORT}"
        else
          echo "# No org ships a second Kubo node — no replica, one custodian."
          echo "IPFS_REPLICA_API_URL="
        fi
      fi
    fi
    echo ""
    echo "# ── chaincode package IDs ──"
    echo "# Deliberately NOT written here. They live in exchange/chaincode/package-ids.env,"
    echo "# published by the orchestrator's cc-package and overlaid by _resolveOrgEnv; a"
    echo "# placeholder in THIS file would be exported under 'set -a' and outrank it, and"
    echo "# every chaincode container would come up as ':pending'. Until cc-package has"
    echo "# run, the compose files' own ':-<name>_1.0:pending' default covers it."
    echo ""
    echo "# ── frontend ──"
    echo "# The browser-facing identity of every org is its MESH IP, not a name. The"
    echo "# generated names live under invented TLDs, and one of them — bank — is a"
    echo "# REAL public gTLD that browsers HSTS-preload as a whole: under it no"
    echo "# certificate warning can be clicked through and every http:// URL is"
    echo "# force-upgraded, on any port. That made one org unreachable by name while"
    echo "# five worked, from a list compiled into the browser and nothing we control."
    echo "# An IP belongs to no such list, every portal cert already carries its IP in"
    echo "# the SAN, and it removes the /etc/hosts prerequisite for anyone browsing."
    echo "PORTAL_ORIGIN=https://${ip}"
    # Quoted: two names, and this file is sourced under `set -a` — unquoted, the
    # second word is read as a command and the whole load dies before compose runs.
    echo "PORTAL_SERVER_NAME=$(_q "${ip} portal.${org}")"
    echo ""
    echo "# ── auth (Keycloak OIDC) ──"
    echo "# KEYCLOAK_URL        internal: where the BACKEND dials Keycloak."
    echo "# KEYCLOAK_URL_PUBLIC external: where the BROWSER dials it, and therefore"
    echo "#                     the issuer stamped into every token. Not the same"
    echo "#                     address — a container cannot reliably reach its own"
    echo "#                     host's published port (see httpapi/authn.go)."
    echo "#"
    echo "# The browser NEVER gets a second origin. Keycloak is proxied by the"
    echo "# portal's own nginx at https://<ip>/auth, so page, API and login all share"
    echo "# one https origin. A separate http://<ip>:8080 origin cost us three"
    echo "# different browser failures — mixed-content on the token exchange, a"
    echo "# partitioned auth cookie surfacing as 'Cookie not found', and a silent"
    echo "# bounce back to /login — each visible in only some browsers, which is the"
    echo "# worst way for a production system to break."
    echo "KEYCLOAK_URL=http://keycloak.${org}:8080/auth"
    echo "KEYCLOAK_URL_PUBLIC=https://${ip}/auth"
    echo "KEYCLOAK_ADMIN_USER=admin"
    echo "KEYCLOAK_ADMIN_PASS=$(_q "$(cat "${SECRETS_DIR}/keycloak.pass")")"
    echo "KEYCLOAK_PUBLISH=${ip}:8080:8080"
    echo "KEYCLOAK_REALM_FILE=./keycloak/realms/${realm}-realm.json"
    echo "AUTH_ENABLED=true"
    echo ""
    echo "# ── παρατηρησιμότητα (Prometheus + Grafana, ΑΝΑ ΦΟΡΕΑ) ──"
    echo "# Loopback, όπως το CouchDB και το Postgres: το ταμπλό ενός φορέα δείχνει"
    echo "# την κατάσταση των κόμβων του και κανένας άλλος δεν έχει λόγο να το"
    echo "# φτάνει. Έτσι δεν χρειάζεται ούτε κανόνας στο harden-mesh.sh ούτε δεύτερο"
    echo "# https origin — ο operator κάθεται σε αυτό εδώ το μηχάνημα."
    echo "#"
    echo "# ΞΕΧΩΡΙΣΤΟΣ ΚΑΤΑΛΟΓΟΣ ΣΤΟΧΩΝ, ΜΟΝΟ ΔΙΚΟΙ ΜΑΣ ΚΟΜΒΟΙ. Το"
    echo "# env/prod/${org}.prometheus.yml παράγεται εδώ από το topology.conf και"
    echo "# απαριθμεί μόνο peer0.${org} και (αν είμαστε consenter) orderer0.${org},"
    echo "# που τους λύνει το docker DNS του ${org}-net. Οι θύρες 9444/17050 είναι"
    echo "# ORG_LOCAL στο harden-mesh.sh: κανείς άλλος στο πλέγμα δεν τις φτάνει."
    echo "PROMETHEUS_PUBLISH=127.0.0.1:${PROMETHEUS_PORT}:${PROMETHEUS_PORT}"
    echo "GRAFANA_PUBLISH=127.0.0.1:${GRAFANA_PORT}:${GRAFANA_PORT}"
    echo "GRAFANA_ADMIN_USER=admin"
    echo "GRAFANA_ADMIN_PASS=$(_q "$(cat "${SECRETS_DIR}/grafana.pass")")"
    if topo_is_orch "${org}"; then
      echo ""
      echo "# ── orchestrator-only: farmer-facing services ──"
      echo "# The PUBLIC farmer portal does NOT live here — it lives on the Oracle"
      echo "# satellite (infra/oracle/), outside the mesh. Farmers are citizens: they"
      echo "# are not on the WireGuard overlay and never will be, so a portal bound to"
      echo "# ${ip} is unreachable to every single one of its users. And publishing a"
      echo "# citizen-facing surface HERE would put it on the machine holding the"
      echo "# OpekepeMSP private keys, the FarmersMSP CA, the exchange hub and a"
      echo "# consenter — exactly what the satellite split exists to prevent."
      echo "# What the Oracle proxies to is BACKEND_PUBLISH below, and nothing else."
      echo "FARMER_PORTAL_URL=${FARMER_PORTAL_URL:-https://farmers.opekepe.gr}"
      if [ -n "${FARMER_PORTAL_LOCAL:-}" ]; then
        echo ""
        echo "# FARMER_PORTAL_LOCAL=1 — demo/debug only: also serve the farmer portal"
        echo "# from this host on :8443, reachable from inside the mesh. Never the"
        echo "# production entry point. The portal image bakes a TLS vhost on 443, so"
        echo "# the host side maps to 443; 8443 keeps it clear of the staff portal."
        echo "PORTAL_CONTEXT_FARMER=../frontends/farmer-portal"
        echo "PORTAL_PUBLISH_FARMER=${ip}:8443:${PORTAL_PORT}"
      fi
      echo "# FarmersMSP CA is co-hosted here; the backend reaches it container-to-"
      echo "# container over fabric-public, so this stays the in-cluster port."
      echo "FARMERS_CA_URL=https://ca.farmers:${CA_PORT}"
      echo "AADE_BACKEND_URL=http://backend.aade:${BACKEND_PORT}"
      echo "SMTP_HOST=mailpit"
      echo "SMTP_PORT=1025"
      echo "MAIL_FROM=noreply@opekepe.gov.gr"
      echo "OAUTH_JWT_SECRET=$(_q "$(cat "${SECRETS_DIR}/oauth-jwt.secret")")"
      # The diploma store used to be rendered here, opekepe-only, with an empty
      # replica and a comment explaining what it would take to switch on. It is
      # now rendered for EVERY org that ships a Kubo node (see below), because
      # the replica needs env of its own — publish specs — and an org that never
      # got a line of IPFS config is an org whose node cannot be reached.
    fi
    if [ "${org}" = aade ]; then
      echo ""
      echo "# ── aade-only: Taxisnet citizen IdP (plain-HTTP :80 vhost by design) ──"
      echo "PORTAL_CONTEXT_TAXISNET=../frontends/taxisnet-mock-portal"
      echo "PORTAL_PUBLISH_TAXISNET=${ip}:8182:80"
      echo "TAXISNET_MODE=local"
      echo "TAXISNET_BCRYPT_COST=12"
      echo "OAUTH_JWT_SECRET=$(_q "$(cat "${SECRETS_DIR}/oauth-jwt.secret")")"
      echo ""
      echo "# AADE is the OAuth ISSUER (it signs the token OPEKEPE verifies), so it"
      echo "# must declare where an authorisation code may be delivered. Setting the"
      echo "# secret above turns on production mode, and a production issuer with an"
      echo "# empty allowlist refuses to start — deliberately, since the alternative"
      echo "# is a backend that rejects every real login for a reason no log explains."
      echo "# It has to be the farmer portal's EXACT callback: the portal lives on the"
      echo "# Oracle satellite, so this is its public URL, not anything on the mesh."
      echo "OAUTH_REDIRECT_URIS=${FARMER_PORTAL_URL}/register/callback"
    fi
  } > "${env_file}"
  chmod 600 "${env_file}"
  ok "env/prod/${org}.env rendered"

  # The orchestrator additionally hosts FarmersMSP (role=citizen: a CA, nothing
  # else — it has no machine in the mesh). Its env is a separate file because it
  # is a separate compose project; _resolveOrgEnv skips citizen envs so the two
  # never collide.
  if topo_is_orch "${org}"; then
    local f_env; f_env="$(_envFile farmers)"
    {
      echo "# Rendered by org.sh init on $(date -u +%FT%TZ) — DO NOT COMMIT."
      echo "# FarmersMSP (role=citizen) co-hosted on the orchestrator: CA only."
      echo "ORG=farmers"
      echo "MSP_ID=$(topo_msp_id farmers)"
      echo "MSP_DIR=$(topo_msp_dir farmers)"
      echo "ROLE=citizen"
      echo "CA_VERSION=${CA_VERSION}"
      echo "CA_BOOTSTRAP_USER=admin"
      echo "CA_BOOTSTRAP_PASS=$(_q "$(cat "${SECRETS_DIR}/ca-bootstrap.pass")")"
      echo "CRYPTO_DIR=./organizations"
      echo "# Loopback, not the mesh address: no other org ever dials the citizen CA."
      echo "# Farmers enrol through the OPEKEPE backend's proxy (which reaches it as"
      echo "# ca.farmers over fabric-public), and the only host CLI that touches it"
      echo "# runs here. Port 7154 because 7054 belongs to this org's own CA."
      echo "CA_PUBLISH=127.0.0.1:${CITIZEN_CA_PORT}:${CA_PORT}"
    } > "${f_env}"
    chmod 600 "${f_env}"
    ok "env/prod/farmers.env rendered (co-hosted citizen CA)"
  fi

  # Self-signed TLS for the portal (replace with Let's Encrypt in real prod).
  if [ ! -f "${DEPLOY_DIR}/tls/server.crt" ]; then
    openssl req -x509 -newkey rsa:2048 -nodes -days 825 \
      -keyout "${DEPLOY_DIR}/tls/server.key" -out "${DEPLOY_DIR}/tls/server.crt" \
      -subj "/O=OPEKEPE-HLF/CN=portal.${org}" \
      -addext "subjectAltName=DNS:portal.${org},IP:${ip}" >/dev/null 2>&1
    chmod 600 "${DEPLOY_DIR}/tls/server.key"
    ok "portal TLS cert generated (self-signed)"
  fi

  gen_hosts > "${SCRIPT_DIR}/hosts.fragment"
  ok "hosts.fragment written — install it with './org.sh hosts'"

  # The same map, for the containers. Generated per org because it lists only the
  # services THIS org actually runs: naming a service no base recipe defines makes
  # compose try to create an incomplete one.
  local xh="${DEPLOY_DIR}/env/prod/${org}.hosts.yaml"
  {
    echo "# Generated by org.sh init — consortium name map for THIS org's containers."
    echo "# The host's /etc/hosts does not reach inside a container; without this the"
    echo "# orderers cannot find each other and SmartBFT never produces a block."
    echo "services:"
    echo "  peer0:"
    echo "    extra_hosts:"
    gen_extra_hosts "${org}"
    if topo_has_orderer "${org}"; then
      echo "  orderer0:"
      echo "    extra_hosts:"
      gen_extra_hosts "${org}"
    fi
    echo "  backend:"
    echo "    extra_hosts:"
    gen_extra_hosts "${org}"
    # ΤΟ PROMETHEUS ΔΕΝ ΠΑΙΡΝΕΙ ΤΟΝ ΧΑΡΤΗ, ΚΑΙ ΑΥΤΟ ΕΙΝΑΙ ΤΟ ΖΗΤΟΥΜΕΝΟ. Σε
    # παραγωγή σαρώνει μόνο τους ΔΙΚΟΥΣ του κόμβους, που τους λύνει το docker DNS
    # του <org>-net. Χωρίς extra_hosts δεν έχει καν τρόπο να ονομάσει κόμβο άλλου
    # φορέα — η απομόνωση δεν στηρίζεται μόνο στον κατάλογο στόχων.
  } > "${xh}"
  ok "env/prod/${org}.hosts.yaml written (container name map)"

  # ── ο κατάλογος στόχων του Prometheus, ΕΝΑΣ ΑΝΑ ΦΟΡΕΑ ──────────────────────
  # ΓΙΑΤΙ ΠΑΡΑΓΕΤΑΙ ΚΑΙ ΔΕΝ ΕΙΝΑΙ ΣΤΑΘΕΡΟ ΑΡΧΕΙΟ. Το dev prometheus.yml απαριθμεί
  # και τους δέκα κόμβους, γιατί εκεί όλοι οι φορείς ζουν στο ίδιο μηχάνημα και ο
  # ένας operator είναι ο ίδιος άνθρωπος. Σε παραγωγή κάθε φορέας είναι άλλος
  # οργανισμός: το ταμπλό του δείχνει ΜΟΝΟ τους δικούς του κόμβους. Ένας φορέας
  # που διαβάζει τις μετρικές λειτουργίας των υπολοίπων είναι σημείο επιτήρησης —
  # ακριβώς ό,τι η τοπολογία δεν έχει πουθενά αλλού.
  #
  # Παράγεται από το topology.conf αντί να γραφτεί με το χέρι έξι φορές, ώστε να
  # μην υπάρχει δεύτερη αλήθεια που ξεμένει πίσω στην πρώτη αλλαγή τοπολογίας.
  local pyml="${DEPLOY_DIR}/env/prod/${org}.prometheus.yml"
  {
    echo "# Generated by org.sh init — targets for THIS org ONLY."
    echo "# Ports 9444/17050 are ORG_LOCAL in harden-mesh.sh: no other machine on the"
    echo "# mesh can reach them, so this file cannot name anyone else's node anyway."
    echo "global:"
    echo "  scrape_interval: 15s"
    echo "  evaluation_interval: 15s"
    echo ""
    echo "scrape_configs:"
    if ! topo_is_citizen "${org}"; then
      echo "  - job_name: fabric-peers"
      echo "    static_configs:"
      echo "      - targets: [\"peer0.${org}:9444\"]"
      echo "        labels: { org: ${org} }"
    fi
    if topo_has_orderer "${org}"; then
      echo ""
      echo "  - job_name: fabric-orderers"
      echo "    static_configs:"
      echo "      - targets: [\"orderer0.${org}:17050\"]"
      echo "        labels: { org: ${org} }"
    fi
  } > "${pyml}"
  ok "env/prod/${org}.prometheus.yml written (own targets only)"
}

# ─── sparse: keep only the code THIS org needs ────────────────────────────────
# The consortium members are separate organisations, so a machine has no business
# holding another org's backend or portal source. The blockchain layer is the
# exception and must stay whole: in Fabric the chaincode package ID is a content
# hash, every org recomputes it and signs `approveformyorg` over it, so approving
# code you cannot read would be signing blind. Chaincode, channel config and the
# deploy recipes are therefore shared BY DESIGN; the application layer is not.
#
# EVERY path below must be a DIRECTORY. Cone mode indexes whole directories, so a
# file in the list is a hard `fatal: '<path>' is not a directory` that aborts the
# whole command — the list is not applied at all. (A directory that does not exist
# is accepted silently, so the asymmetry is easy to trip over: only files bite.)
#
# Naming files here is also pointless, because cone mode ALREADY ships every file
# at the repository root plus every file sitting directly in an ancestor of a
# listed directory. That is how deploy/ctl, deploy/{topology.conf,versions.env,
# core.yaml}, backends/go.{mod,sum}, external/go.{mod,sum} and go.work{,.sum}
# arrive without being mentioned: `deploy/steps` drags in all of deploy/*'s own
# files, `backends/internal` drags in all of backends/*'s, and the root is free.
_sparsePaths() {
  local org="$1" portal
  portal="$(topo_portal "${org}")"

  # Shared BY NECESSITY, not by convenience: the chaincode and the channel config
  # must be byte-identical across the consortium or endorsement means nothing.
  echo chaincodes
  echo deploy/steps deploy/lib deploy/gen
  echo deploy/org deploy/infra deploy/keycloak
  echo deploy/mock-data deploy/policies deploy/overlays deploy/compose/shared
  echo docs

  # Shared runtime of each plane. Every org runs the SAME connector runtime and
  # the SAME registry plumbing — what differs is the per-org package beside it.
  # (go.mod/go.sum/go.work ride along as ancestor files — see the note above.)
  echo backends/internal
  echo external/internal

  # This org's own three layers: its connector, its registry, its portal.
  echo "deploy/compose/${org}"
  echo "backends/${org}"
  _externalDirFor "${org}"
  [ "${portal}" != "-" ] && echo "frontends/${portal}"

  # The orchestrator additionally hosts FarmersMSP and the public farmer portal.
  if topo_is_orch "${org}"; then
    echo deploy/compose/farmers frontends/farmer-portal
  fi
  # AADE serves the Taxisnet citizen IdP alongside its own portal.
  [ "${org}" = aade ] && echo frontends/taxisnet-mock-portal
  return 0
}

# _externalDirFor <org> — the external/ package holding this org's registry.
# Read from the org's own compose file, so there is one place that says which
# binary an org's registry is and sparse cannot fall out of step with it.
_externalDirFor() {
  local f="${DEPLOY_DIR}/compose/$1/registry.yaml" d
  [ -f "${f}" ] || return 0
  d="$(sed -n 's|^[[:space:]]*dockerfile:[[:space:]]*\([^/]*\)/Dockerfile[[:space:]]*$|\1|p' "${f}" | head -1)"
  [ -n "${d}" ] && echo "external/${d}"
  return 0
}

cmd_sparse() {
  local org="${1:-}"
  [ -n "${org}" ] || org="$(prod_this_org)"
  topo_field "${org}" ip >/dev/null
  require_cmd git

  local paths=(); mapfile -t paths < <(_sparsePaths "${org}" | tr ' ' '\n' | grep -v '^$')
  section "Restricting this checkout to what '${org}' needs"

  # Vet the list against HEAD before handing it to git, because both of git's own
  # reactions to a bad path are unhelpful HERE, on a freshly wiped prod machine
  # where this runs as one of the first bootstrap steps: a FILE aborts the whole
  # command (nothing is applied, the operator is left staring at a git internals
  # message), and a path that no longer exists is accepted in SILENCE — the org
  # simply never gets that code, and finds out much later as a missing build
  # context or an import that will not resolve. A directory rename anywhere in
  # the repo produces the second one, which is exactly what a restructure does.
  #
  # Checked against HEAD, not the disk: this may be re-run on an ALREADY sparse
  # checkout, where the directories we are about to restore are legitimately
  # absent from the working tree.
  local repo="${DEPLOY_DIR}/.." keep=() p t
  for p in "${paths[@]}"; do
    t="$(git -C "${repo}" cat-file -t "HEAD:${p}" 2>/dev/null || true)"
    case "${t}" in
      tree) keep+=("${p}") ;;
      blob) warn "skipping '${p}': cone mode takes directories only (files at the"
            warn "  root or beside a listed directory are included anyway)" ;;
      *)    warn "skipping '${p}': not in HEAD — renamed or deleted?"
            warn "  '${org}' will NOT have it; fix _sparsePaths, do not fix it by hand" ;;
    esac
  done
  [ "${#keep[@]}" -gt 0 ] || die "no valid paths to keep — refusing to empty the checkout"

  git -C "${repo}" sparse-checkout set "${keep[@]}"
  # `ls-files` alone counts INDEX entries — every file in the repository, sparse or
  # not — so it printed the same number before and after and made a successful
  # restriction look like a no-op. `-t` tags each entry with its state: H = present
  # in the working tree, S = skipped. Only the H's are actually on this disk.
  local kept total
  kept="$(git -C "${repo}" ls-files -t | grep -c '^H ' || true)"
  total="$(git -C "${repo}" ls-files | wc -l)"
  ok "sparse-checkout applied (${kept} of ${total} tracked files are on disk)"
  info "other orgs' connectors, registries and portals are no longer in the tree"
  # The acceptance test for per-org isolation is not that files disappeared — it
  # is that what REMAINS still builds. If it does not, the org was depending on
  # another org's code and the isolation was a story.
  info "verify with:  (cd backends && go build ./...) && (cd external && go build ./...)"
  info "undo with:  git sparse-checkout disable"
}

# ─── hosts: install the consortium name map into /etc/hosts ───────────────────
# Cross-org gRPC is TLS-authenticated against FQDNs (peer0.aade, orderer0.bank, …),
# so every machine must resolve every other org's names to its mesh address. There
# is no DNS in this design on purpose — the mesh is the only namespace.
#
# infra/wg/join-mesh.sh writes the same block when a node joins the mesh, from
# nodes.conf: peer0/orderer0/backend/ca only. This one regenerates it from
# topology.conf and is a strict SUPERSET (adds portal.<org>, keycloak.<org> and the
# co-hosted ca.farmers). Same markers on purpose — one managed block, never two
# competing ones. Re-joining the mesh reverts it to the shorter map, so re-run
# './org.sh hosts' after any join-mesh run.
HOSTS_MARK='# OPEKEPE-HLF mesh'
HOSTS_END='# end OPEKEPE-HLF mesh'

cmd_hosts() {
  section "Installing the consortium /etc/hosts block"

  # Stale definitions of OUR names from anywhere else in the file must go too, not
  # just the managed block. /etc/hosts resolves on FIRST match, so a leftover line
  # from an earlier mesh generation silently wins over the block we append — and
  # the failure is invisible: names resolve, they just resolve to an overlay that
  # no longer exists, and every Fabric call by FQDN times out against nothing.
  # (Exactly what stranded bank: peer0.bank → 100.64.0.5 from the retired v2 mesh.)
  local names; names=$(gen_hosts | grep -v '^# ──' | cut -d' ' -f2- | tr ' ' '\n' | grep -v '^$' | grep -v '^#')
  local pattern; pattern=$(echo "${names}" | sed 's/\./\\./g' | paste -sd'|')

  local tmp; tmp="$(mktemp)"
  {
    sed "/${HOSTS_MARK}/,/${HOSTS_END}/d" /etc/hosts \
      | grep -vE "^[^#]*[[:space:]](${pattern})([[:space:]]|$)"
    echo "${HOSTS_MARK} — Fabric FQDNs, managed by deploy/org/org.sh hosts"
    gen_hosts | grep -v '^# ──'
    echo "${HOSTS_END}"
  } > "${tmp}"

  if diff -q /etc/hosts "${tmp}" >/dev/null 2>&1; then
    rm -f "${tmp}"; ok "/etc/hosts already current"; return 0
  fi
  sudo cp "${tmp}" /etc/hosts || { rm -f "${tmp}"; die "could not write /etc/hosts (needs sudo)"; }
  rm -f "${tmp}"
  # Count the lines actually written, not the topology rows: a citizen org has no
  # machine and gets no entry, so topo_orgs would over-report by one.
  ok "/etc/hosts updated ($(gen_hosts | grep -cv '^# ──') orgs)"
  gen_hosts | grep -v '^# ──' | sed 's/^/    /'
}

# ─── build: this machine builds its OWN images ────────────────────────────────
# The self-deployable half of what build-and-ship.sh used to do centrally. Compose
# builds the backend and portal from the repo; the chaincode images are built by
# the shared helper on every org that endorses — CCaaS means each peer talks to
# its own chaincode container.
#
# Το build ΘΕΛΕΙ δίκτυο, μία φορά ανά μηχάνημα: οι εξαρτήσεις Go έρχονται από
# go.mod/go.sum (όχι από vendor/, από το e67b780 και μετά) και οι βάσεις των
# images από τα registries. Ό,τι κατέβει μένει· το _requireBaseImages παρακάτω
# φροντίζει να μη χρειάζεται δεύτερη φορά.

# _requireBuildx — the portal Dockerfiles use `RUN --mount=type=cache` for npm, so
# they cannot be built by docker's legacy builder: it fails with "the --mount
# option requires BuildKit" only AFTER the chaincode images are already built.
# Modern docker (23+) prints a deprecation notice for the legacy builder but still
# uses it when the buildx plugin is absent, so the failure looks like a Dockerfile
# problem rather than a missing package. Check up front instead.
_requireBuildx() {
  docker buildx version >/dev/null 2>&1 && return 0
  error "docker buildx is missing, and the portal images need it"
  error "(their Dockerfiles use 'RUN --mount=type=cache', which the legacy builder cannot do)."
  if   command -v pacman  >/dev/null 2>&1; then error "Install:  sudo pacman -S docker-buildx"
  elif command -v apt-get >/dev/null 2>&1; then error "Install:  sudo apt-get install docker-buildx-plugin"
  elif command -v dnf     >/dev/null 2>&1; then error "Install:  sudo dnf install docker-buildx-plugin"
  else error "Install the docker buildx plugin for your distribution."; fi
  die "buildx required"
}

# _requireContexts — every build context named in this org's env must actually be
# on disk. With a sparse checkout it may not be: docker then fails with a bare
# "unable to prepare context: path ... not found" after the chaincode images are
# already built, and nothing in that message mentions sparse-checkout.
_requireContexts() {
  local missing=() name path
  for name in BACKENDS_CONTEXT PORTAL_CONTEXT PORTAL_CONTEXT_FARMER PORTAL_CONTEXT_TAXISNET; do
    path="${!name:-}"
    [ -n "${path}" ] || continue
    # Contexts are written relative to --project-directory (= deploy/).
    [ -d "${DEPLOY_DIR}/${path}" ] || missing+=("${name}=${path}")
  done
  [ "${#missing[@]}" -eq 0 ] && return 0

  error "Build contexts missing from this checkout:"
  for name in "${missing[@]}"; do error "    ${name}"; done
  if git -C "${DEPLOY_DIR}/.." sparse-checkout list >/dev/null 2>&1; then
    error "This is a SPARSE checkout and does not include them. Fix with:"
    error "    ./org.sh sparse ${ORG}      (recomputes the paths this org needs)"
  else
    error "Re-check the clone — these directories are tracked in the repository."
  fi
  die "cannot build without the sources"
}

# _requireBaseImages — οι βάσεις (FROM) όσων χτίζει ΑΥΤΟ το μηχάνημα, στο τοπικό
# image store πριν ξεκινήσει το build. Το γιατί, αναλυτικά, στο ensureBaseImages
# (lib/utils.sh): χωρίς αυτό ένα πλήρως cached build πεθαίνει σε «Temporary
# failure in name resolution» επειδή το BuildKit πρέπει να λύσει τα FROM tags.
_requireBaseImages() {
  local files=() name path rf df
  [ -n "${BACKENDS_CONTEXT:-}" ] && files+=("${DEPLOY_DIR}/${BACKENDS_CONTEXT}/${ORG}/Dockerfile")
  for name in PORTAL_CONTEXT PORTAL_CONTEXT_FARMER PORTAL_CONTEXT_TAXISNET; do
    path="${!name:-}"
    [ -n "${path}" ] && files+=("${DEPLOY_DIR}/${path}/Dockerfile")
  done
  # Ο registry: ποιο external/ Dockerfile χτίζεται το λέει το compose του φορέα —
  # μία πηγή αλήθειας, όπως και στο βήμα external του ctl.
  rf="${DEPLOY_DIR}/compose/${ORG}/registry.yaml"
  if [ -f "${rf}" ] && [ -n "${EXTERNAL_CONTEXT:-}" ]; then
    df=$(sed -n 's/^[[:space:]]*dockerfile:[[:space:]]*//p' "${rf}" | head -1)
    [ -n "${df}" ] && files+=("${DEPLOY_DIR}/${EXTERNAL_CONTEXT}/${df}")
  fi
  ensureBaseImages "${files[@]}"
}

cmd_build() {
  _load_env
  require_cmd docker
  _requireBuildx
  _requireContexts
  _requireBaseImages
  section "Building images for ${ORG}"
  # An observer org runs no chaincode container, so it needs no chaincode image.
  if grep -q 'entitlement-cc' "${DEPLOY_DIR}/compose/${ORG}/network.yaml"; then
    source "${DEPLOY_DIR}/lib/chaincode.sh"
    ccBuildImages
  else
    info "${ORG} runs no CCaaS containers — skipping chaincode images"
  fi
  info "building backend + portal (compose)"
  compose build
  ok "images built — './org.sh up' will not need to build anything"
}

# ─── lifecycle ────────────────────────────────────────────────────────────────
cmd_enroll() {
  _load_env
  # Every step from here on shells out to the Fabric CLI. The dev driver has always
  # checked the toolchain before doing so; the prod driver never did, so a machine
  # with the wrong (or no) binaries only found out mid-enrolment.
  checkBinaries

  # Enrolling REPLACES every key this org owns — including the orderer's TLS
  # keypair, whose certificate is baked into the channel's consenter mapping in
  # the genesis block. Do that after the channel exists and this node keeps
  # working only until it restarts, at which point it presents a certificate the
  # channel has never heard of and silently drops out of consensus. The window
  # between the mistake and the symptom is what makes it dangerous, so refuse.
  if [ -f "${DEPLOY_DIR}/channel-artifacts/${CHANNEL_NAME}.block" ] && [ "${1:-}" != "--force" ]; then
    error "This machine already holds the genesis block for '${CHANNEL_NAME}'."
    error "Re-enrolling would mint new keys, and the channel still expects the old"
    error "certificates — this org would drop out of consensus on its next restart."
    error "Only re-enrol if the channel is going to be rebuilt afterwards:"
    error "    ./org.sh enroll --force"
    die "refusing to replace identities the channel depends on"
  fi

  ensurePublicNet
  source "${DEPLOY_DIR}/lib/crypto.sh"
  section "Starting CA for ${ORG}"
  compose up -d ca
  enrollSelf "${ORG}"
  exportPublicBundle "${ORG}"

  # The orchestrator also enrols the citizen org it hosts. FarmersMSP is a full
  # Application org in the channel config, so genesis cannot be assembled until
  # its public bundle exists — and nobody else can produce it.
  if topo_is_orch "${ORG}"; then
    section "Starting co-hosted FarmersMSP CA"
    composeFarmers up -d ca
    enrollSelf farmers
    exportPublicBundle farmers
  fi

  # Hand the bundle to the consortium straight away — an enrolled org that never
  # publishes is invisible to genesis assembly, and that failure only shows up
  # much later on the orchestrator as a missing-bundle abort.
  if topo_is_orch "${ORG}"; then
    info "orchestrator: bundle stays local (collect gathers the others)"
  else
    "${SCRIPT_DIR}/exchange.sh" push
  fi
}

cmd_genesis() {
  _load_env
  checkBinaries
  topo_is_orch "${ORG}" || die "genesis assembly runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/channel.sh"; assembleGenesis
  "${SCRIPT_DIR}/exchange.sh" publish
}

# _requireNodeCrypto — the peer and orderer bind-mount their MSP and TLS
# directories. Docker CREATES a missing bind-mount source as an empty root-owned
# directory instead of failing, so bringing the stack up before enrolling leaves
# the node with no identity: it exits or never serves, `join` times out against
# the org's own peer, and the empty directories are then root-owned so the next
# enrol cannot even clean them up. Check before starting anything.
_requireNodeCrypto() {
  topo_is_citizen "${ORG}" && return 0
  local msp_dir base missing=() d
  msp_dir="$(topo_msp_dir "${ORG}")"
  base="${DEPLOY_DIR}/organizations/${msp_dir}"

  for d in "peers/peer0.${ORG}/msp" "peers/peer0.${ORG}/tls"; do
    [ -n "$(find "${base}/${d}" -mindepth 1 -print -quit 2>/dev/null)" ] || missing+=("${d}")
  done
  if topo_has_orderer "${ORG}"; then
    for d in "orderers/orderer0.${ORG}/msp" "orderers/orderer0.${ORG}/tls"; do
      [ -n "$(find "${base}/${d}" -mindepth 1 -print -quit 2>/dev/null)" ] || missing+=("${d}")
    done
  fi
  [ "${#missing[@]}" -eq 0 ] && return 0

  error "This org's node identities are missing or empty:"
  for d in "${missing[@]}"; do error "    organizations/${msp_dir}/${d}"; done
  error "Run './org.sh enroll' first — starting the stack now would let docker"
  error "create these as empty root-owned directories and the peer would never serve."
  die "refusing to start nodes without their crypto"
}

cmd_up() {
  _load_env
  _requireNodeCrypto
  ensurePublicNet
  section "Bringing up ${ORG} stack"
  compose up -d
  if topo_is_orch "${ORG}"; then composeFarmers up -d; composeMailpit up -d; fi
  _checkMeshIsolation
  _checkDiplomaStore
  _checkPortalAuth
  ok "stack up — './org.sh status'"
}

# _checkMeshIsolation — bringing the stack up republishes this org's portal,
# Keycloak and REST API on its mesh address, where by default every other org can
# reach them. The rules that stop that are iptables state, not compose state: they
# do not come back with the containers, and they are gone after a reboot. So the
# one moment the ports go live is the moment to say whether the fence is standing.
#
# It only WARNS. Applying needs root, and `up` deliberately refuses to run as root
# (see _guardRoot) — silently escalating privilege from a routine command is worse
# than an unhardened port you were told about.
_checkMeshIsolation() {
  local h="${DEPLOY_DIR}/infra/harden-mesh.sh"
  [ -x "${h}" ] || return 0
  # «Δεν βλέπω κανόνες» και «δεν μπορώ να δω» δεν είναι το ίδιο εύρημα, και τα δύο
  # έβγαιναν ως ο ίδιος συναγερμός: ένα `org.sh up` από απλό χρήστη κατήγγειλε ως
  # ανασφαλές ένα μηχάνημα που ήταν ήδη hardened. Ένας συναγερμός που χτυπά όταν
  # όλα είναι εντάξει εκπαιδεύει τον operator να τον αγνοεί — και τότε δεν θα
  # ακουστεί ούτε την ημέρα που θα λέει την αλήθεια.
  local out rc=0 n
  out=$(/usr/sbin/iptables -S DOCKER-USER 2>&1) || rc=$?
  if [ "${rc}" -ne 0 ]; then
    if [ "$(id -u)" -ne 0 ]; then
      info "mesh isolation: δεν διαβάζεται χωρίς root — έλεγχος: sudo ${h} --status"
    else
      warn "mesh isolation: δεν μπόρεσα να διαβάσω το DOCKER-USER (${out%%$'\n'*})"
    fi
    return 0
  fi
  n=$(printf '%s' "${out}" | grep -c -- '--comment opekepe-mesh' || true)
  if [ -z "${n}" ] || [ "${n}" = 0 ]; then
    warn "mesh isolation not detected — other orgs may reach this machine's portal/Keycloak/API"
    warn "  check:  sudo ${h} --status"
    warn "  apply:  sudo ${h}"
  else
    ok "mesh isolation active (${n} rules)"
  fi
}

# _checkPortalAuth — η μία ρύθμιση της πύλης που ΔΕΝ διαβάζεται στο τρέξιμο.
#
# Το VITE_KEYCLOAK_URL είναι build arg: το Vite το ψήνει μέσα στο JS bundle. Άρα
# μια πύλη μπορεί να τρέχει με σωστό env και λάθος διεύθυνση σύνδεσης — και το
# λάθος εμφανίζεται μόνο στον browser ΤΟΥ ΧΡΗΣΤΗ, ως «Resource not found» από τον
# Keycloak, αφού ο υπάλληλος έχει ήδη πατήσει «Είσοδος». Καμία εντολή στο
# μηχάνημα δεν το δείχνει: τα containers είναι όλα Running.
#
# Ακριβώς αυτό συνέβη όταν το Keycloak μετακόμισε πίσω από ένα origin
# (https://<ip>/auth): ο ΟΠΕΚΕΠΕ ξαναχτίστηκε, οι υπόλοιποι όχι, και οι πύλες
# τους έδειχναν ακόμη http://<ip>:8080 — μια θύρα χωρίς /auth, δηλαδή 404.
_checkPortalAuth() {
  local img lbl
  img="opekepe-hlf-portal-${ORG}:latest"
  docker image inspect "${img}" >/dev/null 2>&1 || return 0
  [ -n "${KEYCLOAK_URL_PUBLIC:-}" ] || return 0
  lbl="$(docker image inspect -f '{{index .Config.Labels "gr.opekepe.keycloak-url"}}' "${img}" 2>/dev/null || true)"
  if [ -z "${lbl}" ] || [ "${lbl}" = "<no value>" ]; then
    warn "η πύλη χτίστηκε πριν μπει ο έλεγχος — ./org.sh build για να ξέρουμε τι κουβαλάει"
    return 0
  fi
  if [ "${lbl}" != "${KEYCLOAK_URL_PUBLIC}" ]; then
    warn "η πύλη είναι ΧΤΙΣΜΕΝΗ για ${lbl}"
    warn "  ενώ το env αυτού του φορέα λέει ${KEYCLOAK_URL_PUBLIC}"
    warn "  το VITE_KEYCLOAK_URL ψήνεται στο bundle — το login θα σκάει σε 404:"
    warn "  fix:  ./org.sh build && ./org.sh up"
  else
    ok "portal auth URL ✓ (${lbl})"
  fi
}

# _checkDiplomaStore — the young-farmer diploma gate depends on a service whose
# absence is invisible from the outside: the backend still answers, the portal still
# loads, and only a YOUNG applicant hits it — as a bare 502 at the last step of the
# form. The node is merged into the stack by the PRESENCE of the swarm key, so a
# missing key means "silently off". Say it out loud at every `up` instead.
_checkDiplomaStore() {
  [ -f "${DEPLOY_DIR}/compose/${ORG}/ipfs.yaml" ] || return 0
  if [ ! -f "${DEPLOY_DIR}/compose/shared/swarm.key" ]; then
    warn "no compose/shared/swarm.key — Kubo node OFF; young-farmer diploma upload will fail (502)"
    warn "  fix:  ./org.sh init ${ORG}   (orchestrator generates it; other orgs pass IPFS_SWARM_KEY)"
    return 0
  fi
  if ! compose ps --status running --services 2>/dev/null | grep -qx ipfs; then
    warn "diploma store (ipfs.${ORG}) is not running — young-farmer uploads will fail (502)"
    return 0
  fi
  ok "diploma store up (private swarm, ipfs.${ORG})"

  # A node that is up is not a node that is CONNECTED, and that distinction is the
  # whole difference between "one copy" and "two custodians". Neither side reports
  # it on its own: the primary logs a warning nobody reads, the replica logs
  # nothing at all — it simply sits there with zero peers, healthy, holding
  # nothing. Both halves are therefore asserted here, at every `up`.
  if [ -n "${IPFS_REPLICA_API_URL:-}" ]; then
    if curl -fsS -m 5 -X POST "${IPFS_REPLICA_API_URL}/api/v0/id" >/dev/null 2>&1; then
      ok "diploma replica reachable (${IPFS_REPLICA_API_URL})"
    else
      warn "diploma replica ${IPFS_REPLICA_API_URL} does NOT answer — uploads still"
      warn "  succeed but the SECOND copy is not being written. On that machine:"
      warn "    git pull && ./org.sh init <org> && ./org.sh up"
      warn "  then here:  ./org.sh diploma-sync   (back-fills what it missed)"
    fi
  fi
  # And the replica's own half: it is the one node whose RPC faces the mesh, and
  # Kubo's RPC has no authentication of any kind. The firewall is what stands
  # between it and five other orgs, so its ABSENCE is reported as loudly as a dead
  # service. Checked through systemd rather than iptables because reading the
  # ruleset needs root and this runs as the operator.
  case "${IPFS_API_PUBLISH:-}" in
    ""|127.0.0.1:*|localhost:*) : ;;
    *) _checkReplicaFirewall ;;
  esac
}

# _checkReplicaFirewall — is the RULESET IN FORCE the one this checkout describes?
#
# "Is the unit active?" is the easy question and the wrong one: the unit RE-RUNS
# harden-mesh.sh rather than replaying a snapshot, so an active unit only means the
# script ran ONCE, with whatever policy it had at the time. The moment 4001/5001
# were added to that policy the machine was left active, healthy, and unprotected —
# reporting a green line for rules that predate the ports they were written for.
# Comparing the script against the last apply catches exactly that, and needs no
# root: reading the ruleset does, reading two timestamps does not.
_checkReplicaFirewall() {
  local unit=opekepe-mesh-isolation.service script="${DEPLOY_DIR}/infra/harden-mesh.sh"
  if ! systemctl is-active --quiet "${unit}" 2>/dev/null; then
    warn "ΠΡΟΣΟΧΗ: this node publishes Kubo's RPC on ${IPFS_API_PUBLISH%%:*} and mesh"
    warn "  isolation is NOT active. That API takes no credentials of any kind, so"
    warn "  every org on the overlay can read and repin every young farmer's diploma."
    warn "  fix:  sudo ${script} --install"
    return 0
  fi
  local ts applied=0 changed=0
  ts="$(systemctl show -p ActiveEnterTimestamp --value "${unit}" 2>/dev/null || true)"
  [ -n "${ts}" ] && applied="$(date -d "${ts}" +%s 2>/dev/null || echo 0)"
  changed="$(stat -c %Y "${script}" 2>/dev/null || echo 0)"
  if [ "${applied}" -gt 0 ] && [ "${changed}" -gt "${applied}" ]; then
    warn "mesh isolation is active but its rules are OLDER than infra/harden-mesh.sh —"
    warn "  the policy in force is not the one in this checkout, and this machine"
    warn "  publishes the diploma RPC on ${IPFS_API_PUBLISH%%:*}."
    warn "  fix:  sudo systemctl restart ${unit}"
    return 0
  fi
  ok "diploma replica RPC gated by mesh isolation (orchestrator only)"
}

cmd_join() {
  _load_env
  checkBinaries
  source "${DEPLOY_DIR}/lib/channel.sh"

  # Two different paths for the same block, and only the orchestrator ever had
  # both: assembleGenesis WRITES it to channel-artifacts/ (where joinLocal reads
  # it) and PUBLISHES a copy to exchange/ (where every member receives it via
  # exchange.sh pull). A member therefore has the block but not where the join
  # looks, and would fail with "ship it from the orchestrator first" — while
  # holding it all along. Put the received copy where the join expects it.
  local received="${DEPLOY_DIR}/exchange/${CHANNEL_NAME}.block"
  local expected="${DEPLOY_DIR}/channel-artifacts/${CHANNEL_NAME}.block"
  [ -f "${received}" ] \
    || die "exchange/${CHANNEL_NAME}.block missing — run './exchange.sh pull' (orchestrator must have published it)"
  if [ ! -f "${expected}" ] || ! cmp -s "${received}" "${expected}"; then
    mkdir -p "${DEPLOY_DIR}/channel-artifacts"
    cp "${received}" "${expected}"
    info "genesis block staged → channel-artifacts/${CHANNEL_NAME}.block"
  fi

  # This org's admin identity must exist, and — more importantly — must still
  # chain to the CA root that went into the genesis block. './org.sh reset' wipes
  # organizations/fabric-ca, so a re-enrol afterwards mints a BRAND NEW CA root;
  # the channel would then reject every identity this org presents, with errors
  # about unknown MSPs rather than anything pointing at the real cause.
  local msp_dir admin_msp local_root published_root
  msp_dir="$(topo_msp_dir "${ORG}")"
  admin_msp="${DEPLOY_DIR}/organizations/${msp_dir}/users/Admin@${ORG}/msp"
  [ -d "${admin_msp}" ] \
    || die "missing ${admin_msp} — this org's crypto is gone; run './org.sh enroll' (see the warning below first)"

  # `|| true` on both: a missing cacerts dir makes ls exit non-zero, which pipefail
  # hands to the assignment and set -e turns into a silent abort of the join — the
  # empty-string case the very next line is written to handle never gets a chance
  # to run.
  local_root=$(ls "${DEPLOY_DIR}/organizations/${msp_dir}/msp/cacerts/"*.pem 2>/dev/null | head -1 || true)
  published_root=$(ls "${DEPLOY_DIR}/exchange/$(topo_msp_id "${ORG}")/msp/cacerts/"*.pem 2>/dev/null | head -1 || true)
  if [ -n "${local_root}" ] && [ -n "${published_root}" ] && ! cmp -s "${local_root}" "${published_root}"; then
    error "This machine's CA root no longer matches the one published for $(topo_msp_id "${ORG}")."
    error "The channel was created with the published root, so nothing this org"
    error "signs will be accepted. That happens when crypto is regenerated after"
    error "the genesis block was built (e.g. './org.sh reset' then './org.sh enroll')."
    error "Tell the orchestrator — the channel has to be rebuilt, or this org's MSP"
    error "updated in the channel config."
    die "CA root mismatch — refusing to join with an identity the channel cannot verify"
  fi

  _waitForLocalNodes
  joinLocal "${ORG}"
}

# _waitForLocalNodes — block until this machine's own peer (and orderer) are
# actually serving. `org.sh up` returns as soon as docker has STARTED the
# containers, but a Fabric peer needs several seconds more before it accepts
# gRPC. Running join immediately fails as "connection refused" or "context
# deadline exceeded" against the org's OWN node — which reads like a mesh or
# firewall problem and sends you looking in entirely the wrong place.
#
# The probe is the real client call, not the operations /healthz endpoint. That
# endpoint permanently reports 503 in this deployment: the peer's built-in health
# checker pings the Docker daemon, and we deliberately do NOT mount docker.sock
# into the peer — under CCaaS the chaincode runs as its own container, so the peer
# never needs to launch anything, and handing it the socket would be a container
# escape waiting to happen. A readiness gate on /healthz would therefore wait
# forever on a perfectly healthy node.
_waitForLocalNodes() {
  local mspid msp_dir i
  mspid="$(topo_msp_id "${ORG}")"; msp_dir="$(topo_msp_dir "${ORG}")"

  info "waiting for peer0.${ORG} to accept requests..."
  local last=""
  for i in $(seq 1 60); do
    if last=$(CORE_PEER_TLS_ENABLED=true \
       CORE_PEER_LOCALMSPID="${mspid}" \
       CORE_PEER_TLS_ROOTCERT_FILE="${DEPLOY_DIR}/organizations/${msp_dir}/peers/peer0.${ORG}/tls/ca.crt" \
       CORE_PEER_MSPCONFIGPATH="${DEPLOY_DIR}/organizations/${msp_dir}/users/Admin@${ORG}/msp" \
       CORE_PEER_ADDRESS="$(peer_address "${ORG}")" \
       peer channel list 2>&1); then
      break
    fi
    if [ "${i}" -eq 60 ]; then
      # Show what actually went wrong. A silent timeout cannot distinguish "the
      # node is still booting" from "it is up but rejects this identity" or "the
      # published port is not reachable from this host" — three very different
      # problems that all look identical when the probe swallows its output.
      error "peer0.${ORG} still not answering after 60s. Last error:"
      echo "${last}" | grep -vE '^\s*$' | tail -3 | sed 's/^/      /' >&2
      error "Check:  ./org.sh logs peer0   ·   getent hosts peer0.${ORG}   ·   ip -4 addr show wg0"
      die "local peer unreachable"
    fi
    sleep 1
  done
  ok "peer0.${ORG} ready"

  if topo_has_orderer "${ORG}"; then
    local tls="${DEPLOY_DIR}/organizations/${msp_dir}/orderers/orderer0.${ORG}/tls"
    info "waiting for orderer0.${ORG} admin endpoint..."
    for i in $(seq 1 60); do
      osnadmin channel list -o "$(orderer_admin_address "${ORG}")" \
        --ca-file "${tls}/ca.crt" --client-cert "${tls}/server.crt" \
        --client-key "${tls}/server.key" >/dev/null 2>&1 && break
      [ "${i}" -eq 60 ] && die "orderer0.${ORG} still not answering after 60s — './org.sh logs orderer0'"
      sleep 1
    done
    ok "orderer0.${ORG} ready"
  fi
}

# ─── Ο ΚΥΚΛΟΣ ΖΩΗΣ ΤΟΥ CHAINCODE, ΑΡΘΡΩΣΗ-ΑΡΘΡΩΣΗ ────────────────────────────
#
#   package  →  install  →  approve  →  commit
#   (orch)      (καθένας)   (καθένας)   (orch, μία φορά για το κανάλι)
#
# Το './deploy/ctl up contracts' τα τρέχει και τα τέσσερα ως ΕΝΑ βήμα, και αυτό
# είναι το κανονικό μονοπάτι μιας εγκατάστασης. Οι εντολές εδώ είναι το ίδιο
# πράγμα σπασμένο στις αρθρώσεις που ορίζει το ίδιο το Fabric — για τον χειριστή
# που πρέπει να δει πού ακριβώς σταμάτησε μια ανάπτυξη, να επαναλάβει ΕΝΑ σκέλος,
# ή να παρουσιάσει τον κύκλο ζωής βήμα-βήμα. Καλούν τις ΙΔΙΕΣ συναρτήσεις της
# lib/chaincode.sh με το ενιαίο βήμα· δεν υπάρχει δεύτερη υλοποίηση.
#
# Σε ΗΔΗ ΑΝΑΠΤΥΓΜΕΝΟ κανάλι κάθε βήμα είναι idempotent και το δηλώνει ("already
# committed at sequence N — nothing to do"). Για να ξανατρέξει ο κύκλος αληθινά
# πάνω σε ζωντανό κανάλι χρειάζεται ΝΕΑ ακολουθία: CC_FORCE_REDEFINE=1 στα
# cc-approve ΚΑΙ cc-commit — και τότε πρέπει να έχουν εγκρίνει ΟΛΟΙ οι φορείς που
# ο orchestrator βάζει στο commit, αλλιώς εκείνο κόβεται με "definition not
# agreed to by this org".
cmd_cc_package() {
  _load_env
  checkBinaries
  topo_is_orch "${ORG}" || die "cc-package runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/chaincode.sh"; ccPackageAll
  # recreate this org's CCaaS containers now that the real package IDs exist
  compose up -d entitlement-cc subsidy-cc policy-cc
  # …and hand the packages + IDs to everyone else, or their approvals would be
  # computed against a different package ID and the commit would never satisfy.
  "${SCRIPT_DIR}/exchange.sh" publish
}
cmd_cc_deploy() {
  _load_env
  checkBinaries
  source "${DEPLOY_DIR}/lib/chaincode.sh"
  [ -f "${DEPLOY_DIR}/exchange/chaincode/package-ids.env" ] \
    || die "exchange/chaincode/package-ids.env missing — run './exchange.sh pull' first"
  # bring up own CCaaS containers with the shipped package IDs, then install/approve
  compose up -d entitlement-cc subsidy-cc policy-cc 2>/dev/null || true
  ccInstallApprove "${ORG}"
}
# install ΜΟΝΟ: το πακέτο κατεβαίνει στο peer αυτού του μηχανήματος. Τοπική πράξη,
# καμία συναλλαγή, κανένας orderer — γι' αυτό είναι και το μόνο σκέλος που δεν
# μπορεί να αποτύχει για λόγο που αφορά άλλον φορέα.
cmd_cc_install() {
  _load_env
  checkBinaries
  source "${DEPLOY_DIR}/lib/chaincode.sh"
  [ -f "$(packageIdsFile)" ] \
    || die "exchange/chaincode/package-ids.env missing — $(topo_orchestrator) runs './org.sh cc-package', then you './org/exchange.sh pull'"
  ccInstall "${ORG}"
}

# approve ΜΟΝΟ: αυτός ο φορέας υπογράφει τον ορισμό. ΕΙΝΑΙ συναλλαγή — πάει στον
# orderer και γράφεται στο κανάλι — αλλά δεσμεύει μόνο αυτόν τον φορέα.
cmd_cc_approve() {
  _load_env
  checkBinaries
  source "${DEPLOY_DIR}/lib/chaincode.sh"
  [ -f "$(packageIdsFile)" ] \
    || die "exchange/chaincode/package-ids.env missing — $(topo_orchestrator) runs './org.sh cc-package', then you './org/exchange.sh pull'"
  ccApprove "${ORG}"
}

cmd_cc_commit() {
  _load_env
  checkBinaries
  topo_is_orch "${ORG}" || die "cc-commit runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/chaincode.sh"; ccCommitAll
}

# ─── diploma-sync: make the replica hold everything the primary holds ─────────
#
# Replication happens at UPLOAD time (backends/internal/ipfs::Replicate) and only
# then. That is the right place for it and the wrong place for everything that
# happened BEFORE the replica existed: every diploma uploaded while the second
# machine was unreachable — or, as here, while its node had never been published
# to the mesh at all — sits on the primary and nowhere else, and no future upload
# will ever go back for it.
#
# So this is the catch-up, and it is deliberately dumb: every recursive pin on the
# primary is pinned on the replica. Not "every diploma in the registry" — the node
# itself is the authority on what it is holding, needs no database, and a CID that
# is already there costs one no-op call. Run it after any window where the two were
# apart; it is idempotent and safe to repeat.
cmd_diploma_sync() {
  _load_env
  [ -f "${DEPLOY_DIR}/compose/${ORG}/ipfs.yaml" ] \
    || die "${ORG} runs no Kubo node — nothing to replicate from"
  [ -n "${IPFS_REPLICA_API_URL:-}" ] \
    || die "IPFS_REPLICA_API_URL is empty — this machine has no replica configured (./org.sh init ${ORG})"
  compose ps --status running --services 2>/dev/null | grep -qx ipfs \
    || die "ipfs.${ORG} is not running — './org.sh up' first"

  section "Diploma replication → ${IPFS_REPLICA_API_URL}"

  # The replica's PeerID is asked of the replica, never configured: a Kubo repo
  # generates its identity on first init, so any copy of it written down here
  # would be wrong the first time that machine is rebuilt.
  local rid rhost proto
  rid="$(curl -fsS -m 15 -X POST "${IPFS_REPLICA_API_URL}/api/v0/id" 2>/dev/null \
        | sed -n 's/.*"ID":"\([^"]*\)".*/\1/p')"
  [ -n "${rid}" ] || die "the replica at ${IPFS_REPLICA_API_URL} did not answer /api/v0/id — is its stack up, are its ports published (./org.sh init && ./org.sh up there), does the mesh reach it?"
  rhost="${IPFS_REPLICA_API_URL#*://}"; rhost="${rhost%%/*}"; rhost="${rhost%%:*}"
  case "${rhost}" in
    *[!0-9.]*) proto=dns4 ;;   # a name — dev's container alias
    *)         proto=ip4  ;;   # an address — prod's mesh IP
  esac
  info "replica peer ${rid}"

  # Dial FIRST, from the primary. Two nodes gated by a swarm key have no discovery
  # between them (no DHT worth the name, no mDNS across machines), so the pin below
  # would sit there fetching a block from a peer it has never met until it timed out.
  compose exec -T ipfs ipfs swarm connect "/${proto}/${rhost}/tcp/${IPFS_SWARM_PORT}/p2p/${rid}" >/dev/null \
    || die "cannot dial the replica's swarm at ${rhost}:${IPFS_SWARM_PORT} — same swarm.key on both? port published there? mesh up?"
  ok "swarm connected"

  local cid total=0 done_=0 failed=0
  while read -r cid; do
    [ -n "${cid}" ] || continue
    total=$((total + 1))
    # Generous timeout: pin/add on the replica BLOCKS while it pulls the blocks
    # over the freshly dialled connection, so this covers a transfer, not an RPC.
    if curl -fsS -m 180 -X POST "${IPFS_REPLICA_API_URL}/api/v0/pin/add?arg=${cid}" >/dev/null 2>&1; then
      done_=$((done_ + 1)); ok "  ${cid}"
    else
      failed=$((failed + 1)); warn "  ${cid} — NOT replicated"
    fi
  done < <(compose exec -T ipfs ipfs pin ls --type=recursive -q 2>/dev/null | tr -d '\r')

  echo ""
  if [ "${failed}" -gt 0 ]; then
    warn "${done_}/${total} objects on the replica, ${failed} failed"
    return 1
  fi
  ok "${done_}/${total} objects pinned on the replica — both custodians hold every diploma"
}

# ─── cc-status: who has what, at each of the three levels ─────────────────────
# Three different things get confused constantly, and each answers a different
# question:
#   INSTALLED  — the package sits on THIS org's peer. Local, per machine.
#   APPROVED   — this org signed off on a definition. Channel-wide record, per org.
#   COMMITTED  — the definition is active on the channel. One answer for everyone.
# An org can have a package installed and never have approved it; a definition can
# be approved by enough orgs and still not be committed. Showing all three side by
# side is the only way to see where a rollout actually stopped.
cmd_cc_status() {
  _load_env
  checkBinaries
  source "${DEPLOY_DIR}/lib/chaincode.sh"
  export FABRIC_LOGGING_SPEC=error
  _ownPeerEnv "${ORG}"

  # A peer that never joined the channel cannot answer a single channel query, and
  # both sections below then render a fully populated channel as empty — "nothing
  # committed yet" plus a blank approvals table. That reads like a lifecycle
  # failure and sends you hunting for a commit that already happened months of
  # blocks ago, when the actual gap is one './org.sh join'. Say so first.
  local joined=yes
  peer channel list 2>/dev/null | grep -qx "${CHANNEL_NAME}" || joined=no

  section "Installed on peer0.${ORG} (this machine only)"
  peer lifecycle chaincode queryinstalled 2>/dev/null \
    | grep -E '^Package ID' | sed 's/^/  /' || info "  none"

  section "Committed on '${CHANNEL_NAME}' (the same for every org)"
  if [ "${joined}" = no ]; then
    warn "  peer0.${ORG} has NOT joined '${CHANNEL_NAME}' — it cannot read channel state"
    warn "  This says nothing about the channel itself, which is unaffected."
    warn "  Fix:  ./exchange.sh pull && ./org.sh join"
  else
    peer lifecycle chaincode querycommitted --channelID "${CHANNEL_NAME}" 2>/dev/null \
      | grep -E '^Name:' | sed 's/^/  /' || info "  nothing committed yet"
  fi

  section "Approvals per chaincode (channel-wide record)"
  local cc pol col
  for cc in policy-chaincode entitlement-chaincode subsidy-chaincode; do
    case "${cc}" in
      policy-chaincode)      pol="${POL_POLICY}"; col="" ;;
      entitlement-chaincode) pol="${ENT_POLICY}"; col="--collections-config ${CC_EXCHANGE}/collections/entitlement.json" ;;
      subsidy-chaincode)     pol="${SUB_POLICY}"; col="--collections-config ${CC_EXCHANGE}/collections/subsidy.json" ;;
    esac
    printf '  %-22s ' "${cc}"
    if [ "${joined}" = no ]; then echo "unknown (peer not on channel)"; continue; fi
    # Once a definition is committed, checkcommitreadiness can only be asked about
    # the NEXT sequence. On a settled channel nobody has approved that one, so the
    # row would be all ✗ for a chaincode that is live and working — hence the
    # committed state is what gets reported. But DURING a redefinition (a second
    # sequence being rolled out over a running channel) that same row is the only
    # thing that answers "who is still missing before the commit can pass", and
    # printing just "LIVE (Sequence: 1)" hides it completely. So: report LIVE, and
    # add the pending row ONLY when at least one org has actually approved the
    # next sequence — no noise on a settled channel, full picture during a rollout.
    # `|| true` — see lib/chaincode.sh::_committedSeqIfApproved. Nothing committed
    # yet is the normal state of a fresh channel, but it makes this pipeline exit
    # non-zero, and pipefail + set -e would kill cc-status mid-row: the diagnostic
    # you reach for when a rollout stalled would itself die, right after printing
    # the first chaincode name and before saying anything about approvals.
    local committed
    committed=$(peer lifecycle chaincode querycommitted --channelID "${CHANNEL_NAME}" \
                  --name "${cc}" 2>/dev/null | grep -oE 'Sequence: [0-9]+' | head -1 || true)
    if [ -n "${committed}" ]; then
      printf 'LIVE (%s)' "${committed}"
      local pend nextcommitted
      nextcommitted="$(_nextSeq "${cc}" "${ORG}")"
      _ownPeerEnv "${ORG}"
      pend=$(peer lifecycle chaincode checkcommitreadiness --channelID "${CHANNEL_NAME}" \
               --name "${cc}" --version "${CC_VERSION}" --sequence "${nextcommitted}" \
               --signature-policy "${pol}" ${col} --output json 2>/dev/null \
             | python3 -c 'import json,sys
d=json.load(sys.stdin); a=d["approvals"]; n=sum(1 for v in a.values() if v)
if n: print(" ".join(k.replace("MSP","")+("✓" if v else "✗") for k,v in sorted(a.items())) + "   [%d/%d approved]" % (n, len(a)))' 2>/dev/null || true)
      [ -n "${pend}" ] && printf '  ·  ΕΚΚΡΕΜΕΙ seq %s: %s' "${nextcommitted}" "${pend}"
      echo ""
      continue
    fi
    # Ask OUR OWN peer for the next sequence, and re-assert our env afterwards:
    # _nextSeq exports CORE_PEER_* for whichever org it queried, which would carry
    # into the remaining loop iterations.
    local nextseq; nextseq="$(_nextSeq "${cc}" "${ORG}")"
    _ownPeerEnv "${ORG}"
    peer lifecycle chaincode checkcommitreadiness --channelID "${CHANNEL_NAME}" \
      --name "${cc}" --version "${CC_VERSION}" --sequence "${nextseq}" \
      --signature-policy "${pol}" ${col} --output json 2>/dev/null \
      | python3 -c 'import json,sys
d=json.load(sys.stdin); a=d["approvals"]; n=sum(1 for v in a.values() if v)
print(" ".join(k.replace("MSP","")+("✓" if v else "✗") for k,v in sorted(a.items())) + "   [%d/%d approved]" % (n, len(a)))' 2>/dev/null \
      || echo "(could not read)"
  done
}

cmd_down() {
  _load_env
  local extra=()
  if [ "${1:-}" = "--clean" ]; then
    warn "Removing containers AND volumes (ledger wiped)"
    extra=(--volumes)
  fi
  compose down "${extra[@]}" --remove-orphans
  if topo_is_orch "${ORG}"; then
    composeFarmers down "${extra[@]}" --remove-orphans
    composeMailpit down "${extra[@]}" --remove-orphans
  fi
}
cmd_restart() { _load_env; compose restart "${@:-}"; }
cmd_status()  {
  _load_env
  compose ps
  if topo_is_orch "${ORG}"; then section "Co-hosted FarmersMSP"; composeFarmers ps; fi
}
# No forced -f. A follow stream never reaches EOF, so the natural diagnostic —
# `./org.sh logs backend | tail -30` — hung forever and read as "the command is
# stuck", which is the exact opposite of the answer being looked for on a
# crash-looping container. Pass the caller's flags straight through instead:
#   ./org.sh logs backend            ./org.sh logs -f backend
#   ./org.sh logs --tail 30 backend  ./org.sh logs --since 10m backend
cmd_logs()    { _load_env; compose logs "$@"; }

# ─── autostart: το stack ανεβαίνει μόνο του σε κάθε boot ──────────────────────
# Τα containers έχουν restart: unless-stopped, που καλύπτει το «πέθανε η
# διεργασία». ΔΕΝ καλύπτει το «λείπει το container»: μετά από ένα `down`, μετά
# από compose αρχείο που άλλαξε, ή μετά από docker που δεν σηκώθηκε στο boot, δεν
# υπάρχει τίποτα να επανεκκινηθεί και το μηχάνημα ανεβαίνει με άδειο stack —
# σιωπηλά, γιατί το Fabric των υπολοίπων συνεχίζει κανονικά.
#
# Το unit τρέχει `org.sh up`, που είναι idempotent και δηλωτικό: φέρνει ό,τι
# λείπει, αφήνει ό,τι τρέχει. Δηλαδή το boot συγκλίνει στην ΙΔΙΑ κατάσταση που
# περιγράφουν τα compose αρχεία, όχι σε ό,τι έτυχε να θυμάται ο docker.
#
# User=<κάτοχος του repo>: το org.sh αρνείται να τρέξει ως root (_guardRoot) και
# ένα unit που θα το παραβίαζε θα γέμιζε το repo root-owned αρχεία, σπάζοντας
# κάθε επόμενη εντολή του χειριστή. Ο κάτοχος διαβάζεται από τον δίσκο αντί να
# ρυθμίζεται: δεν υπάρχει τιμή να αποκλίνει ανά μηχάνημα.
_AUTOSTART_UNIT="/etc/systemd/system/opekepe-stack.service"

cmd_autostart() {
  local action="${1:-install}"

  if [ "${action}" = status ]; then
    systemctl status --no-pager opekepe-stack.service 2>&1 | head -20
    return 0
  fi

  [ "$(id -u)" -eq 0 ] || die "χρειάζεται root για να γράψει στο ${_AUTOSTART_UNIT} — sudo ./org.sh autostart ${action}"

  if [ "${action}" = remove ]; then
    systemctl disable --now opekepe-stack.service >/dev/null 2>&1 || true
    rm -f "${_AUTOSTART_UNIT}"
    systemctl daemon-reload
    ok "το autostart αφαιρέθηκε"
    return 0
  fi
  [ "${action}" = install ] || die "χρήση: ./org.sh autostart [install|remove|status]"

  # ORG δεν έχει οριστεί εδώ (το cmd_autostart δεν κάνει _load_env — δεν χρειάζεται
  # το env, μόνο το όνομα για την περιγραφή του unit).
  local org owner group
  org="$(ORG='' prod_this_org 2>/dev/null || echo '?')"
  owner="$(stat -c %U "${DEPLOY_DIR}")"
  group="$(stat -c %G "${DEPLOY_DIR}")"
  [ "${owner}" = root ] && die "το repo ανήκει στον root — το org.sh δεν τρέχει ως root· διόρθωσε πρώτα: chown -R <χρήστης> ${DEPLOY_DIR}/.."

  # Χωρίς docker group το unit θα αποτύχει στο boot, και το μόνο ίχνος θα είναι
  # μια γραμμή στο journal που κανείς δεν κοιτάει πριν χαλάσει κάτι.
  id -nG "${owner}" | tr ' ' '\n' | grep -qx docker \
    || warn "ο χρήστης ${owner} ΔΕΝ είναι στο group docker — το unit θα αποτύχει: usermod -aG docker ${owner}"

  cat > "${_AUTOSTART_UNIT}" <<EOF
# Γραμμένο από ./org.sh autostart install — μη το επεξεργάζεσαι με το χέρι.
[Unit]
Description=ΟΠΕΚΕΠΕ consortium stack (${org})
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
User=${owner}
Group=${group}
WorkingDirectory=${DEPLOY_DIR}/org
ExecStart=${DEPLOY_DIR}/org/org.sh up
# Πρώτο boot μετά από build τραβάει images· 10 λεπτά είναι άνετα αρκετά και
# αποτρέπουν ένα unit που «κόλλησε» να μένει για πάντα σε activating.
TimeoutStartSec=600

[Install]
WantedBy=multi-user.target
EOF

  systemctl daemon-reload
  systemctl enable opekepe-stack.service >/dev/null
  ok "εγκαταστάθηκε: ${_AUTOSTART_UNIT} (User=${owner})"
  ok "δοκιμή τώρα:   sudo systemctl start opekepe-stack && ./org.sh status"
  ok "τι έκανε:      journalctl -u opekepe-stack -b"
}

# ─── dispatch ─────────────────────────────────────────────────────────────────
# ── the deployment lifecycle now lives in the step driver ─────────────────────
#
# `enroll`, `genesis`, `up`, `join` and `contracts` were this file's own
# implementation of a bring-up. The SAME work is now in deploy/steps/*, which the
# dev host runs too — so what is exercised a hundred times on a laptop is
# literally the code that runs on six machines, instead of a second
# implementation that merely resembles it.
#
# They still work. They forward, with the equivalent named step printed, so an
# operator following the old runbook is told the new vocabulary rather than
# silently taking a different path.
#
# ΤΑ cc-* ΔΕΝ ΠΡΟΩΘΟΥΝΤΑΙ, και αυτό είναι σκόπιμο. Προωθούνταν — και τα τρία στο
# ίδιο `ctl up contracts` — οπότε cc-package, cc-deploy και cc-commit έκαναν κατά
# λέξη την ίδια δουλειά και τύπωναν την ίδια έξοδο: ο κύκλος ζωής του Fabric
# (package · install · approve · commit) γινόταν ένα αδιαίρετο μπλοκ, ακριβώς τη
# στιγμή που ο χειριστής χρειάζεται να δει σε ΠΟΙΑ από τις τέσσερις αρθρώσεις
# βρίσκεται. Καλούν πλέον τις διακριτές συναρτήσεις της lib/chaincode.sh — τις
# ίδιες που καλεί και το ενιαίο βήμα. Για το ενιαίο βήμα: './org.sh contracts'.
_ctl() {
  local step="$1"; shift || true
  info "→ ./deploy/ctl up ${step}"
  "${DEPLOY_DIR}/ctl" up "${step}" "$@"
}

CMD="${1:-help}"; shift || true
_guardRoot "${CMD}"
case "${CMD}" in
  # ── this machine's own identity and layout (nothing else can do these) ──────
  init)       cmd_init "$@" ;;
  hosts)      cmd_hosts ;;
  sparse)     cmd_sparse "${1:-}" ;;
  build)      cmd_build ;;
  autostart)  cmd_autostart "${1:-install}" ;;

  # ── lifecycle → the shared steps ───────────────────────────────────────────
  enroll)     _ctl identity ;;
  genesis)    _ctl ordering ;;
  up)         "${DEPLOY_DIR}/ctl" up ;;
  join)       _ctl ordering && _ctl ledger ;;
  contracts)  _ctl contracts ;;
  status)     "${DEPLOY_DIR}/ctl" status ;;
  down)       "${DEPLOY_DIR}/ctl" down ;;
  reset)      "${DEPLOY_DIR}/ctl" reset ;;
  nuke)       "${DEPLOY_DIR}/ctl" nuke ;;

  # ── ο κύκλος ζωής του chaincode, άρθρωση-άρθρωση (το ενιαίο βήμα: 'contracts')
  cc-package)    cmd_cc_package ;;
  cc-install)    cmd_cc_install ;;
  cc-approve)    cmd_cc_approve ;;
  cc-deploy)     cmd_cc_deploy ;;
  cc-commit)     cmd_cc_commit ;;

  # ── inspection and per-service surgery ─────────────────────────────────────
  cc-status)     cmd_cc_status ;;
  diploma-sync)  cmd_diploma_sync ;;
  restart)    "${DEPLOY_DIR}/ctl" restart "$(prod_this_org)" "${1:-}" ;;
  logs)       cmd_logs "$@" ;;

  help|*)     grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//' ;;
esac

#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/utils.sh — shared foundation for BOTH modes (dev single-host & prod
# per-VM). Sourced by deploy/ctl (both modes) and org/org.sh (this machine's setup)
# and by the other lib modules. Do not execute directly.
#
# The ONE thing that differs between modes is the ENDPOINT a host-run Fabric CLI
# (fabric-ca-client / peer / osnadmin) dials to reach a container:
#   • dev  — every org shares one host, so each container publishes on a UNIQUE
#            host port (row-index formula, rendered by tools/gen-env.sh); the CLI
#            dials  localhost:<host-port>.
#   • prod — every org runs on its OWN VM, so ports are ROLE-STANDARD and the FQDN
#            (peer0.<org>, ca.<org>, …) — resolved via the /etc/hosts fragment —
#            disambiguates; the CLI dials  <fqdn>:<role-port>.
# Everything else (the fabric-ca-client / peer command sequences, the crypto MSP
# layout, the SmartBFT configtx) is identical, so it lives ONCE in the lib modules
# and the endpoint resolvers below are the only branch on ${MODE}.
# ═══════════════════════════════════════════════════════════════════════════════

# ─── Mode ─────────────────────────────────────────────────────────────────────
# dev  : single host, localhost:<host-port>   (default — network.sh)
# prod : per VM,      <fqdn>:<role-port>       (org.sh exports MODE=prod)
export MODE="${MODE:-dev}"

# ─── Role-standard container ports (identical on every host, both modes) ───────
export CA_PORT=7054
export PEER_PORT=7051
export PEER_CC_PORT=7052
export PEER_OPS_PORT=9444
export ORDERER_PORT=7050
export ORDERER_ADMIN_PORT=7053
export ORDERER_OPS_PORT=17050
export COUCHDB_PORT=5984
export BACKEND_PORT=8090
export PORTAL_PORT=443
# Παρατηρησιμότητα. Και οι δύο δημοσιεύονται ΜΟΝΟ σε loopback στο prod (βλ.
# org.sh::_render_env) — είναι ιδιωτικά εργαλεία του φορέα, όχι υπηρεσίες της
# κοινοπραξίας, ακριβώς όπως το CouchDB και το Postgres.
export PROMETHEUS_PORT=9090
export GRAFANA_PORT=3000
# A citizen org (FarmersMSP) has no machine of its own — the orchestrator hosts its
# CA alongside its own, so in prod that one CA cannot also own the standard 7054 on
# the orchestrator's address. It gets a second port on the SAME host instead.
export CITIZEN_CA_PORT=7154

# ─── ΠΟΙΟΣ ΤΡΕΧΕΙ ΤΟΝ CONNECTOR ───────────────────────────────────────────────
#
# Ο connector διαβάζει το ιδιωτικό κλειδί του backend@<org> από ένα keystore που
# είναι —σωστά— 0700 και ανήκει στον ΧΕΙΡΙΣΤΗ που έτρεξε το org.sh (το
# steps/identity.sh::_assert_crypto_writable το επιβάλλει κιόλας). Τα Dockerfile
# όμως φτιάχνουν χρήστη με ΚΑΡΦΩΤΟ uid 1000. Οπότε ο connector ξεκινούσε μόνο
# εκεί όπου ο λογαριασμός του χειριστή ΤΥΧΑΙΝΕ να είναι ο 1000 — στα πέντε από τα
# έξι μηχανήματα, κατά σύμπτωση. Στο έκτο:
#
#     panic: private key not found for backend@regional:
#       open /network/organizations/.../keystore: permission denied
#
# Και επειδή το compose δηλώνει `restart: unless-stopped`, ο κύκλος πανικού →
# επανεκκίνησης κρατούσε το container ζωντανό-και-άχρηστο για πάντα: το βήμα
# `connectors` περίμενε 180 δευτερόλεπτα κάτι που δεν επρόκειτο να συμβεί.
#
# Η ταυτότητα με την οποία τρέχει ο connector ΠΡΕΠΕΙ να είναι αυτή που κατέχει το
# υλικό που του δίνουμε — ιδιότητα ΤΟΥ ΜΗΧΑΝΗΜΑΤΟΣ, όχι της εικόνας.
#
# ── ΓΙΑΤΙ ΕΔΩ ΚΑΙ ΟΧΙ ΣΤΟ lib/compose.sh ────────────────────────────────────
# Γιατί υπάρχουν ΔΥΟ δρόμοι προς το docker compose: το ctl (που περνά από το
# lib/compose.sh) και το org/org.sh (που έχει δική του compose()). Μόνο αυτό το
# αρχείο το κάνουν source ΚΑΙ ΤΑ ΔΥΟ. Αν ζούσε στο compose.sh, ένα `./org.sh up`
# —δηλαδή η εντολή που επιβάλλει η παγίδα των ':pending' package ids— θα ξανα-
# έφτιαχνε τον connector με uid 1000 και το σφάλμα θα επέστρεφε σιωπηλά.
export CRYPTO_UID="${CRYPTO_UID:-$(id -u)}"
export CRYPTO_GID="${CRYPTO_GID:-$(id -g)}"

# ─── Colour logging ───────────────────────────────────────────────────────────
if [ -t 1 ]; then
  _C_BOLD='\033[1m'; _C_RST='\033[0m'; _C_GRN='\033[0;32m'
  _C_YLW='\033[1;33m'; _C_CYN='\033[0;36m'; _C_RED='\033[0;31m'
else
  _C_BOLD=''; _C_RST=''; _C_GRN=''; _C_YLW=''; _C_CYN=''; _C_RED=''
fi
section() { echo -e "\n${_C_BOLD}${_C_CYN}━━ $* ━━${_C_RST}"; }
info()    { echo -e "  $*"; }
ok()      { echo -e "  ${_C_GRN}✓${_C_RST} $*"; }
warn()    { echo -e "  ${_C_YLW}⚠${_C_RST}  $*" >&2; }
error()   { echo -e "  ${_C_RED}✗${_C_RST}  $*" >&2; }
die()     { error "$*"; exit 1; }

# ─── Topology (single source of truth) ─────────────────────────────────────────
_LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="${DEPLOY_DIR:-$(cd "${_LIB_DIR}/.." && pwd)}"
export TOPOLOGY="${TOPOLOGY:-${DEPLOY_DIR}/topology.conf}"

# Column index (1-based) for a named field in topology.conf.
_topo_col() {
  case "$1" in
    org) echo 1;; ip) echo 2;; msp_id) echo 3;; msp_dir) echo 4;;
    has_orderer) echo 5;; consenter) echo 6;; role) echo 7;;
    portal) echo 8;; vcpu) echo 9;; mem_mb) echo 10;;
    *) die "unknown topology field: $1";;
  esac
}

# topo_orgs — print all org keys in declared order.
topo_orgs() {
  grep -vE '^\s*(#|$)' "${TOPOLOGY}" | awk '{print $1}'
}

# topo_field <org> <field> — print one field for one org.
topo_field() {
  local org="$1" col
  col="$(_topo_col "$2")"
  grep -vE '^\s*(#|$)' "${TOPOLOGY}" | awk -v o="${org}" -v c="${col}" \
    '$1==o {print $c; found=1} END{if(!found) exit 3}' \
    || die "org '${org}' not found in ${TOPOLOGY}"
}

topo_ip()          { topo_field "$1" ip; }
topo_msp_id()      { topo_field "$1" msp_id; }
topo_msp_dir()     { topo_field "$1" msp_dir; }
topo_consenter()   { topo_field "$1" consenter; }
topo_role()        { topo_field "$1" role; }
topo_portal()      { topo_field "$1" portal; }
topo_vcpu()        { topo_field "$1" vcpu; }
topo_mem()         { topo_field "$1" mem_mb; }
topo_has_orderer() { [ "$(topo_field "$1" has_orderer)" = "yes" ]; }
topo_is_orch()     { [ "$(topo_field "$1" role)" = "orchestrator" ]; }
# topo_is_citizen — client-only org (role=citizen): CA + MSP only, NO peer/orderer/
# couch/backend/portal/chaincode. Used by FarmersMSP (self-custody αγρότες).
topo_is_citizen()  { [ "$(topo_field "$1" role)" = "citizen" ]; }

# topo_orderer_orgs — print only the orgs that run a SmartBFT consenter.
topo_orderer_orgs() {
  local o
  for o in $(topo_orgs); do topo_has_orderer "$o" && echo "$o"; done
}

# topo_orchestrator — print the org key whose role is orchestrator.
topo_orchestrator() {
  local o
  for o in $(topo_orgs); do
    [ "$(topo_role "$o")" = "orchestrator" ] && { echo "$o"; return 0; }
  done
  die "no orchestrator defined in ${TOPOLOGY}"
}

# topo_index <org> — 0-based row index among data rows (drives the dev port
# formula; tools/gen-env.sh renders the env files from these same helpers).
topo_index() {
  awk -v o="$1" '
    /^[[:space:]]*(#|$)/ { next }
    { if ($1==o) { print i+0; found=1; exit }; i++ }
    END { if (!found) exit 3 }
  ' "${TOPOLOGY}" || die "org '$1' not found in ${TOPOLOGY}"
}

# ─── dev host-port formula — THE single implementation ─────────────────────────
# In dev every org shares one host, so a published port must be unique per org:
# each is derived from that org's 0-based row index in topology.conf.
#
# This used to be computed independently in FIVE places (gen-env.sh's own row
# counter, topo_index here, the dev driver's PORT/DBPORT loop, its
# hardcoded PROXY_PORT map, and the seeding script's case statement). They agreed only
# because all five happened to walk topology.conf top-to-bottom; nothing checked
# it. Everything now calls the helpers below, so the formula exists once.
#
# Container ports stay role-standard in BOTH modes (peer 7051, backend 8090,
# registry 8100 …) — only the dev HOST side is offset. In prod each org has its
# own machine, so no offset is needed and none is applied.
_dev_port() { local i; i="$(topo_index "$1")"; echo $(( $2 + i * $3 )); }
dev_ca_port()           { _dev_port "$1" 7054 1000; }
dev_peer_port()         { _dev_port "$1" 7051 1000; }
dev_peer_ops_port()     { _dev_port "$1" 9444 1; }
dev_orderer_port()      { _dev_port "$1" 7050 1000; }
dev_orderer_admin_port(){ _dev_port "$1" 7053 1000; }
dev_orderer_ops_port()  { _dev_port "$1" 17050 1; }
dev_couch_port()        { _dev_port "$1" 5984 1; }
dev_backend_port()      { _dev_port "$1" 8090 1; }
dev_registry_port()     { _dev_port "$1" 8100 1; }
dev_db_port()           { _dev_port "$1" 5432 1; }
dev_portal_port()       { _dev_port "$1" 8175 1; }

# ─── Mode-aware endpoints (the ONLY dev/prod branch) ───────────────────────────
# The CA server's logical name is ALWAYS ca.<org> (fabric-ca-client --caname);
# only the transport host:port it is dialled on differs by mode.
ca_name()     { echo "ca.$1"; }

# A CA is dialled ONLY from its own machine. Each org enrols its own identities and
# nothing in the consortium ever asks another org's CA for anything — peers and
# orderers authenticate each other with certificates, not by calling back to the
# issuer. So in prod the endpoint is always loopback, whichever org it is:
#   · it removes a needless listener from the consortium overlay, matching what
#     CouchDB and the sovereign Postgres already do;
#   · and it stops your own enrolment from depending on the mesh being up — a
#     tunnel hiccup would otherwise make a machine unable to enrol ITSELF.
# `localhost` is already a SAN in every CA cert (FABRIC_CA_SERVER_CSR_HOSTS), so
# TLS verification is unaffected. Containers still reach a CA as ca.<org> over
# fabric-public — that is docker's name resolution, not the host's.
ca_endpoint() {
  if [ "${MODE}" = prod ]; then
    # Citizen orgs are co-hosted on the orchestrator, on a second port.
    if topo_is_citizen "$1"; then echo "localhost:${CITIZEN_CA_PORT}"; else echo "localhost:${CA_PORT}"; fi
  else echo "localhost:$(dev_ca_port "$1")"; fi
}
# Host the CA TLS cert is validated against (must be a SAN in the CA cert).
ca_tls_host() { echo localhost; }

# ca_cert_path <org> — the CA's self-signed root, written by the CA container on
# first boot. Every TLS call to that CA validates against this file, so the path
# is stated once here rather than rebuilt at each call site.
ca_cert_path() { echo "${ORGANIZATIONS_DIR:-${DEPLOY_DIR}/organizations}/fabric-ca/$1/ca-cert.pem"; }

peer_address() {
  if [ "${MODE}" = prod ]; then echo "peer0.$1:${PEER_PORT}"
  else echo "localhost:$(dev_peer_port "$1")"; fi
}
orderer_admin_address() {
  if [ "${MODE}" = prod ]; then echo "orderer0.$1:${ORDERER_ADMIN_PORT}"
  else echo "localhost:$(dev_orderer_admin_port "$1")"; fi
}
orderer_endpoint() {
  if [ "${MODE}" = prod ]; then echo "orderer0.$1:${ORDERER_PORT}"
  else echo "localhost:$(dev_orderer_port "$1")"; fi
}

# ─── application-plane URLs (used by the bootstrap gates in lib/wait.sh) ───────
# Dialled from the HOST. A URL here must name the address the service is actually
# PUBLISHED on (org.sh writes those specs into env/prod/<org>.env) — a gate that
# dials somewhere else reports a healthy service as down.
#
# ΓΙΑΤΙ Ο CONNECTOR ΔΕΝ ΕΙΝΑΙ ΣΤΟ LOOPBACK, ΟΠΩΣ ΤΟ ΜΗΤΡΩΟ:
# το μητρώο (και η CouchDB, και η CA) το ρωτά ΜΟΝΟ αυτό το μηχάνημα, άρα
# 127.0.0.1. Τον connector όμως τον καλούν και ΑΛΛΟΙ πάνω από το mesh — ο
# ΟΠΕΚΕΠΕ ρωτά την ΑΑΔΕ (AADE_BACKEND_URL) και ο Oracle satellite proxy-άρει την
# πύλη των αγροτών εδώ — γι' αυτό το BACKEND_PUBLISH είναι `${VM_IP}:8090:8090`.
# Ένα publish στη διεύθυνση του mesh ΔΕΝ ακούει στο 127.0.0.1: το loopback εδώ
# έδινε connection-refused και κρατούσε το βήμα `seed` κλειδωμένο σε ένα
# υγιέστατο σύστημα.
backend_url() {
  if [ "${MODE}" = prod ]; then echo "http://$(topo_ip "$1"):${BACKEND_PORT}"
  else echo "http://localhost:$(dev_backend_port "$1")"; fi
}
registry_url() {
  if [ "${MODE}" = prod ]; then echo "http://127.0.0.1:8100"
  else echo "http://localhost:$(dev_registry_port "$1")"; fi
}
# The portal is the one service published to real users, so prod is TLS on the
# VM's own address; -k is used by the gate because the certificate is self-signed.
portal_url() {
  if [ "${MODE}" = prod ]; then echo "https://$(topo_ip "$1")"
  else echo "http://localhost:$(dev_portal_port "$1")"; fi
}

# ─── gen_hosts — /etc/hosts fragment mapping every FQDN to its org's VM IP ──────
# (prod only — distributed to every VM so cross-host TLS gRPC can resolve names.)
#
# A citizen org is skipped entirely: it owns a topology address but no machine, and
# nothing on any host ever dials it by name — its CA answers on the orchestrator's
# loopback (ca_endpoint) and inside docker under its fabric-public alias.
gen_hosts() {
  local o ip
  echo "# ── OPEKEPE-HLF consortium (generated by deploy/lib/utils.sh) ──"
  for o in $(topo_orgs); do
    topo_is_citizen "$o" && continue
    ip="$(topo_ip "$o")"
    printf '%-14s %s %s %s %s %s %s\n' "${ip}" \
      "peer0.${o}" "orderer0.${o}" "ca.${o}" "backend.${o}" "portal.${o}" "keycloak.${o}"
  done
}

# ─── gen_extra_hosts — the SAME map, for containers ────────────────────────────
# /etc/hosts on the host is invisible inside a container: docker gives each one
# its own resolver (127.0.0.11) that knows only the aliases of the networks it is
# attached to. So the host map fixes the CLI and nothing else — and the failure is
# brutal to trace, because the node that cannot resolve is not the one reporting
# an error. SmartBFT was the case in point: every orderer accepted requests and
# logged nothing wrong at the client, while quietly failing to reach its fellow
# consenters ("lookup orderer0.regional on 127.0.0.11:53: no such host"), so no
# block was ever cut and the CLI just timed out waiting for one.
#
# Emits compose `extra_hosts` entries, which docker writes into the container's
# own /etc/hosts. Skips OWN names — those already resolve as network aliases, and
# overriding them would send container-local traffic out over the mesh.
gen_extra_hosts() {
  local self="$1" o ip
  for o in $(topo_orgs); do
    topo_is_citizen "$o" && continue
    [ "$o" = "${self}" ] && continue
    ip="$(topo_ip "$o")"
    printf '      - "peer0.%s:%s"\n'    "$o" "${ip}"
    printf '      - "orderer0.%s:%s"\n' "$o" "${ip}"
    printf '      - "ca.%s:%s"\n'       "$o" "${ip}"
    printf '      - "backend.%s:%s"\n'  "$o" "${ip}"
  done
}

# ─── prod: which org owns THIS machine? ────────────────────────────────────────
# A prod machine holds exactly one rendered env, and that file IS the machine's
# identity. env/prod/farmers.env is excluded: FarmersMSP is a citizen org co-hosted
# on the orchestrator, never the identity of a machine.
prod_this_org() {
  [ -n "${ORG:-}" ] && { echo "${ORG}"; return 0; }
  # An ARRAY, not a newline-joined string: "how many are there" is then a count
  # rather than a line-count of a string whose trailing newline decides the answer.
  local envs=() f
  for f in "${DEPLOY_DIR}"/env/prod/*.env; do
    [ -e "${f}" ] || continue                            # no match ⇒ the glob itself
    [ "$(basename "${f}")" = farmers.env ] && continue    # co-hosted citizen CA, not an org
    envs+=("${f}")
  done
  [ ${#envs[@]} -gt 0 ] || die "no env/prod/*.env — run './org.sh init <org>' first"
  [ ${#envs[@]} -eq 1 ] || die "multiple env/prod/*.env found — set ORG explicitly"
  basename "${envs[0]}" .env
}

# ─── org_compose_files <org> [mode] — the recipe set for one org ───────────────
# The per-org recipes (compose/<org>/*.yaml) are mode-neutral; what differs is
# WHICH of them a mode merges and which overlay lands on top. Keeping that rule in
# one place is not cosmetic — it drifted once already: after database.yaml was
# added, the dev driver picked it up and the prod driver did not, so every prod
# backend would have started without the sovereign registry DB it depends on.
# Prints one path per line, in merge order.
org_compose_files() {
  local org=$1 mode="${2:-${MODE}}" f
  echo "${DEPLOY_DIR}/compose/${org}/network.yaml"
  # Merge order IS the dependency order of the external plane: the database, then
  # the registry service that owns it, then the connector that consults the
  # registry. Each declares depends_on: service_healthy on the previous, so the
  # org's own external system is fully up before anything touches Fabric — which
  # is the whole point of the reordering (the ΑΑΔΕ's tax database predates the
  # consortium by decades; it does not wait for a peer to boot).
  for f in database registry backend; do
    [ -f "${DEPLOY_DIR}/compose/${org}/${f}.yaml" ] && echo "${DEPLOY_DIR}/compose/${org}/${f}.yaml"
  done
  # ipfs.yaml: automatic in dev, opt-in in prod. Activating the private Kubo swarm on
  # a real machine is a deliberate step because BOTH nodes must mount the SAME PSK —
  # a per-host key would give two swarms that can never see each other, so the key is
  # distributed by hand and never generated per-host. Its presence IS the switch (the
  # same rule the farmer portal uses below): a machine without the key merges nothing
  # and comes up exactly as before, and the one that has it starts its node on every
  # `org.sh up`. Without this the node survives only until the next `org.sh down`,
  # which passes --remove-orphans and would silently delete it — taking the
  # young-farmer diploma gate down with it (uploadDiploma → 502) on a stack that
  # otherwise looks healthy.
  if [ -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" ] \
     && { [ "${mode}" = dev ] || [ -f "${DEPLOY_DIR}/compose/shared/swarm.key" ]; }; then
    echo "${DEPLOY_DIR}/compose/${org}/ipfs.yaml"
    # …and in prod the overlay that publishes its ports on the host. Dev needs no
    # overlay: both nodes share fabric-public and reach each other by alias. Prod
    # needs one for exactly the same reason the portal does — the recipe is
    # mode-neutral, the address it answers on is not.
    if [ "${mode}" = prod ]; then echo "${DEPLOY_DIR}/overlays/prod/ipfs.yaml"; fi
  fi
  # Frontend + the mode overlay that decides how nginx terminates: plain HTTP on a
  # dev host, TLS with this machine's certificate in prod. One overlay serves every
  # org — only the orchestrator's extra public farmer portal needs its own, and it
  # is added just for the org whose recipe actually defines that service.
  if [ -f "${DEPLOY_DIR}/compose/${org}/frontend.yaml" ]; then
    echo "${DEPLOY_DIR}/compose/${org}/frontend.yaml"
    echo "${DEPLOY_DIR}/overlays/${mode}/portal.yaml"
    grep -q '^  portal-farmer:' "${DEPLOY_DIR}/compose/${org}/frontend.yaml" \
      && echo "${DEPLOY_DIR}/overlays/${mode}/portal-farmer.yaml"
  fi
  # Keycloak: dev shares ONE instance run as its own project by the dev driver;
  # prod gives each org its own, merged into that org's project. A citizen org has
  # no staff and no portal to log into, so it gets none in either mode.
  [ "${mode}" = prod ] && ! topo_is_citizen "${org}" \
    && echo "${DEPLOY_DIR}/compose/shared/keycloak.prod.yaml"
  # Prometheus + Grafana: στο dev ένα κοινό ζεύγος σαν δικό του compose project
  # (lib/monitoring.sh, ανεβαίνει από το steps/external.sh)· στο prod ένα ζεύγος
  # ΑΝΑ ΦΟΡΕΑ μέσα στο project του, με τον ίδιο ακριβώς λόγο που ισχύει για το
  # Keycloak από πάνω — ένα κεντρικό στιγμιότυπο θα έβλεπε την υγεία ολόκληρης
  # της κοινοπραξίας από ένα μηχάνημα, δηλαδή θα εισήγαγε το κεντρικό σημείο
  # ελέγχου που η τοπολογία δεν έχει πουθενά αλλού. Ο citizen φορέας δεν έχει
  # ούτε peer ούτε orderer, άρα δεν έχει τι να μετρήσει.
  [ "${mode}" = prod ] && ! topo_is_citizen "${org}" \
    && echo "${DEPLOY_DIR}/compose/shared/monitoring.prod.yaml"
  # Consortium name map for the containers (prod only — in dev every org shares
  # one docker network, so the aliases already resolve). Rendered by org.sh init.
  [ "${mode}" = prod ] && [ -f "${DEPLOY_DIR}/env/prod/${org}.hosts.yaml" ] \
    && echo "${DEPLOY_DIR}/env/prod/${org}.hosts.yaml"
  return 0
}

# ─── prerequisite checks ───────────────────────────────────────────────────────
require_cmd() {
  local c
  for c in "$@"; do
    command -v "$c" >/dev/null 2>&1 || die "required command not found: $c"
  done
}

# ─── base images ───────────────────────────────────────────────────────────────
# ensureBaseImages <Dockerfile> [<Dockerfile>…] — κάθε βάση (FROM) που ονομάζουν
# αυτά τα αρχεία πρέπει να βρίσκεται στο image store ΑΥΤΟΥ του μηχανήματος πριν
# ξεκινήσει οποιοδήποτε build.
#
# «Μα δεν τις κατεβάζει μόνο του το docker;» Τις κατεβάζει — αν φτάνει στο
# registry. Και ακριβώς αυτό έριξε το `ctl up contracts` ένα λεπτό μετά από
# reboot, σε μηχάνημα που δεν του έλειπε τίποτα:
#
#     ERROR [internal] load metadata for gcr.io/distroless/static-debian12:nonroot
#     dial tcp: lookup gcr.io: Temporary failure in name resolution
#
# Το BuildKit μεταφράζει ΚΑΘΕ FROM tag σε digest στο βήμα `load metadata`, και το
# κάνει τοπικά ΜΟΝΟ όταν το tag υπάρχει στο image store· αλλιώς ρωτάει το
# registry — ακόμη κι όταν το build είναι ολόκληρο CACHED και δεν έχει απολύτως
# τίποτα να κατεβάσει. Μετρημένο εδώ, με το δίκτυο σε πλήρη λειτουργία:
#
#     load metadata for docker.io/library/golang:1.25-alpine   0.0s  (tagged στο store)
#     load metadata for gcr.io/distroless/static-debian12:...  0.7s  (ταξίδι στο registry)
#
# Η distroless λείπει από το store επειδή χρησιμοποιείται ΜΟΝΟ ως runtime stage:
# τέτοια βάση ζει στο cache του BuildKit και δεν αποκτά ποτέ tag εκεί. Άρα το
# chaincode build απαιτούσε ζωντανό DNS σε κάθε εκτέλεση, για πάντα — και τα 0.7s
# γίνονται 20s EAI_AGAIN και θάνατος του βήματος όταν ο resolver δεν απαντά.
#
# Το `docker pull` βάζει το tag στο store· από εκεί και πέρα το build λύνει τοπικά.
#
# Οι επαναλήψεις είναι εξίσου σκόπιμες. Στην παραγωγή ο μόνος resolver αυτών των
# μηχανημάτων είναι το MagicDNS του mesh, που χρειάζεται δεκάδες δευτερόλεπτα μετά
# την εκκίνηση για να απαντήσει — και ο operator που ανοίγει terminal και τρέχει
# το runbook φτάνει πριν από το δίκτυο. Πέντε προσπάθειες × 10s καλύπτουν αυτό το
# παράθυρο, αντί να τον στείλουν να ψάχνει λάθος μέσα στο Dockerfile.
ensureBaseImages() {
  local f bases="" todo
  for f in "$@"; do
    [ -f "${f}" ] || continue
    bases="${bases}$(awk 'toupper($1)=="FROM" {print $2}' "${f}")"$'\n'
  done
  # Κρατάμε ό,τι είναι όντως εικόνα: έξω τα ARG-templated refs (${...}) και τα
  # σκέτα ονόματα σταδίων (`FROM builder`), που δεν υπάρχουν σε κανένα registry.
  todo=$(printf '%s\n' "${bases}" | grep -v '\$' | grep -E '[:/]' | sort -u) || true
  [ -n "${todo}" ] || return 0
  # shellcheck disable=SC2086
  ensureImages ${todo}
}

# ensureImages <image>… — ΤΟ ΕΝΑ ΣΗΜΕΙΟ ΠΟΥ ΚΑΤΕΒΑΖΕΙ ΕΙΚΟΝΑ ΣΕ ΑΥΤΟ ΤΟ ΔΕΝΤΡΟ.
#
# Ο βρόχος ζούσε μέσα στο ensureBaseImages, δηλαδή τον έβλεπαν ΜΟΝΟ οι εικόνες
# που ονομάζει κάποιο Dockerfile. Οι εικόνες που έρχονται έτοιμες από registry
# μέσω `image:` στα compose —orderer, peer, couchdb, kubo, keycloak— δεν περνούσαν
# από πουθενά: τις κατέβαζε μόνο του το `docker compose up`, χωρίς επανάληψη, και
# ό,τι έβλεπε ο operator ήταν το ωμό μήνυμα του compose:
#
#     ✘ Image hyperledger/fabric-orderer:3.0.0  Error Head "https://registry-…"
#     Error response from daemon: … context deadline exceeded
#
# Δηλαδή ακριβώς η περίπτωση που το ensureBaseImages υπάρχει για να εξηγήσει, στο
# πρώτο βήμα που σηκώνει container χωρίς build (`ordering`), χωρίς καμία από τις
# πέντε προσπάθειες και χωρίς καμία διάγνωση. Η ασυμμετρία δεν είχε λόγο: το
# «η εικόνα λείπει και το registry δεν απαντά» είναι το ΙΔΙΟ πρόβλημα, είτε το
# ρωτά ένα build είτε ένα compose up.
#
# Καλείται από ensureBaseImages (Dockerfiles) και ensureServiceImages (compose).
ensureImages() {
  require_cmd docker
  # ΓΙΑΤΙ ΡΥΘΜΙΖΟΝΤΑΙ. Οι πέντε προσπάθειες × 10s καλύπτουν το παράθυρο του
  # resolver μετά το boot, που είναι ένα ΠΕΠΕΡΑΣΜΕΝΟ παράθυρο. Δεν καλύπτουν ένα
  # uplink που χάνει πακέτα: εκεί κάθε προσπάθεια είναι ένα ανεξάρτητο ρίξιμο
  # ζαριού, μετρήθηκε 33% απώλεια προς τον ίδιο τον router, και μια εικόνα 100MB
  # θέλει δεκάδες προσπάθειες αντί για πέντε. Το να ξαναγράφεται ο αριθμός στον
  # κώδικα για ένα κακό δίκτυο μιας ημέρας είναι λάθος σημείο· ο operator το λέει
  # στη γραμμή:  PULL_TRIES=30 PULL_WAIT=15 ./deploy/ctl up ordering
  local img host try err tries="${PULL_TRIES:-5}" wait_s="${PULL_WAIT:-10}"
  for img in "$@"; do
    # Ό,τι χτίζει αυτό το δέντρο δεν υπάρχει σε κανένα registry — και το `image:`
    # του compose δεν ξεχωρίζει το «χτίσε με έτσι» από το «κατέβασέ με». Η
    # σύμβαση ονομασίας είναι το κριτήριο, και είναι γραμμένη στο versions.env.
    case "${img}" in ''|opekepe-hlf-*) continue ;; esac
    docker image inspect "${img}" >/dev/null 2>&1 && continue
    info "image not on this machine — pulling ${img}"
    for try in $(seq "${tries}"); do
      # Το stderr του pull κρατιέται και ΤΥΠΩΝΕΤΑΙ. Χωρίς αυτό ο operator διάβαζε
      # μόνο «pull failed» και μια εικασία για την αιτία, οπότε έπρεπε να ξανατρέξει
      # μόνος του το pull για να τη μάθει. Οι αιτίες δεν είναι μία: μετρήθηκαν εδώ
      # «Temporary failure in name resolution» (ο resolver δεν απαντά) και «TLS
      # handshake timeout» (απαντά, αλλά το uplink δεν προλαβαίνει) στο ΙΔΙΟ
      # τρέξιμο, και στέλνουν σε τελείως διαφορετικές κατευθύνσεις.
      err=$(docker pull --quiet "${img}" 2>&1 >/dev/null) && { ok "pulled ${img}"; break; }
      err=$(printf '%s\n' "${err}" | grep -v '^[[:space:]]*$' | tail -1)
      # ΜΟΝΙΜΗ ΑΡΝΗΣΗ — ΤΕΛΟΣ ΑΜΕΣΩΣ. Το registry απάντησε· απλώς είπε όχι. Η
      # επανάληψη δεν πρόκειται να αλλάξει ούτε το tag ούτε τα δικαιώματα, και οι
      # πέντε προσπάθειες επί δέκα δευτερόλεπτα καταλήγουν να τυπώνουν συμβουλή
      # για resolver και MTU πάνω σε ένα σφάλμα που δεν έχει καμία σχέση με το
      # δίκτυο. Ακριβώς η σύγχυση που η διάγνωση από κάτω υπάρχει για να λύσει.
      case "${err}" in
        *"access denied"*|*"repository does not exist"*|*"manifest unknown"*|*"not found"*|*"unauthorized"*)
          error "could not fetch the image ${img}"
          error "    ${err}"
          error "The registry ANSWERED and refused: wrong tag, or a private repository."
          error "Nothing here is a network fault, and no retry changes it."
          die   "the registry refused ${img}" ;;
      esac
      if [ "${try}" -eq "${tries}" ]; then
        host="${img%%/*}"; case "${host}" in *.*) ;; *) host="docker.io" ;; esac
        error "could not fetch the image ${img}"
        error "    ${err}"
        error "This machine needs the registry ONCE per image; after that the tag sits"
        error "in the local store and neither a build nor a compose up asks for it again."
        # Η συμβουλή ακολουθεί το σφάλμα, δεν το προαναγγέλλει. Το «check your DNS»
        # τυπωνόταν και σε TLS timeout και σε access denied, δηλαδή έστελνε τον
        # operator να μετρήσει τον resolver ενώ ο resolver είχε ήδη απαντήσει.
        case "${err}" in
          *"name resolution"*|*"no such host"*|*"server misbehaving"*)
            error "That is name resolution — the usual fault right after a reboot:"
            error "    getent hosts ${host}" ;;
          *)
            error "Read that line before blaming DNS: a TLS or i/o timeout means the"
            error "resolver answered and the uplink did not. Separate the two:"
            error "    getent hosts ${host}"
            error "    curl -sSI --max-time 20 https://${host}/v2/ | head -1"
            # Ένα uplink που απαντά σε μικρά πακέτα και κολλάει στο TLS handshake
            # είναι σχεδόν πάντα MTU: η διεπαφή διαφημίζει MSS μεγαλύτερο από ό,τι
            # χωρά η διαδρομή, το TCP στήνεται και τα πρώτα μεγάλα πακέτα χάνονται.
            error "If the first line answers and the second hangs, measure the path:"
            error "    ip link show <iface> | head -1     # MTU της διεπαφής"
            error "    ping -M do -s 1472 -c2 1.1.1.1     # περνά ⇒ path MTU 1500" ;;
        esac
        die   "cannot fetch from ${host}"
      fi
      warn "pull failed (${try}/${tries}): ${err:-<no output>}"
      warn "  retrying in ${wait_s}s  (PULL_TRIES/PULL_WAIT to be more patient)"
      sleep "${wait_s}"
    done
  done
}

# checkBinaries — the Fabric toolchain the lib scripts shell out to.
#
# The MAJOR version has to match FABRIC_VERSION, not merely be present. This
# network runs SmartBFT consensus, which exists only from Fabric 3.x: a 2.5
# configtxgen cannot even express the ConsenterMapping, and a 2.5 osnadmin/peer
# talking to 3.0 containers fails in ways that read like TLS or channel errors
# rather than "wrong version". install-fabric.sh defaults to 2.5.x, so getting
# this wrong is the easy path — catch it here instead of three steps later.
# ensureFabricPath — put the repository's own Fabric CLIs on PATH.
#
# Nothing ever added them to PATH: every operator had to remember an export, and
# forgetting it produced "peer not found" on a machine where peer is sitting
# right there in the checkout. That is precisely the class of manual step this
# project has decided must not exist — if a script does not do it, it is lost at
# the next bootstrap, on the next machine, by the next person.
#
# ── ΓΙΑΤΙ ΤΡΕΙΣ ΔΙΑΔΡΟΜΕΣ ΚΑΙ ΟΧΙ ΜΙΑ ────────────────────────────────────────
#
# Επειδή το install-fabric.sh βάζει τα binaries σε ΔΥΟ διαφορετικά σημεία, και
# ποιο από τα δύο εξαρτάται από κάτι που δεν λέει πουθενά:
#
#     DEST_DIR=$(pwd); if [ -d fabric-samples ]; then DEST_DIR="fabric-samples"; fi
#
# Δηλαδή ξεπακετάρει στο fabric-samples/ ΜΟΝΟ αν ο φάκελος υπάρχει ήδη· αλλιώς
# στο CWD, οπότε ένα φρέσκο clone αποκτά bin/ στη ρίζα. Η μηχανή ανάπτυξης έχει
# fabric-samples/ από παλιότερο πλήρες τράβηγμα, ένα μηχάνημα παραγωγής δεν έχει
# — άρα η ΙΔΙΑ εντολή εγκατάστασης δίνει άλλη διάταξη στα δύο, και το μονοπάτι
# που ήξερε αυτή η συνάρτηση ήταν εκείνο που υπάρχει μόνο στο dev.
#
# Το αποτέλεσμα ήταν «Missing Fabric binaries» σε έξι μηχανήματα όπου το peer
# ήταν μέσα στο checkout, ενώ το org.sh — που ήξερε και τις τρεις διαδρομές —
# δούλευε μια χαρά. Δύο resolvers για το ίδιο ερώτημα, και ο ένας απαντούσε
# σωστά. Πλέον υπάρχει ΕΝΑΣ: το org.sh καλεί κι αυτό αυτή τη συνάρτηση.
#
# An ALREADY-INSTALLED CLI on PATH wins: a machine with a system-wide Fabric
# install has made a deliberate choice, and checkBinaries below still verifies
# the major version either way.
ensureFabricPath() {
  command -v peer >/dev/null 2>&1 && return 0
  local d
  for d in "${DEPLOY_DIR}/bin" "${DEPLOY_DIR}/../bin" "${DEPLOY_DIR}/../fabric-samples/bin"; do
    # -x on the binary, not -d on the directory: an empty or half-extracted bin/
    # would otherwise be accepted and shadow a good one later in the list.
    [ -x "${d}/peer" ] || continue
    PATH="${d}:${PATH}"; export PATH
    info "using the Fabric CLIs from ${d}"
    return 0
  done
  return 0
}

checkBinaries() {
  ensureFabricPath
  local missing=0 bin
  for bin in peer osnadmin configtxgen fabric-ca-client; do
    command -v "${bin}" >/dev/null 2>&1 || { warn "'${bin}' not found in PATH"; missing=$((missing+1)); }
  done
  if [ "${missing}" -gt 0 ]; then
    error "Missing Fabric binaries. Install the versions this network needs:"
    error "  ./install-fabric.sh --fabric-version ${FABRIC_VERSION:-3.0.0} --ca-version ${CA_VERSION:-1.5.12} binary"
    exit 1
  fi

  local want got
  want="${FABRIC_VERSION%%.*}"
  # `peer version` prints "  Version: v3.0.0" — the v is optional across releases.
  got="$(peer version 2>/dev/null | sed -n 's/^ *Version: *v\?\([0-9]\+\).*/\1/p' | head -1)"
  if [ -n "${got}" ] && [ -n "${want}" ] && [ "${got}" != "${want}" ]; then
    error "Fabric CLI is v${got}.x but this network needs v${want}.x (${FABRIC_VERSION})."
    error "SmartBFT consensus requires Fabric 3.x — a v2 configtxgen cannot build this genesis."
    error "Reinstall with the right versions (install-fabric.sh defaults to 2.5, which is wrong here):"
    error "  ./install-fabric.sh --fabric-version ${FABRIC_VERSION} --ca-version ${CA_VERSION} binary"
    error "  (then make sure fabric-samples/bin is the one on PATH — 'peer version' to confirm)"
    die "Fabric CLI version mismatch"
  fi
}

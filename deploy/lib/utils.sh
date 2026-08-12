#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/utils.sh — shared foundation for BOTH modes (dev single-host & prod
# per-VM). Sourced by scripts/network.sh (dev driver) and org/org.sh (prod driver)
# and by the other lib modules. Do not execute directly.
#
# The ONE thing that differs between modes is the ENDPOINT a host-run Fabric CLI
# (fabric-ca-client / peer / osnadmin) dials to reach a container:
#   • dev  — every org shares one host, so each container publishes on a UNIQUE
#            host port (row-index formula, mirror of scripts/gen-env.sh); the CLI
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
# A citizen org (FarmersMSP) has no machine of its own — the orchestrator hosts its
# CA alongside its own, so in prod that one CA cannot also own the standard 7054 on
# the orchestrator's address. It gets a second port on the SAME host instead.
export CITIZEN_CA_PORT=7154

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
  local org="$1" field col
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
# formula; MUST stay in step with scripts/gen-env.sh's row counter).
topo_index() {
  awk -v o="$1" '
    /^[[:space:]]*(#|$)/ { next }
    { if ($1==o) { print i+0; found=1; exit }; i++ }
    END { if (!found) exit 3 }
  ' "${TOPOLOGY}" || die "org '$1' not found in ${TOPOLOGY}"
}

# ─── dev host-port formula (mirror of scripts/gen-env.sh) ──────────────────────
# CA 7054+i*1000 · peer 7051+i*1000 · orderer 7050+i*1000 · ord-adm 7053+i*1000
_dev_port() { local i; i="$(topo_index "$1")"; echo $(( $2 + i * $3 )); }
dev_ca_port()           { _dev_port "$1" 7054 1000; }
dev_peer_port()         { _dev_port "$1" 7051 1000; }
dev_orderer_port()      { _dev_port "$1" 7050 1000; }
dev_orderer_admin_port(){ _dev_port "$1" 7053 1000; }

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
  local envs
  envs=$(ls "${DEPLOY_DIR}"/env/prod/*.env 2>/dev/null | grep -v '/farmers\.env$' || true)
  [ -n "${envs}" ] || die "no env/prod/*.env — run './org.sh init <org>' first"
  [ "$(echo "${envs}" | wc -l)" -eq 1 ] || die "multiple env/prod/*.env found — set ORG explicitly"
  basename "${envs}" .env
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
  for f in database backend; do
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
  [ -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" ] \
    && { [ "${mode}" = dev ] || [ -f "${DEPLOY_DIR}/compose/shared/swarm.key" ]; } \
    && echo "${DEPLOY_DIR}/compose/${org}/ipfs.yaml"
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

# checkBinaries — the Fabric toolchain the lib scripts shell out to.
#
# The MAJOR version has to match FABRIC_VERSION, not merely be present. This
# network runs SmartBFT consensus, which exists only from Fabric 3.x: a 2.5
# configtxgen cannot even express the ConsenterMapping, and a 2.5 osnadmin/peer
# talking to 3.0 containers fails in ways that read like TLS or channel errors
# rather than "wrong version". install-fabric.sh defaults to 2.5.x, so getting
# this wrong is the easy path — catch it here instead of three steps later.
checkBinaries() {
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

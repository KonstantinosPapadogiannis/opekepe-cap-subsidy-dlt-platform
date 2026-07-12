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
ca_endpoint() {
  if [ "${MODE}" = prod ]; then echo "ca.$1:${CA_PORT}"
  else echo "localhost:$(dev_ca_port "$1")"; fi
}
# Host the CA TLS cert is validated against (must be a SAN in the CA cert).
ca_tls_host() { if [ "${MODE}" = prod ]; then echo "ca.$1"; else echo localhost; fi; }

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
gen_hosts() {
  local o ip
  echo "# ── OPEKEPE-HLF consortium (generated by deploy/lib/utils.sh) ──"
  for o in $(topo_orgs); do
    ip="$(topo_ip "$o")"
    printf '%-14s %s %s %s %s %s %s\n' "${ip}" \
      "peer0.${o}" "orderer0.${o}" "ca.${o}" "backend.${o}" "portal.${o}" "keycloak.${o}"
  done
}

# ─── prerequisite checks ───────────────────────────────────────────────────────
require_cmd() {
  local c
  for c in "$@"; do
    command -v "$c" >/dev/null 2>&1 || die "required command not found: $c"
  done
}

# checkBinaries — the Fabric toolchain the lib scripts shell out to.
checkBinaries() {
  local missing=0 bin
  for bin in peer osnadmin configtxgen fabric-ca-client; do
    command -v "${bin}" >/dev/null 2>&1 || { warn "'${bin}' not found in PATH"; missing=$((missing+1)); }
  done
  if [ "${missing}" -gt 0 ]; then
    error "Missing Fabric binaries. Install with:"
    error "  curl -sSL https://bit.ly/2ysbOFE | bash -s -- ${FABRIC_VERSION:-3.0.0} ${CA_VERSION:-1.5.12}"
    exit 1
  fi
}

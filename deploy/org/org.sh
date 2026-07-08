#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# org.sh — production lifecycle for ONE organisation, run on that org's own VM.
#
# This is the "δικό του script" each consortium member runs in isolation. It owns
# only this org's crypto, containers and channel-join; it never touches another
# org's private material.
#
# Typical order (run on each org's VM after `ship/build-and-ship.sh`):
#   ./org.sh init <org>     render .env + secrets + portal TLS (once)
#   ./org.sh enroll         start own CA, self-generate crypto, export PUBLIC bundle
#   ./org.sh genesis        [orchestrator only] assemble + publish genesis block
#   ./org.sh up             start peer/couch/orderer/chaincode/backend/portal
#   ./org.sh join           join own orderer + peer to the channel
#   ./org.sh cc-deploy      install/approve (+ commit on orchestrator)
#
# Management:  ./org.sh status | logs <svc> | down [--clean] | restart
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"  # deploy/
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
ENV_FILE="${SCRIPT_DIR}/.env"
COMPOSE_FILE="${SCRIPT_DIR}/docker-compose.yml"

source "${DEPLOY_DIR}/lib/utils.sh"

# Fabric binaries: project bin/, fabric-samples/bin/, then PATH.
for b in "${SCRIPT_DIR}/bin" "${SCRIPT_DIR}/../bin" "${SCRIPT_DIR}/../../bin" \
         "${SCRIPT_DIR}/../../fabric-samples/bin"; do
  [ -d "$b" ] && { export PATH="$b:${PATH}"; break; }
done

# ─── .env helpers ─────────────────────────────────────────────────────────────
_load_env() {
  [ -f "${ENV_FILE}" ] || die "no .env — run './org.sh init <org>' first"
  set -a; source "${ENV_FILE}"; set +a
}

# compose() — docker compose with this org's env + the right profiles.
# --project-directory pins DEPLOY_DIR as the base for every relative path in the
# compose file (./organizations, ./assets, ./build/*, ./tls) so it agrees with
# where crypto.sh / channel.sh / chaincode.sh and `org.sh init` put those dirs.
compose() {
  local profiles="backend,portal"
  topo_has_orderer "${ORG}" && profiles="orderer,${profiles}"
  COMPOSE_PROFILES="${profiles}" \
    docker compose --project-directory "${DEPLOY_DIR}" \
      --env-file "${ENV_FILE}" -f "${COMPOSE_FILE}" "$@"
}

# ─── init: render .env, secrets, portal TLS, hosts fragment ───────────────────
_gen_secret() { openssl rand -base64 24 | tr -d '/+=' | head -c 28; }

cmd_init() {
  local org="${1:-}"; [ -n "${org}" ] || die "usage: org.sh init <org>"
  topo_field "${org}" ip >/dev/null   # validates org exists

  section "Initialising org '${org}'"
  # Runtime state (crypto, public bundles, genesis, portal TLS, build contexts)
  # lives under DEPLOY_DIR so it matches compose's --project-directory base and
  # the lib scripts. Only secrets/.env/hosts.fragment are org.sh-private (SCRIPT_DIR).
  local sec="${SCRIPT_DIR}/secrets"
  mkdir -p "${sec}" "${DEPLOY_DIR}/organizations" "${DEPLOY_DIR}/exchange" \
           "${DEPLOY_DIR}/tls" "${DEPLOY_DIR}/assets" "${DEPLOY_DIR}/build"
  chmod 700 "${sec}"

  [ -f "${sec}/ca-bootstrap.pass" ] || { _gen_secret > "${sec}/ca-bootstrap.pass"; }
  [ -f "${sec}/couchdb.pass" ]      || { _gen_secret > "${sec}/couchdb.pass"; }
  chmod 600 "${sec}"/*.pass

  local ip msp_id msp_dir
  ip="$(topo_ip "${org}")"; msp_id="$(topo_msp_id "${org}")"; msp_dir="$(topo_msp_dir "${org}")"

  cat > "${ENV_FILE}" <<EOF
# Rendered by org.sh init on $(date -u +%FT%TZ) — do not commit.
ORG=${org}
MSP_ID=${msp_id}
MSP_DIR=${msp_dir}
VM_IP=${ip}
FABRIC_VERSION=${FABRIC_VERSION:-3.0.0}
CA_VERSION=${CA_VERSION:-1.5.12}
CHANNEL_NAME=${CHANNEL_NAME:-subsidychannel}
CA_BOOTSTRAP_USER=admin
CA_BOOTSTRAP_PASS=$(cat "${sec}/ca-bootstrap.pass")
COUCHDB_USER=admin
COUCHDB_PASSWORD=$(cat "${sec}/couchdb.pass")
CRYPTO_DIR=./organizations
NETWORK_ASSETS=./assets
BACKENDS_CONTEXT=./build/backends
PORTAL_CONTEXT=./build/portal
TLS_DIR=./tls
ENTITLEMENT_CC_PACKAGE_ID=entitlement-chaincode_1.0:pending
SUBSIDY_CC_PACKAGE_ID=subsidy-chaincode_1.0:pending
POLICY_CC_PACKAGE_ID=policy-chaincode_1.0:pending
PORTAL_ORIGIN=https://portal.${org}
EOF
  chmod 600 "${ENV_FILE}"
  ok ".env rendered"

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
  ok "hosts.fragment written (append to /etc/hosts on every VM)"
}

# ─── lifecycle commands ───────────────────────────────────────────────────────
cmd_enroll() {
  _load_env
  source "${DEPLOY_DIR}/lib/crypto.sh"
  section "Starting CA for ${ORG}"
  compose up -d ca
  enrollSelf "${ORG}"
  exportPublicBundle "${ORG}"
}

cmd_genesis() {
  _load_env
  topo_is_orch "${ORG}" || die "genesis assembly runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/channel.sh"; assembleGenesis
}

cmd_up() {
  _load_env
  section "Bringing up ${ORG} stack"
  compose up -d
  ok "stack up — './org.sh status' to inspect"
}

cmd_join() { _load_env; source "${DEPLOY_DIR}/lib/channel.sh"; joinLocal "${ORG}"; }

cmd_cc_package() {
  _load_env
  topo_is_orch "${ORG}" || die "cc-package runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/chaincode.sh"; ccPackageAll
}
cmd_cc_deploy() { _load_env; source "${DEPLOY_DIR}/lib/chaincode.sh"; ccInstallApprove "${ORG}"; }
cmd_cc_commit() {
  _load_env
  topo_is_orch "${ORG}" || die "cc-commit runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/chaincode.sh"; ccCommitAll
}

cmd_down() {
  _load_env
  if [ "${1:-}" = "--clean" ]; then
    warn "Removing containers AND volumes (ledger wiped)"
    compose down --volumes --remove-orphans
  else
    compose down --remove-orphans
  fi
}
cmd_restart() { _load_env; compose restart "${@:-}"; }
cmd_status()  { _load_env; compose ps; }
cmd_logs()    { _load_env; compose logs -f "${1:-}"; }

# ─── dispatch ─────────────────────────────────────────────────────────────────
CMD="${1:-help}"; shift || true
case "${CMD}" in
  init)        cmd_init "$@" ;;
  enroll)      cmd_enroll ;;
  genesis)     cmd_genesis ;;
  up)          cmd_up ;;
  join)        cmd_join ;;
  cc-package)  cmd_cc_package ;;
  cc-deploy)   cmd_cc_deploy ;;
  cc-commit)   cmd_cc_commit ;;
  down)        cmd_down "${1:-}" ;;
  restart)     cmd_restart "$@" ;;
  status)      cmd_status ;;
  logs)        cmd_logs "${1:-}" ;;
  help|*)
    grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//' ;;
esac

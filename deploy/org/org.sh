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
# Typical order (on each org's VM, after ship/build-and-ship.sh delivers images+bundles):
#   ./org.sh init <org>    render env/prod/<org>.env + secrets + portal TLS + hosts fragment
#   ./org.sh enroll        start own CA, self-generate crypto, export PUBLIC bundle
#   ./org.sh genesis       [orchestrator only] assemble + publish channel genesis
#   ./org.sh up            start ca/couch/peer/[orderer]/cc/backend/portal/keycloak
#   ./org.sh join          join own orderer (if any) + own peer to the channel
#   ./org.sh cc-package    [orchestrator] build+package chaincode → publish IDs
#   ./org.sh cc-deploy     install (if endorser) + approve for self
#   ./org.sh cc-commit     [orchestrator] commit all chaincode definitions
#
# Management:  ./org.sh status | logs <svc> | down [--clean] | restart [svc]
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=prod

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"   # deploy/
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
export FABRIC_CFG_PATH="${DEPLOY_DIR}"

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"

SECRETS_DIR="${SCRIPT_DIR}/secrets"

# Fabric binaries: project bin/, fabric-samples/bin/, then PATH.
for b in "${DEPLOY_DIR}/bin" "${DEPLOY_DIR}/../bin" "${DEPLOY_DIR}/../fabric-samples/bin"; do
  [ -d "$b" ] && { export PATH="$b:${PATH}"; break; }
done

# ─── env / compose helpers ────────────────────────────────────────────────────
_envFile() { echo "${DEPLOY_DIR}/env/prod/${1}.env"; }

_load_env() {
  local f; f="$(_envFile "${ORG:-}")"
  [ -n "${ORG:-}" ] && [ -f "${f}" ] || _resolveOrgEnv
}

# _resolveOrgEnv — find the single rendered prod env on this VM (an org's VM holds
# exactly one). Sets ORG + sources its env.
_resolveOrgEnv() {
  local envs; envs=$(ls "${DEPLOY_DIR}"/env/prod/*.env 2>/dev/null || true)
  [ -n "${envs}" ] || die "no env/prod/*.env — run './org.sh init <org>' first"
  [ "$(echo "${envs}" | wc -l)" -eq 1 ] || die "multiple env/prod/*.env found — set ORG explicitly"
  set -a; # shellcheck disable=SC1090
  source "${envs}"; set +a
}

# compose() — this org's full stack with the prod overlay + keycloak profile.
# --project-directory pins DEPLOY_DIR so every relative path (./organizations,
# ./assets, ./build/*, ./tls, ./keycloak) resolves the same as the lib scripts.
compose() {
  local env_file; env_file="$(_envFile "${ORG}")"
  local envs=(--env-file "${DEPLOY_DIR}/versions.env" --env-file "${env_file}")
  local pkg="${DEPLOY_DIR}/exchange/chaincode/package-ids.env"
  [ -f "${pkg}" ] && envs+=(--env-file "${pkg}")
  COMPOSE_PROFILES="${COMPOSE_PROFILES:-keycloak}" \
    docker compose -p "${ORG}" --project-directory "${DEPLOY_DIR}" "${envs[@]}" \
      -f "${DEPLOY_DIR}/compose/${ORG}/network.yaml" \
      -f "${DEPLOY_DIR}/compose/${ORG}/backend.yaml" \
      -f "${DEPLOY_DIR}/compose/${ORG}/frontend.yaml" \
      -f "${DEPLOY_DIR}/overlays/prod/${ORG}.frontend.yaml" \
      -f "${DEPLOY_DIR}/compose/shared/keycloak.prod.yaml" "$@"
}

# ─── init: render env/prod/<org>.env, secrets, portal TLS, hosts fragment ──────
_gen_secret() { openssl rand -base64 24 | tr -d '/+=' | head -c 28; }

cmd_init() {
  local org="${1:-}"; [ -n "${org}" ] || die "usage: org.sh init <org>"
  topo_field "${org}" ip >/dev/null   # validates org exists

  section "Initialising org '${org}' (prod)"
  mkdir -p "${SECRETS_DIR}" "${DEPLOY_DIR}/organizations" "${DEPLOY_DIR}/exchange" \
           "${DEPLOY_DIR}/tls" "${DEPLOY_DIR}/assets" "${DEPLOY_DIR}/build" \
           "${DEPLOY_DIR}/env/prod" "${DEPLOY_DIR}/keycloak"
  chmod 700 "${SECRETS_DIR}"
  [ -f "${SECRETS_DIR}/ca-bootstrap.pass" ] || _gen_secret > "${SECRETS_DIR}/ca-bootstrap.pass"
  [ -f "${SECRETS_DIR}/couchdb.pass" ]      || _gen_secret > "${SECRETS_DIR}/couchdb.pass"
  [ -f "${SECRETS_DIR}/keycloak.pass" ]     || _gen_secret > "${SECRETS_DIR}/keycloak.pass"
  chmod 600 "${SECRETS_DIR}"/*.pass

  local ip msp_id msp_dir role portal realm
  ip="$(topo_ip "${org}")"; msp_id="$(topo_msp_id "${org}")"; msp_dir="$(topo_msp_dir "${org}")"
  role="$(topo_role "${org}")"; portal="$(topo_portal "${org}")"; realm="${portal%-portal}"

  local env_file; env_file="$(_envFile "${org}")"
  {
    echo "# Rendered by org.sh init on $(date -u +%FT%TZ) — DO NOT COMMIT (holds secrets)."
    echo "# prod mode: every publish is bound to THIS VM's IP at role-standard ports."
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
    echo "CA_BOOTSTRAP_PASS=$(cat "${SECRETS_DIR}/ca-bootstrap.pass")"
    echo "COUCHDB_USER=admin"
    echo "COUCHDB_PASSWORD=$(cat "${SECRETS_DIR}/couchdb.pass")"
    echo ""
    echo "# ── paths on the VM (relative to --project-directory = deploy/) ──"
    echo "CRYPTO_DIR=./organizations"
    echo "NETWORK_ASSETS=./assets"
    echo "BACKENDS_CONTEXT=./build/backends"
    echo "PORTAL_CONTEXT=./build/portal"
    echo "TLS_DIR=./tls"
    echo ""
    echo "# ── host publish specs (VM_IP:role:role; CouchDB internal-only) ──"
    echo "CA_PUBLISH=${ip}:7054:7054"
    echo "COUCH_PUBLISH=127.0.0.1:5984:5984"
    echo "PEER_PUBLISH=${ip}:7051:7051"
    echo "PEER_OPS_PUBLISH=${ip}:9444:9444"
    echo "BACKEND_PUBLISH=${ip}:8090:8090"
    echo "PORTAL_PUBLISH=${ip}:443:443"
    if topo_has_orderer "${org}"; then
      echo "ORDERER_PUBLISH=${ip}:7050:7050"
      echo "ORDERER_ADMIN_PUBLISH=${ip}:7053:7053"
      echo "ORDERER_OPS_PUBLISH=${ip}:17050:17050"
    fi
    echo ""
    echo "# ── chaincode package IDs (filled by 'cc-package' on the orchestrator) ──"
    echo "ENTITLEMENT_CC_PACKAGE_ID=entitlement-chaincode_1.0:pending"
    echo "SUBSIDY_CC_PACKAGE_ID=subsidy-chaincode_1.0:pending"
    echo "POLICY_CC_PACKAGE_ID=policy-chaincode_1.0:pending"
    echo ""
    echo "# ── frontend ──"
    echo "PORTAL_ORIGIN=https://portal.${org}"
    echo "PORTAL_SERVER_NAME=portal.${org}"
    echo ""
    echo "# ── auth (Keycloak OIDC) — KEYCLOAK_URL(_PUBLIC) is the token ISSUER the"
    echo "#    browser AND backend both use; front with the org's TLS proxy in real prod ──"
    echo "KEYCLOAK_URL=http://keycloak.${org}:8080"
    echo "KEYCLOAK_URL_PUBLIC=http://keycloak.${org}:8080"
    echo "KEYCLOAK_ADMIN_USER=admin"
    echo "KEYCLOAK_ADMIN_PASS=$(cat "${SECRETS_DIR}/keycloak.pass")"
    echo "KEYCLOAK_PUBLISH=${ip}:8080:8080"
    echo "KEYCLOAK_REALM_FILE=./keycloak/realms/${realm}-realm.json"
    echo "AUTH_ENABLED=true"
    if [ "${org}" = "$(topo_orchestrator)" ]; then
      echo ""
      echo "# ── orchestrator-only extra portals (public farmer + legacy dapp) ──"
      echo "PORTAL_CONTEXT_FARMER=./build/portal-farmer"
      echo "PORTAL_CONTEXT_DAPP=./build/portal-dapp"
      echo "PORTAL_PUBLISH_FARMER=${ip}:8443:80"
      echo "PORTAL_PUBLISH_DAPP=${ip}:9443:80"
    fi
  } > "${env_file}"
  chmod 600 "${env_file}"
  ok "env/prod/${org}.env rendered"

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

# ─── lifecycle ────────────────────────────────────────────────────────────────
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

cmd_up() { _load_env; section "Bringing up ${ORG} stack"; compose up -d; ok "stack up — './org.sh status'"; }

cmd_join() { _load_env; source "${DEPLOY_DIR}/lib/channel.sh"; joinLocal "${ORG}"; }

cmd_cc_package() {
  _load_env
  topo_is_orch "${ORG}" || die "cc-package runs on the orchestrator only"
  source "${DEPLOY_DIR}/lib/chaincode.sh"; ccPackageAll
  # recreate this org's CCaaS containers now that the real package IDs exist
  compose up -d entitlement-cc subsidy-cc policy-cc
}
cmd_cc_deploy() {
  _load_env
  source "${DEPLOY_DIR}/lib/chaincode.sh"
  # bring up own CCaaS containers with the shipped package IDs, then install/approve
  compose up -d entitlement-cc subsidy-cc policy-cc 2>/dev/null || true
  ccInstallApprove "${ORG}"
}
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
  init)       cmd_init "$@" ;;
  enroll)     cmd_enroll ;;
  genesis)    cmd_genesis ;;
  up)         cmd_up ;;
  join)       cmd_join ;;
  cc-package) cmd_cc_package ;;
  cc-deploy)  cmd_cc_deploy ;;
  cc-commit)  cmd_cc_commit ;;
  down)       cmd_down "${1:-}" ;;
  restart)    cmd_restart "$@" ;;
  status)     cmd_status ;;
  logs)       cmd_logs "${1:-}" ;;
  help|*)     grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//' ;;
esac

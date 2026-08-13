#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# registry.sh — Solution 3: local Docker registry for the CCaaS chaincode images.
#
# CCaaS decouples the chaincode PACKAGE (identity/consensus — handled by
# chaincode.sh + exchange/) from the runtime IMAGE (the Go server the peer talks
# to). The images `opekepe-hlf-{policy,entitlement,subsidy}-cc:1.0` are built once
# on the orchestrator and every endorsing VM needs them. This script serves them
# from a private registry running on the orchestrator, so each VM just pulls.
#
# Runs in two places (each side LOCAL — no SSH here; `build-and-ship.sh push`
# already places this script on every VM):
#
#   [orchestrator]  ./registry.sh up      start registry:2 + build + push 3 images
#   [each org VM]   ./registry.sh pull     trust registry + pull + retag to the
#                                          bare names the compose expects (unchanged)
#   [orchestrator]  ./registry.sh down | status
#
# The orchestrator pushes via localhost:5000 (trusted by default). VMs pull from
# <orchestrator-ip>:5000, which needs a one-time insecure-registries entry in the
# docker daemon (this script adds it, with sudo, idempotently) — standard for a
# lab HTTP registry. For a public deployment use a TLS registry instead.
#
# Override: REGISTRY_ADDR=<host:port> (default <orchestrator topo_ip>:5000),
#           REGISTRY_PORT, CHAINCODE_SRC.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"; export DEPLOY_DIR      # deploy/
PROJECT_ROOT="$(cd "${DEPLOY_DIR}/.." && pwd)"
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
source "${DEPLOY_DIR}/lib/utils.sh"                         # logging + topo_* helpers

REGISTRY_NAME="opekepe-registry"
REGISTRY_IMAGE="registry:2"
REGISTRY_PORT="${REGISTRY_PORT:-5000}"
ORCH="$(topo_orchestrator)"
REGISTRY_ADDR="${REGISTRY_ADDR:-$(topo_ip "${ORCH}"):${REGISTRY_PORT}}"

# repo → image name map (chaincode dir stem → opekepe-hlf-<stem>-cc:1.0)
CC_STEMS=(policy entitlement subsidy)
_img() { echo "opekepe-hlf-${1}-cc:1.0"; }

# ── up (orchestrator): registry + build + push ────────────────────────────────
cmd_up() {
  require_cmd docker
  topo_is_orch "${ORCH}" || true   # informational; this is meant for the orchestrator

  section "Local registry: ${REGISTRY_NAME} (:${REGISTRY_PORT})"
  if docker ps --format '{{.Names}}' | grep -qx "${REGISTRY_NAME}"; then
    ok "registry already running"
  else
    docker run -d --restart unless-stopped --name "${REGISTRY_NAME}" \
      -p "${REGISTRY_PORT}:5000" \
      -v opekepe-registry-data:/var/lib/registry \
      "${REGISTRY_IMAGE}" >/dev/null
    ok "registry started → :${REGISTRY_PORT}"
  fi

  # Build the CC images from source (reuses chaincode.sh::ccBuildImages unchanged).
  # Prefer the pushed build context, fall back to the repo's chaincode/.
  export CHAINCODE_SRC="${CHAINCODE_SRC:-${DEPLOY_DIR}/build/chaincode}"
  [ -d "${CHAINCODE_SRC}/policy-chaincode" ] || CHAINCODE_SRC="${PROJECT_ROOT}/chaincodes"
  [ -d "${CHAINCODE_SRC}/policy-chaincode" ] || die "chaincode source not found (tried deploy/build/chaincode and ./chaincodes)"
  require_cmd go
  source "${DEPLOY_DIR}/lib/chaincode.sh"
  ccBuildImages

  section "Tag + push → localhost:${REGISTRY_PORT}"
  local stem img
  for stem in "${CC_STEMS[@]}"; do
    img="$(_img "${stem}")"
    docker tag  "${img}" "localhost:${REGISTRY_PORT}/${img}"
    docker push "localhost:${REGISTRY_PORT}/${img}" >/dev/null
    ok "pushed ${img}"
  done
  info "VMs pull with:  REGISTRY_ADDR=${REGISTRY_ADDR} ./registry.sh pull"
}

# ── pull (each VM): trust registry + pull + retag ─────────────────────────────
_ensure_insecure() {
  local addr="${REGISTRY_ADDR}" cfg=/etc/docker/daemon.json
  if [ -f "${cfg}" ] && grep -q "${addr}" "${cfg}" 2>/dev/null; then
    ok "docker already trusts ${addr}"; return 0
  fi
  warn "adding insecure-registry ${addr} to ${cfg} (needs sudo, restarts docker)"
  if [ ! -f "${cfg}" ]; then
    sudo mkdir -p /etc/docker
    printf '{\n  "insecure-registries": ["%s"]\n}\n' "${addr}" | sudo tee "${cfg}" >/dev/null
  elif command -v jq >/dev/null 2>&1; then
    sudo cp "${cfg}" "${cfg}.bak.$(date +%s)"
    sudo sh -c "jq --arg r '${addr}' '.\"insecure-registries\" = (((.\"insecure-registries\" // []) + [\$r]) | unique)' '${cfg}' > '${cfg}.new' && mv '${cfg}.new' '${cfg}'"
  else
    die "cannot safely edit ${cfg} (install jq, or add \"insecure-registries\":[\"${addr}\"] manually) then: sudo systemctl restart docker"
  fi
  sudo systemctl restart docker
  ok "docker restarted — trusts ${addr}"
}

cmd_pull() {
  require_cmd docker
  section "Pull CCaaS images from ${REGISTRY_ADDR}"
  _ensure_insecure
  local stem img
  for stem in "${CC_STEMS[@]}"; do
    img="$(_img "${stem}")"
    docker pull "${REGISTRY_ADDR}/${img}"
    docker tag  "${REGISTRY_ADDR}/${img}" "${img}"   # bare name = what docker-compose.yml expects
    ok "ready: ${img}"
  done
  info "compose will now find the images locally (no build/pull needed on 'org.sh up')"
}

cmd_down() {
  require_cmd docker
  docker rm -f "${REGISTRY_NAME}" >/dev/null 2>&1 && ok "registry stopped" || info "registry not running"
}

cmd_status() {
  require_cmd docker
  docker ps --filter "name=${REGISTRY_NAME}" --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
  echo
  info "catalog @ ${REGISTRY_ADDR}:"
  curl -fsS "http://${REGISTRY_ADDR}/v2/_catalog" 2>/dev/null || warn "catalog unreachable (registry down or addr wrong)"
}

# ── dispatch ───────────────────────────────────────────────────────────────────
case "${1:-help}" in
  up)      cmd_up ;;
  pull)    cmd_pull ;;
  down)    cmd_down ;;
  status)  cmd_status ;;
  help|*)
    grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//' ;;
esac

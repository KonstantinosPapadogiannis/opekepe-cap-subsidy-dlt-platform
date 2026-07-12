#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# build-and-ship.sh — orchestrator-side transport for the PER-VM (prod) deploy.
#
# Runs ON the orchestrator (OPEKEPE). It NEVER moves private keys: each org
# self-enrols on its OWN VM (`org.sh enroll`); only PUBLIC bundles travel.
#
#   push       Sync code to each VM: the deploy/ scripts (excl. generated state)
#              + build contexts (whole backends module, chaincodes, this org's
#              portal — with its OWN per-app Dockerfile) into deploy/build/. Each
#              VM builds its own per-org images from these.
#   collect    Pull each VM's PUBLIC bundle (deploy/exchange/<MSPID>/) back to the
#              orchestrator, so `org.sh genesis` can assemble the channel. Aborts
#              if a private key is ever found in a collected bundle.
#   distribute Push the orchestrator's deploy/exchange/ (all public bundles) AND
#              the genesis block (deploy/channel-artifacts/<channel>.block) OUT to
#              every VM.
#   remote     Run `org.sh <args…>` on one org's VM over SSH (convenience).
#
# ── end-to-end order ────────────────────────────────────────────────────────────
#   1. build-and-ship.sh push                 # code → every VM
#   2. [each VM]  org.sh init <org> && org.sh enroll   # self-enroll → exchange/
#   3. build-and-ship.sh collect              # public bundles → orchestrator
#   4. [orchestrator] org.sh genesis          # assemble genesis from exchange/
#   5. build-and-ship.sh distribute           # bundles + genesis → every VM
#   6. [each VM]  org.sh up && org.sh join     # start stack + join channel (self)
#   7. [orchestrator] org.sh cc-package ; [each] org.sh cc-deploy ; [orch] cc-commit
#
# Usage:
#   ./build-and-ship.sh push        [org|all]
#   ./build-and-ship.sh collect     [org|all]
#   ./build-and-ship.sh distribute  [org|all]
#   ./build-and-ship.sh remote      <org> <org.sh args…>
#
# Prereqs: passwordless SSH to each VM, rsync both ends, SSH key ~/.ssh/opekepe_deploy
#          (or $DEPLOY_SSH_KEY), infra/tailscale/hosts.env.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=prod
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"        # deploy/
PROJECT_ROOT="$(cd "${DEPLOY_DIR}/.." && pwd)"             # repo root
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
source "${DEPLOY_DIR}/lib/utils.sh"

CHANNEL_NAME="${CHANNEL_NAME:-subsidychannel}"
SSH_KEY="${DEPLOY_SSH_KEY:-$HOME/.ssh/opekepe_deploy}"
REMOTE_DIR="${REMOTE_DIR:-/opt/opekepe-hlf}"
REMOTE_DEPLOY="${REMOTE_DIR}/deploy"
ORCHESTRATOR="$(topo_orchestrator)"

# Tailscale IPs + SSH users (overridable via infra/tailscale/hosts.env).
TS_ENV="${DEPLOY_DIR}/infra/tailscale/hosts.env"
[[ -f "${TS_ENV}" ]] && { set -a; source "${TS_ENV}"; set +a; }

declare -A ORG_IP=(
  [opekepe]="${TS_OPEKEPE:-100.64.0.3}"   [aade]="${TS_AADE:-100.64.0.4}"
  [regional]="${TS_REGIONAL:-100.64.0.2}" [ministry]="${TS_MINISTRY:-100.64.0.6}"
  [bank]="${TS_BANK:-100.64.0.5}"         [euobserver]="${TS_EUOBSERVER:-100.64.0.1}"
)
declare -A ORG_USER=(
  [opekepe]="${SSH_USER_OPEKEPE:-papadooo}"   [aade]="${SSH_USER_AADE:-papadooo}"
  [regional]="${SSH_USER_REGIONAL:-papadooo}" [ministry]="${SSH_USER_MINISTRY:-papadooo}"
  [bank]="${SSH_USER_BANK:-papadooo}"         [euobserver]="${SSH_USER_EUOBSERVER:-papadooo}"
)

# ── SSH / rsync plumbing ───────────────────────────────────────────────────────
_ssh_opts=(-i "${SSH_KEY}" -o StrictHostKeyChecking=no -o ConnectTimeout=15)
_target()  { echo "${ORG_USER[$1]}@${ORG_IP[$1]}"; }
_is_local(){ [ "$1" = "${ORCHESTRATOR}" ]; }
ssh_org()  { local org=$1; shift; ssh "${_ssh_opts[@]}" "$(_target "${org}")" "$@"; }

rsync_out() {
  local org=$1 src=$2 rel=$3
  ssh_org "${org}" "mkdir -p '${REMOTE_DEPLOY}/$(dirname "${rel}")'"
  rsync -a -e "ssh ${_ssh_opts[*]}" "${src}" "$(_target "${org}"):${REMOTE_DEPLOY}/${rel}"
}
rsync_in() {
  local org=$1 rel=$2 dest=$3
  mkdir -p "${dest}"
  rsync -a -e "ssh ${_ssh_opts[*]}" "$(_target "${org}"):${REMOTE_DEPLOY}/${rel}" "${dest}"
}

_reachable() {
  local org=$1
  ssh_org "${org}" "echo ok" >/dev/null 2>&1 && return 0
  warn "[${org}] SSH unreachable at $(_target "${org}") — run: ssh-copy-id -i ${SSH_KEY}.pub $(_target "${org}")"
  return 1
}

_orgset() {
  local sel="${1:-all}"
  if [ "${sel}" = all ]; then topo_orgs; else topo_field "${sel}" ip >/dev/null && echo "${sel}"; fi
}

# ── push: code + build contexts → VM(s) ────────────────────────────────────────
# Excludes every generated/per-VM path so we NEVER overwrite a VM's own crypto,
# secrets, env, genesis or TLS.
_PUSH_EXCLUDES=(
  --exclude 'organizations' --exclude 'exchange' --exclude 'assets'
  --exclude 'channel-artifacts' --exclude 'tls' --exclude 'build'
  --exclude 'org/secrets' --exclude 'env/prod' --exclude 'org/hosts.fragment'
  --exclude 'configtx.yaml' --exclude '*.block' --exclude '.git'
)

# _sync_build_contexts <org> <dest_prefix>  (dest = local path OR user@ip:path)
# Per-app Dockerfiles now live INSIDE each context (backends/<org>/Dockerfile,
# chaincodes/Dockerfile, frontends/<portal>/Dockerfile), so a plain dir sync ships
# the right recipe — no shared-Dockerfile copy needed.
_sync_build_contexts() {
  local org=$1 dest=$2 portal_dir; portal_dir="$(topo_portal "${org}")"
  local rr=(rsync -a --delete)
  [[ "${dest}" == *:* ]] && rr=(rsync -a --delete -e "ssh ${_ssh_opts[*]}")
  "${rr[@]}" --exclude 'node_modules' --exclude '.backend-logs' --exclude 'bin' \
    "${PROJECT_ROOT}/backends/"  "${dest}/backends/"
  "${rr[@]}" --exclude '*-binary' \
    "${PROJECT_ROOT}/chaincodes/" "${dest}/chaincode/"
  if [ "${portal_dir}" != "-" ] && [ -d "${PROJECT_ROOT}/frontends/${portal_dir}" ]; then
    "${rr[@]}" --exclude 'node_modules' --exclude 'dist' \
      "${PROJECT_ROOT}/frontends/${portal_dir}/" "${dest}/portal/"
  fi
  # Orchestrator also serves the public farmer portal + legacy dapp.
  if _is_local "${org}" || [ "${org}" = "${ORCHESTRATOR}" ]; then
    "${rr[@]}" --exclude 'node_modules' --exclude 'dist' \
      "${PROJECT_ROOT}/frontends/farmer-portal/" "${dest}/portal-farmer/"
    "${rr[@]}" --exclude 'node_modules' --exclude 'dist' \
      "${PROJECT_ROOT}/frontends/dapp/" "${dest}/portal-dapp/"
  fi
}

do_push() {
  local org
  for org in $(_orgset "${1:-all}"); do
    if _is_local "${org}"; then
      section "[${org}] push (local — build contexts only)"
      mkdir -p "${DEPLOY_DIR}/build"
      _sync_build_contexts "${org}" "${DEPLOY_DIR}/build"
      ok "[${org}] build contexts synced → deploy/build/"
      continue
    fi
    _reachable "${org}" || continue
    section "[${org}] push → $(_target "${org}")"
    ssh_org "${org}" "mkdir -p '${REMOTE_DEPLOY}'"
    rsync -a --delete "${_PUSH_EXCLUDES[@]}" -e "ssh ${_ssh_opts[*]}" \
      "${DEPLOY_DIR}/" "$(_target "${org}"):${REMOTE_DEPLOY}/"
    ok "[${org}] deploy/ scripts synced"
    _sync_build_contexts "${org}" "$(_target "${org}"):${REMOTE_DEPLOY}/build"
    ok "[${org}] build contexts synced → deploy/build/"
  done
}

# ── collect: PUBLIC bundles VM → orchestrator ──────────────────────────────────
do_collect() {
  local org mspid
  for org in $(_orgset "${1:-all}"); do
    _is_local "${org}" && { info "[${org}] local — bundle already in exchange/"; continue; }
    _reachable "${org}" || continue
    mspid="$(topo_msp_id "${org}")"
    section "[${org}] collect public bundle (${mspid})"
    rsync_in "${org}" "exchange/${mspid}/" "${DEPLOY_DIR}/exchange/${mspid}/"
    # INVARIANT: no private key may ever cross the bridge.
    if find "${DEPLOY_DIR}/exchange/${mspid}" \( -name '*_sk' -o -name '*.key' \) | grep -q .; then
      die "ABORT: private key found in collected bundle exchange/${mspid} — enroll leaked a key"
    fi
    ok "[${org}] public bundle → exchange/${mspid}/ (verified: no private keys)"
  done
}

# ── distribute: bundles + genesis orchestrator → VM(s) ─────────────────────────
do_distribute() {
  local org
  local block="${DEPLOY_DIR}/channel-artifacts/${CHANNEL_NAME}.block"
  [ -f "${block}" ] || warn "genesis block not found (${block}) — run 'org.sh genesis' first; distributing bundles only"
  for org in $(_orgset "${1:-all}"); do
    _is_local "${org}" && { info "[${org}] local — exchange/channel-artifacts already here"; continue; }
    _reachable "${org}" || continue
    section "[${org}] distribute exchange/ + genesis → $(_target "${org}")"
    rsync_out "${org}" "${DEPLOY_DIR}/exchange/" "exchange/"
    if [ -f "${block}" ]; then
      rsync_out "${org}" "${block}" "channel-artifacts/${CHANNEL_NAME}.block"
      ok "[${org}] genesis block delivered → deploy/channel-artifacts/"
    fi
    ok "[${org}] public bundles delivered → deploy/exchange/"
  done
}

# ── remote: run org.sh on an org's VM ──────────────────────────────────────────
do_remote() {
  local org="${1:-}"; shift || true
  [ -n "${org}" ] || die "usage: build-and-ship.sh remote <org> <org.sh args…>"
  _is_local "${org}" && die "org '${org}' is the local orchestrator — run ./org.sh directly"
  _reachable "${org}" || exit 1
  section "[${org}] remote: org.sh $*"
  ssh_org "${org}" "cd '${REMOTE_DEPLOY}/org' && ./org.sh $*"
}

# ── dispatch ───────────────────────────────────────────────────────────────────
require_cmd rsync ssh
[ -f "${SSH_KEY}" ] || warn "SSH key not found: ${SSH_KEY} (set DEPLOY_SSH_KEY)"

CMD="${1:-help}"; shift || true
case "${CMD}" in
  push)       do_push "${1:-all}" ;;
  collect)    do_collect "${1:-all}" ;;
  distribute) do_distribute "${1:-all}" ;;
  remote)     do_remote "$@" ;;
  help|*)     grep '^#' "$0" | grep -v '^#!/' | sed 's/^# \{0,1\}//' ;;
esac

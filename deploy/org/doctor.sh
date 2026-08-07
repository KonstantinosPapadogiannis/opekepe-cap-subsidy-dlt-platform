#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# doctor.sh — where is it broken? Run on the affected machine.
#
# The consortium is a stack of layers, and a failure in a lower one is reported by
# the layer above in its own vocabulary: a dropped WireGuard tunnel surfaces as
# "peer channel join: context deadline exceeded", which reads like a Fabric or TLS
# problem and sends you to the wrong logs. This walks the layers bottom-up and
# names the first one that is actually broken.
#
#   1 overlay address   wg0 up and holding this org's 10.10.0.x
#   2 tunnels           WireGuard handshakes (needs sudo to read; skipped without)
#   3 containers        this org's own nodes running
#   4 own published port  can THIS host reach its own peer? (binds to the wg0 IP,
#                         so it dies with the tunnel — even locally)
#   5 names             /etc/hosts resolves every org
#   6 consortium        the other orgs' peers and orderers
#
# Usage:  ./doctor.sh          (add sudo to include the handshake check)
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
export MODE=prod
# shellcheck disable=SC1091
source "${DEPLOY_DIR}/lib/utils.sh"

ORG="$(prod_this_org)"
MY_IP="$(topo_ip "${ORG}")"
PROBLEMS=0
_bad()  { error "$*"; PROBLEMS=$((PROBLEMS + 1)); }
_tcp()  { timeout 4 bash -c "</dev/tcp/$1/$2" 2>/dev/null; }

section "Diagnosing '${ORG}' (${MY_IP})"

# ── 1. overlay address ────────────────────────────────────────────────────────
section "1 · overlay address"
if ! ip link show wg0 >/dev/null 2>&1; then
  _bad "wg0 does not exist — the mesh is not up on this machine"
  error "   sudo wg-quick up wg0     (or: sudo ./infra/wg/join-mesh.sh ${ORG})"
elif ip -4 addr show wg0 2>/dev/null | grep -qF "${MY_IP}"; then
  ok "wg0 up and holding ${MY_IP}"
else
  _bad "wg0 exists but does NOT hold ${MY_IP}"
  ip -4 addr show wg0 2>/dev/null | sed 's/^/      /'
  error "   Everything this org publishes is bound to ${MY_IP}, so nothing is"
  error "   reachable — not even from this machine. Re-run join-mesh.sh."
fi

# ── 2. tunnels ────────────────────────────────────────────────────────────────
section "2 · WireGuard tunnels"
if [ "$(id -u)" -ne 0 ]; then
  info "skipped (needs sudo to read handshakes) — re-run as: sudo ./doctor.sh"
elif ! command -v wg >/dev/null 2>&1; then
  info "wg tool not installed — skipped"
else
  now=$(date +%s); any=0
  while read -r pk hs; do
    [ -z "${pk}" ] && continue
    any=1
    peer_org="?"
    while read -r o k _; do [ "${k}" = "${pk}" ] && peer_org="${o}"; done \
      < <(grep -vE '^\s*#|^\s*$' "${DEPLOY_DIR}/infra/wg/peers.conf" 2>/dev/null)
    if [ "${hs}" = "0" ]; then
      _bad "${peer_org}: never handshaked"
    else
      age=$(( now - hs ))
      # WireGuard rehandshakes about every 2 minutes while traffic flows.
      if [ "${age}" -gt 300 ]; then _bad "${peer_org}: last handshake ${age}s ago — tunnel is down"
      else ok "${peer_org}: handshake ${age}s ago"; fi
    fi
  done < <(wg show wg0 latest-handshakes 2>/dev/null)
  [ "${any}" -eq 0 ] && _bad "no peers configured on wg0"
fi

# ── 3. containers ─────────────────────────────────────────────────────────────
section "3 · own containers"
for svc in peer0 orderer0 couchdb ca; do
  [ "${svc}" = orderer0 ] && ! topo_has_orderer "${ORG}" && continue
  name="${ORG}-${svc}-1"
  st=$(docker inspect "${name}" --format '{{.State.Status}}' 2>/dev/null || echo missing)
  case "${st}" in
    running) ok "${name}: running" ;;
    missing) _bad "${name}: does not exist — run './org.sh up'" ;;
    *)       _bad "${name}: ${st} — './org.sh logs ${svc}'" ;;
  esac
done

# ── 4. own published port ─────────────────────────────────────────────────────
section "4 · own peer, from this machine"
if _tcp "${MY_IP}" 7051; then
  ok "${MY_IP}:7051 reachable"
else
  _bad "${MY_IP}:7051 NOT reachable from this machine"
  error "   The peer publishes on the wg0 address, so this fails whenever the"
  error "   tunnel is down — even though the container is healthy and serving"
  error "   its own backend over the docker network."
  error "   · wg0 missing/wrong address (layer 1)  → fix that first."
  error "   · wg0 fine but ping works and TCP does not → the tunnel FLAPPED: the"
  error "     containers still hold sockets bound to an address that went away."
  error "     Recreate them:  ./org.sh down && ./org.sh up"
fi
if topo_has_orderer "${ORG}"; then
  _tcp "${MY_IP}" 7050 && ok "${MY_IP}:7050 reachable" || _bad "${MY_IP}:7050 NOT reachable"
fi

# ── 5. names ──────────────────────────────────────────────────────────────────
section "5 · name resolution"
for o in $(topo_orgs); do
  topo_is_citizen "${o}" && continue
  want="$(topo_ip "${o}")"
  got=$(getent hosts "peer0.${o}" 2>/dev/null | awk '{print $1}' | head -1)
  if [ -z "${got}" ]; then _bad "peer0.${o} does not resolve — run 'sudo ./org.sh hosts'"
  elif [ "${got}" != "${want}" ]; then _bad "peer0.${o} resolves to ${got}, expected ${want}"
  fi
done
[ "${PROBLEMS}" -eq 0 ] && ok "all consortium names resolve correctly"

# ── 6. consortium ─────────────────────────────────────────────────────────────
section "6 · the other orgs"
for o in $(topo_orgs); do
  topo_is_citizen "${o}" && continue
  [ "${o}" = "${ORG}" ] && continue
  ip="$(topo_ip "${o}")"
  line="  $(printf '%-11s' "${o}")"
  _tcp "${ip}" 7051 && line+=" peer ✓" || line+=" peer ✗"
  if topo_has_orderer "${o}"; then
    _tcp "${ip}" 7050 && line+="  orderer ✓" || line+="  orderer ✗"
  fi
  echo "${line}"
done
info ""
info "Unreachable peers here are THEIR machine or the tunnel to it — not a"
info "problem with this org. Compare with what they see from their side."

# ── verdict ───────────────────────────────────────────────────────────────────
section "Verdict"
if [ "${PROBLEMS}" -eq 0 ]; then
  ok "no problem found in layers 1-5 on this machine"
else
  error "${PROBLEMS} problem(s) above — fix the LOWEST-numbered section first;"
  error "everything below it reports the same outage in its own words."
fi

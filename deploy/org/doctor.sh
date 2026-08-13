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
#   1b underlay identity  the pinned <prefix>::<iid> every OTHER node dials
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
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"; export DEPLOY_DIR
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
  # MTU has to be the SAME on every node and small enough for the real path
  # between the houses. wg-quick derives it from the interface that reaches the
  # endpoint minus 80, which is right only if that interface reports 1500 — a USB
  # wifi adapter reporting the raw 802.11 MTU of 2312 silently produced a 2232
  # wg0 here. Oversized packets then vanish somewhere in the middle, and with
  # ICMPv6 blocked end to end nothing ever reports it: ping works, ports answer,
  # and only TLS handshakes big enough to carry a certificate chain fail — so the
  # node drops out of gossip while every other check says it is healthy.
  _mtu=$(cat /sys/class/net/wg0/mtu 2>/dev/null)
  if [ -n "${_mtu}" ] && [ "${_mtu}" != "${WG_MTU:-1420}" ]; then
    _bad "wg0 MTU is ${_mtu}, expected ${WG_MTU:-1420}"
    error "   Large packets will be black-holed on paths that cannot carry them,"
    error "   while everything small keeps working. Pin it and restart the tunnel:"
    error "     sudo ./infra/wg/join-mesh.sh ${ORG}     (writes MTU into wg0.conf)"
  else
    ok "wg0 MTU ${_mtu}"
  fi
else
  _bad "wg0 exists but does NOT hold ${MY_IP}"
  ip -4 addr show wg0 2>/dev/null | sed 's/^/      /'
  error "   Everything this org publishes is bound to ${MY_IP}, so nothing is"
  error "   reachable — not even from this machine. Re-run join-mesh.sh."
fi

# ── 1b. underlay identity ─────────────────────────────────────────────────────
# Layer 1 says nothing about the UNDERLAY, and that gap has cost this project a
# whole evening. wg0 holds its 10.10.0.x whatever happens below it, so a node whose
# public IPv6 identity has evaporated still reports a clean layer 1 — while nobody
# in the consortium can open a tunnel to it, because peers.conf hands them all the
# pinned <prefix>::<iid> and there is nothing at that address any more.
#
# It disappears without a config file being touched: setup-node.sh pins the IID as
# NetworkManager's `ipv6.token` on the ACTIVE connection profile. Join a different
# wlan and you are on a different profile — no token, privacy IIDs back on — so the
# machine returns with a random address. The symptom is deeply misleading: this node
# still handshakes with any peer that had already learned its address through
# roaming, everyone else says `never handshaked`, on-link pings work fine, and the
# whole thing reads like a firewall or a routing problem somewhere else.
section "1b · underlay identity (own pinned IPv6)"
_nodes_conf="${DEPLOY_DIR}/infra/wg/nodes.conf"
if [ ! -f "${_nodes_conf}" ]; then
  info "skipped — no infra/wg/nodes.conf in this checkout"
else
  _iid=$(awk -v o="${ORG}" '$1=="NODE" && $2==o {print $5; exit}' "${_nodes_conf}")
  _wan=$(awk -v o="${ORG}" '$1=="NODE" && $2==o {print $6; exit}' "${_nodes_conf}")
  if [ -z "${_iid}" ]; then
    info "skipped — '${ORG}' has no NODE line in infra/wg/nodes.conf"
  elif ip -6 addr show scope global 2>/dev/null | grep -qF "${_iid}/"; then
    ok "pinned ${_iid} present:$(ip -6 addr show scope global \
        | awk -v i="${_iid}/" '$1=="inet6" && index($2,i){printf " %s",$2}')"
  else
    _bad "no global IPv6 ending in ${_iid} — this node's underlay identity is GONE"
    ip -6 addr show scope global 2>/dev/null | awk '$1=="inet6"{print "      have: "$2}'
    error "   Every other org dials <prefix>${_iid}:51820 from peers.conf, so none of"
    error "   them can ever initiate a tunnel here. Handshakes survive only where a"
    error "   peer already learned this machine's address by roaming."
    error "   Usual cause: the machine joined a different wlan, so NetworkManager is"
    error "   on another connection profile — one without the ipv6.token. Re-pin it"
    error "   WHILE CONNECTED to the right network:"
    error "     sudo ./infra/wg/setup-node.sh ${ORG}     # stamps the ACTIVE profile"
    error "     sudo ./infra/wg/join-mesh.sh ${ORG}"
    [ -n "${_wan}" ] && ip link show "${_wan}" >/dev/null 2>&1 \
      || error "   NB: nodes.conf says iface '${_wan}' — it does not exist here."
  fi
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

# ── 4b. can OTHERS reach it? ──────────────────────────────────────────────────
# A published port answering locally proves nothing about the consortium: the host
# reaches it through the loopback path, while everyone else arrives via DNAT and
# then FORWARD. A firewall that permits ICMP but drops forwarded TCP produces the
# exact picture we hit on one node — ping works, every port is dead from outside,
# and the node silently drops out of the BFT signature set while looking healthy.
section "4b · forwarding (how OTHER machines reach this node)"
if [ "$(cat /proc/sys/net/ipv4/ip_forward 2>/dev/null)" != "1" ]; then
  _bad "net.ipv4.ip_forward is off — nothing published can be reached from outside"
  error "   sudo sysctl -w net.ipv4.ip_forward=1   (persist in /etc/sysctl.d/)"
else
  ok "ip_forward enabled"
fi

# A running firewall is NOT a fault by itself — nodes in this consortium run ufw
# and work fine, because docker inserts its rules ahead of it. It only matters
# when other machines cannot reach this node, so it is reported as context for
# that case rather than counted as a problem.
for fw in firewalld ufw nftables; do
  systemctl is-active --quiet "${fw}" 2>/dev/null \
    && info "${fw} is running (fine by itself; suspect it only if OTHERS cannot reach this node)"
done

# nftables and docker's iptables-nft rules live in SEPARATE tables that both hook
# `forward`, and a drop in either kills the packet. Arch's stock nftables.service
# ships `table inet filter` with an EMPTY forward chain at policy drop — which is
# invisible from `iptables -L` (that shows only `table ip filter`, where docker's
# rules sit and look perfectly healthy). The result is a node that reaches
# everyone, answers its own ports locally, replies to ping, and is unreachable
# from every other machine: local traffic goes through OUTPUT and never touches
# `forward`, inbound traffic is DNAT'd and then dropped there.
if [ "$(id -u)" -eq 0 ] && command -v nft >/dev/null 2>&1; then
  fwd=$(nft -a list chain inet filter forward 2>/dev/null || true)
  if [ -n "${fwd}" ] && echo "${fwd}" | grep -q 'policy drop' \
     && ! echo "${fwd}" | grep -qE 'accept'; then
    _bad "nftables 'inet filter forward' is policy drop with no accept rules"
    error "   Every packet other machines send to this node's published ports dies"
    error "   here — silently, and invisibly to 'iptables -L'. Allow the mesh:"
    error "     sudo nft add rule inet filter forward iifname \"wg0\" accept"
    error "     sudo nft add rule inet filter forward oifname \"wg0\" accept"
    error "   Persist the same two lines in /etc/nftables.conf, then restart docker"
    error "   so it reinstates its own rules:  sudo systemctl restart docker"
  else
    ok "nftables forward chain permits traffic"
  fi
fi

if [ "$(id -u)" -eq 0 ] && command -v iptables >/dev/null 2>&1; then
  pol=$(iptables -L FORWARD -n 2>/dev/null | head -1 | grep -oE 'policy [A-Z]+' | awk '{print $2}')
  if [ "${pol}" = DROP ] && ! iptables -L FORWARD -n 2>/dev/null | grep -q DOCKER; then
    _bad "FORWARD policy is DROP and docker's rules are absent — published ports are unreachable"
    error "   Something flushed the firewall after docker started. Restarting docker"
    error "   reinstalls its rules:  sudo systemctl restart docker"
    error "   then:  ./org.sh down && ./org.sh up"
  else
    ok "FORWARD chain looks sane (policy ${pol:-unknown}, docker rules present)"
  fi
elif [ "$(id -u)" -ne 0 ]; then
  info "firewall rules not inspected (needs sudo)"
fi

# ── 5. names ──────────────────────────────────────────────────────────────────
section "5 · name resolution"
# Compare against the count on ENTRY, not against zero. PROBLEMS is cumulative, so
# any earlier failure — a satellite that never handshaked, say — swallowed this
# section's ✓ and left it printing nothing at all. An empty section reads as "this
# check found something it could not say", which is the opposite of the truth and
# aims the operator at DNS while the real fault sits two sections above.
_res_before=${PROBLEMS}
for o in $(topo_orgs); do
  topo_is_citizen "${o}" && continue
  want="$(topo_ip "${o}")"
  got=$(getent hosts "peer0.${o}" 2>/dev/null | awk '{print $1}' | head -1)
  if [ -z "${got}" ]; then _bad "peer0.${o} does not resolve — run 'sudo ./org.sh hosts'"
  elif [ "${got}" != "${want}" ]; then _bad "peer0.${o} resolves to ${got}, expected ${want}"
  fi
done
[ "${PROBLEMS}" -eq "${_res_before}" ] && ok "all consortium names resolve correctly"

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

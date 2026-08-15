#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# harden-mesh.sh — per-org isolation on the consortium overlay.
#
# The mesh is deliberately flat: every machine can reach every other machine on
# every published port, because WireGuard carries the whole 10.10.0.0/24 and
# nothing below it ever said otherwise. That is exactly right for Fabric — peers
# gossip, orderers reach consensus, and none of it works through a filter. It is
# exactly wrong for everything above Fabric. An org's staff portal, its identity
# provider and its REST API are its OWN; another org has no business so much as
# seeing their login pages. They cannot get IN (realm-per-org, separate Keycloak,
# separate credentials) but the surface should not be there to knock on at all.
#
# So: Fabric stays open across the mesh, the application tier does not.
#
#   ./harden-mesh.sh --status     what is in force right now
#   sudo ./harden-mesh.sh         apply (idempotent — safe to re-run)
#   sudo ./harden-mesh.sh --install    apply AND survive reboot + docker restart
#   sudo ./harden-mesh.sh --uninstall  drop the rules and the unit
#   sudo ./harden-mesh.sh --dry-run
#   sudo ./harden-mesh.sh --remove     rules only, unit stays
#
# WHY DOCKER-USER, and not INPUT: every one of these services is a container with
# a published port. Traffic to it is DNAT'd in PREROUTING and then traverses
# FORWARD — it never reaches INPUT, so an INPUT rule silently does nothing and
# you would believe the machine was locked down when it was not. DOCKER-USER is
# the one chain Docker guarantees it will consult and never flush, so it is both
# the correct hook and the only one that survives `docker restart`/daemon reload.
#
# WHY THIS DOES NOT LOCK YOU OUT OF YOUR OWN PORTAL: packets from a machine to
# its own mesh address are routed over `lo`, not `wg0` —
#     ip route get 10.10.0.10  →  local 10.10.0.10 dev lo
# — so `-i wg0` never matches them. Each operator keeps reaching their own
# https://<own-ip> exactly as before; only the other five lose the route.
#
# THE ONE EXCEPTION — SATELLITES: the Oracle farmer-portal is not an org, but it
# has to reach exactly the upstreams its nodes.conf <links> column declares, and
# both of them land inside the ranges dropped below. Isolation without that
# exception silently kills farmer login and every farmer API call. See
# _sat_links() — the exception is derived from the same column that generates
# the tunnel keys, so the two cannot drift apart.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

WG_IF="${WG_IF:-wg0}"
CHAIN="DOCKER-USER"
TAG="opekepe-mesh"          # comment stamped on every rule we own

# The orchestrator is the only machine with a legitimate cross-org reason to talk
# to the application tier: it drives the lifecycle and seeds the registries, which
# provisions each authority through that authority's own admin API and mints a
# token in that authority's own realm. Everyone else needs nothing above Fabric.
ORCH_IP="${ORCH_IP:-$(awk '$7=="orchestrator"{print $2; exit}' "${DEPLOY_DIR}/topology.conf" 2>/dev/null || echo 10.10.0.10)}"

# ── the policy, in one place ──────────────────────────────────────────────────
# MESH_OPEN   consensus and endorsement: every peer, every orderer, always.
# ORCH_ONLY   reachable from the orchestrator, refused to every other org.
# ORG_LOCAL   nobody else on the mesh, full stop. Own machine only.
MESH_OPEN_PORTS="7050,7051,7052,7053,17050,9444,8800"
ORCH_ONLY_PORTS="4001,5001,8080,8090"
ORG_LOCAL_PORTS="443,1025,8025,8182,8443"

# WHY 4001 AND 5001 ARE HERE — the diploma replica. One org (the Ministry) runs a
# Kubo node whose whole purpose is to hold a second copy of documents created on
# the orchestrator, so it is the one node that must be reachable ACROSS the mesh:
# 4001 for the libp2p swarm, 5001 for the RPC the orchestrator drives to make it
# pin a CID. The Kubo RPC API accepts no credentials whatsoever — reaching :5001
# is reading and repinning every young farmer's diploma. The orchestrator already
# holds the originals, so granting it and refusing everyone else costs the flow
# nothing and takes citizens' documents off five machines' reach. On every other
# machine these ports are published on 127.0.0.1 and the rule is simply inert.

# ── satellites: the one cross-org exception, and it is declared, not assumed ───
# A satellite is not an org — no MSP, no peer, and a WireGuard key for only the
# machines its <links> column names. Those links are its entire reason to exist:
# the public farmer portal proxies /api/farmer/ to opekepe:8090 and the Taxisnet
# OAuth redirect of the citizen's BROWSER to aade:8182. Both are dropped by the
# policy above — 8090 because the satellite is not the orchestrator, 8182 because
# it is org-local — so applying isolation as written takes down farmer login and
# every farmer API call at once, on a host where nothing else looks wrong. It had
# not bitten yet only because the satellite has never handshaked.
#
# The exemption is read from the SAME nodes.conf column that produces the tunnel
# keys (join-mesh.sh) and the per-host guard (satellite-guard.sh). A link absent
# from that column gets no key, no guard and no accept — the three cannot drift.
NODES_CONF="${SCRIPT_DIR}/wg/nodes.conf"

# Which org is this machine? The wg0 address is the answer everywhere else in the
# tree (doctor.sh, satellite-guard.sh), so it is the answer here too. Readable
# without root, which matters because --status must work unprivileged.
MY_OVERLAY="$(ip -4 addr show "${WG_IF}" 2>/dev/null | grep -oE 'inet 10\.10\.0\.[0-9]+' | awk '{print $2}' || true)"
ME=""
if [ -n "${MY_OVERLAY}" ] && [ -f "${NODES_CONF}" ]; then
  ME="$(awk -v ip="${MY_OVERLAY}" '$1=="NODE" && $4==ip {print $2; exit}' "${NODES_CONF}")"
fi

# _sat_links → "<satellite_overlay_ip> <port>" for every link terminating HERE.
# Nothing is printed on the other four machines, which is the point: they hold no
# key for the satellite, so an accept rule there would be theatre.
_sat_links() {
  [ -n "${ME}" ] || return 0
  [ -f "${NODES_CONF}" ] || return 0
  awk -v me="${ME}" '
    $1 == "SAT" {
      n = split($5, pairs, ",")
      for (i = 1; i <= n; i++) {
        split(pairs[i], kv, ":")
        if (kv[1] == me && kv[2] != "") print $3, kv[2]
      }
    }' "${NODES_CONF}"
}

_c()   { printf '\033[36m%s\033[0m\n' "$*"; }
_ok()  { printf '  \033[32m✓\033[0m %s\n' "$*"; }
_warn(){ printf '  \033[33m!\033[0m %s\n' "$*" >&2; }
_die() { printf '  \033[31m✗\033[0m %s\n' "$*" >&2; exit 1; }

DRY=0; MODE=apply; INSTALL=0
for a in "$@"; do
  case "$a" in
    --dry-run)   DRY=1 ;;
    --remove)    MODE=remove ;;
    --status)    MODE=status ;;
    --install)   INSTALL=1 ;;
    --uninstall) MODE=uninstall ;;
    -h|--help) sed -n '2,42p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) _die "unknown flag: $a" ;;
  esac
done

UNIT_NAME="opekepe-mesh-isolation.service"
UNIT_PATH="/etc/systemd/system/${UNIT_NAME}"

# iptables lives in /usr/sbin, which is not on a normal user's PATH on Debian and
# friends — so --status, the one mode that does not need root, would report the
# tool missing on a machine that has it.
export PATH="/usr/sbin:/sbin:${PATH}"
command -v iptables >/dev/null 2>&1 || _die "iptables not found — install iptables (or nftables' iptables-nft shim)"

run() {
  # stderr, not stdout: _flush() reads its own output through $( ) to count the
  # rules it removed, so a preview line printed on stdout would be captured as if
  # it were that count — `[: would run: … : integer expression expected`, and the
  # preview lines land out of order too. Only --dry-run was affected, which is the
  # one mode whose entire job is to be read before anything is changed.
  if [ "${DRY}" = 1 ]; then printf '  would run: iptables %s\n' "$*" >&2; return 0; fi
  iptables "$@"
}

# ── status ────────────────────────────────────────────────────────────────────
if [ "${MODE}" = status ]; then
  _c "━━ mesh isolation on $(hostname) ━━"
  if ! iptables -S "${CHAIN}" >/dev/null 2>&1; then
    # Reading the ruleset is itself privileged, so "cannot read" and "not there"
    # look identical from here. Say which one it is rather than send someone
    # debugging a Docker chain that is present and fine.
    [ "$(id -u)" -ne 0 ] && { _warn "reading the firewall needs root — re-run: sudo $0 --status"; exit 1; }
    _warn "${CHAIN} chain does not exist — is Docker running?"; exit 1
  fi
  n=$(iptables -S "${CHAIN}" | grep -c -- "--comment ${TAG}" || true)
  if [ "${n}" -eq 0 ]; then
    _warn "NOT hardened — every org can reach this machine's portal, Keycloak and API"
    _warn "apply with:  sudo ${BASH_SOURCE[0]}"
  else
    _ok "${n} rule(s) in force:"
    iptables -S "${CHAIN}" | grep -- "--comment ${TAG}" | sed 's/^/      /'
  fi
  exit 0
fi

[ "$(id -u)" -eq 0 ] || _die "needs root — re-run with sudo"

ip link show "${WG_IF}" >/dev/null 2>&1 || _die "${WG_IF} is not up — bring the mesh up first (deploy/infra/wg/join-mesh.sh)"
iptables -S "${CHAIN}" >/dev/null 2>&1 || _die "${CHAIN} chain missing — start Docker first, it creates the chain"

# ── remove ────────────────────────────────────────────────────────────────────
# Delete by rule spec, repeatedly: -D removes ONE match, and re-running apply on a
# machine where a previous version left rules behind would otherwise stack them.
_flush() {
  local removed=0
  while iptables -S "${CHAIN}" | grep -q -- "--comment ${TAG}"; do
    local spec
    spec=$(iptables -S "${CHAIN}" | grep -- "--comment ${TAG}" | head -1 | sed 's/^-A //')
    # shellcheck disable=SC2086
    run -D ${spec} || break
    removed=$((removed + 1))
    [ "${DRY}" = 1 ] && break
  done
  echo "${removed}"
}

if [ "${MODE}" = remove ]; then
  _c "━━ removing mesh isolation ━━"
  r=$(_flush); _ok "removed ${r} rule(s) — this machine is open to the mesh again"
  exit 0
fi

if [ "${MODE}" = uninstall ]; then
  _c "━━ uninstalling mesh isolation ━━"
  [ "$(id -u)" -eq 0 ] || _die "needs root — sudo $0 --uninstall"
  if [ -f "${UNIT_PATH}" ]; then
    systemctl disable --now "${UNIT_NAME}" >/dev/null 2>&1 || true
    rm -f "${UNIT_PATH}"; systemctl daemon-reload
    _ok "removed ${UNIT_PATH}"
  else
    _ok "no unit installed"
  fi
  r=$(_flush); _ok "removed ${r} rule(s) — this machine is open to the mesh again"
  exit 0
fi

# ── apply ─────────────────────────────────────────────────────────────────────
_c "━━ isolating $(hostname) on ${WG_IF} ━━"
r=$(_flush); [ "${r}" -gt 0 ] && _ok "cleared ${r} stale rule(s) first"

# Order matters now: everything we add is appended to DOCKER-USER in the order
# written here, so the satellite exemptions MUST be appended before the DROPs —
# first match wins, and an accept after the drop that already discarded the packet
# is dead text. Fabric ports are never named at all: what is not dropped stays
# reachable, so consensus is untouched by construction.

# ── FIRST of all: never drop the answer to a question this machine asked ───────
#
# The rules below match on --dports, and DOCKER-USER is the first chain FORWARD
# consults — so it sees REPLY packets too, before docker's own conntrack accepts.
# The destination port of a reply is the LOCAL source port, which makes every DROP
# below double as an outbound ban for any flow that happens to have been opened
# from one of those ports.
#
# Not hypothetical, and not rare: libp2p dials with reuseport, so the OPEKEPE Kubo
# node opens its connection to the Ministry's replica FROM port 4001. The SYN went
# out, the SYN-ACK came back addressed to port 4001, and this machine's own rule
# discarded it. What the operator saw was `i/o timeout` against a node that pings,
# answers RPC, and accepts a connection instantly from `nc` — because nc uses an
# ephemeral source port and Kubo does not.
#
# ESTABLISHED,RELATED is the standard answer and costs no isolation: a flow only
# reaches that state if its opening packet was already allowed through, so an
# unsolicited connection from another org still meets the DROPs untouched.
run -A "${CHAIN}" -i "${WG_IF}" -m conntrack --ctstate ESTABLISHED,RELATED \
    -m comment --comment "${TAG}" -j ACCEPT
_ok "replies to connections opened from this machine are never dropped"

_sat_n=0
while read -r _sat_ip _sat_port; do
  [ -n "${_sat_ip:-}" ] || continue
  # Narrow on purpose: one source /32, one destination port, TCP. Anything else
  # from that address still meets the DROPs below — a compromised satellite gains
  # exactly the reachability the topology already granted it, and not a port more.
  run -A "${CHAIN}" -i "${WG_IF}" -s "${_sat_ip}" -p tcp --dport "${_sat_port}" \
      -m comment --comment "${TAG}" -j ACCEPT
  _ok "satellite ${_sat_ip} → ${ME}:${_sat_port} allowed (declared in nodes.conf)"
  _sat_n=$((_sat_n + 1))
done < <(_sat_links)
if [ "${_sat_n}" -eq 0 ]; then
  _ok "no satellite link terminates here — nothing exempted"
fi

run -A "${CHAIN}" -i "${WG_IF}" -p tcp -m multiport --dports "${ORG_LOCAL_PORTS}" \
    -m comment --comment "${TAG}" -j DROP
_ok "org-local only (${ORG_LOCAL_PORTS}) — portal, mail, citizen portals"

run -A "${CHAIN}" -i "${WG_IF}" ! -s "${ORCH_IP}" -p tcp -m multiport --dports "${ORCH_ONLY_PORTS}" \
    -m comment --comment "${TAG}" -j DROP
_ok "orchestrator-only (${ORCH_ONLY_PORTS}) — Keycloak, backend API · allowed from ${ORCH_IP}"

_ok "left open to the mesh: ${MESH_OPEN_PORTS} (Fabric + exchange hub)"

if [ "${DRY}" = 1 ]; then
  printf '\n  dry run — nothing was changed\n'; exit 0
fi

# ── persistence ───────────────────────────────────────────────────────────────
# iptables state is not a file — it is kernel memory, and a reboot erases it.
#
# The reflex on Debian is `netfilter-persistent save`, and that is the wrong tool
# here. It snapshots the ENTIRE ruleset, which on a Docker host means freezing the
# dozens of DNAT and isolation rules Docker generates per container. Replayed at
# the next boot they collide with the ones Docker regenerates, and any container
# that has since changed leaves a stale rule pointing at an address nothing
# answers on. It is also Debian-only, and these six machines run three distros.
#
# A systemd oneshot RE-RUNS this script instead of replaying a snapshot, so the
# rules are always derived from the policy above and never from a stale copy, and
# it is the same mechanism everywhere. PartOf=docker.service is what also makes it
# survive `systemctl restart docker`: the daemon rebuilds its chains, systemd
# re-runs this, the rules go back on top.
_install_unit() {
  cat > "${UNIT_PATH}" <<UNIT
[Unit]
Description=OPEKEPE-HLF per-org mesh isolation (DOCKER-USER)
Documentation=file://${SCRIPT_DIR}/harden-mesh.sh
After=docker.service
Requires=docker.service
PartOf=docker.service

[Service]
Type=oneshot
RemainAfterExit=yes
# docker.service reports "started" before dockerd has finished building its
# chains, so at boot the chain can still be missing for a second or two. Without
# this wait the unit loses that race and the machine comes up unprotected.
ExecStartPre=/bin/sh -c 'PATH=/usr/sbin:/sbin:\$PATH; for i in \$(seq 30); do iptables -S ${CHAIN} >/dev/null 2>&1 && exit 0; sleep 1; done; exit 1'
ExecStart=${SCRIPT_DIR}/harden-mesh.sh
# '-': when Docker is stopping, the chain is already gone and --remove has
# nothing to do. That is success, not a failed unit.
ExecStop=-${SCRIPT_DIR}/harden-mesh.sh --remove

[Install]
WantedBy=multi-user.target
UNIT
  systemctl daemon-reload
  # --now, not a bare enable: an enabled-but-never-started oneshot arms the BOOT
  # path only. PartOf=docker.service is evaluated for ACTIVE units, so until this
  # has been started once, `systemctl restart docker` does not re-trigger it — the
  # rules survive on luck (Docker not flushing DOCKER-USER) rather than by design.
  # Starting it re-runs this script without --install; that is idempotent (it
  # clears its own rules by comment tag first) and cannot recurse.
  systemctl enable --now "${UNIT_NAME}" >/dev/null 2>&1
}

printf '\n'
if [ "${INSTALL}" = 1 ]; then
  _install_unit
  _ok "installed ${UNIT_PATH} (enabled)"
  _ok "rules now return after reboot AND after 'systemctl restart docker'"
elif [ -f "${UNIT_PATH}" ]; then
  _ok "persistent — ${UNIT_NAME} is installed"
else
  _warn "NOT persistent — these rules die at the next reboot."
  _warn "make them stick:  sudo $0 --install"
fi

printf '\n'
_ok "done — verify from ANOTHER org:  nc -vz $(hostname -I | awk '{print $1}') 443   (should fail)"
_ok "and locally:                     curl -sk https://<own-ip>/ -o /dev/null -w '%{http_code}\\n'"

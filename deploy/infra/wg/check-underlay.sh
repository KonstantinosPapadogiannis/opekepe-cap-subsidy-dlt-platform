#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# check-underlay.sh — Preflight: ΕΙΝΑΙ ΚΑΝ ΕΦΙΚΤΟ το serverless IPv6 mesh εδώ;
#
# Το #2 design στηρίζεται σε ΕΝΑ πράγμα: κάθε κόμβος να δέχεται INBOUND UDP στην
# public IPv6 του. Σε home fiber συνήθως ναι· σε phone hotspot / CGNAT συχνά ΟΧΙ.
# Αυτό το script το ελέγχει — πρώτα local preconditions, μετά (προαιρετικά) πραγματικό
# two-sided inbound test με UDP echo.
#
# ── Χρήση ──────────────────────────────────────────────────────────────────────
#   ./check-underlay.sh <org>                 # local preconditions (γρήγορο)
#
#   Πραγματικό inbound test (2 μηχανήματα, out-of-band συνεννόηση):
#     Κόμβος Α:  ./check-underlay.sh listen [port]         # ανοίγει echo, τυπώνει endpoint
#     Κόμβος Β:  ./check-underlay.sh probe [<ipv6>]:<port> # στέλνει, περιμένει echo
#   Αν ο Β πάρει "PONG" → ο Α είναι inbound-reachable → cross-home mesh γίνεται.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
bad()  { echo -e "${RED}[NO]${NC} $*"; }
warn() { echo -e "${YELLOW}[??]${NC} $*"; }

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
WG_PORT=$(awk '$1=="WG_PORT"{print $2; exit}' "$NODES_CONF" 2>/dev/null); WG_PORT="${WG_PORT:-51820}"

# ── UDP echo helper (python3 — υπάρχει παντού) ─────────────────────────────────
_udp_listen() {  # $1=port
    command -v python3 >/dev/null || { echo "χρειάζεται python3" >&2; exit 1; }
    python3 - "$1" <<'PY'
import socket, sys
p=int(sys.argv[1])
s=socket.socket(socket.AF_INET6, socket.SOCK_DGRAM)
s.bind(("::", p))
print(f"[listen] UDP :{p} (IPv6) — περιμένω probe... Ctrl-C για έξοδο", flush=True)
while True:
    data, addr = s.recvfrom(2048)
    print(f"[listen] got {data!r} από {addr[0]}", flush=True)
    s.sendto(b"PONG", addr)
PY
}
_udp_probe() {  # $1=[ipv6]:port  ή  ipv4:port
    command -v python3 >/dev/null || { echo "χρειάζεται python3" >&2; exit 1; }
    python3 - "$1" <<'PY'
import socket, sys, re
# Δέχεται και IPv4: οι satellites είναι cloud VMs με δημόσια IPv4, ενώ τα σπίτια
# έχουν IPv6. Μέχρι τώρα το probe ήταν IPv6-only και απαντούσε «format:» σε κάθε
# διεύθυνση με τελείες — δηλαδή ήταν άχρηστο ακριβώς για τον κόμβο που είναι ο
# μόνος δημόσια εκτεθειμένος και ο μόνος που πρέπει να δέχεται inbound.
tgt=sys.argv[1]
m6=re.match(r'^\[([0-9a-fA-F:]+)\]:(\d+)$', tgt) or re.match(r'^([0-9a-fA-F]*:[0-9a-fA-F:]*):(\d+)$', tgt)
m4=re.match(r'^(\d{1,3}(?:\.\d{1,3}){3}):(\d+)$', tgt)
if m6:   ip, port, fam = m6.group(1), int(m6.group(2)), socket.AF_INET6
elif m4: ip, port, fam = m4.group(1), int(m4.group(2)), socket.AF_INET
else:    print("format: [<ipv6>]:<port>  ή  <ipv4>:<port>"); sys.exit(2)
s=socket.socket(fam, socket.SOCK_DGRAM); s.settimeout(5)
s.sendto(b"PING", (ip, port))
try:
    data,_=s.recvfrom(2048)
    print(f"INBOUND OK — πήρα {data!r} από {ip}"); sys.exit(0)
except socket.timeout:
    print(f"NO ECHO — καμία απάντηση από {ip}:{port} σε 5s (inbound μπλοκαρισμένο ή listener down)"); sys.exit(1)
PY
}

_udp_punch() {  # $1=[ip]:port  $2=local_port
    command -v python3 >/dev/null || { echo "χρειάζεται python3" >&2; exit 1; }
    python3 - "$1" "${2:-51820}" <<'PY'
# Αμοιβαίο hole-punch — ΤΡΕΞΕ ΤΑΥΤΟΧΡΟΝΑ και στις δύο πλευρές (μιμείται WireGuard).
# Στέλνει από την ΙΔΙΑ local port προς την ΙΔΙΑ peer port (symmetric 5-tuple, όπως wg),
# ώστε το outbound να ανοίγει το stateful-firewall pinhole για το return traffic.
import socket, sys, re, time
tgt=sys.argv[1]; lport=int(sys.argv[2])
m=re.match(r'^\[?([0-9a-fA-F:]+)\]?:(\d+)$', tgt)
if not m: print("format: [<ipv6>]:<port>"); sys.exit(2)
ip, port = m.group(1), int(m.group(2))
s=socket.socket(socket.AF_INET6, socket.SOCK_DGRAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("::", lport)); s.settimeout(0.4)
print(f"[punch] local :{lport} -> [{ip}]:{port} — στέλνω+ακούω ~20s (τρέξε ΤΑΥΤΟΧΡΟΝΑ αντίπερα)", flush=True)
deadline=time.time()+20; got=False; sent=0
while time.time()<deadline:
    s.sendto(b"PUNCH", (ip, port)); sent+=1
    try:
        while True:
            data, addr = s.recvfrom(2048)
            if not got:
                print(f"[punch] OK ΕΛΑΒΑ {data!r} από {addr[0]} — pinhole ΑΝΟΙΞΕ", flush=True)
            got=True
            s.sendto(b"PUNCH-ACK", addr)
    except socket.timeout:
        pass
    time.sleep(0.3)
if got:
    print(f"\nPUNCH OK — αμφίδρομη κίνηση πέρασε ({sent} pkts). Το WireGuard ΘΑ συνδεθεί direct."); sys.exit(0)
else:
    print(f"\nNO PUNCH — τίποτα σε 20s ({sent} pkts). Symmetric NAT/firewall και στις 2 πλευρές -> relay."); sys.exit(1)
PY
}

case "${1:-}" in
    listen) _udp_listen "${2:-$WG_PORT}"; exit $? ;;
    probe)  _udp_probe  "${2:?Χρήση: $0 probe [<ipv6>]:<port>}"; exit $? ;;
    punch)  _udp_punch  "${2:?Χρήση: $0 punch [<ipv6>]:<port>}" "${3:-$WG_PORT}"; exit $? ;;
esac

# ── Local preconditions ────────────────────────────────────────────────────────
ORG="${1:?Χρήση: $0 <org>   |   $0 listen [port]   |   $0 probe [<ipv6>]:<port>}"
read -r _ _org _home _overlay IID LAN_IFACE _ < <(
    awk -v o="$ORG" '$1=="NODE" && $2==o {print; exit}' "$NODES_CONF")
[[ -n "${IID:-}" ]] || { bad "άγνωστο org '$ORG' στο nodes.conf"; exit 1; }
IID_SUFFIX="${IID#::}"
IFACE="$LAN_IFACE"
[[ -d "/sys/class/net/$IFACE" ]] || IFACE=$(ip route get 1.1.1.1 2>/dev/null | grep -oP 'dev \K\S+' || true)

echo -e "\n${BOLD}Preflight: ${ORG^^} (iface ${IFACE}, iid ::${IID_SUFFIX}, port ${WG_PORT})${NC}\n"

# 1) global IPv6 prefix
PREFIX=$(ip -6 route show dev "$IFACE" 2>/dev/null | grep -oiP '^[0-9a-f:]+::/64' | grep -viE '^fe80|^f[cd]' | head -1 | sed 's|::/64||' || true)
if [[ -n "$PREFIX" ]]; then ok "Global IPv6 /64: ${PREFIX}::/64"
else bad "ΚΑΝΕΝΑ global IPv6 /64 στην $IFACE → serverless mesh ΑΔΥΝΑΤΟ (χρειάζεσαι relay)"; fi

# 2) egress IPv6
if ping6 -c1 -W2 2001:4860:4860::8888 >/dev/null 2>&1; then ok "IPv6 egress (internet) λειτουργεί"
else bad "Δεν βγαίνει IPv6 στο internet → serverless mesh ΑΔΥΝΑΤΟ"; fi

# 3) pinned IID actually assigned
if [[ -n "$PREFIX" ]] && ip -6 addr show dev "$IFACE" 2>/dev/null | grep -q "${PREFIX}::${IID_SUFFIX}/"; then
    ok "Σταθερό IID ενεργό: ${PREFIX}::${IID_SUFFIX}"
else
    warn "Το ${PREFIX:-<prefix>}::${IID_SUFFIX} ΔΕΝ είναι ακόμα assigned → τρέξε: sudo ./setup-node.sh $ORG"
fi

# 4) host firewall που να κόβει το port
FW="clean"
if command -v nft >/dev/null && nft list ruleset 2>/dev/null | grep -qiE "drop|reject"; then FW="nftables έχει drop/reject rules"; fi
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -qi "Status: active"; then FW="ufw active"; fi
[[ "$FW" == clean ]] && ok "Host firewall: κανένα προφανές block" || warn "Host firewall: $FW — βεβαιώσου ότι επιτρέπει UDP ${WG_PORT}"

# 5) verdict
echo ""
if [[ -n "$PREFIX" ]]; then
    echo -e "${BOLD}Endpoint σου:${NC} [${PREFIX}::${IID_SUFFIX}]:${WG_PORT}"
    echo -e "${BOLD}Τελικό test (το μόνο σίγουρο):${NC} βάλε ένα cross-home μηχάνημα να τρέξει:"
    echo    "    ./check-underlay.sh probe [${PREFIX}::${IID_SUFFIX}]:${WG_PORT}"
    echo    "  ενώ εσύ τρέχεις εδώ:  ./check-underlay.sh listen"
    echo    "  PONG = inbound περνάει = cross-home mesh γίνεται. NO ECHO = χρειάζεσαι relay."
fi

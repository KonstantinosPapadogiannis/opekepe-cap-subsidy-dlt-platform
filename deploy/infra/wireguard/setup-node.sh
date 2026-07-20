#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# setup-node.sh — Εκτελείται ΜΙΑΜΙΑ ΦΟΡΑ σε κάθε machine (ως root).
#
# Τι κάνει:
#   1. Εγκαθιστά wireguard-tools
#   2. Δημιουργεί private/public key pair στο /etc/wireguard/keys/
#   3. Γράφει /etc/wireguard/duckdns.conf με το token + subdomain
#   4. Εγκαθιστά το ddns-update.sh ως systemd timer (κάθε 60s)
#   5. Εκτυπώνει το public key + LAN IP → τα δίνεις στο OPEKEPE για το gen-mesh.sh
#
# Χρήση:
#   sudo DUCKDNS_TOKEN=<token> ./setup-node.sh <org>
#
#   Παράδειγμα:
#   sudo DUCKDNS_TOKEN=abc123-xxxx-xxxx ./setup-node.sh aade
#
# Το DUCKDNS_TOKEN βρίσκεται στο https://www.duckdns.org μετά το login.
# Χρησιμοποίησε το ΙΔΙΟtoken για όλα τα nodes (ανήκει στον account σου),
# αλλά ΔΙΑΦΟΡΕΤΙΚΟ subdomain για κάθε org (hlf-opekepe, hlf-aade, κλπ).
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*" >&2; }
die()  { echo -e "${RED}[ERR]${NC} $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root: sudo DUCKDNS_TOKEN=<token> $0 <org>"

NODES_CONF="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/nodes.conf"
[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε nodes.conf: $NODES_CONF"

ORG="${1:?Χρήση: sudo DUCKDNS_TOKEN=<token> $0 <org>}"

# Parse nodes.conf
_nodes_field() {
    awk -v org="$1" -v col="$2" '
        /^#/ { next } $1==org { print $col; exit }
    ' "$NODES_CONF"
}

WG_IP=$(_nodes_field "$ORG" 2)
LAN_GROUP=$(_nodes_field "$ORG" 3)
WG_PORT=$(_nodes_field "$ORG" 6)

[[ -n "$WG_IP" ]]   || die "Org '$ORG' δεν βρέθηκε στο nodes.conf"
[[ -n "$WG_PORT" ]] || WG_PORT=51820

DUCK_SUBDOMAIN=$(_nodes_field "$ORG" 5)
[[ -n "${DUCKDNS_TOKEN:-}" ]] || die "Env var DUCKDNS_TOKEN δεν ορίστηκε"

KEYS_DIR="/etc/wireguard/keys"
DDNS_CONF="/etc/wireguard/duckdns.conf"
DDNS_SCRIPT="/usr/local/bin/opekepe-ddns-update.sh"
DEPLOY_SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/ddns-update.sh"

# ── 1. Εγκατάσταση WireGuard ──────────────────────────────────────────────────
step "Εγκατάσταση wireguard-tools"
if command -v apt-get &>/dev/null; then
    apt-get update -qq
    apt-get install -y --no-install-recommends wireguard-tools iproute2 curl
elif command -v dnf &>/dev/null; then
    dnf install -y wireguard-tools iproute curl
elif command -v pacman &>/dev/null; then
    pacman -Sy --noconfirm wireguard-tools iproute2 curl
else
    warn "Δεν βρέθηκε apt/dnf/pacman — εγκατέστησε wireguard-tools manually"
fi
ok "wireguard-tools installed"

# ── 2. Keys ───────────────────────────────────────────────────────────────────
step "Δημιουργία WireGuard keys για ${ORG^^}"
mkdir -p "$KEYS_DIR"
chmod 700 "$KEYS_DIR"

PRIV_FILE="$KEYS_DIR/${ORG}-private.key"
PUB_FILE="$KEYS_DIR/${ORG}-public.key"

if [[ -f "$PRIV_FILE" ]]; then
    warn "Keys υπάρχουν ήδη — επαναχρησιμοποίηση (διέγραψε αν θέλεις νέα: rm $PRIV_FILE)"
else
    wg genkey | tee "$PRIV_FILE" | wg pubkey > "$PUB_FILE"
    chmod 600 "$PRIV_FILE"
    ok "Νέα keys δημιουργήθηκαν"
fi

MY_PUBKEY=$(cat "$PUB_FILE")

# ── 3. DuckDNS config ─────────────────────────────────────────────────────────
step "Αποθήκευση DuckDNS config"
cat > "$DDNS_CONF" <<EOF
# DuckDNS credentials για ${ORG^^}
# Δημιουργήθηκε από setup-node.sh — ΜΗΝ ΕΠΕΞΕΡΓΑΣΤΕΙΣ ΧΕΙΡΟΚΙΝΗΤΑ
DUCKDNS_TOKEN=${DUCKDNS_TOKEN}
DUCKDNS_SUBDOMAIN=${DUCK_SUBDOMAIN}
EOF
chmod 600 "$DDNS_CONF"
ok "DuckDNS config → $DDNS_CONF"

# ── 4. Εγκατάσταση ddns-update.sh ────────────────────────────────────────────
step "Εγκατάσταση ddns-update script + systemd timer"

if [[ -f "$DEPLOY_SCRIPT" ]]; then
    cp "$DEPLOY_SCRIPT" "$DDNS_SCRIPT"
else
    warn "ddns-update.sh δεν βρέθηκε στο $DEPLOY_SCRIPT"
    warn "Αφού τρέξεις build-and-ship.sh push, ξανατρέξε: sudo $0 $ORG"
fi
chmod +x "$DDNS_SCRIPT" 2>/dev/null || true

SYSTEMD_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVICE_SRC="$SYSTEMD_DIR/wg-ddns.service"
TIMER_SRC="$SYSTEMD_DIR/wg-ddns.timer"

if [[ -f "$SERVICE_SRC" && -f "$TIMER_SRC" ]]; then
    cp "$SERVICE_SRC" /etc/systemd/system/wg-ddns.service
    cp "$TIMER_SRC"   /etc/systemd/system/wg-ddns.timer
    systemctl daemon-reload
    systemctl enable --now wg-ddns.timer
    ok "systemd timer wg-ddns.timer ενεργοποιήθηκε"
else
    warn "Service/timer files δεν βρέθηκαν — θα εγκατασταθούν μετά το push"
fi

# ── 5. IP forwarding ──────────────────────────────────────────────────────────
step "IP forwarding"
sysctl -qw net.ipv4.ip_forward=1
grep -q "net.ipv4.ip_forward" /etc/sysctl.conf 2>/dev/null || \
    echo "net.ipv4.ip_forward=1" >> /etc/sysctl.conf
ok "IP forwarding on"

# ── 6. Βρες LAN IP ────────────────────────────────────────────────────────────
LAN_IP=$(ip route get 8.8.8.8 2>/dev/null | grep -oP 'src \K[\d.]+' || true)
if [[ -z "$LAN_IP" ]]; then
    LAN_IP=$(ip -4 addr show scope global | grep -oP '(?<=inet )\d+\.\d+\.\d+\.\d+' | \
             grep -v '^10\.10\.' | head -1 || echo "UNKNOWN")
fi

# ── 7. Αποθήκευση info για τον orchestrator ────────────────────────────────────
INFO_FILE="$KEYS_DIR/${ORG}-info.txt"
cat > "$INFO_FILE" <<EOF
ORG=${ORG}
WG_IP=${WG_IP}
WG_PORT=${WG_PORT}
LAN_GROUP=${LAN_GROUP}
LAN_IP=${LAN_IP}
PUBLIC_KEY=${MY_PUBKEY}
EOF
ok "Info → $INFO_FILE"

# ── Output ────────────────────────────────────────────────────────────────────
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "  ${BOLD}ORG:${NC}          ${ORG^^}"
echo -e "  ${BOLD}WireGuard IP:${NC} ${WG_IP}"
echo -e "  ${BOLD}WG Port:${NC}      ${WG_PORT}"
echo -e "  ${BOLD}LAN Group:${NC}    ${LAN_GROUP}"
echo -e "  ${BOLD}LAN IP:${NC}       ${LAN_IP}"
echo -e "  ${BOLD}DuckDNS:${NC}      ${DUCK_SUBDOMAIN}.duckdns.org"
echo ""
echo -e "  ${BOLD}Public Key (δώσε στον admin/OPEKEPE):${NC}"
echo ""
echo "  ${MY_PUBKEY}"
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
warn "ROUTER: βεβαιώσου ότι UDP ${WG_PORT} → ${LAN_IP} (port forward)"
warn "Δώσε στο OPEKEPE: ${ORG}=${MY_PUBKEY}"
echo ""
ok "setup-node.sh ${ORG^^} DONE — περίμενε gen-mesh.sh από OPEKEPE"

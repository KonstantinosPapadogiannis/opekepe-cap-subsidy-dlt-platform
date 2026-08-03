#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# undo-node.sh — Αναιρεί ΟΛΑ όσα έκανε το (παλιό) setup-node.sh. Τρέξε ως root.
#
#   sudo ./undo-node.sh <org>
#
# Καθαρίζει τα ρίσκα που προκάλεσαν το μαύρισμα οθόνης:
#   · σβήνει το netprep systemd service + script (που πάλευε με το NetworkManager)
#   · γυρίζει IPv6 forwarding → 0 και επαναφέρει accept_ra → 1
#   · αφαιρεί τη χειροκίνητη ::<iid> διεύθυνση
#   · unmask τα sleep/suspend targets + επαναφέρει το logind.conf
#   · κάνει NM re-up την κάρτα για καθαρό IPv6
#
# Ασφαλές να τρέξει όσες φορές θέλεις (idempotent). Μετά: κάνε ή όχι reboot — δουλεύει και live.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*" >&2; }
die()  { echo -e "${RED}[ERR]${NC} $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root:  sudo $0 <org>"
ORG="${1:?Χρήση: sudo $0 <org>}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
read -r _ _org _home _overlay IID LAN_IFACE _ < <(
    awk -v o="$ORG" '$1=="NODE" && $2==o {print; exit}' "$NODES_CONF" 2>/dev/null)
IID_SUFFIX="${IID#::}"
IFACE="$LAN_IFACE"
[[ -d "/sys/class/net/$IFACE" ]] || IFACE=$(ip route get 1.1.1.1 2>/dev/null | grep -oP 'dev \K\S+' || true)

# ── 1. netprep service + script ────────────────────────────────────────────────
step "Αφαίρεση netprep service"
systemctl disable --now opekepe-mesh-netprep.service 2>/dev/null || true
rm -f /etc/systemd/system/opekepe-mesh-netprep.service /usr/local/sbin/opekepe-mesh-netprep.sh
# τυχόν transient re-run timers
for t in $(systemctl list-timers --all 2>/dev/null | grep -oE 'run-r[0-9a-f]+\.timer'); do
    systemctl stop "$t" 2>/dev/null || true
done
systemctl daemon-reload
ok "netprep αφαιρέθηκε"

# ── 2. IPv6 forwarding → 0, accept_ra → 1 ──────────────────────────────────────
step "Επαναφορά IPv6 (forwarding off, accept_ra on)"
sysctl -qw net.ipv6.conf.all.forwarding=0 || true
sed -i '/^net.ipv6.conf.all.forwarding=1/d' /etc/sysctl.conf 2>/dev/null || true
[[ -n "$IFACE" ]] && { sysctl -qw "net.ipv6.conf.${IFACE}.accept_ra=1" || true; }
sysctl -qw net.ipv6.conf.all.accept_ra=1 || true
ok "IPv6 sysctls επαναφέρθηκαν"

# ── 3. Αφαίρεση χειροκίνητης ::iid διεύθυνσης ───────────────────────────────────
if [[ -n "$IFACE" && -n "${IID_SUFFIX:-}" ]]; then
    step "Αφαίρεση χειροκίνητης διεύθυνσης ::${IID_SUFFIX}"
    while read -r a; do
        ip -6 addr del "$a" dev "$IFACE" 2>/dev/null && ok "del $a" || true
    done < <(ip -6 addr show dev "$IFACE" scope global 2>/dev/null \
             | grep -oP "inet6 \K[0-9a-f:]+::${IID_SUFFIX}/\d+")
fi

# ── 4. unmask sleep/suspend + logind ───────────────────────────────────────────
# ΠΡΟΣΟΧΗ: ΠΟΤΕ `systemctl restart systemd-logind` σε ζωντανό γραφικό session —
# σκοτώνει το session, σε πετάει στο login και μαυρίζει η οθόνη. Οι αλλαγές του
# logind.conf εφαρμόζονται μόνες τους στο επόμενο ΦΥΣΙΚΟ reboot.
step "Επαναφορά sleep/suspend + logind (χωρίς logind restart)"
systemctl unmask sleep.target suspend.target hibernate.target hybrid-sleep.target >/dev/null 2>&1 || true
LOGIND=/etc/systemd/logind.conf
for k in HandleLidSwitch HandleLidSwitchExternalPower HandleLidSwitchDocked; do
    sed -i -E "/^${k}=ignore/d" "$LOGIND" 2>/dev/null || true
done
ok "sleep/logind επαναφέρθηκαν (η ρύθμιση logind ισχύει στο επόμενο reboot)"

# ── 5. NM re-up για καθαρό IPv6 ────────────────────────────────────────────────
if command -v nmcli >/dev/null && [[ -n "$IFACE" ]]; then
    CON=$(nmcli -t -f NAME,DEVICE con show --active 2>/dev/null | awk -F: -v d="$IFACE" '$2==d{print $1; exit}')
    if [[ -n "$CON" ]]; then
        step "NM re-up '$CON'"
        nmcli con up "$CON" >/dev/null 2>&1 && ok "NM re-applied καθαρό IPv6" || warn "NM re-up skipped"
    fi
fi

echo ""
ok "undo-node ${ORG^^} DONE — η μηχανή επανήλθε στην προηγούμενη κατάσταση."
echo "   (Τα WireGuard keys στο /etc/wireguard/keys ΔΕΝ σβήστηκαν — τα κρατάμε.)"

#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# mesh-status.sh — Γρήγορος έλεγχος υγείας του mesh (handshake age + overlay ping).
#
#   sudo ./mesh-status.sh          # μία φορά
#   watch -n5 sudo ./mesh-status.sh   # συνεχής παρακολούθηση κάθε 5s
#
# Πράσινο = υγιές· κόκκινο = πρόβλημα. "handshake age" > ~3' σημαίνει ο peer έπεσε.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail
GREEN='\033[0;32m'; RED='\033[0;31m'; YELLOW='\033[1;33m'; BOLD='\033[1m'; NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
WG_IFACE="wg0"

[[ $EUID -eq 0 ]] || { echo "Τρέξε με sudo (χρειάζεται wg show)"; exit 1; }
ip link show "$WG_IFACE" &>/dev/null || { echo -e "${RED}wg0 ΔΕΝ είναι πάνω${NC} — τρέξε: sudo ./join-mesh.sh <org>"; exit 1; }

# overlay_ip -> org
declare -A ORG_OF
while read -r kw org home overlay iid iface ssh; do
    [[ "$kw" == "NODE" ]] || continue
    ORG_OF["$overlay"]="$org"
done < "$NODES_CONF"

MY_OVERLAY=$(ip -4 addr show "$WG_IFACE" 2>/dev/null | grep -oP 'inet \K10\.10\.0\.\d+')
NOW=$(date +%s)

echo -e "${BOLD}Mesh status @ $(date +%H:%M:%S)  (εγώ: ${ORG_OF[$MY_OVERLAY]:-?} $MY_OVERLAY)${NC}"
printf "%-12s %-14s %-16s %-10s %s\n" "ORG" "OVERLAY" "HANDSHAKE" "PING" "TRANSFER"
echo "──────────────────────────────────────────────────────────────────────"

UP=0; DOWN=0
# wg show dump: pubkey psk endpoint allowed-ips last-handshake rx tx keepalive
while IFS=$'\t' read -r pubkey psk endpoint allowed hs rx tx ka; do
    [[ "$allowed" =~ ^10\.10\.0\.([0-9]+) ]] || continue
    ov="${allowed%%/*}"; org="${ORG_OF[$ov]:-?}"

    # handshake age
    if [[ "$hs" == "0" || -z "$hs" ]]; then hs_txt="ΠΟΤΕ"; hs_col="$RED"
    else age=$((NOW - hs))
        if   [[ $age -lt 180 ]]; then hs_txt="πριν ${age}s"; hs_col="$GREEN"
        elif [[ $age -lt 600 ]]; then hs_txt="πριν ${age}s"; hs_col="$YELLOW"
        else hs_txt="πριν $((age/60))m"; hs_col="$RED"; fi
    fi

    # overlay ping
    if ping -c1 -W2 "$ov" &>/dev/null; then ping_txt="✓"; ping_col="$GREEN"; ((UP++))
    else ping_txt="✗"; ping_col="$RED"; ((DOWN++)); fi

    # transfer human
    xfer=$(numfmt --to=iec "$rx" 2>/dev/null)↓/$(numfmt --to=iec "$tx" 2>/dev/null)↑
    printf "%-12s %-14s ${hs_col}%-16s${NC} ${ping_col}%-10s${NC} %s\n" "$org" "$ov" "$hs_txt" "$ping_txt" "$xfer"
done < <(wg show "$WG_IFACE" dump | tail -n +2)

echo "──────────────────────────────────────────────────────────────────────"
if [[ $DOWN -eq 0 ]]; then echo -e "${GREEN}${BOLD}ΟΛΟΙ ΟΙ PEERS UP ($UP)${NC}"
else echo -e "${RED}${BOLD}$DOWN peer(s) DOWN${NC}, $UP up"; fi

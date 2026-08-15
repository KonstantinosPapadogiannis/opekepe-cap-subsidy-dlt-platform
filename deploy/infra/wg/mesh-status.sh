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

# overlay_ip -> org. Διαβάζονται ΚΑΙ οι SAT γραμμές: ο satellite είναι peer σαν
# τους άλλους στο wg, και χωρίς αυτόν εμφανιζόταν ως «?» πάνω στο ίδιο του το
# μηχάνημα — η πρώτη ένδειξη ότι το script δεν ήξερε ότι υπάρχει.
declare -A ORG_OF
declare -A IS_SAT
# The row's full shape is spelled out even where only some fields are used —
# the names ARE the column documentation, and a `_` would hide which is which.
# shellcheck disable=SC2034
while read -r kw org home overlay iid iface ssh; do
    case "$kw" in
        NODE) ORG_OF["$overlay"]="$org" ;;
        # SAT <org> <overlay> <endpoint> <links>
        SAT)  ORG_OF["$home"]="$org"; IS_SAT["$home"]=1 ;;
        *)    continue ;;
    esac
done < "$NODES_CONF"

MY_OVERLAY=$(ip -4 addr show "$WG_IFACE" 2>/dev/null | grep -oP 'inet \K10\.10\.0\.\d+')
NOW=$(date +%s)

echo -e "${BOLD}Mesh status @ $(date +%H:%M:%S)  (εγώ: ${ORG_OF[$MY_OVERLAY]:-?} $MY_OVERLAY)${NC}"
printf "%-12s %-14s %-16s %-10s %s\n" "ORG" "OVERLAY" "HANDSHAKE" "PING" "TRANSFER"
echo "──────────────────────────────────────────────────────────────────────"

UP=0; DOWN=0
# wg show dump: pubkey psk endpoint allowed-ips last-handshake rx tx keepalive
# The row's full shape is spelled out even where only some fields are used —
# the names ARE the column documentation, and a `_` would hide which is which.
# shellcheck disable=SC2034
while IFS=$'\t' read -r pubkey psk endpoint allowed hs rx tx ka; do
    [[ "$allowed" =~ ^10\.10\.0\.([0-9]+) ]] || continue
    ov="${allowed%%/*}"; org="${ORG_OF[$ov]:-?}"

    # ── Η ΕΤΥΜΗΓΟΡΙΑ ΒΓΑΙΝΕΙ ΑΠΟ ΤΟ HANDSHAKE, ΟΧΙ ΑΠΟ ΤΟ PING ────────────────
    # Το handshake είναι η αυθεντική ένδειξη του WireGuard: αν έγινε, ο peer
    # απάντησε κρυπτογραφικά μέσα στα τελευταία δευτερόλεπτα. Το ICMP είναι απλώς
    # ΜΙΑ υπηρεσία μέσα στο tunnel, και μπορεί να απαγορεύεται νόμιμα.
    if [[ "$hs" == "0" || -z "$hs" ]]; then hs_txt="ΠΟΤΕ"; hs_col="$RED"; ((DOWN++))
    else age=$((NOW - hs))
        if   [[ $age -lt 180 ]]; then hs_txt="πριν ${age}s"; hs_col="$GREEN"; ((UP++))
        elif [[ $age -lt 600 ]]; then hs_txt="πριν ${age}s"; hs_col="$YELLOW"; ((UP++))
        else hs_txt="πριν $((age/60))m"; hs_col="$RED"; ((DOWN++)); fi
    fi

    # ── Το ping είναι ΠΛΗΡΟΦΟΡΙΑ, όχι κριτήριο ───────────────────────────────
    # Στους συνδέσμους του satellite το ICMP ΠΡΕΠΕΙ να αποτυγχάνει: ο
    # satellite-guard δέχεται από το 10.10.0.80 μία μόνο θύρα TCP και ρίχνει τα
    # υπόλοιπα — αυτό είναι όλο το νόημά του. Μετρώντας ping, το script ανακήρυσσε
    # «2 peers DOWN» πάνω σε tunnel με handshake 27 δευτερολέπτων και 26MB κίνησης,
    # δηλαδή κατήγγειλε ως βλάβη το ίδιο το χαρακτηριστικό ασφαλείας.
    if [[ -n "${IS_SAT[$ov]:-}" || -n "${IS_SAT[$MY_OVERLAY]:-}" ]]; then
        ping_txt="— (guard)"; ping_col="$NC"
    elif ping -c1 -W2 "$ov" &>/dev/null; then
        ping_txt="✓"; ping_col="$GREEN"
    else
        ping_txt="✗"; ping_col="$YELLOW"
    fi

    # transfer human
    xfer=$(numfmt --to=iec "$rx" 2>/dev/null)↓/$(numfmt --to=iec "$tx" 2>/dev/null)↑
    printf "%-12s %-14s ${hs_col}%-16s${NC} ${ping_col}%-10s${NC} %s\n" "$org" "$ov" "$hs_txt" "$ping_txt" "$xfer"
done < <(wg show "$WG_IFACE" dump | tail -n +2)

echo "──────────────────────────────────────────────────────────────────────"
if [[ $DOWN -eq 0 ]]; then echo -e "${GREEN}${BOLD}ΟΛΟΙ ΟΙ PEERS UP ($UP)${NC}  (κριτήριο: handshake)"
else echo -e "${RED}${BOLD}$DOWN peer(s) DOWN${NC}, $UP up  (κριτήριο: handshake· το ping είναι πληροφορία)"; fi

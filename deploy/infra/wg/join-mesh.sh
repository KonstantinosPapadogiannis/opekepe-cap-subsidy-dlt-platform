#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# join-mesh.sh — Ο generator που ΕΛΕΙΠΕ. Τρέχει ΤΟΠΙΚΑ σε κάθε κόμβο (ως root).
#
#   sudo ./join-mesh.sh <org>
#
# Pull-model: ΚΑΝΕΝΑ inbound SSH — ο καθένας στο δικό του κουτί. Διαβάζει:
#   · nodes.conf  → ταυτότητα/overlay (overlay_ip, iid, iface) όλων των κόμβων
#   · peers.conf  → public keys + underlay endpoints όλων (από collect-endpoint.sh)
#   · /etc/wireguard/keys/<org>-private.key  → το ΔΙΚΟ του private key (ποτέ δεν φεύγει)
# και γράφει:
#   · /etc/wireguard/wg0.conf   (Interface = overlay IPv4· ένα [Peer] ανά άλλο org)
#   · /etc/hosts fragment        (Fabric FQDNs → overlay IPs)
# μετά:  wg-quick up wg0  +  enable  +  test connectivity.
#
# Prereq: setup-node.sh + collect-endpoint.sh έχουν τρέξει ΠΑΝΤΟΥ, το peers.conf
#         είναι συμπληρωμένο & μοιρασμένο σε όλους.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*" >&2; }
die()  { echo -e "${RED}[ERR]${NC} $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root:  sudo $0 <org>"
ORG="${1:?Χρήση: sudo $0 <org>  (opekepe|ministry|euobserver|aade|regional|bank)}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
PEERS_CONF="${PEERS_CONF:-${SCRIPT_DIR}/peers.conf}"
[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε nodes.conf: $NODES_CONF"
[[ -f "$PEERS_CONF" ]] || die "Δεν βρέθηκε peers.conf: $PEERS_CONF (γέμισέ το από collect-endpoint.sh)"

WG_IFACE="wg0"
KEYS_DIR="/etc/wireguard/keys"
WG_PORT=$(awk '$1=="WG_PORT"{print $2; exit}' "$NODES_CONF"); WG_PORT="${WG_PORT:-51820}"

# ── nodes.conf → πίνακες ταυτότητας/overlay ────────────────────────────────────
declare -A OVERLAY HOME_OF
ORGS=()
# The row's full shape is spelled out even where only some fields are used —
# the names ARE the column documentation, and a `_` would hide which is which.
# shellcheck disable=SC2034
while read -r kw org home overlay iid iface ssh; do
    [[ "$kw" == "NODE" ]] || continue
    ORGS+=("$org"); OVERLAY["$org"]="$overlay"; HOME_OF["$org"]="$home"
done < "$NODES_CONF"

# ── SAT lines: satellites (δες nodes.conf) ─────────────────────────────────────
# Δεν είναι φορείς. Μπαίνουν στο ίδιο overlay αλλά με ΡΗΤΑ δηλωμένους peers, και
# αυτή η λίστα ΕΙΝΑΙ το segmentation: ό,τι δεν γράφεται εδώ δεν αποκτά ποτέ κλειδί,
# άρα δεν υπάρχει διαδρομή προς αυτό — ούτε λάθος να γίνει σε firewall.
declare -A SAT_ENDPOINT SAT_LINKS
SATS=()
while read -r kw name overlay endpoint links _; do
    [[ "$kw" == "SAT" ]] || continue
    SATS+=("$name"); OVERLAY["$name"]="$overlay"
    SAT_ENDPOINT["$name"]="$endpoint"; SAT_LINKS["$name"]="$links"
done < "$NODES_CONF"

[[ -n "${OVERLAY[$ORG]:-}" ]] || die "Άγνωστο org/satellite '$ORG' στο nodes.conf"

IS_SAT=false
for _s in "${SATS[@]:-}"; do [[ "$_s" == "$ORG" ]] && IS_SAT=true; done

MY_OVERLAY="${OVERLAY[$ORG]}"
MY_HOME="${HOME_OF[$ORG]:--}"

# ── peers.conf → pubkey + endpoint ανά org ─────────────────────────────────────
declare -A PUBKEY ENDPOINT
while read -r org pk ep; do
    [[ -z "${org:-}" || "$org" == \#* ]] && continue
    PUBKEY["$org"]="$pk"; ENDPOINT["$org"]="$ep"
done < <(grep -vE '^\s*#|^\s*$' "$PEERS_CONF")

[[ -n "${PUBKEY[$ORG]:-}" ]] || warn "Το peers.conf δεν έχει τη δική σου γραμμή ($ORG) — δεν πειράζει για local, αλλά οι άλλοι τη χρειάζονται."

# Ο endpoint ενός satellite είναι ΣΤΑΘΕΡΟΣ (cloud VM, public IP) και ζει στο
# nodes.conf· το peers.conf κρατάει μόνο το κλειδί του. Τα σπίτια roam-άρουν και
# μαθαίνονται από το peers.conf — ο satellite όχι, και δεν πρέπει μια παλιά γραμμή
# peers.conf να τον στείλει σε διεύθυνση που δεν είχε ποτέ.
for _s in "${SATS[@]:-}"; do
    [[ -n "${SAT_ENDPOINT[$_s]:-}" ]] && ENDPOINT["$_s"]="${SAT_ENDPOINT[$_s]}"
done

# ── local private key ──────────────────────────────────────────────────────────
PRIV="$KEYS_DIR/${ORG}-private.key"
[[ -f "$PRIV" ]] || die "Λείπει $PRIV — τρέξε πρώτα: sudo ./setup-node.sh $ORG"
MY_PRIV=$(cat "$PRIV")

# ── Ποιοι peers έχουν στοιχεία; ─────────────────────────────────────────────────
#
# Οι φορείς σχηματίζουν πλήρες mesh μεταξύ τους και προσθέτουν όποιον satellite
# τους έχει δηλώσει στα links του. Ο satellite παίρνει ΜΟΝΟ τα δικά του links —
# δεν βλέπει καν τα κλειδιά των υπολοίπων, οπότε δεν υπάρχει διαδρομή να κλείσει.
# _satOrgs <sat> — τα ονόματα των orgs από το links, χωρίς το :port.
_satOrgs() { tr ',' '\n' <<< "${SAT_LINKS[$1]}" | cut -d: -f1; }

CANDIDATES=()
if $IS_SAT; then
    while read -r _o; do [[ -n "$_o" ]] && CANDIDATES+=("$_o"); done < <(_satOrgs "$ORG")
    ok "satellite '${ORG}' → links: ${SAT_LINKS[$ORG]} (και τίποτε άλλο)"
else
    CANDIDATES=("${ORGS[@]}")
    for _s in "${SATS[@]:-}"; do
        while read -r _o; do
            [[ "$_o" == "$ORG" ]] && CANDIDATES+=("$_s")
        done < <(_satOrgs "$_s")
    done
fi

PEER_ORGS=()
for org in "${CANDIDATES[@]}"; do
    [[ "$org" == "$ORG" ]] && continue
    if [[ -n "${PUBKEY[$org]:-}" && -n "${ENDPOINT[$org]:-}" ]]; then
        PEER_ORGS+=("$org")
    else
        warn "[$org] λείπει από peers.conf (pubkey/endpoint) — παραλείπεται από το mesh"
    fi
done
[[ ${#PEER_ORGS[@]} -gt 0 ]] || die "Κανένας peer με στοιχεία στο peers.conf — γέμισέ το πρώτα."

# ── Γράψιμο wg0.conf ───────────────────────────────────────────────────────────
step "Δημιουργία /etc/wireguard/${WG_IFACE}.conf για ${ORG^^} (overlay ${MY_OVERLAY})"
CONF="/etc/wireguard/${WG_IFACE}.conf"
umask 077
{
    echo "[Interface]"
    echo "# ${ORG^^} — overlay ${MY_OVERLAY} · underlay IPv6 :${WG_PORT}"
    echo "Address    = ${MY_OVERLAY}/24"
    echo "ListenPort = ${WG_PORT}"
    echo "PrivateKey = ${MY_PRIV}"
    # Pin the MTU instead of letting wg-quick derive it. Left alone, wg-quick takes
    # the MTU of the interface that reaches the endpoint and subtracts 80 — which
    # is right only if that interface reports 1500. One node here runs a USB wifi
    # adapter that reports the raw 802.11 MTU of 2312, so its wg0 came up at 2232
    # while every other node sat at 1420. That node then emits inner packets no
    # path between the houses can carry, and because ICMPv6 is blocked end to end
    # (see README) the Packet-Too-Big that would trigger PMTU discovery never
    # arrives. Small packets sail through, large ones vanish: TCP connects fine,
    # ports answer, ping is happy — and TLS handshakes carrying a certificate
    # chain die with a bare EOF, which is how a peer ends up invisible to gossip
    # on a link that looks perfect at every other layer.
    # 1420 = 1500 Ethernet − 40 IPv6 − 8 UDP − 32 WireGuard.
    echo "MTU        = ${WG_MTU:-1420}"
    echo ""
    for org in "${PEER_ORGS[@]}"; do
        if [[ -z "${HOME_OF[$org]:-}" ]]; then local_tag="satellite"
        elif $IS_SAT; then                     local_tag="uplink"
        elif [[ "${HOME_OF[$org]}" == "$MY_HOME" ]]; then local_tag="same-home"
        else                                   local_tag="cross-home"; fi
        echo "[Peer]"
        echo "# ${org^^} — ${local_tag}"
        echo "PublicKey           = ${PUBKEY[$org]}"
        echo "AllowedIPs          = ${OVERLAY[$org]}/32"
        echo "Endpoint            = ${ENDPOINT[$org]}"
        echo "PersistentKeepalive = 25"
        echo ""
    done
} > "$CONF"
chmod 600 "$CONF"
ok "Γράφτηκε $CONF (${#PEER_ORGS[@]} peers)"

# ── /etc/hosts: Fabric FQDNs → overlay IPs ─────────────────────────────────────
# ΟΧΙ σε satellite. Δεν είναι επιμέλεια — ένα δημόσια εκτεθειμένο μηχάνημα δεν
# πρέπει να κρατάει χάρτη του consortium. Αν παραβιαστεί, ο επιτιθέμενος βρίσκει
# ονόματα και διευθύνσεις έτοιμα· και ο satellite δεν τα χρειάζεται ούτως ή άλλως,
# αφού κάνει proxy σε ρητές διευθύνσεις:θύρες, όχι σε FQDN.
if $IS_SAT; then
    ok "satellite: παραλείπεται το /etc/hosts fragment (δεν είναι κόμβος Fabric)"
else
    step "Ενημέρωση /etc/hosts (Fabric FQDNs)"
    sed -i '/# OPEKEPE-HLF mesh/,/# end OPEKEPE-HLF mesh/d' /etc/hosts 2>/dev/null || true
    {
        echo "# OPEKEPE-HLF mesh — managed by join-mesh.sh, μην επεξεργαστείς χειροκίνητα"
        for org in "${ORGS[@]}"; do
            printf "%-13s peer0.%s orderer0.%s backend.%s ca.%s\n" \
                "${OVERLAY[$org]}" "$org" "$org" "$org" "$org"
        done
        echo "# end OPEKEPE-HLF mesh"
    } >> /etc/hosts
    ok "/etc/hosts ενημερώθηκε (${#ORGS[@]} orgs)"
fi

# ── wg-quick up ────────────────────────────────────────────────────────────────
step "Εκκίνηση WireGuard (${WG_IFACE})"
wg-quick down "$WG_IFACE" 2>/dev/null || true
wg-quick up   "$WG_IFACE"
systemctl enable "wg-quick@${WG_IFACE}" >/dev/null 2>&1 || true
ok "wg-quick up ${WG_IFACE}"

# ── Firewall: άνοιξε underlay port + overlay iface (αλλιώς το mesh μπλοκάρεται) ─
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -qi "Status: active"; then
    step "ufw active → άνοιγμα UDP ${WG_PORT} + wg0"
    ufw allow "${WG_PORT}/udp"      >/dev/null 2>&1 || true   # underlay tunnel
    ufw allow in  on "$WG_IFACE"    >/dev/null 2>&1 || true   # overlay traffic in
    ufw allow out on "$WG_IFACE"    >/dev/null 2>&1 || true   # overlay traffic out
    ok "ufw: επιτρέπεται UDP ${WG_PORT} + traffic on ${WG_IFACE}"
elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    step "firewalld active → άνοιγμα UDP ${WG_PORT} + wg0"
    firewall-cmd --add-port="${WG_PORT}/udp" >/dev/null 2>&1 || true
    firewall-cmd --add-interface="$WG_IFACE" --zone=trusted >/dev/null 2>&1 || true
    ok "firewalld: UDP ${WG_PORT} + ${WG_IFACE} (trusted)"
fi

# ── Test connectivity (overlay ping + handshake) ───────────────────────────────
step "Έλεγχος mesh (handshake + overlay ping) — περίμενε ~6s"
sleep 6

SAME_OK=(); SAME_FAIL=(); CROSS_OK=(); CROSS_FAIL=()
for org in "${PEER_ORGS[@]}"; do
    ov="${OVERLAY[$org]}"
    # same/cross-home είναι ιδιότητα ΔΥΟ σπιτιών — και ένας satellite δεν έχει
    # σπίτι: το nodes.conf του δίνει γραμμή SAT, χωρίς στήλη HOME. Η σύγκριση
    # έβγαινε τότε πάντα ψευδής και ΟΛΟΙ οι peers του κατέληγαν «cross-home»,
    # οπότε η σύνοψη τύπωνε `same-home ✓:0/0` — κουβάς δομικά αδύνατος — και
    # `cross-home ✓:0/2` για μια διάκριση που δεν τον αφορά. Οι peers ενός
    # satellite είναι uplinks· έτσι ακριβώς τους ονομάζει και το wg0.conf.
    same="cross"
    if $IS_SAT; then
        tag="uplink"
    else
        tag="cross-home"
        if [[ -n "${HOME_OF[$org]:-}" && "${HOME_OF[$org]}" == "$MY_HOME" ]]; then
            same="same"; tag="same-home"
        fi
    fi
    if ping -c 2 -W 3 "$ov" &>/dev/null; then
        ok "${org} (${ov}) ✓ [${tag}]"
        [[ "$same" == same ]] && SAME_OK+=("$org") || CROSS_OK+=("$org")
    else
        warn "${org} (${ov}) — καμία απάντηση [${tag}]"
        [[ "$same" == same ]] && SAME_FAIL+=("$org") || CROSS_FAIL+=("$org")
    fi
done

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
if $IS_SAT; then
    # Το ✓ εδώ δεν μετράει τι πέτυχε ο satellite — μετράει ποιοι τον βρήκαν ήδη.
    _up_all=$(( ${#CROSS_OK[@]} + ${#CROSS_FAIL[@]} ))
    echo -e "  ${BOLD}${ORG^^}${NC}  uplinks ✓:${#CROSS_OK[@]}/${_up_all}   (το handshake το ξεκινούν ΕΚΕΙΝΟΙ)"
else
    echo -e "  ${BOLD}${ORG^^}${NC}  same-home ✓:${#SAME_OK[@]}/$(( ${#SAME_OK[@]}+${#SAME_FAIL[@]} ))   cross-home ✓:${#CROSS_OK[@]}/$(( ${#CROSS_OK[@]}+${#CROSS_FAIL[@]} ))"
fi
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

if [[ ${#SAME_FAIL[@]} -gt 0 ]]; then
    warn "Same-home peers ${SAME_FAIL[*]} δεν απαντούν → local πρόβλημα (iid/keys/wg-quick)."
    warn "  Debug: wg show ${WG_IFACE}  ·  journalctl -u wg-quick@${WG_IFACE} -n 30"
fi
# Οι satellites χωρίζονται από τους φορείς ΠΡΙΝ δοθεί συμβουλή: η διάγνωση
# «inbound IPv6 φιλτράρεται σε hotspot/CGNAT» αφορά οικιακές συνδέσεις με δυναμικό
# IPv6. Ένα cloud VM με στατική IPv4 δεν έχει τίποτα από αυτά, και το να σταλεί ο
# operator στο check-underlay.sh είναι καθαρή απώλεια χρόνου — εκεί τα αίτια είναι
# άλλα δύο, συγκεκριμένα και συνηθισμένα.
SAT_FAIL=(); HOME_FAIL=()
for org in "${CROSS_FAIL[@]:-}"; do
    [[ -z "$org" ]] && continue
    if [[ -z "${HOME_OF[$org]:-}" ]]; then SAT_FAIL+=("$org"); else HOME_FAIL+=("$org"); fi
done

if [[ ${#SAT_FAIL[@]} -gt 0 ]]; then
    warn "Ο satellite ${SAT_FAIL[*]} δεν απαντά. Δύο συνήθεις αιτίες, με αυτή τη σειρά:"
    warn "  1. Δεν έχει τρέξει ακόμα εκεί:  sudo ./join-mesh.sh ${SAT_FAIL[*]}"
    warn "  2. Το firewall του παρόχου cloud (Security List / NSG) κόβει UDP :${WG_PORT}."
    warn "     Είναι ΞΕΧΩΡΙΣΤΟ στρώμα από το ufw του μηχανήματος — άνοιξέ το εκεί."
    warn "  (ΟΧΙ θέμα IPv6/CGNAT: ο satellite έχει σταθερή δημόσια IPv4.)"
fi
if $IS_SAT && [[ ${#HOME_FAIL[@]} -gt 0 ]]; then
    # Από τη ΔΙΚΗ του τη μεριά ο satellite σχεδόν πάντα βλέπει αποτυχία, και αυτό
    # ΔΕΝ σημαίνει τίποτα: οι φορείς έχουν IPv6-only endpoints, ο satellite είναι
    # cloud VM με IPv4 — δεν μπορεί να τους καλέσει καν. Το tunnel το ανοίγουν
    # ΕΚΕΙΝΟΙ, και ο satellite μαθαίνει τη διεύθυνσή τους από το πακέτο που θα
    # λάβει. Χωρίς αυτή τη διάκριση ο operator κυνηγάει IPv6 που δεν υπάρχει.
    warn "Οι peers ${HOME_FAIL[*]} δεν απαντούν — ΑΝΑΜΕΝΟΜΕΝΟ σε satellite."
    warn "  Έχουν IPv6-only endpoints· αυτό το μηχάνημα είναι IPv4-only, οπότε δεν"
    warn "  μπορεί να ξεκινήσει το handshake. Το ανοίγουν ΕΚΕΙΝΟΙ προς τη δική σου IPv4."
    warn "  Άρα το μόνο που μετράει εδώ: να ΦΤΑΝΕΙ inbound UDP :${WG_PORT} σε αυτό το VM."
    warn "    1. firewall του cloud (Security List / NSG)"
    warn "    2. iptables του ίδιου του image:  sudo iptables -S INPUT | tail -3"
    warn "       Ένα '-A INPUT -j REJECT' στο τέλος τα ρίχνει όλα — ../oracle/harden-oracle.sh"
    warn "  Η αλήθεια φαίνεται ΑΠΟ ΕΚΕΙΝΟΥΣ:  sudo wg show wg0   (ψάξε 'latest handshake')"
elif [[ ${#HOME_FAIL[@]} -gt 0 && ${#SAME_FAIL[@]} -eq 0 ]]; then
    warn "Same-home OK αλλά cross-home ${HOME_FAIL[*]} πέφτουν → INBOUND IPv6 φιλτράρεται."
    warn "  Αυτό είναι το κρίσιμο σημείο του serverless design σε hotspot/CGNAT:"
    warn "  αν το inbound UDP :${WG_PORT} δεν περνάει στην IPv6 του κόμβου, το direct"
    warn "  mesh ΔΕΝ γίνεται χωρίς relay. Τρέξε ./check-underlay.sh για επιβεβαίωση."
fi
if [[ ${#CROSS_FAIL[@]} -eq 0 && ${#SAME_FAIL[@]} -eq 0 ]]; then
    if $IS_SAT; then
        # «Full mesh» θα ήταν λάθος ισχυρισμός: ο satellite έχει εξ ορισμού peers
        # μόνο όσους ονομάζει η στήλη <links> του, και δεν πρέπει ποτέ να αποκτήσει
        # άλλους. Αυτό που πράγματι αποδεικνύει το ping είναι ότι ΤΟΝ ΒΡΗΚΑΝ.
        ok "Uplinks UP — οι φορείς άνοιξαν το tunnel προς αυτό το VM."
    else
        ok "Full mesh UP — όλοι οι peers επικοινωνούν πάνω από το overlay."
    fi
fi
echo ""
ok "join-mesh ${ORG^^} DONE"

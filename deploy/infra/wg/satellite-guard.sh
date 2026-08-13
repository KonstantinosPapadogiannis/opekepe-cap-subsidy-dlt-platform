#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# satellite-guard.sh — το ΔΕΥΤΕΡΟ στρώμα του segmentation ενός satellite.
#
# Το WireGuard δίνει ήδη το πρώτο: κάθε peer έχει AllowedIPs /32, και ο πυρήνας
# ρίχνει πακέτο από το κλειδί του satellite με source εκτός του /32 του — πριν από
# κάθε firewall, χωρίς να spoof-άρεται. Αυτό όμως περιορίζει ΠΟΙΟΣ μιλάει, όχι ΣΕ
# ΤΙ: μέσα από το tunnel ο satellite φτάνει κάθε θύρα αυτού του μηχανήματος, και
# το `ufw allow in on wg0` του join-mesh ακριβώς αυτό επιτρέπει.
#
# Ένας satellite είναι δημόσια εκτεθειμένο VM. Αν παραβιαστεί, η διαφορά ανάμεσα
# στο «έφτασε μία θύρα» και «έφτασε ο peer, ο orderer, το CA και η CouchDB» είναι
# όλη η διαφορά. Γι' αυτό εδώ: από τη διεύθυνση του satellite δεκτή ΜΟΝΟ η θύρα
# που δηλώνει το nodes.conf, τα υπόλοιπα drop.
#
# Δεν τρέχει μέσα από το join-mesh επίτηδες. Κανόνες firewall σε ζωντανό
# παραγωγικό κόμβο δεν αλλάζουν ως παρενέργεια μιας εντολής που ο operator τρέχει
# για άλλο λόγο. Εδώ είναι ρητό, idempotent, και έχει --check που δεν γράφει.
#
# Χρήση (στα μηχανήματα που ΕΧΟΥΝ link από satellite — εδώ: opekepe, aade):
#   sudo ./satellite-guard.sh            # εφαρμογή
#   sudo ./satellite-guard.sh --check    # μόνο αναφορά, καμία αλλαγή
#   sudo ./satellite-guard.sh --remove   # αφαίρεση των κανόνων
#
# Επιμονή μετά από reboot: το nft ruleset είναι runtime. Το script γράφει και
# /etc/nftables.d/opekepe-satellite.nft και σου λέει πώς να το φορτώσεις — δεν
# πειράζει μόνο του το /etc/nftables.conf, γιατί σε αυτά τα μηχανήματα το
# διαχειρίζονται ufw/firewalld/η διανομή, και ένα silent edit εκεί είναι ο
# γρηγορότερος τρόπος να κλειδωθείς έξω από κόμβο σε άλλο σπίτι.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

# Το nft ζει στο /usr/sbin, που δεν είναι στο PATH ενός απλού χρήστη — το --check
# θα έλεγε «λείπει το nftables» σε μηχάνημα που το έχει.
export PATH="/usr/sbin:/sbin:${PATH}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
TABLE="opekepe_sat"
PERSIST_DIR="/etc/nftables.d"
PERSIST_FILE="${PERSIST_DIR}/opekepe-satellite.nft"

RED=$'\033[0;31m'; GRN=$'\033[0;32m'; YEL=$'\033[1;33m'; BLD=$'\033[1m'; NC=$'\033[0m'
ok()   { echo -e "  ${GRN}✓${NC} $*"; }
warn() { echo -e "  ${YEL}!${NC} $*"; }
bad()  { echo -e "  ${RED}✗${NC} $*"; }
die()  { echo -e "${RED}$*${NC}" >&2; exit 1; }

MODE="apply"
case "${1:-}" in
  --check)  MODE="check" ;;
  --remove) MODE="remove" ;;
  "")       ;;
  *)        die "Χρήση: $0 [--check|--remove]" ;;
esac

[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε nodes.conf: $NODES_CONF"
command -v nft >/dev/null || die "Λείπει το nft (nftables) — απαραίτητο για το guard."
[[ "$MODE" == "check" || $EUID -eq 0 ]] || die "Τρέξε με sudo (γράφει firewall κανόνες)."

# ── Ποιος είμαι; από τη διεύθυνση του wg0, όπως κάνει και το doctor.sh ──────────
MY_OVERLAY=$(ip -4 addr show wg0 2>/dev/null | grep -oP 'inet \K10\.10\.0\.\d+')
[[ -n "$MY_OVERLAY" ]] || die "Το wg0 δεν έχει διεύθυνση 10.10.0.x — σήκωσε πρώτα το mesh."

ME=""
# The row's full shape is spelled out even where only some fields are used —
# the names ARE the column documentation, and a `_` would hide which is which.
# shellcheck disable=SC2034
while read -r kw org home overlay iid iface ssh; do
    [[ "$kw" == "NODE" && "$overlay" == "$MY_OVERLAY" ]] && ME="$org"
done < "$NODES_CONF"
[[ -n "$ME" ]] || die "Το ${MY_OVERLAY} δεν αντιστοιχεί σε NODE του nodes.conf (satellite δεν τρέχει αυτό το script)."

echo -e "\n${BLD}satellite-guard — ${ME} (${MY_OVERLAY})${NC}"

# ── Ποιοι satellites δείχνουν σε ΕΜΕΝΑ, και σε ποια θύρα; ──────────────────────
declare -a SAT_NAME SAT_IP SAT_PORT
# The row's full shape is spelled out even where only some fields are used —
# the names ARE the column documentation, and a `_` would hide which is which.
# shellcheck disable=SC2034
while read -r kw name overlay endpoint links _; do
    [[ "$kw" == "SAT" ]] || continue
    while IFS= read -r pair; do
        [[ "${pair%%:*}" == "$ME" ]] || continue
        SAT_NAME+=("$name"); SAT_IP+=("$overlay"); SAT_PORT+=("${pair##*:}")
    done < <(tr ',' '\n' <<< "$links")
done < "$NODES_CONF"

if [[ ${#SAT_NAME[@]} -eq 0 ]]; then
    ok "κανένας satellite δεν έχει link προς αυτόν τον κόμβο — τίποτα να γίνει"
    exit 0
fi

for i in "${!SAT_NAME[@]}"; do
    echo "  link: ${SAT_NAME[$i]} (${SAT_IP[$i]}) → ${ME}:${SAT_PORT[$i]}"
done

# ── --remove ───────────────────────────────────────────────────────────────────
if [[ "$MODE" == "remove" ]]; then
    if nft list table inet "$TABLE" >/dev/null 2>&1; then
        nft delete table inet "$TABLE" && ok "table inet ${TABLE} αφαιρέθηκε"
    else
        ok "δεν υπήρχε table inet ${TABLE}"
    fi
    [[ -f "$PERSIST_FILE" ]] && { rm -f "$PERSIST_FILE"; ok "αφαιρέθηκε ${PERSIST_FILE}"; }
    exit 0
fi

# ── Το ruleset ─────────────────────────────────────────────────────────────────
# Ξεχωριστό table (inet opekepe_sat) με priority ΜΙΚΡΟΤΕΡΗ από filter/ufw, ώστε να
# αποφασίζει ΠΡΙΝ το γενικό `allow in on wg0`. Το table είναι δικό μας και μόνο:
# ένα `nft delete table` το ξηλώνει ολόκληρο χωρίς να αγγίξει τίποτα της διανομής.
#
# accept ΜΟΝΟ την ακριβή θύρα· ό,τι άλλο από τη διεύθυνση του satellite → drop.
# Το drop ΔΕΝ είναι policy του chain: το chain δέχεται τα πάντα by default και
# ρίχνει μόνο ό,τι έρχεται από satellite IP — έτσι ένα λάθος εδώ δεν μπορεί να
# κόψει την κίνηση του consortium.
build_ruleset() {
    echo "table inet ${TABLE} {"
    echo "  chain input {"
    echo "    type filter hook input priority -10; policy accept;"
    for i in "${!SAT_NAME[@]}"; do
        echo "    # ${SAT_NAME[$i]} → ${ME}:${SAT_PORT[$i]} (και τίποτε άλλο)"
        echo "    iifname \"wg0\" ip saddr ${SAT_IP[$i]} tcp dport ${SAT_PORT[$i]} accept"
    done
    for i in "${!SAT_NAME[@]}"; do
        echo "    iifname \"wg0\" ip saddr ${SAT_IP[$i]} ct state established,related accept"
        echo "    iifname \"wg0\" ip saddr ${SAT_IP[$i]} drop"
    done
    echo "  }"
    echo "}"
}

# ── --check ────────────────────────────────────────────────────────────────────
if [[ "$MODE" == "check" ]]; then
    if ! nft list table inet "$TABLE" >/dev/null 2>&1; then
        bad "table inet ${TABLE} ΔΕΝ υπάρχει — ο satellite φτάνει κάθε θύρα αυτού του κόμβου"
        echo "     sudo $0"
        exit 1
    fi
    ok "table inet ${TABLE} ενεργό"
    for i in "${!SAT_NAME[@]}"; do
        if nft list table inet "$TABLE" | grep -q "${SAT_IP[$i]} tcp dport ${SAT_PORT[$i]} accept"; then
            ok "${SAT_NAME[$i]} → :${SAT_PORT[$i]} επιτρέπεται· τα υπόλοιπα drop"
        else
            bad "λείπει ο κανόνας για ${SAT_NAME[$i]} → :${SAT_PORT[$i]}"; exit 1
        fi
    done
    [[ -f "$PERSIST_FILE" ]] && ok "persist: ${PERSIST_FILE}" || warn "χωρίς persist — χάνεται στο reboot (δες οδηγία παρακάτω)"
    exit 0
fi

# ── apply ──────────────────────────────────────────────────────────────────────
nft delete table inet "$TABLE" 2>/dev/null || true
if ! build_ruleset | nft -f -; then
    die "Το nft απέρριψε το ruleset — καμία αλλαγή δεν έμεινε ενεργή."
fi
ok "εφαρμόστηκε table inet ${TABLE}"

mkdir -p "$PERSIST_DIR"
{ echo "#!/usr/sbin/nft -f"; echo "# OPEKEPE-HLF satellite guard — παράγεται από satellite-guard.sh"; build_ruleset; } > "$PERSIST_FILE"
chmod 644 "$PERSIST_FILE"
ok "γράφτηκε ${PERSIST_FILE}"

echo ""
echo "  Για να επιβιώσει reboot, πρόσθεσε ΜΙΑ γραμμή στο /etc/nftables.conf:"
echo "      include \"${PERSIST_FILE}\""
echo "  (δεν το κάνω εγώ: το αρχείο το διαχειρίζεται η διανομή/ufw σε αυτά τα"
echo "   μηχανήματα, και ένα silent edit είναι ο γρηγορότερος τρόπος να κλειδωθείς"
echo "   έξω από κόμβο που βρίσκεται σε άλλο σπίτι.)"
echo ""
echo "  Επαλήθευση:  sudo $0 --check"

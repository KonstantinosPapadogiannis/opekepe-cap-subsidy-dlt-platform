#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# setup-node.sh — τρέχει ΜΙΑ φορά ΤΟΠΙΚΑ σε κάθε μηχάνημα (ως root). NM-native & ασφαλές.
#
#   sudo ./setup-node.sh <org>
#
# Τι κάνει (ΧΩΡΙΣ να πολεμάει το NetworkManager — αυτό προκαλούσε το μαύρισμα οθόνης):
#   1. WireGuard keypair στο /etc/wireguard/keys/ (private ΠΟΤΕ δεν φεύγει)
#   2. Σταθερό IPv6 IID ::<iid> μέσω NM (ipv6.token) — persistent, roaming-safe.
#      Fallback σε systemd oneshot ΜΟΝΟ αν δεν υπάρχει NetworkManager (networkd κ.λπ.).
#   3. WiFi power-save OFF (κόβει τα 1000ms spikes που ρίχνουν το BFT) — μέσω NM.
#   4. No-sleep (mask suspend/hibernate + lid=ignore) → 24/7 κόμβος.
#   5. Τυπώνει PUBLIC KEY + planned endpoint → out-of-band στον orchestrator.
#
# ΔΕΝ ανάβει IPv6 forwarding (άχρηστο για endpoint· έσβηνε το accept_ra).
# ΔΕΝ κάνει χειροκίνητο `ip token`/`ip addr` σε NM-managed κάρτα.
# Για πλήρη αναίρεση:  sudo ./undo-node.sh <org>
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
[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε nodes.conf: $NODES_CONF"

# ── Είναι ΑΥΤΟ το μηχάνημα ο φορέας που δηλώθηκε; ─────────────────────────────
# Το <org> είναι απλό όρισμα γραμμής εντολών σε ένα script που τρέχει με sudo και
# γράφει ταυτότητα δικτύου: IPv6 IID, κλειδιά WireGuard, endpoint. Δοθέν λάθος,
# δίνει σε ένα μηχάνημα τη διεύθυνση ΑΛΛΟΥ φορέα — και τότε χαλάνε ΔΥΟ κόμβοι, ο
# διπλότυπος και ο νόμιμος, με σύμπτωμα «δεν ανοίγουν οι πύλες» που δεν δείχνει
# πουθενά προς την πληκτρολόγηση μιας λάθος λέξης πριν από ώρες.
#
# Ο μάρτυρας υπάρχει ήδη στον δίσκο: το `org.sh init <org>` αφήνει ΕΝΑ αρχείο
# env/prod/<org>.env, και είναι το ίδιο σημείο αλήθειας που χρησιμοποιεί το
# utils.sh::prod_this_org για να απαντήσει «ποιος είμαι». Αν αυτό διαφωνεί με το
# όρισμα, ο χειριστής είναι σε λάθος μηχάνημα — όχι το αρχείο.
_DEPLOY_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
_ENVS=("${_DEPLOY_DIR}"/env/prod/*.env)
_THIS_ORG=""
for _e in "${_ENVS[@]}"; do
    [[ -f "$_e" ]] || continue
    _b="$(basename "$_e" .env)"
    [[ "$_b" == farmers ]] && continue   # co-hosted CA, όχι ταυτότητα μηχανήματος
    if [[ -n "$_THIS_ORG" ]]; then _THIS_ORG="__multi__"; break; fi
    _THIS_ORG="$_b"
done
if [[ -n "$_THIS_ORG" && "$_THIS_ORG" != "__multi__" && "$_THIS_ORG" != "$ORG" ]]; then
    die "Αυτό το μηχάνημα είναι ο φορέας '${_THIS_ORG}', όχι '${ORG}'.
  Μαρτυρία:  ${_DEPLOY_DIR}/env/prod/${_THIS_ORG}.env
  Τρέχοντας '${ORG}' εδώ θα έδινες στον ${_THIS_ORG} το IID και τα κλειδιά του
  ${ORG} — δύο κόμβοι με την ίδια ταυτότητα, και πέφτουν και οι δύο.
  Αν όντως θέλεις να ξαναστήσεις αυτό το μηχάνημα ως '${ORG}', σβήσε πρώτα την
  παλιά ταυτότητα:  ./org.sh reset   (και μετά ./org.sh init ${ORG})"
fi

KEYS_DIR="/etc/wireguard/keys"

# ── Parse nodes.conf ───────────────────────────────────────────────────────────
WG_PORT=$(awk '$1=="WG_PORT"{print $2; exit}' "$NODES_CONF"); WG_PORT="${WG_PORT:-51820}"

# Satellite (γραμμή SAT): cloud VM με ΣΤΑΘΕΡΗ δημόσια IP και εικονική κάρτα. Δεν
# έχει τίποτα από τα προβλήματα που λύνουν τα βήματα 2-4 — κανένα δυναμικό prefix
# να καρφωθεί με ip token, κανένα wifi power-save να σβήσει, κανένα καπάκι laptop
# να μην κοιμηθεί. Χρειάζεται ΜΟΝΟ ζεύγος κλειδιών. Ο endpoint του είναι γραμμένος
# στη γραμμή SAT ακριβώς επειδή δεν roam-άρει: τα σπίτια τον καλούν, όχι εκείνος.
IS_SAT=false
SAT_LINE=$(awk -v o="$ORG" '$1=="SAT" && $2==o {print; exit}' "$NODES_CONF")
if [[ -n "$SAT_LINE" ]]; then
    IS_SAT=true
    read -r _ _n OVERLAY_IP SAT_ENDPOINT SAT_LINKS <<< "$SAT_LINE"
    IID_SUFFIX=""; IFACE=""
    echo -e "\n${BOLD}Satellite:${NC} ${ORG^^}  overlay=${OVERLAY_IP}  endpoint=${SAT_ENDPOINT}  links=${SAT_LINKS}"
else
    # The row's full shape is spelled out even where only some fields are used —
    # the names ARE the column documentation, and a `_` would hide which is which.
    # shellcheck disable=SC2034
    read -r _ _org HOME_LETTER OVERLAY_IP IID LAN_IFACE SSH_USER < <(
        awk -v o="$ORG" '$1=="NODE" && $2==o {print; exit}' "$NODES_CONF")
    [[ -n "${IID:-}" ]] || die "Άγνωστο org '$ORG' — δεν είναι στο nodes.conf (ούτε ως NODE ούτε ως SAT)"
    IID_SUFFIX="${IID#::}"

    # iface: nodes.conf value αν ισχύει, αλλιώς auto-detect
    IFACE="$LAN_IFACE"
    if [[ -z "$IFACE" || ! -d "/sys/class/net/$IFACE" ]]; then
        IFACE=$(ip route get 1.1.1.1 2>/dev/null | grep -oP 'dev \K\S+' || true)
        warn "iface από nodes.conf δεν ισχύει — auto-detect: $IFACE"
    fi
    [[ -d "/sys/class/net/$IFACE" ]] || die "Δεν βρέθηκε network interface: $IFACE"

    echo -e "\n${BOLD}Node:${NC} ${ORG^^}  overlay=${OVERLAY_IP}  iface=${IFACE}  iid=::${IID_SUFFIX}  port=${WG_PORT}"
fi

command -v wg >/dev/null || die "λείπει wireguard-tools (sudo apt install wireguard-tools)"
command -v ip >/dev/null || die "λείπει iproute2"

# ── 1. WireGuard keypair ───────────────────────────────────────────────────────
step "WireGuard keypair"
mkdir -p "$KEYS_DIR"; chmod 700 "$KEYS_DIR"
PRIV="$KEYS_DIR/${ORG}-private.key"; PUB="$KEYS_DIR/${ORG}-public.key"
if [[ -f "$PRIV" ]]; then
    warn "keys υπάρχουν ήδη — reuse (rm $PRIV για νέα)"
else
    (umask 077; wg genkey | tee "$PRIV" | wg pubkey > "$PUB")
    ok "νέα keys"
fi
# /etc/wireguard μένει root-only (700) — γι' αυτό collect-endpoint/join-mesh θέλουν sudo
chmod 700 "$KEYS_DIR"; chmod 600 "$PRIV" "$PUB"
MY_PUBKEY=$(cat "$PUB")

# ── Satellite: τέλος εδώ ──────────────────────────────────────────────────────
# Τα βήματα 2-4 λύνουν προβλήματα laptop σε οικιακή σύνδεση: δυναμικό prefix, wifi
# power-save, καπάκι που κλείνει. Ένα cloud VM δεν έχει κανένα από αυτά, και το
# `ip token` σε εικονική κάρτα με στατική IP δεν έχει νόημα.
if $IS_SAT; then
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo -e "  ${BOLD}${ORG^^}${NC} (satellite)   overlay=${OVERLAY_IP}"
    echo -e "  ${BOLD}Underlay:${NC}  ${SAT_ENDPOINT}   (σταθερό — από το nodes.conf)"
    echo ""
    echo -e "  ${BOLD}Γραμμή για το peers.conf:${NC}"
    printf '    %-13s %-45s %s\n' "$ORG" "$MY_PUBKEY" "$SAT_ENDPOINT"
    echo ""
    echo -e "  Πήγαινέ τη ΜΟΝΟ στους: ${BOLD}$(tr ',' '\n' <<< "$SAT_LINKS" | cut -d: -f1 | paste -sd' ')${NC} — όχι στους υπόλοιπους."
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    ok "setup-node ${ORG^^} DONE (satellite: μόνο κλειδιά)"
    exit 0
fi

# ── 2. Σταθερό IPv6 IID ─── NM-native (χωρίς μάχη με το NetworkManager) ─────────
NM_CON=""
if command -v nmcli >/dev/null && systemctl is-active --quiet NetworkManager; then
    NM_CON=$(nmcli -t -f NAME,DEVICE con show --active 2>/dev/null | awk -F: -v d="$IFACE" '$2==d{print $1; exit}')
fi

USE_FALLBACK=true
if [[ -n "$NM_CON" ]]; then
    step "Σταθερό IID ::${IID_SUFFIX} μέσω NetworkManager (con: ${NM_CON})"
    # plain NM: eui64+token μαζί. netplan-backed NM (Ubuntu): τα δύο είναι mutually-exclusive
    # → δοκίμασε token-only. Αν κι αυτό αποτύχει → systemd oneshot fallback.
    if nmcli con mod "$NM_CON" ipv6.addr-gen-mode eui64 ipv6.token "::${IID_SUFFIX}" ipv6.ip6-privacy 0 2>/dev/null; then
        ok "NM token ::${IID_SUFFIX} (eui64)"
    elif nmcli con mod "$NM_CON" ipv6.token "::${IID_SUFFIX}" ipv6.ip6-privacy 0 2>/dev/null; then
        warn "netplan-backed NM → token-only (addr-gen-mode παραλείπεται)"
    else
        nmcli con mod "$NM_CON" ipv6.ip6-privacy 0 2>/dev/null || true
        warn "NM token απέτυχε — fallback σε systemd oneshot"
        NM_CON=""
    fi
    if [[ -n "$NM_CON" ]]; then
        nmcli con mod "$NM_CON" 802-11-wireless.powersave 2 2>/dev/null || true
        nmcli con up "$NM_CON" >/dev/null 2>&1 || warn "nmcli con up: το WiFi θα ξανασυνδεθεί σε λίγο"
        ok "NM: token ::${IID_SUFFIX}, privacy off, powersave off (το WiFi ίσως αναβοσβήσει μια στιγμή)"
        USE_FALLBACK=false
    fi
fi
# ── Δίχτυ ασφαλείας: netprep.sh + NM dispatcher — ΠΑΝΤΑ, σε ΚΑΘΕ org ────────────
# Ακόμα κι όταν το βήμα 2 πέτυχε μέσω NM (ipv6.token στο ίδιο το connection profile —
# η "καθαρή" μόνιμη λύση), δεν αποκλείεται ΚΑΠΟΙΑ στιγμή στο μέλλον να χαλάσει: το NM
# profile να ξαναδημιουργηθεί (π.χ. χειροκίνητη επανασύνδεση wifi από GUI), αναβάθμιση
# NM, κτλ. Το ίδιο ακριβώς πρόβλημα που έπαθε το regional θα μπορούσε να συμβεί σε
# ΟΠΟΙΟΝΔΗΠΟΤΕ οργανισμό. Γι' αυτό αυτό το δίχτυ ασφαλείας εγκαθίσταται ΠΑΝΤΑ, ό,τι κι
# αν έγινε παραπάνω — όταν το NM path πετυχαίνει, απλώς κάθεται σιωπηλό από πίσω· όταν
# αποτύχει (σαν το regional), γίνεται ο κύριος μηχανισμός. Ποτέ ξανά σε κανέναν.
#   (1) retry-with-verify αντί για try-once στο boot (λύνει race στη σειρά εκκίνησης·
#       το network-online.target εγγυάται μόνο "το NM λέει connected", όχι "έφτασε ήδη
#       το IPv6 Router Advertisement")
#   (2) NM dispatcher hook που ξανατρέχει το ίδιο script σε ΚΑΘΕ μελλοντικό network
#       event στο interface (up/dhcp6-change/connectivity-change) — αυτοθεραπεία
#       συνεχώς, όχι μόνο μία φορά στο boot.
if $USE_FALLBACK; then
    warn "NM path απέτυχε — το netprep γίνεται ο ΚΥΡΙΟΣ μηχανισμός για $IFACE"
else
    step "Δίχτυ ασφαλείας: netprep + NM dispatcher δίπλα στο NM token (backstop)"
fi
{
    NETPREP_SH="/usr/local/sbin/opekepe-mesh-netprep.sh"
    NETPREP_SVC="/etc/systemd/system/opekepe-mesh-netprep.service"
    SYSCTL_FILE="/etc/sysctl.d/90-opekepe-mesh-${ORG}.conf"
    DISPATCH_SH="/etc/NetworkManager/dispatcher.d/90-opekepe-mesh-${ORG}"
    cat > "$NETPREP_SH" <<NETPREP
#!/usr/bin/env bash
# Auto-generated by setup-node.sh. Σταθερό IID + wifi power-save off — κύριος μηχανισμός
# αν το NM token απέτυχε, αλλιώς δίχτυ ασφαλείας πίσω από το NM. Τρέχει (α) στο boot μέσω
# systemd oneshot, (β) σε κάθε NM network event μέσω dispatcher — αυτοθεραπεύεται αν κάτι
# ξαναγράψει τη διεύθυνση αργότερα μέσα στη μέρα.
set -u
IFACE="${IFACE}"; IID_SUFFIX="${IID_SUFFIX}"
sysctl -qw "net.ipv6.conf.\${IFACE}.use_tempaddr=0" || true
ip token set "::\${IID_SUFFIX}" dev "\${IFACE}" 2>/dev/null || true
PREFIX=""
for _ in \$(seq 1 15); do
    PREFIX=\$(ip -6 route show dev "\${IFACE}" 2>/dev/null | grep -oiP '^[0-9a-f:]+::/64' | grep -viE '^fe80|^f[cd]' | head -1 | sed 's|::/64||')
    [ -n "\${PREFIX}" ] && break
    sleep 1
done
[ -n "\${PREFIX}" ] && ip -6 addr replace "\${PREFIX}::\${IID_SUFFIX}/64" dev "\${IFACE}" 2>/dev/null || true
iw dev "\${IFACE}" set power_save off 2>/dev/null || true
NETPREP
    chmod 750 "$NETPREP_SH"
    cat > "$NETPREP_SVC" <<UNIT
[Unit]
Description=OPEKEPE-HLF mesh net prep (stable IPv6 IID + wifi power-save off)
After=network-online.target
Wants=network-online.target
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=${NETPREP_SH}
[Install]
WantedBy=multi-user.target
UNIT
    # Persist το use_tempaddr=0 (backstop· το netprep.sh το ξαναβάζει ούτως ή άλλως σε κάθε τρέξιμο)
    cat > "$SYSCTL_FILE" <<SYSCTL
net.ipv6.conf.${IFACE}.use_tempaddr = 0
SYSCTL
    sysctl --system >/dev/null 2>&1 || true
    # NM dispatcher: ξανατρέχει το netprep.sh σε κάθε up/dhcp6-change/connectivity-change
    # στο ΣΥΓΚΕΚΡΙΜΕΝΟ interface — εδώ είναι η πραγματική μονιμότητα, όχι στο boot oneshot.
    mkdir -p /etc/NetworkManager/dispatcher.d
    cat > "$DISPATCH_SH" <<DISP
#!/usr/bin/env bash
# Auto-generated by setup-node.sh. Ξαναβάζει το σταθερό ::${IID_SUFFIX} σε κάθε NM event
# στο ${IFACE} (self-healing όταν το NM regenerate-άρει privacy address).
IFACE_EVT="\$1"; ACTION="\$2"
[ "\${IFACE_EVT}" = "${IFACE}" ] || exit 0
case "\${ACTION}" in
    up|dhcp6-change|connectivity-change) ${NETPREP_SH} & ;;
esac
DISP
    chmod 755 "$DISPATCH_SH"
    systemctl daemon-reload
    systemctl enable --now opekepe-mesh-netprep.service
    if $USE_FALLBACK; then
        ok "netprep oneshot + NM dispatcher ενεργά ως κύριος μηχανισμός (self-healing)"
    else
        ok "netprep oneshot + NM dispatcher ενεργά ως δίχτυ ασφαλείας πίσω από το NM token"
    fi
}

# ── 2.5 Εγγύηση ::<iid> (cross-distro: NM token αργεί/διαφέρει σε Debian/Arch/Mint/Ubuntu) ──
step "Επιβεβαίωση σταθερής διεύθυνσης ::${IID_SUFFIX}"
ensure_addr() {
    local prefix=""
    for _ in $(seq 1 8); do
        prefix=$(ip -6 route show dev "$IFACE" 2>/dev/null | grep -oiP '^[0-9a-f:]+::/64' | grep -viE '^fe80|^f[cd]' | head -1 | sed 's|::/64||')
        if [[ -n "$prefix" ]] && ip -6 addr show dev "$IFACE" 2>/dev/null | grep -q "${prefix}::${IID_SUFFIX}/"; then
            echo "$prefix"; return 0
        fi
        sleep 1
    done
    # Universal fallback (κάθε distro): σβήσε privacy + πρόσθεσε ρητά τη διεύθυνση
    if [[ -n "$prefix" ]]; then
        sysctl -qw "net.ipv6.conf.${IFACE}.use_tempaddr=0" 2>/dev/null || true
        ip -6 addr add "${prefix}::${IID_SUFFIX}/64" dev "$IFACE" 2>/dev/null || true
        echo "$prefix"; return 0
    fi
    return 1
}
if PREFIX_OK=$(ensure_addr); then
    ok "::${IID_SUFFIX} ενεργό → [${PREFIX_OK}::${IID_SUFFIX}]:${WG_PORT}"
else
    warn "Κανένα global IPv6 /64 στην $IFACE ακόμα — δες: ip -6 addr show $IFACE"
fi

# ── 3. No-sleep (laptops → 24/7 κόμβος) ────────────────────────────────────────
step "No-sleep"
systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target >/dev/null 2>&1 || true
LOGIND=/etc/systemd/logind.conf
for k in HandleLidSwitch HandleLidSwitchExternalPower HandleLidSwitchDocked; do
    if grep -qE "^#?${k}=" "$LOGIND" 2>/dev/null; then
        sed -i -E "s/^#?${k}=.*/${k}=ignore/" "$LOGIND"
    else
        echo "${k}=ignore" >> "$LOGIND"
    fi
done
ok "no-sleep set (η ρύθμιση καπακιού εφαρμόζεται στο επόμενο reboot· desktop: κλείσε 'Automatic Suspend')"

# ── 4. Output ──────────────────────────────────────────────────────────────────
sleep 2
PREFIX=$(ip -6 route show dev "$IFACE" 2>/dev/null | grep -oiP '^[0-9a-f:]+::/64' | grep -viE '^fe80|^f[cd]' | head -1 | sed 's|::/64||' || true)
ACTUAL=$(ip -6 addr show dev "$IFACE" scope global 2>/dev/null | grep -oP "inet6 \K${PREFIX}::${IID_SUFFIX}" | head -1 || true)

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "  ${BOLD}${ORG^^}${NC}   overlay=${OVERLAY_IP}   port=${WG_PORT}"
echo -e "  ${BOLD}Underlay v6:${NC}  [${ACTUAL:-${PREFIX}::${IID_SUFFIX}}]:${WG_PORT}"
[[ -z "$ACTUAL" ]] && warn "Το ::${IID_SUFFIX} δεν εμφανίστηκε ΑΚΟΜΑ — δώσ' του 1-2' (RA) ή ξανατρέξε το collect."
echo ""
echo -e "  ${BOLD}Δώσε στον orchestrator:${NC}   ${ORG}=${MY_PUBKEY}"
echo -e "  ${BOLD}Ή τρέξε:${NC}  ./collect-endpoint.sh ${ORG}   (βγάζει τη γραμμή για το peers.conf)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
ok "setup-node ${ORG^^} DONE"

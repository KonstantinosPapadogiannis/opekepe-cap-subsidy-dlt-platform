#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# gen-mesh.sh — WireGuard Full Mesh: δημιουργία & διανομή configs
#
# Τρέχει ΜΟΝΟ ΑΠΟ ΤΟ OPEKEPE (orchestrator), αφού κάθε org έχει τρέξει
# setup-node.sh και έχει δώσει το public key.
#
# Χρήση:
#   sudo ./gen-mesh.sh \
#     opekepe=<PUBKEY> \
#     aade=<PUBKEY>    \
#     regional=<PUBKEY>\
#     ministry=<PUBKEY>\
#     bank=<PUBKEY>    \
#     euobserver=<PUBKEY>
#
# Τι κάνει:
#   1. Διαβάζει nodes.conf (WG IPs, LAN groups, DuckDNS subdomains, ports)
#   2. Για κάθε org: δημιουργεί wg0.conf με smart endpoint selection:
#        - ίδιο LAN group → χρησιμοποιεί LAN IP (αποφεύγει hairpin NAT)
#        - διαφορετικό LAN → χρησιμοποιεί <subdomain>.duckdns.org (dynamic)
#   3. Κάθε config έχει PrivateKey PLACEHOLDER — ο admin το αντικαθιστά
#      διαβάζοντας το key από το ίδιο το remote machine (never leaves the box)
#   4. SSH διανομή + wg-quick up σε κάθε machine
#   5. Test ping connectivity
#
# Prereqs:
#   - Κάθε org έχει τρέξει: sudo DUCKDNS_TOKEN=<t> ./setup-node.sh <org>
#   - Passwordless SSH (ή deploy key): ssh-copy-id -i ~/.ssh/opekepe_deploy.pub user@lan_ip
#   - Router port forwarding: UDP <wg_port> → <lan_ip> per machine
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
step() { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC} $*" >&2; }
die()  { echo -e "${RED}[ERR]${NC} $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root: sudo $0 org=PUBKEY ..."
[[ $# -ge 2 ]]    || die "Χρήση: sudo $0 opekepe=<PK> aade=<PK> regional=<PK> ministry=<PK> bank=<PK> euobserver=<PK>"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε nodes.conf: $NODES_CONF"

SSH_KEY="${DEPLOY_SSH_KEY:-$HOME/.ssh/opekepe_deploy}"
SSH_USERS_ENV="${SCRIPT_DIR}/ssh-users.env"
[[ -f "$SSH_USERS_ENV" ]] && { set -a; source "$SSH_USERS_ENV"; set +a; }
DEFAULT_SSH_USER="${DEPLOY_SSH_USER:-$(logname 2>/dev/null || echo ubuntu)}"

WG_IFACE="wg0"
TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT

# ── Parse nodes.conf ──────────────────────────────────────────────────────────
_nodes_field() {
    awk -v org="$1" -v col="$2" '
        /^#/ { next } $1==org { print $col; exit }
    ' "$NODES_CONF"
}

ORGS=()
declare -A N_WG_IP N_LAN_GROUP N_LAN_IP N_DUCKDNS N_WG_PORT

while IFS= read -r line; do
    [[ "$line" =~ ^# || -z "${line// }" ]] && continue
    read -r org wg_ip lan_group lan_ip duckdns wg_port <<< "$line"
    ORGS+=("$org")
    N_WG_IP["$org"]="$wg_ip"
    N_LAN_GROUP["$org"]="$lan_group"
    N_LAN_IP["$org"]="$lan_ip"
    N_DUCKDNS["$org"]="$duckdns"
    N_WG_PORT["$org"]="${wg_port:-51820}"
done < "$NODES_CONF"

[[ ${#ORGS[@]} -gt 0 ]] || die "nodes.conf είναι κενό"

# ── Parse public keys από args ────────────────────────────────────────────────
declare -A ORG_PUBKEY

for arg in "$@"; do
    org="${arg%%=*}"
    pubkey="${arg#*=}"
    [[ -v "N_WG_IP[$org]" ]] || die "Άγνωστο org '$org' — δεν βρίσκεται στο nodes.conf"
    ORG_PUBKEY["$org"]="$pubkey"
done

for org in "${ORGS[@]}"; do
    [[ -v "ORG_PUBKEY[$org]" ]] || die "Λείπει public key για '$org' — πρόσθεσε: $org=<PUBKEY>"
done

# ── SSH helpers ───────────────────────────────────────────────────────────────
_ssh_user() {
    local org="$1" upper="${1^^}"
    local var="SSH_USER_${upper}"
    echo "${!var:-$DEFAULT_SSH_USER}"
}
_ssh_opts=(-i "$SSH_KEY" -o StrictHostKeyChecking=no -o ConnectTimeout=10)

_ssh_run() {
    local org="$1" lan_ip="${N_LAN_IP[$1]}"
    shift
    ssh "${_ssh_opts[@]}" "$(_ssh_user "$org")@$lan_ip" "$@"
}

_reachable() {
    local org="$1"
    _ssh_run "$org" "echo ok" &>/dev/null && return 0
    warn "[$org] SSH unreachable @ ${N_LAN_IP[$org]} — βεβαιώσου SSH key: ssh-copy-id -i ${SSH_KEY}.pub $(_ssh_user "$org")@${N_LAN_IP[$org]}"
    return 1
}

# ── Δημιουργία wg0.conf per org ───────────────────────────────────────────────
# Endpoint selection:
#   - Same LAN group  → LAN IP (σταθερό, no DNS re-resolution needed)
#   - Different group → <duckdns>.duckdns.org (dynamic, ddns-update.sh το re-resolves)
generate_conf() {
    local target_org="$1"
    local my_wg_ip="${N_WG_IP[$target_org]}"
    local my_port="${N_WG_PORT[$target_org]}"
    local my_group="${N_LAN_GROUP[$target_org]}"
    local conf_file="$TMP_DIR/wg0-${target_org}.conf"
    local ddns_script="/usr/local/bin/opekepe-ddns-update.sh"

    cat > "$conf_file" <<CONFEOF
[Interface]
# ${target_org^^} — WireGuard mesh IP: ${my_wg_ip}
Address    = ${my_wg_ip}/16
ListenPort = ${my_port}
PrivateKey = PRIVATE_KEY_PLACEHOLDER

# ddns-update.sh κάνει periodic re-resolution των dynamic endpoints
PostUp   = systemctl start wg-ddns.timer 2>/dev/null || true
PreDown  = systemctl stop  wg-ddns.timer 2>/dev/null || true

CONFEOF

    for peer_org in "${ORGS[@]}"; do
        [[ "$peer_org" == "$target_org" ]] && continue

        local peer_wg_ip="${N_WG_IP[$peer_org]}"
        local peer_pubkey="${ORG_PUBKEY[$peer_org]}"
        local peer_group="${N_LAN_GROUP[$peer_org]}"
        local peer_port="${N_WG_PORT[$peer_org]}"
        local endpoint_line endpoint_type

        if [[ "$peer_group" == "$my_group" ]]; then
            # Same LAN: χρησιμοποίησε LAN IP απευθείας
            endpoint_line="Endpoint           = ${N_LAN_IP[$peer_org]}:${peer_port}"
            endpoint_type="static lan"
        else
            # Διαφορετικό LAN: DuckDNS (dynamic, ddns-update.sh θα το re-resolves)
            endpoint_line="Endpoint           = ${N_DUCKDNS[$peer_org]}.duckdns.org:${peer_port}"
            endpoint_type="dynamic ddns"
        fi

        cat >> "$conf_file" <<PEEREOF
[Peer]
# ${peer_org^^} — ${endpoint_type}
PublicKey          = ${peer_pubkey}
AllowedIPs         = ${peer_wg_ip}/32
${endpoint_line}
PersistentKeepalive = 25

PEEREOF
    done

    echo "$conf_file"
}

# ── /etc/hosts fragment ───────────────────────────────────────────────────────
generate_hosts_fragment() {
    echo "# OPEKEPE-HLF mesh — managed by gen-mesh.sh, do not edit manually"
    for org in "${ORGS[@]}"; do
        local wg="${N_WG_IP[$org]}"
        # Fabric FQDNs used in core.yaml and docker-compose
        printf "%-15s  peer0.%s orderer0.%s backend.%s ca.%s\n" \
            "$wg" "$org" "$org" "$org" "$org"
    done
}

# ── Apply: install config + private key + start WireGuard ────────────────────
apply_conf() {
    local org="$1"
    local conf_template="$2"
    local is_local="${3:-false}"

    local conf_final="$TMP_DIR/wg0-${org}-final.conf"

    if [[ "$is_local" == "true" ]]; then
        # Τοπικό (OPEKEPE): διαβάζουμε το private key locally
        local priv_key
        priv_key=$(cat "/etc/wireguard/keys/${org}-private.key") || \
            die "[$org] Private key δεν βρέθηκε: /etc/wireguard/keys/${org}-private.key — τρέξε setup-node.sh πρώτα"
        sed "s|PRIVATE_KEY_PLACEHOLDER|${priv_key}|" "$conf_template" > "$conf_final"
        chmod 600 "$conf_final"

        wg-quick down "$WG_IFACE" 2>/dev/null || true
        cp "$conf_final" "/etc/wireguard/${WG_IFACE}.conf"
        chmod 600 "/etc/wireguard/${WG_IFACE}.conf"
        wg-quick up "$WG_IFACE"
        systemctl enable "wg-quick@${WG_IFACE}"

        # /etc/hosts
        apply_hosts_local

        ok "[$org] WireGuard UP (${N_WG_IP[$org]}) — local"
    else
        # Remote: fetch private key από το remote machine, assemble locally, push back
        _reachable "$org" || { warn "[$org] παράλειψη"; return 0; }

        local remote_priv
        remote_priv=$(_ssh_run "$org" \
            "sudo cat /etc/wireguard/keys/${org}-private.key" 2>/dev/null) || \
            die "[$org] Private key δεν βρέθηκε — τρέξε setup-node.sh πρώτα"

        sed "s|PRIVATE_KEY_PLACEHOLDER|${remote_priv}|" "$conf_template" > "$conf_final"
        chmod 600 "$conf_final"

        # Σταλτό config μέσω SSH (encrypted) — private key δεν αποθηκεύεται αλλού
        scp "${_ssh_opts[@]}" "$conf_final" \
            "$(_ssh_user "$org")@${N_LAN_IP[$org]}:/tmp/wg0-new.conf"

        _ssh_run "$org" "
            sudo cp /tmp/wg0-new.conf /etc/wireguard/${WG_IFACE}.conf
            sudo chmod 600 /etc/wireguard/${WG_IFACE}.conf
            rm -f /tmp/wg0-new.conf
            sudo wg-quick down ${WG_IFACE} 2>/dev/null || true
            sudo wg-quick up   ${WG_IFACE}
            sudo systemctl enable wg-quick@${WG_IFACE}
        "

        apply_hosts_remote "$org"

        ok "[$org] WireGuard UP (${N_WG_IP[$org]}) @ ${N_LAN_IP[$org]}"
    fi
}

apply_hosts_local() {
    sed -i '/# OPEKEPE-HLF mesh/,/^$/d' /etc/hosts 2>/dev/null || true
    {
        echo ""
        generate_hosts_fragment
        echo ""
    } >> /etc/hosts
    ok "[local] /etc/hosts ενημερώθηκε"
}

apply_hosts_remote() {
    local org="$1"
    local frag
    frag=$(generate_hosts_fragment)
    _ssh_run "$org" "
        sudo sed -i '/# OPEKEPE-HLF mesh/,/^$/d' /etc/hosts 2>/dev/null || true
        printf '\n%s\n\n' '$frag' | sudo tee -a /etc/hosts > /dev/null
    "
}

# ── Main ─────────────────────────────────────────────────────────────────────

step "Δημιουργία WireGuard configs (full mesh)"

# Βρες ποιο org τρέχει τοπικά (OPEKEPE = orchestrator)
LOCAL_ORG=$(hostname -s 2>/dev/null | grep -oE 'opekepe|aade|regional|ministry|bank|euobserver' || echo "opekepe")
warn "Τοπικό org (orchestrator): ${LOCAL_ORG^^}"
warn "Αν δεν είναι σωστό, ορίσε: LOCAL_ORG=<org> sudo $0 ..."
LOCAL_ORG="${LOCAL_ORG:-opekepe}"

for org in "${ORGS[@]}"; do
    conf=$(generate_conf "$org")
    ok "Config δημιουργήθηκε: $conf"

    if [[ "$org" == "$LOCAL_ORG" ]]; then
        step "[$org] Εφαρμογή τοπικά"
        apply_conf "$org" "$conf" "true"
    else
        step "[$org] Αποστολή + εφαρμογή → ${N_LAN_IP[$org]}"
        apply_conf "$org" "$conf" "false"
    fi
done

# ── DuckDNS initial update ────────────────────────────────────────────────────
step "Εκκίνηση DuckDNS timer (initial update)"
systemctl start wg-ddns.timer 2>/dev/null && ok "wg-ddns.timer started" || \
    warn "wg-ddns.timer δεν εκκινήθηκε τοπικά (run setup-node.sh)"

# Σε remote machines
for org in "${ORGS[@]}"; do
    [[ "$org" == "$LOCAL_ORG" ]] && continue
    _reachable "$org" 2>/dev/null || continue
    _ssh_run "$org" "sudo systemctl start wg-ddns.timer 2>/dev/null || true" || true
done

# ── Test connectivity ─────────────────────────────────────────────────────────
step "Test WireGuard mesh connectivity (ping)"
sleep 4  # WireGuard handshake takes ~1-2s per peer

PASSED=() FAILED=()
for org in "${ORGS[@]}"; do
    [[ "$org" == "$LOCAL_ORG" ]] && continue
    wg_ip="${N_WG_IP[$org]}"
    if ping -c 2 -W 3 "$wg_ip" &>/dev/null; then
        ok "$org (${wg_ip}) ✓"
        PASSED+=("$org")
    else
        warn "$org (${wg_ip}) — no response"
        FAILED+=("$org")
    fi
done

echo ""
if [[ ${#FAILED[@]} -eq 0 ]]; then
    ok "Full mesh UP — όλοι οι ${#PASSED[@]} peers επικοινωνούν"
else
    warn "Δεν απαντούν: ${FAILED[*]}"
    warn "Debug:"
    warn "  wg show ${WG_IFACE}"
    warn "  journalctl -u wg-quick@${WG_IFACE} -n 30"
    warn "  Βεβαιώσου port forwarding: UDP ${N_WG_PORT[$LOCAL_ORG]} → ${N_LAN_IP[$LOCAL_ORG]:-LOCAL}"
fi

echo ""
ok "Επόμενο βήμα: ./deploy/ship/build-and-ship.sh push"

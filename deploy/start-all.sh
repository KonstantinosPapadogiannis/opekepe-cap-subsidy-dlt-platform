#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# OPEKEPE-HLF — Master start script
# Εκκινεί ΟΛΑ τα LXC containers με τη σωστή σειρά
#
# Χρήση:
#   sudo ./start-all.sh           # 26GB laptop
#   sudo ./start-all.sh --lite    # 15GB (συνεργάτης) — OPEKEPE_RAM_PROFILE=lite
#   sudo ./start-all.sh --status  # μόνο status χωρίς εκκίνηση
#
# Σειρά εκκίνησης:
#   1. lxc-opekepe (peer + orderer + CA + CouchDB + backend)  ← orderer leader
#   2. lxc-aade    (peer + orderer + CA + CouchDB + backend)
#   3. lxc-regional(peer + orderer + CA + CouchDB + backend)
#   4. lxc-ministry(peer + orderer + CA + CouchDB + backend)
#   5. lxc-bank    (peer + CA + CouchDB + backend)
#   6. lxc-euobserver (peer + CA + CouchDB — read only)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/lib/colors.sh"
source "$SCRIPT_DIR/lib/config.sh"
require_root

# ─── Args ─────────────────────────────────────────────────────────────────────
STATUS_ONLY=false
for arg in "$@"; do
    case "$arg" in
        --lite)   RAM_PROFILE=lite; export OPEKEPE_RAM_PROFILE=lite ;;
        --status) STATUS_ONLY=true ;;
    esac
done

# ─── RAM profile info ──────────────────────────────────────────────────────────
if [[ "$RAM_PROFILE" == "lite" ]]; then
    warn "RAM Profile: LITE (για 15GB RAM — συνεργάτης)"
    info "Peer: 512MB | CouchDB: 256MB | CA: 128MB | Orderer: 256MB"
    info "Σύνολο εκτίμηση: ~6-7GB RAM (6 containers × ~1GB)"
else
    info "RAM Profile: FULL (για 26GB RAM — laptop)"
    info "Peer: 1GB | CouchDB: 512MB | CA: 256MB | Orderer: 512MB"
    info "Σύνολο εκτίμηση: ~13-14GB RAM (6 containers × ~2.3GB)"
fi

# ─── Status function ───────────────────────────────────────────────────────────
show_status() {
    echo ""
    step "Status — LXC Containers"
    printf "%-20s %-15s %-12s %-20s\n" "Container" "IP" "LXC State" "Backend"
    printf "%-20s %-15s %-12s %-20s\n" "---------" "--" "---------" "-------"

    for container in lxc-opekepe lxc-aade lxc-regional lxc-ministry lxc-bank lxc-euobserver; do
        ip="${CONTAINER_IP[$container]}"
        org="${container/lxc-/}"

        lxc_state="stopped"
        if lxc-ls --running 2>/dev/null | grep -q "$container"; then
            lxc_state="${GREEN}running${NC}"
        else
            lxc_state="${RED}stopped${NC}"
        fi

        # Backend health (αν τρέχει)
        backend_status="-"
        if [[ -v "BACKEND_PORT[$container]" ]]; then
            port="${BACKEND_PORT[$container]}"
            if curl -sf --max-time 2 "http://${ip}:${port}/health" &>/dev/null; then
                backend_status="${GREEN}healthy${NC}"
            else
                backend_status="${YELLOW}down${NC}"
            fi
        fi

        printf "%-20s %-15s " "$container" "$ip"
        echo -e "${lxc_state}        ${backend_status}"
    done

    echo ""
    step "WireGuard"
    if ip link show wg0 &>/dev/null; then
        echo -e "  wg0: ${GREEN}UP${NC} (${WG_LAPTOP_IP})"
        # Peer status
        if wg show wg0 latest-handshakes 2>/dev/null | grep -q "[0-9]"; then
            echo -e "  Oracle peer: ${GREEN}connected${NC}"
        else
            echo -e "  Oracle peer: ${YELLOW}no handshake yet${NC}"
        fi
    else
        echo -e "  wg0: ${RED}DOWN${NC}"
    fi
}

[[ "$STATUS_ONLY" == "true" ]] && { show_status; exit 0; }

# ─── Pre-flight checks ────────────────────────────────────────────────────────
step "Pre-flight checks"
require_cmd lxc-start
require_cmd lxc-attach
require_cmd wg

# LXC net bridge
if ! ip link show "${LXC_BRIDGE_NAME}" &>/dev/null; then
    warn "lxcbr0 bridge δεν βρέθηκε — εκκίνηση lxc-net"
    systemctl start lxc-net || die "lxc-net απέτυχε — τρέξε πρώτα ./lxc-setup/01-install-lxc.sh"
fi

# ─── Εκκίνηση containers ──────────────────────────────────────────────────────
ORDERED=(lxc-opekepe lxc-aade lxc-regional lxc-ministry lxc-bank lxc-euobserver)

step "Εκκίνηση LXC containers"
for container in "${ORDERED[@]}"; do
    if check_lxc_running "$container"; then
        info "$container ήδη τρέχει"
    else
        echo -n "  Εκκίνηση $container ... "
        lxc-start -n "$container" 2>/dev/null && echo -e "${GREEN}OK${NC}" || \
            echo -e "${RED}FAIL${NC}"
    fi
done

step "Αναμονή για boot όλων των containers"
for container in "${ORDERED[@]}"; do
    wait_for_container "$container" 2>/dev/null || warn "$container timeout"
done

# ─── Εκτέλεση start.sh μέσα σε κάθε container ───────────────────────────────
LITE_FLAG=""
[[ "$RAM_PROFILE" == "lite" ]] && LITE_FLAG="--lite"

run_in_container() {
    local container="$1"
    local org="${container/lxc-/}"
    local start_script="/opt/opekepe-hlf/deploy/${org}/start.sh"

    step "[$container] Εκκίνηση Fabric services"
    if lxc-attach -n "$container" -- test -f "$start_script" 2>/dev/null; then
        lxc-attach -n "$container" -- bash "$start_script" $LITE_FLAG
    else
        warn "[$container] $start_script δεν βρέθηκε — το deploy dir δεν έχει γίνει rsync"
        warn "  Τρέξε: sudo ./lib/distribute-crypto.sh"
    fi
}

for container in "${ORDERED[@]}"; do
    if check_lxc_running "$container"; then
        run_in_container "$container" &
    fi
done

# OPEKEPE πρέπει να είναι έτοιμο πρώτο (orderer leader)
# Περιμένουμε OPEKEPE backend να είναι healthy
step "Αναμονή για OPEKEPE backend"
OPEKEPE_IP="${CONTAINER_IP[lxc-opekepe]}"
OPEKEPE_PORT="${BACKEND_PORT[lxc-opekepe]}"
max_wait=120
i=0
echo -n "  Αναμονή "
while ! curl -sf --max-time 2 "http://${OPEKEPE_IP}:${OPEKEPE_PORT}/health" &>/dev/null; do
    echo -n "."
    i=$((i+2))
    [[ $i -ge $max_wait ]] && echo "" && warn "OPEKEPE backend timeout — συνέχεια..." && break
    sleep 2
done
echo ""
curl -sf --max-time 2 "http://${OPEKEPE_IP}:${OPEKEPE_PORT}/health" &>/dev/null && \
    success "OPEKEPE backend healthy!" || warn "OPEKEPE backend δεν απαντά"

# Περίμενε τα υπόλοιπα background processes
wait 2>/dev/null || true

# ─── Final status ─────────────────────────────────────────────────────────────
show_status

echo ""
success "OPEKEPE-HLF network εκκινήθηκε!"
echo ""
info "Χρήσιμες εντολές:"
echo "  Status:          sudo ./start-all.sh --status"
echo "  Stop all:        sudo ./stop-all.sh"
echo "  OPEKEPE portal:  http://10.0.1.1/ (intranet)"
echo "  OPEKEPE API:     http://10.0.1.1:8090/health"
echo "  Farmer portal:   https://${ORACLE_DOMAIN}/ (Oracle VM)"
echo ""
if [[ "$RAM_PROFILE" == "lite" ]]; then
    warn "LITE MODE: Αν κολλήσει κάποιο container, μείωσε περαιτέρω με:"
    echo "  OPEKEPE_RAM_PROFILE=lite PEER_MEM_LIMIT=256m sudo ./start-all.sh --lite"
fi

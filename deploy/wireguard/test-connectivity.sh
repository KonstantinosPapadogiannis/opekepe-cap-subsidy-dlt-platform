#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Test WireGuard connectivity: laptop → Oracle και Oracle → LXC
# Τρέξε από το laptop host (ΟΧΙ μέσα σε container)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/../lib/colors.sh"
source "$SCRIPT_DIR/../lib/config.sh"

ping_test() {
    local label="$1"
    local ip="$2"
    local count="${3:-3}"
    echo -n "  Ping $label ($ip): "
    if ping -c "$count" -W 2 "$ip" &>/dev/null; then
        echo -e "${GREEN}OK${NC}"
        return 0
    else
        echo -e "${RED}FAIL${NC}"
        return 1
    fi
}

step "Test 1: WireGuard interface"
if ip addr show wg0 &>/dev/null; then
    success "wg0 interface υπάρχει"
    ip addr show wg0 | grep "inet "
else
    die "wg0 interface δεν βρέθηκε — τρέξε πρώτα ./setup-laptop.sh"
fi

step "Test 2: Ping Oracle VM (μέσω WireGuard)"
ping_test "Oracle WG IP" "${WG_ORACLE_IP}" || \
    warn "Ο tunnel δεν λειτουργεί ακόμα — ίσως το Oracle VM δεν έχει ξεκινήσει"

step "Test 3: Ping LXC containers (από laptop)"
for name in lxc-opekepe lxc-aade lxc-regional lxc-ministry lxc-bank lxc-euobserver; do
    ip="${CONTAINER_IP[$name]}"
    ping_test "$name" "$ip"
done

step "Test 4: OPEKEPE backend health (αν τρέχει)"
OPEKEPE_IP="${CONTAINER_IP[lxc-opekepe]}"
OPEKEPE_PORT="${BACKEND_PORT[lxc-opekepe]}"
echo -n "  HTTP GET http://${OPEKEPE_IP}:${OPEKEPE_PORT}/health: "
if curl -sf --max-time 3 "http://${OPEKEPE_IP}:${OPEKEPE_PORT}/health" &>/dev/null; then
    echo -e "${GREEN}OK${NC}"
else
    echo -e "${YELLOW}SKIP (backend δεν τρέχει ακόμα)${NC}"
fi

step "Test 5: WireGuard peers"
wg show wg0 2>/dev/null || warn "wg0 δεν τρέχει"

step "Αποτελέσματα"
success "Connectivity test ολοκληρώθηκε"
info "Αν το Oracle VM δεν απαντά: ελέγξε ότι έχεις τρέξει setup-oracle.sh και έχεις ανοίξει UDP:${WG_PORT} στο Oracle Security List"

#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# OPEKEPE-HLF — Master stop script
# Σταματά ΟΛΑ τα services και containers
#
# Χρήση: sudo ./stop-all.sh [--destroy]
#   --destroy: διαγράφει Docker volumes (ΠΡΟΣΟΧΗ: χάνει blockchain data)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/lib/colors.sh"
source "$SCRIPT_DIR/lib/config.sh"
require_root

DESTROY=false
[[ "${1:-}" == "--destroy" ]] && DESTROY=true

if [[ "$DESTROY" == "true" ]]; then
    warn "DESTROY MODE: Θα διαγραφούν Docker volumes (blockchain data)"
    echo -n "  Είσαι σίγουρος; (yes/no): "
    read -r confirm
    [[ "$confirm" == "yes" ]] || die "Ακυρώθηκε"
fi

ORDERED=(lxc-euobserver lxc-bank lxc-ministry lxc-regional lxc-aade lxc-opekepe)

step "Διακοπή services μέσα σε κάθε container"
for container in "${ORDERED[@]}"; do
    if check_lxc_running "$container"; then
        org="${container/lxc-/}"
        step "[$container] Διακοπή"
        lxc-attach -n "$container" -- bash -c "
            systemctl stop ${org}-backend 2>/dev/null || true
            systemctl stop nginx 2>/dev/null || true
            cd /opt/opekepe-hlf 2>/dev/null && \
                docker compose -f deploy/${org}/docker-compose.yml down $([ '$DESTROY' == 'true' ] && echo '-v' || echo '') 2>/dev/null || true
        " 2>/dev/null || warn "[$container] Σφάλμα κατά τη διακοπή"
        success "[$container] Stopped"
    fi
done

step "Διακοπή LXC containers"
for container in "${ORDERED[@]}"; do
    if check_lxc_running "$container"; then
        echo -n "  Stopping $container ... "
        lxc-stop -n "$container" -t 10 2>/dev/null && \
            echo -e "${GREEN}OK${NC}" || echo -e "${YELLOW}force${NC}"
    fi
done

step "Status"
lxc-ls -f 2>/dev/null || true

success "OPEKEPE-HLF network σταμάτησε."
[[ "$DESTROY" == "true" ]] && warn "Blockchain data διαγράφηκε (volumes removed)"

#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# OPEKEPE — Start script
# Εκτελείται ΜΕΣΑ στο lxc-opekepe container
# Εκκινεί: Docker services (peer+CouchDB+CA+orderer) → Go backend → Nginx
#
# Χρήση: sudo ./start.sh [--lite]   (--lite για 15GB RAM)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASE_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

source "$BASE_DIR/deploy/lib/colors.sh"
source "$BASE_DIR/deploy/lib/config.sh"
source "$BASE_DIR/deploy/lib/fabric-common.sh"

# RAM profile από arg ή env
if [[ "${1:-}" == "--lite" ]]; then
    RAM_PROFILE="lite"
    export OPEKEPE_RAM_PROFILE=lite
fi

if [[ "$RAM_PROFILE" == "lite" ]]; then
    info "RAM Profile: LITE (15GB) — reduced memory limits"
    export PEER_MEM_LIMIT="512m"
    export COUCHDB_MEM_LIMIT="256m"
    export CA_MEM_LIMIT="128m"
    export ORDERER_MEM_LIMIT="256m"
else
    info "RAM Profile: FULL (26GB)"
    export PEER_MEM_LIMIT="1g"
    export COUCHDB_MEM_LIMIT="512m"
    export CA_MEM_LIMIT="256m"
    export ORDERER_MEM_LIMIT="512m"
fi

COMPOSE_FILE="$SCRIPT_DIR/docker-compose.yml"
ORG="opekepe"
ORG_IP="10.0.1.1"
BACKEND_PORT_LOCAL=8090

step "OPEKEPE — Εκκίνηση Fabric services"

# ─── 1. Docker services ────────────────────────────────────────────────────────
step "Εκκίνηση CA"
docker compose -f "$COMPOSE_FILE" up -d ca.opekepe
wait_docker_healthy "ca.opekepe"

step "Εκκίνηση CouchDB"
docker compose -f "$COMPOSE_FILE" up -d couchdb.opekepe
wait_docker_healthy "couchdb.opekepe"

step "Εκκίνηση Peer"
docker compose -f "$COMPOSE_FILE" up -d peer0.opekepe
wait_docker_healthy "peer0.opekepe"

step "Εκκίνηση Orderer"
docker compose -f "$COMPOSE_FILE" up -d orderer0.opekepe
wait_docker_healthy "orderer0.opekepe"

# ─── 2. Log directories ────────────────────────────────────────────────────────
mkdir -p /var/log/opekepe

# ─── 3. Nginx intranet portal ─────────────────────────────────────────────────
step "Εκκίνηση Nginx (intranet portal)"
cp "$SCRIPT_DIR/nginx.conf" /etc/nginx/sites-available/opekepe
ln -sf /etc/nginx/sites-available/opekepe /etc/nginx/sites-enabled/opekepe
rm -f /etc/nginx/sites-enabled/default
nginx -t && systemctl restart nginx && systemctl enable nginx
success "Nginx OK — http://${ORG_IP}/"

# ─── 4. Go Backend ─────────────────────────────────────────────────────────────
step "Εκκίνηση OPEKEPE backend (systemd)"
BACKEND_BIN="/opt/opekepe-hlf/bin/opekepe-backend"
if [[ ! -f "$BACKEND_BIN" ]]; then
    warn "Backend binary δεν βρέθηκε: $BACKEND_BIN"
    warn "Build: cd backends/opekepe && go build -o ../bin/opekepe-backend ."
else
    cp "$SCRIPT_DIR/opekepe-backend.service" /etc/systemd/system/
    systemctl daemon-reload
    systemctl enable opekepe-backend
    systemctl restart opekepe-backend
    sleep 3
    if systemctl is-active --quiet opekepe-backend; then
        success "Backend running → http://${ORG_IP}:${BACKEND_PORT_LOCAL}/health"
    else
        warn "Backend δεν ξεκίνησε — δες: journalctl -u opekepe-backend -n 50"
    fi
fi

# ─── 5. Status ─────────────────────────────────────────────────────────────────
step "Status ελέγχος"
echo ""
echo -e "  ${BOLD}Docker services:${NC}"
docker compose -f "$COMPOSE_FILE" ps

echo ""
echo -e "  ${BOLD}Systemd services:${NC}"
systemctl is-active opekepe-backend && \
    echo -e "  opekepe-backend: ${GREEN}active${NC}" || \
    echo -e "  opekepe-backend: ${RED}inactive${NC}"
systemctl is-active nginx && \
    echo -e "  nginx:           ${GREEN}active${NC}" || \
    echo -e "  nginx:           ${RED}inactive${NC}"

echo ""
echo -e "  ${BOLD}Network:${NC}"
echo "  Peer:    ${ORG_IP}:7051 (Fabric gRPC — internal only)"
echo "  Backend: ${ORG_IP}:${BACKEND_PORT_LOCAL} (REST API — WireGuard accessible)"
echo "  Portal:  http://${ORG_IP}/ (Nginx intranet)"

echo ""
success "OPEKEPE container ready!"

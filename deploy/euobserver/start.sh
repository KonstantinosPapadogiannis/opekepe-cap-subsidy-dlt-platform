#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASE_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
source "$BASE_DIR/deploy/lib/colors.sh"
source "$BASE_DIR/deploy/lib/config.sh"
source "$BASE_DIR/deploy/lib/fabric-common.sh"

[[ "${1:-}" == "--lite" ]] && RAM_PROFILE=lite && export OPEKEPE_RAM_PROFILE=lite
if [[ "$RAM_PROFILE" == "lite" ]]; then
    export PEER_MEM_LIMIT="512m" COUCHDB_MEM_LIMIT="256m" CA_MEM_LIMIT="128m" ORDERER_MEM_LIMIT="256m"
else
    export PEER_MEM_LIMIT="1g" COUCHDB_MEM_LIMIT="512m" CA_MEM_LIMIT="256m" ORDERER_MEM_LIMIT="512m"
fi

ORG="euobserver"
ORG_IP="10.0.6.1"
BACKEND_PORT_LOCAL=0
HAS_ORDERER=false
HAS_BACKEND=false
COMPOSE_FILE="$SCRIPT_DIR/docker-compose.yml"
step "${ORG^^} — Εκκίνηση Fabric services"
docker compose -f "$COMPOSE_FILE" up -d "ca.${ORG}"
wait_docker_healthy "ca.${ORG}"
docker compose -f "$COMPOSE_FILE" up -d "couchdb.${ORG}"
wait_docker_healthy "couchdb.${ORG}"
docker compose -f "$COMPOSE_FILE" up -d "peer0.${ORG}"
wait_docker_healthy "peer0.${ORG}"
if [[ "$HAS_ORDERER" == "true" ]]; then
    docker compose -f "$COMPOSE_FILE" up -d "orderer0.${ORG}"
    wait_docker_healthy "orderer0.${ORG}"
fi
mkdir -p /var/log/opekepe
step "Nginx"
cp "$SCRIPT_DIR/nginx.conf" "/etc/nginx/sites-available/${ORG}"
ln -sf "/etc/nginx/sites-available/${ORG}" "/etc/nginx/sites-enabled/${ORG}"
rm -f /etc/nginx/sites-enabled/default
nginx -t && systemctl restart nginx && systemctl enable nginx
success "Nginx OK → http://${ORG_IP}/"
if [[ "$HAS_BACKEND" == "true" ]]; then
    BACKEND_BIN="/opt/opekepe-hlf/bin/${ORG}-backend"
    if [[ -f "$BACKEND_BIN" ]]; then
        cp "$SCRIPT_DIR/${ORG}-backend.service" /etc/systemd/system/
        systemctl daemon-reload
        systemctl enable "${ORG}-backend"
        systemctl restart "${ORG}-backend"
        sleep 3
        systemctl is-active --quiet "${ORG}-backend" && \
            success "Backend → http://${ORG_IP}:${BACKEND_PORT_LOCAL}/health" || \
            warn "Backend inactive — journalctl -u ${ORG}-backend"
    else
        warn "Backend binary not found: $BACKEND_BIN"
    fi
fi
step "Status"
docker compose -f "$COMPOSE_FILE" ps
success "${ORG^^} container ready!"

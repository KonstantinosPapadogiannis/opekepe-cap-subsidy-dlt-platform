#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Δημιουργεί τα αρχεία deploy για ένα org από template
# Χρήση: ./gen-org.sh <org> <ip> <port> <msp_id> [has_orderer=true|false]
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

ORG="${1:?Χρειάζεται org name (π.χ. aade)}"
IP="${2:?Χρειάζεται IP (π.χ. 10.0.2.1)}"
PORT="${3:?Χρειάζεται backend port (π.χ. 8091)}"
MSP_ID="${4:?Χρειάζεται MSP ID (π.χ. AAADEMSP)}"
HAS_ORDERER="${5:-false}"
HAS_BACKEND="${6:-true}"

OUT_DIR="${DEPLOY_DIR}/${ORG}"
mkdir -p "$OUT_DIR"

# ─── docker-compose.yml ────────────────────────────────────────────────────────
ORDERER_SECTION=""
if [[ "$HAS_ORDERER" == "true" ]]; then
ORDERER_SECTION="
  orderer0.${ORG}:
    image: hyperledger/fabric-orderer:3.0.0
    container_name: orderer0.${ORG}
    restart: unless-stopped
    environment:
      - FABRIC_LOGGING_SPEC=INFO
      - ORDERER_GENERAL_LISTENADDRESS=0.0.0.0
      - ORDERER_GENERAL_LISTENPORT=7050
      - ORDERER_GENERAL_LOCALMSPID=${MSP_ID}
      - ORDERER_GENERAL_LOCALMSPDIR=/var/hyperledger/orderer/msp
      - ORDERER_GENERAL_TLS_ENABLED=true
      - ORDERER_GENERAL_TLS_PRIVATEKEY=/var/hyperledger/orderer/tls/server.key
      - ORDERER_GENERAL_TLS_CERTIFICATE=/var/hyperledger/orderer/tls/server.crt
      - ORDERER_GENERAL_TLS_ROOTCAS=[/var/hyperledger/orderer/tls/ca.crt]
      - ORDERER_GENERAL_BOOTSTRAPMETHOD=none
      - ORDERER_CHANNELPARTICIPATION_ENABLED=true
      - ORDERER_ADMIN_TLS_ENABLED=true
      - ORDERER_ADMIN_TLS_CERTIFICATE=/var/hyperledger/orderer/tls/server.crt
      - ORDERER_ADMIN_TLS_PRIVATEKEY=/var/hyperledger/orderer/tls/server.key
      - ORDERER_ADMIN_TLS_ROOTCAS=[/var/hyperledger/orderer/tls/ca.crt]
      - ORDERER_ADMIN_TLS_CLIENTROOTCAS=[/var/hyperledger/orderer/tls/ca.crt]
      - ORDERER_ADMIN_LISTENADDRESS=0.0.0.0:7053
      - ORDERER_OPERATIONS_LISTENADDRESS=0.0.0.0:9444
    ports:
      - \"7050:7050\"
      - \"7053:7053\"
      - \"9444:9444\"
    volumes:
      - /opt/opekepe-hlf/organizations/${ORG}MSP/orderers/orderer0.${ORG}/msp:/var/hyperledger/orderer/msp:ro
      - /opt/opekepe-hlf/organizations/${ORG}MSP/orderers/orderer0.${ORG}/tls:/var/hyperledger/orderer/tls:ro
      - orderer0-${ORG}-data:/var/hyperledger/production/orderer
    mem_limit: \${ORDERER_MEM_LIMIT:-512m}
    networks:
      - ${ORG}-fabric"
fi

cat > "${OUT_DIR}/docker-compose.yml" <<EOF
version: '3.8'

# ─── ${ORG^^} LXC Container — Docker Compose ─────────────────────────────────
# Τρέχει μέσα στο lxc-${ORG} (IP: ${IP})

networks:
  ${ORG}-fabric:
    name: ${ORG}-fabric
    driver: bridge

volumes:
  peer0-${ORG}-data:
  couchdb-${ORG}-data:
  ca-${ORG}-data:
$([ "$HAS_ORDERER" == "true" ] && echo "  orderer0-${ORG}-data:")

services:

  ca.${ORG}:
    image: hyperledger/fabric-ca:1.5.12
    container_name: ca.${ORG}
    restart: unless-stopped
    environment:
      - FABRIC_CA_HOME=/etc/hyperledger/fabric-ca-server
      - FABRIC_CA_SERVER_CA_NAME=ca.${ORG}
      - FABRIC_CA_SERVER_TLS_ENABLED=true
      - FABRIC_CA_SERVER_PORT=7054
    ports:
      - "7054:7054"
    volumes:
      - ca-${ORG}-data:/etc/hyperledger/fabric-ca-server
      - /opt/opekepe-hlf/organizations/${ORG}MSP/ca:/etc/hyperledger/fabric-ca-server/msp:ro
    mem_limit: \${CA_MEM_LIMIT:-256m}
    networks:
      - ${ORG}-fabric
    healthcheck:
      test: ["CMD-SHELL", "curl -sk https://localhost:7054/cainfo || exit 1"]
      interval: 15s
      timeout: 10s
      retries: 5

  couchdb.${ORG}:
    image: couchdb:3.3
    container_name: couchdb.${ORG}
    restart: unless-stopped
    environment:
      - COUCHDB_USER=admin
      - COUCHDB_PASSWORD=adminpw
    ports:
      - "5984:5984"
    volumes:
      - couchdb-${ORG}-data:/opt/couchdb/data
    mem_limit: \${COUCHDB_MEM_LIMIT:-512m}
    networks:
      - ${ORG}-fabric
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:5984/_up"]
      interval: 10s
      timeout: 5s
      retries: 5

  peer0.${ORG}:
    image: hyperledger/fabric-peer:3.0.0
    container_name: peer0.${ORG}
    restart: unless-stopped
    environment:
      - CORE_VM_ENDPOINT=unix:///host/var/run/docker.sock
      - CORE_VM_DOCKER_HOSTCONFIG_NETWORKMODE=${ORG}-fabric
      - FABRIC_LOGGING_SPEC=INFO
      - CORE_PEER_TLS_ENABLED=true
      - CORE_PEER_GOSSIP_USELEADERELECTION=true
      - CORE_PEER_GOSSIP_ORGLEADER=false
      - CORE_PEER_TLS_CERT_FILE=/etc/hyperledger/fabric/tls/server.crt
      - CORE_PEER_TLS_KEY_FILE=/etc/hyperledger/fabric/tls/server.key
      - CORE_PEER_TLS_ROOTCERT_FILE=/etc/hyperledger/fabric/tls/ca.crt
      - CORE_PEER_ID=peer0.${ORG}
      - CORE_PEER_ADDRESS=${IP}:7051
      - CORE_PEER_LISTENADDRESS=0.0.0.0:7051
      - CORE_PEER_CHAINCODEADDRESS=${IP}:7052
      - CORE_PEER_CHAINCODELISTENADDRESS=0.0.0.0:7052
      - CORE_PEER_GOSSIP_BOOTSTRAP=10.0.1.1:7051
      - CORE_PEER_GOSSIP_EXTERNALENDPOINT=${IP}:7051
      - CORE_PEER_LOCALMSPID=${MSP_ID}
      - CORE_PEER_MSPCONFIGPATH=/etc/hyperledger/fabric/msp
      - CORE_LEDGER_STATE_STATEDATABASE=CouchDB
      - CORE_LEDGER_STATE_COUCHDBCONFIG_COUCHDBADDRESS=couchdb.${ORG}:5984
      - CORE_LEDGER_STATE_COUCHDBCONFIG_USERNAME=admin
      - CORE_LEDGER_STATE_COUCHDBCONFIG_PASSWORD=adminpw
      - CORE_OPERATIONS_LISTENADDRESS=0.0.0.0:9443
    depends_on:
      couchdb.${ORG}:
        condition: service_healthy
    ports:
      - "7051:7051"
      - "7052:7052"
      - "9443:9443"
    volumes:
      - /var/run/docker.sock:/host/var/run/docker.sock
      - /opt/opekepe-hlf/organizations/${ORG}MSP/peers/peer0.${ORG}/msp:/etc/hyperledger/fabric/msp:ro
      - /opt/opekepe-hlf/organizations/${ORG}MSP/peers/peer0.${ORG}/tls:/etc/hyperledger/fabric/tls:ro
      - peer0-${ORG}-data:/var/hyperledger/production
    mem_limit: \${PEER_MEM_LIMIT:-1g}
    networks:
      - ${ORG}-fabric
    healthcheck:
      test: ["CMD", "peer", "node", "status"]
      interval: 15s
      timeout: 10s
      retries: 8
${ORDERER_SECTION}
EOF

# ─── nginx.conf ────────────────────────────────────────────────────────────────
BACKEND_PROXY=""
if [[ "$HAS_BACKEND" == "true" ]]; then
BACKEND_PROXY="
    location /api/ {
        proxy_pass http://127.0.0.1:${PORT};
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_read_timeout 60s;
    }
    location /health {
        proxy_pass http://127.0.0.1:${PORT}/health;
    }"
fi

cat > "${OUT_DIR}/nginx.conf" <<EOF
server {
    listen ${IP}:80;
    server_name ${ORG}.intranet _;

    root /opt/opekepe-hlf/portals/${ORG}-portal/dist;
    index index.html;

    location / {
        try_files \$uri \$uri/ /index.html;
    }
${BACKEND_PROXY}
    location ~* \\.(js|css|png|jpg|svg|ico|woff2?)\$ {
        expires 7d;
        add_header Cache-Control "public, immutable";
    }

    add_header X-Frame-Options SAMEORIGIN;
    add_header X-Content-Type-Options nosniff;

    access_log /var/log/opekepe/nginx-${ORG}-access.log;
    error_log  /var/log/opekepe/nginx-${ORG}-error.log warn;
}
EOF

# ─── systemd service ───────────────────────────────────────────────────────────
if [[ "$HAS_BACKEND" == "true" ]]; then
cat > "${OUT_DIR}/${ORG}-backend.service" <<EOF
[Unit]
Description=${ORG^^} Fabric Backend
After=network.target docker.service
Requires=docker.service

[Service]
Type=simple
User=root
WorkingDirectory=/opt/opekepe-hlf
Environment=FABRIC_GATEWAY_PEER_ENDPOINT=${IP}:7051
Environment=FABRIC_GATEWAY_PEER_TLS_CERT=/opt/opekepe-hlf/organizations/${ORG}MSP/peers/peer0.${ORG}/tls/ca.crt
Environment=FABRIC_MSP_ID=${MSP_ID}
Environment=FABRIC_CHANNEL_NAME=subsidychannel
Environment=API_PORT=${PORT}
Environment=API_BIND=${IP}
Environment=LOG_LEVEL=info
Environment=BACKEND_ORG=${ORG}
Environment=FABRIC_IDENTITY_PATH=/opt/opekepe-hlf/organizations/${ORG}MSP/users/Admin@${ORG}/msp
ExecStart=/opt/opekepe-hlf/bin/${ORG}-backend
ExecReload=/bin/kill -HUP \$MAINPID
Restart=on-failure
RestartSec=5s
StartLimitInterval=60s
StartLimitBurst=3
StandardOutput=append:/var/log/opekepe/${ORG}-backend.log
StandardError=append:/var/log/opekepe/${ORG}-backend-error.log
MemoryLimit=512M

[Install]
WantedBy=multi-user.target
EOF
fi

# ─── start.sh ─────────────────────────────────────────────────────────────────
cat > "${OUT_DIR}/start.sh" <<'STARTEOF'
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

STARTEOF

# Append org-specific variables
cat >> "${OUT_DIR}/start.sh" <<EOF
ORG="${ORG}"
ORG_IP="${IP}"
BACKEND_PORT_LOCAL=${PORT}
HAS_ORDERER=${HAS_ORDERER}
HAS_BACKEND=${HAS_BACKEND}
EOF

cat >> "${OUT_DIR}/start.sh" <<'STARTEOF'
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
STARTEOF
chmod +x "${OUT_DIR}/start.sh"

echo "Generated: ${OUT_DIR}/"
ls -la "${OUT_DIR}/"

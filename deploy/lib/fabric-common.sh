#!/usr/bin/env bash
# Κοινές Fabric functions — sourced από όλα τα org start scripts

# Δημιουργεί το Docker compose override αρχείο ανά org με σωστά memory limits
generate_compose_override() {
    local org="$1"
    local mem_peer="$2"
    local mem_couchdb="$3"
    local mem_ca="$4"
    local out_file="/opt/opekepe-hlf/docker-compose.override.yml"

    cat > "$out_file" <<EOF
version: '3.8'
services:
  peer0.${org}:
    mem_limit: ${mem_peer}
  couchdb.${org}:
    mem_limit: ${mem_couchdb}
  ca.${org}:
    mem_limit: ${mem_ca}
EOF
}

# Περιμένει μέχρι ένα Docker container να είναι healthy
wait_docker_healthy() {
    local container="$1"
    local max="${2:-60}"
    local i=0
    echo -n "  Αναμονή για $container "
    while true; do
        local status
        status=$(docker inspect --format='{{.State.Health.Status}}' "$container" 2>/dev/null || echo "missing")
        case "$status" in
            healthy)  echo " ${GREEN}healthy${NC}"; return 0 ;;
            missing)  echo " ${YELLOW}(no healthcheck)${NC}"; return 0 ;;
            *)
                echo -n "."
                i=$((i+1))
                [[ $i -ge $max ]] && echo " ${RED}TIMEOUT${NC}" && return 1
                sleep 2
        esac
    done
}

# Ελέγχει αν ένα Docker service τρέχει
docker_running() {
    docker ps --format '{{.Names}}' | grep -q "^${1}$"
}

# Επαλήθευση Fabric peer connection
check_peer_connection() {
    local peer_addr="$1"
    local msp_path="$2"
    local channel="subsidychannel"
    FABRIC_CFG_PATH=/opt/opekepe-hlf \
    peer channel list \
        --orderer "" \
        --peerAddress "$peer_addr" \
        --tlsRootCertFiles "${msp_path}/tls/ca.crt" \
        &>/dev/null
}

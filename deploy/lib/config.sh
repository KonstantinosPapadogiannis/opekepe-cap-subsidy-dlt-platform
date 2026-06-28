#!/usr/bin/env bash
# Κεντρική διαμόρφωση — IP, ports, ονόματα containers
# Sourced από όλα τα deploy scripts

# ─── Containers ────────────────────────────────────────────────────────────────
declare -A CONTAINER_IP=(
    [lxc-opekepe]="10.0.1.1"
    [lxc-aade]="10.0.2.1"
    [lxc-regional]="10.0.3.1"
    [lxc-ministry]="10.0.4.1"
    [lxc-bank]="10.0.5.1"
    [lxc-euobserver]="10.0.6.1"
)

declare -A CONTAINER_ORG=(
    [lxc-opekepe]="opekepe"
    [lxc-aade]="aade"
    [lxc-regional]="regional"
    [lxc-ministry]="ministry"
    [lxc-bank]="bank"
    [lxc-euobserver]="euobserver"
)

# Backend API ports (LAN only)
declare -A BACKEND_PORT=(
    [lxc-opekepe]=8090
    [lxc-aade]=8091
    [lxc-regional]=8092
    [lxc-ministry]=8093
    [lxc-bank]=8094
)

# ─── Fabric ports ──────────────────────────────────────────────────────────────
PEER_PORT=7051
PEER_CHAINCODE_PORT=7052
ORDERER_PORT=7050
CA_PORT=7054
COUCHDB_PORT=5984

# ─── WireGuard ─────────────────────────────────────────────────────────────────
WG_LAPTOP_IP="10.99.0.2"
WG_ORACLE_IP="10.99.0.1"
WG_PORT=51820
WG_SUBNET="10.99.0.0/24"
LXC_BRIDGE="10.0.0.0/8"

# ─── LXC bridge ────────────────────────────────────────────────────────────────
LXC_BRIDGE_NAME="lxcbr0"
LXC_BRIDGE_IP="10.0.0.1"

# ─── Fabric versions ───────────────────────────────────────────────────────────
FABRIC_VERSION="3.0.0"
FABRIC_CA_VERSION="1.5.12"

# ─── Project paths ─────────────────────────────────────────────────────────────
# Αλλάξτε αυτά αν το project είναι σε διαφορετικό μονοπάτι
OPEKEPE_PROJECT="/opt/opekepe-hlf"
DEPLOY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$DEPLOY_DIR/.." && pwd)"

# ─── RAM profiles ──────────────────────────────────────────────────────────────
# laptop (26GB): FULL — peer 1GB, CouchDB 512MB, CA 256MB
# collaborator (15GB): LITE — peer 512MB, CouchDB 256MB, CA 128MB
# Ορίστε OPEKEPE_RAM_PROFILE=lite αν ο συνεργάτης κάνει git pull & τρέχει
RAM_PROFILE="${OPEKEPE_RAM_PROFILE:-full}"

if [[ "$RAM_PROFILE" == "lite" ]]; then
    PEER_MEM_LIMIT="512m"
    COUCHDB_MEM_LIMIT="256m"
    CA_MEM_LIMIT="128m"
    BACKEND_MEM_LIMIT="256m"
    PEER_JAVA_HEAP=""  # CouchDB Erlang heap
else
    PEER_MEM_LIMIT="1g"
    COUCHDB_MEM_LIMIT="512m"
    CA_MEM_LIMIT="256m"
    BACKEND_MEM_LIMIT="512m"
fi

# ─── Ubuntu image για LXC ─────────────────────────────────────────────────────
LXC_IMAGE="ubuntu:22.04"

# ─── Oracle VM ────────────────────────────────────────────────────────────────
ORACLE_PUBLIC_IP=""       # Συμπλήρωσε μετά τη δημιουργία VM
ORACLE_DOMAIN="farmers.opekepe.gr"  # ή IP για demo χωρίς domain
CERTBOT_EMAIL="ananaaa8888@gmail.com"

#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# build-and-ship.sh — Build per-org Docker images + distribute crypto
#
# Τρέχει ΑΠΟ ΤΟ OPEKEPE MACHINE (που έχει access σε όλα τα crypto materials).
# Για κάθε org:
#   1. Builds το Docker image (backend binary + ΜΟΝΟ τα δικά του certs)
#   2. Saves σε .tar.gz
#   3. Scp στο αντίστοιχο machine (μέσω LAN IP ή WireGuard)
#   4. Scp το αντίστοιχο deploy/ directory
#   5. Scp ΜΟΝΟ τα δικά του crypto materials
#
# Χρήση:
#   ./build-and-ship.sh                    # build + ship όλα (μέσω WireGuard 10.99.1.x)
#   ./build-and-ship.sh opekepe            # μόνο opekepe
#   ./build-and-ship.sh --build-only       # μόνο build, χωρίς ship
#   ./build-and-ship.sh --lan              # ship μέσω LAN IPs (πριν το WireGuard)
#
# Προϋποθέσεις:
#   - SSH access σε κάθε org machine
#   - SSH key: ~/.ssh/opekepe_deploy (ή set DEPLOY_SSH_KEY)
#   - Για --lan: ορίσε ORG_LAN_IP στο deploy/docker/lan-ips.env
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
NETWORK_DIR="$PROJECT_ROOT/network"

BOLD='\033[1m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; RED='\033[0;31m'; NC='\033[0m'
step()    { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }
ok()      { echo -e "${GREEN}[OK]${NC}    $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
die()     { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
info()    { echo -e "${BLUE}[INFO]${NC}  $*"; }

# ── Config ────────────────────────────────────────────────────────────────────
SSH_KEY="${DEPLOY_SSH_KEY:-$HOME/.ssh/opekepe_deploy}"
SSH_USER="${DEPLOY_SSH_USER:-ubuntu}"
REMOTE_DIR="/opt/opekepe-hlf"
BUILD_ONLY=false
USE_LAN=false
TARGET_ORG="${1:-all}"

[[ "$TARGET_ORG" == "--build-only" ]] && { BUILD_ONLY=true; TARGET_ORG="all"; }
[[ "$TARGET_ORG" == "--lan" ]] && { USE_LAN=true; TARGET_ORG="${2:-all}"; }

# WireGuard IPs ανά org machine (χρησιμοποιούνται για Docker configs)
declare -A ORG_WG_IP=(
    [opekepe]=10.99.1.1
    [aade]=10.99.1.2
    [regional]=10.99.1.3
    [ministry]=10.99.1.4
    [bank]=10.99.1.5
    [euobserver]=10.99.1.6
)

# LAN IPs — χρησιμοποιούνται για scp πριν το WireGuard
# Φόρτωσε από lan-ips.env αν υπάρχει, αλλιώς χρησιμοποίησε WireGuard IPs
declare -A ORG_LAN_IP=(
    [opekepe]="${LAN_OPEKEPE:-10.99.1.1}"
    [aade]="${LAN_AADE:-10.99.1.2}"
    [regional]="${LAN_REGIONAL:-10.99.1.3}"
    [ministry]="${LAN_MINISTRY:-10.99.1.4}"
    [bank]="${LAN_BANK:-10.99.1.5}"
    [euobserver]="${LAN_EUOBSERVER:-10.99.1.6}"
)

LAN_ENV="$SCRIPT_DIR/lan-ips.env"
if [[ -f "$LAN_ENV" ]]; then
    set -a; source "$LAN_ENV"; set +a
    ORG_LAN_IP=(
        [opekepe]="${LAN_OPEKEPE:-10.99.1.1}"
        [aade]="${LAN_AADE:-10.99.1.2}"
        [regional]="${LAN_REGIONAL:-10.99.1.3}"
        [ministry]="${LAN_MINISTRY:-10.99.1.4}"
        [bank]="${LAN_BANK:-10.99.1.5}"
        [euobserver]="${LAN_EUOBSERVER:-10.99.1.6}"
    )
    info "Φορτώθηκαν LAN IPs από $LAN_ENV"
fi

# Επίλεξε ποια IPs χρησιμοποιούμε για SSH/scp
get_ship_ip() {
    local org="$1"
    if [[ "$USE_LAN" == "true" ]]; then
        echo "${ORG_LAN_IP[$org]}"
    else
        echo "${ORG_WG_IP[$org]}"
    fi
}

# MSP directory names ανά org
declare -A ORG_MSP=(
    [opekepe]="opekepeMSP"
    [aade]="aaadeMSP"
    [regional]="regionalMSP"
    [ministry]="ministryMSP"
    [bank]="bankMSP"
    [euobserver]="euobserverMSP"
)

# Orgs με backend (euobserver δεν έχει)
declare -A HAS_BACKEND=(
    [opekepe]=true [aade]=true [regional]=true
    [ministry]=true [bank]=true [euobserver]=false
)

ORGS=(opekepe aade regional ministry bank euobserver)

# ── SSH helper ────────────────────────────────────────────────────────────────
ssh_cmd() {
    local ip="$1"; shift
    ssh -i "$SSH_KEY" -o StrictHostKeyChecking=no \
        -o ConnectTimeout=10 \
        "${SSH_USER}@${ip}" "$@"
}

scp_to() {
    local src="$1"
    local ip="$2"
    local dest="$3"
    scp -i "$SSH_KEY" -o StrictHostKeyChecking=no \
        -o ConnectTimeout=10 \
        -r "$src" "${SSH_USER}@${ip}:${dest}"
}

# ── Build image ───────────────────────────────────────────────────────────────
build_image() {
    local org="$1"
    [[ "${HAS_BACKEND[$org]}" == "false" ]] && { info "[$org] Χωρίς backend — παράλειψη build"; return 0; }

    step "[$org] Build Docker image: ${org}-backend:latest"
    docker build \
        --file "$SCRIPT_DIR/${org}/Dockerfile.backend" \
        --tag "${org}-backend:latest" \
        --label "org=${org}" \
        --label "built=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
        "$PROJECT_ROOT"

    ok "[$org] Image built: ${org}-backend:latest ($(docker image inspect ${org}-backend:latest --format='{{.Size}}' | numfmt --to=iec))"

    # Save σε tar για ship
    local tar_file="/tmp/${org}-backend.tar.gz"
    docker save "${org}-backend:latest" | gzip > "$tar_file"
    ok "[$org] Saved: $tar_file ($(du -sh $tar_file | cut -f1))"
}

# ── Ship to org machine ───────────────────────────────────────────────────────
ship_to_org() {
    local org="$1"
    local ip
    ip=$(get_ship_ip "$org")
    local msp="${ORG_MSP[$org]}"

    step "[$org] Shipping to ${ip} (${SSH_USER}@${ip})"

    # Test SSH connectivity
    if ! ssh_cmd "$ip" "echo ok" &>/dev/null; then
        warn "[$org] Δεν μπορώ να συνδεθώ στο ${ip} — παράλειψη"
        warn "  Βεβαιώσου ότι: WireGuard τρέχει + SSH key ${SSH_KEY} είναι σωστό"
        return 1
    fi

    # Δημιουργία remote directories
    ssh_cmd "$ip" "mkdir -p ${REMOTE_DIR}/deploy/docker/${org} ${REMOTE_DIR}/network/organizations"

    # 1. Deploy files (docker-compose, .env, Dockerfile)
    info "[$org] Αντιγραφή deploy files..."
    scp_to "$SCRIPT_DIR/${org}/" "$ip" "${REMOTE_DIR}/deploy/docker/"

    # 2. ΜΟΝΟ τα crypto materials αυτού του org
    info "[$org] Αντιγραφή crypto: ${msp} ΜΟΝΟ"
    scp_to "${NETWORK_DIR}/organizations/${msp}" "$ip" "${REMOTE_DIR}/network/organizations/"

    # Αν υπάρχει και capitalized version (π.χ. OpekepeMSP)
    local cap_msp
    cap_msp=$(ls "${NETWORK_DIR}/organizations/" | grep -i "^${org}MSP$" | grep -v "^${msp}$" || true)
    if [[ -n "$cap_msp" ]]; then
        scp_to "${NETWORK_DIR}/organizations/${cap_msp}" "$ip" "${REMOTE_DIR}/network/organizations/"
    fi

    # 3. Docker image (αν έχει backend)
    if [[ "${HAS_BACKEND[$org]}" == "true" ]]; then
        local tar_file="/tmp/${org}-backend.tar.gz"
        info "[$org] Μεταφορά Docker image ($(du -sh $tar_file | cut -f1))..."
        scp_to "$tar_file" "$ip" "/tmp/"
        ssh_cmd "$ip" "docker load < /tmp/${org}-backend.tar.gz && rm /tmp/${org}-backend.tar.gz"
        ok "[$org] Docker image loaded στο remote"
    fi

    # 4. Δημιουργία symlink crypto → deploy/docker/<org>/crypto
    ssh_cmd "$ip" "
        ln -sfn ${REMOTE_DIR}/network/organizations/${msp} \
            ${REMOTE_DIR}/deploy/docker/${org}/crypto 2>/dev/null || true
    "

    ok "[$org] Ship ολοκληρώθηκε → ${ip}"
}

# ── Main ──────────────────────────────────────────────────────────────────────
info "Project root: $PROJECT_ROOT"
info "SSH key: $SSH_KEY"
[[ -f "$SSH_KEY" ]] || warn "SSH key δεν βρέθηκε: $SSH_KEY — ship θα αποτύχει"

# Επιλογή orgs
if [[ "$TARGET_ORG" == "all" ]]; then
    BUILD_ORGS=("${ORGS[@]}")
else
    [[ -v "ORG_WG_IP[$TARGET_ORG]" ]] || die "Άγνωστο org: $TARGET_ORG"
    BUILD_ORGS=("$TARGET_ORG")
fi

step "Build phase"
for org in "${BUILD_ORGS[@]}"; do
    build_image "$org"
done

if [[ "$BUILD_ONLY" == "true" ]]; then
    ok "Build-only mode — παράλειψη ship"
    exit 0
fi

step "Ship phase"
FAILED=()
for org in "${BUILD_ORGS[@]}"; do
    ship_to_org "$org" || FAILED+=("$org")
done

echo ""
if [[ ${#FAILED[@]} -eq 0 ]]; then
    ok "Όλα τα orgs ενημερώθηκαν επιτυχώς!"
else
    warn "Απέτυχε: ${FAILED[*]}"
    warn "Τρέξε ξανά για τα συγκεκριμένα orgs αφού διορθώσεις το SSH/WireGuard"
fi

echo ""
info "Επόμενο βήμα σε κάθε org machine:"
echo "  cd ${REMOTE_DIR}/deploy/docker/<org>"
echo "  docker compose up -d"

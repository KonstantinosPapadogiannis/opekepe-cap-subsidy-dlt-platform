#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# build-and-ship.sh — Build per-org Docker images + distribute crypto
#
# Τρέχει ΑΠΟ ΤΟ OPEKEPE MACHINE (Lenovo) που έχει access σε όλα τα crypto.
# Για κάθε org (εκτός OPEKEPE — local):
#   1. Builds το Docker image (backend binary + ΜΟΝΟ τα δικά του certs)
#   2. Saves σε .tar.gz
#   3. Scp στο αντίστοιχο machine μέσω Tailscale IP
#   4. Scp το αντίστοιχο deploy/ directory
#   5. Scp ΜΟΝΟ τα δικά του crypto materials
#
# Χρήση:
#   ./build-and-ship.sh                    # build + ship όλα
#   ./build-and-ship.sh aade               # μόνο aade
#   ./build-and-ship.sh --build-only       # μόνο build, χωρίς ship
#
# Προϋποθέσεις:
#   - SSH access σε κάθε org machine (χωρίς password — ssh-copy-id πρώτα)
#   - SSH key: ~/.ssh/opekepe_deploy (ή set DEPLOY_SSH_KEY)
#   - tailscale-hosts.env με Tailscale IPs + SSH users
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
REMOTE_DIR="/opt/opekepe-hlf"
BUILD_ONLY=false
TARGET_ORG="${1:-all}"

[[ "$TARGET_ORG" == "--build-only" ]] && { BUILD_ONLY=true; TARGET_ORG="all"; }

# Φόρτωσε Tailscale IPs + SSH users
TS_ENV="$(cd "${SCRIPT_DIR}/../infra/tailscale" && pwd)/hosts.env"
[[ -f "$TS_ENV" ]] && { set -a; source "$TS_ENV"; set +a; }

declare -A ORG_TS_IP=(
    [opekepe]="${TS_OPEKEPE:-100.64.0.3}"
    [aade]="${TS_AADE:-100.64.0.4}"
    [regional]="${TS_REGIONAL:-100.64.0.2}"
    [ministry]="${TS_MINISTRY:-100.64.0.6}"
    [bank]="${TS_BANK:-100.64.0.5}"
    [euobserver]="${TS_EUOBSERVER:-100.64.0.1}"
)

declare -A ORG_SSH_USER=(
    [opekepe]="papadooo"
    [aade]="${SSH_USER_AADE:-papadooo}"
    [regional]="${SSH_USER_REGIONAL:-papadooo}"
    [ministry]="${SSH_USER_MINISTRY:-papadooo}"
    [bank]="${SSH_USER_BANK:-papadooo}"
    [euobserver]="${SSH_USER_EUOBSERVER:-papadooo}"
)

# MSP directory names
declare -A ORG_MSP=(
    [opekepe]="opekepeMSP"
    [aade]="aaadeMSP"
    [regional]="regionalMSP"
    [ministry]="ministryMSP"
    [bank]="bankMSP"
    [euobserver]="euobserverMSP"
)

declare -A HAS_BACKEND=(
    [opekepe]=true [aade]=true [regional]=true
    [ministry]=true [bank]=true [euobserver]=false
)

ORGS=(opekepe aade regional ministry bank euobserver)

# ── SSH helpers ───────────────────────────────────────────────────────────────
ssh_cmd() {
    local user="$1" ip="$2"; shift 2
    ssh -i "$SSH_KEY" -o StrictHostKeyChecking=no \
        -o ConnectTimeout=15 \
        "${user}@${ip}" "$@"
}

scp_to() {
    local src="$1" user="$2" ip="$3" dest="$4"
    scp -i "$SSH_KEY" -o StrictHostKeyChecking=no \
        -o ConnectTimeout=15 \
        -r "$src" "${user}@${ip}:${dest}"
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

    local size
    size=$(docker image inspect "${org}-backend:latest" --format='{{.Size}}' | numfmt --to=iec 2>/dev/null || echo "?")
    ok "[$org] Image built: ${org}-backend:latest (${size})"

    local tar_file="/tmp/${org}-backend.tar.gz"
    docker save "${org}-backend:latest" | gzip > "$tar_file"
    ok "[$org] Saved: $tar_file ($(du -sh "$tar_file" | cut -f1))"
}

# ── Ship to org machine ───────────────────────────────────────────────────────
ship_to_org() {
    local org="$1"
    local ip="${ORG_TS_IP[$org]}"
    local user="${ORG_SSH_USER[$org]}"
    local msp="${ORG_MSP[$org]}"

    # OPEKEPE είναι το local machine — τα crypto ήδη εδώ
    if [[ "$org" == "opekepe" ]]; then
        info "[opekepe] Local machine — παράλειψη ship"
        return 0
    fi

    step "[$org] Shipping to ${user}@${ip} (Tailscale)"

    if ! ssh_cmd "$user" "$ip" "echo ok" &>/dev/null; then
        warn "[$org] Δεν μπορώ να συνδεθώ στο ${user}@${ip}"
        warn "  Βεβαιώσου ότι: tailscale up + ssh-copy-id -i ${SSH_KEY}.pub ${user}@${ip}"
        return 1
    fi

    ssh_cmd "$user" "$ip" "mkdir -p ${REMOTE_DIR}/deploy/ship/${org} ${REMOTE_DIR}/network/organizations"

    info "[$org] Αντιγραφή deploy files..."
    scp_to "$SCRIPT_DIR/${org}/" "$user" "$ip" "${REMOTE_DIR}/deploy/ship/"

    info "[$org] Αντιγραφή crypto: ${msp} μόνο..."
    scp_to "${NETWORK_DIR}/organizations/${msp}" "$user" "$ip" "${REMOTE_DIR}/network/organizations/"

    # Genesis block — χρειάζεται στον admin για channel join
    if [[ -f "${NETWORK_DIR}/channel-artifacts/subsidychannel.block" ]]; then
        info "[$org] Αντιγραφή genesis block..."
        ssh_cmd "$user" "$ip" "mkdir -p ${REMOTE_DIR}/network/channel-artifacts"
        scp_to "${NETWORK_DIR}/channel-artifacts/subsidychannel.block" \
            "$user" "$ip" "${REMOTE_DIR}/network/channel-artifacts/"
    fi

    if [[ "${HAS_BACKEND[$org]}" == "true" ]]; then
        local tar_file="/tmp/${org}-backend.tar.gz"
        info "[$org] Μεταφορά Docker image ($(du -sh "$tar_file" | cut -f1))..."
        scp_to "$tar_file" "$user" "$ip" "/tmp/"
        ssh_cmd "$user" "$ip" "docker load < /tmp/${org}-backend.tar.gz && rm /tmp/${org}-backend.tar.gz"
        ok "[$org] Docker image loaded"
    fi

    ok "[$org] Ship ολοκληρώθηκε → ${user}@${ip}"
}

# ── Main ──────────────────────────────────────────────────────────────────────
info "Project root: $PROJECT_ROOT"
info "SSH key:      $SSH_KEY"
[[ -f "$SSH_KEY" ]] || warn "SSH key δεν βρέθηκε: $SSH_KEY"

if [[ "$TARGET_ORG" == "all" ]]; then
    BUILD_ORGS=("${ORGS[@]}")
else
    [[ -v "ORG_TS_IP[$TARGET_ORG]" ]] || die "Άγνωστο org: $TARGET_ORG"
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

step "Ship phase (Tailscale)"
FAILED=()
for org in "${BUILD_ORGS[@]}"; do
    ship_to_org "$org" || FAILED+=("$org")
done

echo ""
if [[ ${#FAILED[@]} -eq 0 ]]; then
    ok "Όλα τα orgs ενημερώθηκαν επιτυχώς!"
else
    warn "Απέτυχε: ${FAILED[*]}"
    warn "Για κάθε αποτυχημένο org, κάνε πρώτα:"
    warn "  ssh-copy-id -i ${SSH_KEY}.pub <user>@<tailscale-ip>"
fi

echo ""
info "Επόμενο βήμα σε κάθε org machine (SSH):"
echo "  cd ${REMOTE_DIR}/deploy/ship/<org>"
echo "  docker compose --env-file .env up -d"
echo ""
info "Μετά από όλα τα machines, από το Lenovo:"
echo "  cd ~/Desktop/OPEKEPE-HLF"
echo "  ./network/scripts/network.sh createChannelDistributed"

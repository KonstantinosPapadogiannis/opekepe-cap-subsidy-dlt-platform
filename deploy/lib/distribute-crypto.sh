#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 3α: Μοίρασμα crypto materials σε κάθε LXC container
#
# Κάθε container παίρνει ΜΟΝΟ τα δικά του MSP/TLS certs.
# Εκτελείται ΑΠΟ ΤΟ HOST (laptop), ΟΧΙ μέσα σε container.
# Τρέξε ως: sudo ./distribute-crypto.sh
#
# Προϋποθέσεις:
#   - network/scripts/crypto-config.sh έχει ήδη τρέξει
#   - Όλα τα containers τρέχουν
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/colors.sh"
source "$SCRIPT_DIR/config.sh"
require_root

ORGS_DIR="${PROJECT_ROOT}/network/organizations"
DEST="/opt/opekepe-hlf"

copy_to_container() {
    local container="$1"
    local src="$2"
    local dest="$3"

    # Δημιουργία destination directory
    lxc-attach -n "$container" -- mkdir -p "$dest" 2>/dev/null || true

    # Tar + pipe (αξιόπιστο για directories)
    tar -C "$(dirname "$src")" -czf - "$(basename "$src")" | \
        lxc-attach -n "$container" -- bash -c "tar -C '$dest' -xzf -"
}

distribute_org() {
    local container="$1"
    local org="$2"

    step "[$container] Αντιγραφή crypto materials για org: $org"

    local org_src=""
    # Βρες το σωστό MSP folder name
    for dir in "${ORGS_DIR}"/*; do
        local basename
        basename=$(basename "$dir")
        if echo "$basename" | grep -qi "$org"; then
            org_src="$dir"
            break
        fi
    done

    if [[ -z "$org_src" || ! -d "$org_src" ]]; then
        warn "[$container] Δεν βρέθηκε crypto dir για org '$org' στο $ORGS_DIR"
        return 1
    fi

    # Αντιγραφή ΜΟΝΟ των αρχείων αυτής της org
    lxc-attach -n "$container" -- mkdir -p "${DEST}/organizations" 2>/dev/null || true
    copy_to_container "$container" "$org_src" "${DEST}/organizations/"

    # Orderer certs — μόνο για orgs με orderer
    local orderer_dir="${ORGS_DIR}/ordererOrganizations"
    if [[ -d "$orderer_dir" ]]; then
        # Κάθε org παίρνει ΜΟΝΟ τον δικό του orderer folder
        for odir in "${orderer_dir}"/*; do
            local oname
            oname=$(basename "$odir")
            if echo "$oname" | grep -qi "$org"; then
                copy_to_container "$container" "$odir" "${DEST}/organizations/ordererOrganizations/"
            fi
        done
    fi

    # configtx.yaml + channel artifacts (read-only reference)
    copy_to_container "$container" \
        "${PROJECT_ROOT}/network/configtx.yaml" \
        "${DEST}/"

    success "[$container] Crypto materials αντιγράφηκαν"
}

distribute_channel_artifacts() {
    local container="$1"
    step "[$container] Αντιγραφή channel artifacts"
    local artifacts_dir="${PROJECT_ROOT}/network/channel-artifacts"
    if [[ -d "$artifacts_dir" ]]; then
        copy_to_container "$container" "$artifacts_dir" "${DEST}/"
        success "[$container] Channel artifacts OK"
    else
        warn "[$container] channel-artifacts dir δεν βρέθηκε — παράλειψη"
    fi
}

distribute_chaincode() {
    local container="lxc-opekepe"
    step "[$container] Αντιγραφή chaincode packages"
    # Μόνο ο OPEKEPE χρειάζεται τα chaincode packages για deploy
    local cc_dir="${PROJECT_ROOT}/chaincode"
    copy_to_container "$container" "$cc_dir" "${DEST}/"
    success "[$container] Chaincode OK"
}

# ─── Main ─────────────────────────────────────────────────────────────────────
declare -A CONTAINER_ORG_MAP=(
    [lxc-opekepe]="opekepe"
    [lxc-aade]="aade"
    [lxc-regional]="regional"
    [lxc-ministry]="ministry"
    [lxc-bank]="bank"
    [lxc-euobserver]="euobserver"
)

step "Έλεγχος: crypto materials υπάρχουν στο host"
if [[ ! -d "$ORGS_DIR" ]]; then
    die "Δεν βρέθηκε το $ORGS_DIR — τρέξε πρώτα: network/scripts/crypto-config.sh"
fi

for container in "${!CONTAINER_ORG_MAP[@]}"; do
    org="${CONTAINER_ORG_MAP[$container]}"
    if check_lxc_running "$container"; then
        distribute_org "$container" "$org"
        distribute_channel_artifacts "$container"
    else
        warn "$container δεν τρέχει — παράλειψη"
    fi
done

distribute_chaincode

# Backends binaries
step "Αντιγραφή backend binaries"
for container in lxc-opekepe lxc-aade lxc-regional lxc-ministry lxc-bank; do
    org="${CONTAINER_ORG_MAP[$container]}"
    bin_src="${PROJECT_ROOT}/backends/bin/${org}"
    if [[ -f "$bin_src" ]]; then
        copy_to_container "$container" "$bin_src" "${DEST}/bin/"
        lxc-attach -n "$container" -- chmod +x "${DEST}/bin/$(basename $bin_src)"
        success "[$container] Backend binary OK"
    else
        warn "[$container] Backend binary δεν βρέθηκε: $bin_src (build πρώτα)"
    fi
done

success "Μοίρασμα crypto materials ολοκληρώθηκε!"
info "Επόμενο: Εκκίνηση containers με τα org-specific scripts"

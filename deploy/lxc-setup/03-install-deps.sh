#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 1γ: Εγκατάσταση Docker, Go, Node 22, WireGuard tools σε κάθε container
# Τρέξε ως: sudo ./03-install-deps.sh
#
# RAM profile: set OPEKEPE_RAM_PROFILE=lite για τον συνεργάτη (15GB RAM)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/../lib/colors.sh"
source "$SCRIPT_DIR/../lib/config.sh"
require_root

GO_VERSION="1.21.13"
NODE_VERSION="22"

install_base() {
    local name="$1"
    step "[$name] Εγκατάσταση base packages"
    lxc-attach -n "$name" -- bash -s <<'INNER'
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y --no-install-recommends \
    ca-certificates curl gnupg lsb-release \
    git wget jq htop net-tools iputils-ping \
    nginx logrotate systemd \
    wireguard-tools iproute2 \
    openssl
INNER
    success "[$name] base packages OK"
}

install_docker() {
    local name="$1"
    step "[$name] Εγκατάσταση Docker (nested)"
    lxc-attach -n "$name" -- bash -s <<'INNER'
set -euo pipefail
if command -v docker &>/dev/null; then
    echo "Docker ήδη εγκατεστημένο"
    exit 0
fi
# Docker official repo
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | \
    gpg --dearmor -o /etc/apt/keyrings/docker.gpg
chmod a+r /etc/apt/keyrings/docker.gpg
echo \
  "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] \
  https://download.docker.com/linux/ubuntu \
  $(lsb_release -cs) stable" | \
  tee /etc/apt/sources.list.d/docker.list > /dev/null
apt-get update -qq
apt-get install -y docker-ce docker-ce-cli containerd.io docker-compose-plugin
systemctl enable docker
systemctl start docker
docker --version
INNER
    success "[$name] Docker OK"
}

install_go() {
    local name="$1"
    step "[$name] Εγκατάσταση Go ${GO_VERSION}"
    lxc-attach -n "$name" -- bash -s <<INNER
set -euo pipefail
if [ -d /usr/local/go ]; then
    echo "Go ήδη εγκατεστημένο: \$(go version 2>/dev/null || true)"
    exit 0
fi
cd /tmp
curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o go.tar.gz
tar -C /usr/local -xzf go.tar.gz
rm go.tar.gz
echo 'export PATH=\$PATH:/usr/local/go/bin' >> /etc/profile.d/go.sh
echo 'export GOPATH=/root/go' >> /etc/profile.d/go.sh
chmod +x /etc/profile.d/go.sh
/usr/local/go/bin/go version
INNER
    success "[$name] Go OK"
}

install_node() {
    local name="$1"
    step "[$name] Εγκατάσταση Node.js ${NODE_VERSION}"
    lxc-attach -n "$name" -- bash -s <<INNER
set -euo pipefail
if command -v node &>/dev/null; then
    echo "Node.js ήδη εγκατεστημένο: \$(node --version)"
    exit 0
fi
curl -fsSL "https://deb.nodesource.com/setup_${NODE_VERSION}.x" | bash -
apt-get install -y nodejs
node --version
npm --version
INNER
    success "[$name] Node.js OK"
}

install_fabric_binaries() {
    local name="$1"
    local org="${name/lxc-/}"
    step "[$name] Αντιγραφή Fabric binaries"

    # Τα binaries είναι ήδη στο host (fabric-samples/bin/)
    local bin_src="${PROJECT_ROOT}/fabric-samples/bin"
    if [[ ! -d "$bin_src" ]]; then
        warn "[$name] Fabric binaries δεν βρέθηκαν στο $bin_src — παράλειψη"
        return 0
    fi

    lxc-attach -n "$name" -- mkdir -p /opt/opekepe-hlf/bin

    for binary in peer orderer fabric-ca-client fabric-ca-server configtxgen osnadmin; do
        if [[ -f "${bin_src}/${binary}" ]]; then
            # Copy μέσω stdin (λειτουργεί χωρίς lxc file push)
            cat "${bin_src}/${binary}" | \
                lxc-attach -n "$name" -- bash -c "cat > /opt/opekepe-hlf/bin/${binary} && chmod +x /opt/opekepe-hlf/bin/${binary}"
        fi
    done

    lxc-attach -n "$name" -- bash -c \
        "echo 'export PATH=\$PATH:/opt/opekepe-hlf/bin' >> /etc/profile.d/fabric.sh && chmod +x /etc/profile.d/fabric.sh"

    success "[$name] Fabric binaries OK"
}

configure_logrotate() {
    local name="$1"
    step "[$name] Ρύθμιση logrotate"
    lxc-attach -n "$name" -- bash -s <<'INNER'
cat > /etc/logrotate.d/opekepe <<EOF
/var/log/opekepe/*.log {
    daily
    missingok
    rotate 14
    compress
    delaycompress
    notifempty
    create 0640 root root
    sharedscripts
    postrotate
        systemctl reload opekepe-backend 2>/dev/null || true
    endscript
}
EOF
mkdir -p /var/log/opekepe
INNER
    success "[$name] logrotate OK"
}

# ─── Main ─────────────────────────────────────────────────────────────────────
step "Ελέγχω ποια containers τρέχουν"
RUNNING_CONTAINERS=()
for name in lxc-opekepe lxc-aade lxc-regional lxc-ministry lxc-bank lxc-euobserver; do
    if check_lxc_running "$name"; then
        RUNNING_CONTAINERS+=("$name")
    else
        warn "Container $name δεν τρέχει — παράλειψη"
    fi
done

if [[ ${#RUNNING_CONTAINERS[@]} -eq 0 ]]; then
    die "Κανένα container δεν τρέχει. Τρέξε πρώτα ./02-create-containers.sh"
fi

info "RAM Profile: ${RAM_PROFILE} ($([ "$RAM_PROFILE" == "lite" ] && echo '15GB — συνεργάτης' || echo '26GB — laptop'))"

for name in "${RUNNING_CONTAINERS[@]}"; do
    install_base "$name"
    install_docker "$name"
    install_go "$name"
    # Node 22 μόνο στο opekepe container (build portals)
    if [[ "$name" == "lxc-opekepe" ]]; then
        install_node "$name"
    fi
    install_fabric_binaries "$name"
    configure_logrotate "$name"
done

step "Επαλήθευση εγκατάστασης"
for name in "${RUNNING_CONTAINERS[@]}"; do
    echo -n "  $name: "
    docker_v=$(lxc-attach -n "$name" -- docker --version 2>/dev/null | cut -d' ' -f3 | tr -d ',')
    go_v=$(lxc-attach -n "$name" -- /usr/local/go/bin/go version 2>/dev/null | cut -d' ' -f3)
    echo "Docker $docker_v | Go $go_v"
done

success "Όλες οι εγκαταστάσεις ολοκληρώθηκαν!"
echo ""
echo "Επόμενο βήμα: ../wireguard/setup-laptop.sh"

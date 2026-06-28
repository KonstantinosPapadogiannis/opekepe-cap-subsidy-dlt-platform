#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 1β: Δημιουργία 6 LXC containers με static IPs
# Τρέξε ως: sudo ./02-create-containers.sh
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/../lib/colors.sh"
source "$SCRIPT_DIR/../lib/config.sh"
require_root

# Containers με τα IPs τους
declare -A CONTAINERS=(
    [lxc-opekepe]="10.0.1.1"
    [lxc-aade]="10.0.2.1"
    [lxc-regional]="10.0.3.1"
    [lxc-ministry]="10.0.4.1"
    [lxc-bank]="10.0.5.1"
    [lxc-euobserver]="10.0.6.1"
)

create_container() {
    local name="$1"
    local ip="$2"

    if lxc-ls | grep -q "^${name}$"; then
        warn "Container $name υπάρχει ήδη — παράλειψη"
        return 0
    fi

    step "Δημιουργία container: $name ($ip)"

    # Δημιουργία privileged container (Ubuntu 22.04)
    lxc-create -n "$name" -t download -- \
        --dist ubuntu --release jammy --arch amd64 \
        --keyserver hkp://keyserver.ubuntu.com

    # Config αρχείο
    local cfg="/var/lib/lxc/${name}/config"

    cat >> "$cfg" <<EOF

# Network
lxc.net.0.type = veth
lxc.net.0.link = ${LXC_BRIDGE_NAME}
lxc.net.0.flags = up
lxc.net.0.ipv4.address = ${ip}/8
lxc.net.0.ipv4.gateway = ${LXC_BRIDGE_IP}

# Privileged (για nested Docker)
lxc.include = /usr/share/lxc/config/nesting.conf
lxc.cap.drop =

# AppArmor
lxc.apparmor.profile = generated
lxc.apparmor.allow_nesting = 1

# cgroups — memory limits
lxc.cgroup2.memory.max = 4294967296

# Hostname
lxc.uts.name = ${name}

# Mounts — project dir read-only για crypto materials
lxc.mount.entry = /home/papadooo/Desktop/OPEKEPE-HLF/network/organizations opt/opekepe-hlf/organizations none bind,ro,create=dir 0 0
EOF

    success "Container $name δημιουργήθηκε"
}

step "Δημιουργία όλων των containers"
for name in "${!CONTAINERS[@]}"; do
    create_container "$name" "${CONTAINERS[$name]}"
done

step "Εκκίνηση containers"
for name in "${!CONTAINERS[@]}"; do
    lxc-start -n "$name" || warn "Δεν ξεκίνησε το $name — ίσως χρειαστεί reboot"
    sleep 1
done

step "Αναμονή για boot"
for name in "${!CONTAINERS[@]}"; do
    wait_for_container "$name" || true
done

step "Ρύθμιση /etc/hosts στο host"
for name in "${!CONTAINERS[@]}"; do
    local ip="${CONTAINERS[$name]}"
    local org="${name/lxc-/}"
    # Αφαίρεση παλιών εγγραφών
    sed -i "/${name}/d" /etc/hosts 2>/dev/null || true
    echo "${ip}  ${name} peer0.${org} ca.${org}" >> /etc/hosts
done

step "Ρύθμιση DNS μέσα σε κάθε container"
for name in "${!CONTAINERS[@]}"; do
    lxc-attach -n "$name" -- bash -c "
        echo 'nameserver 8.8.8.8' > /etc/resolv.conf
        echo 'nameserver 1.1.1.1' >> /etc/resolv.conf
    " 2>/dev/null || true
done

success "Όλα τα containers δημιουργήθηκαν!"
echo ""
info "Containers:"
lxc-ls -f
echo ""
echo "Επόμενο βήμα: ./03-install-deps.sh"

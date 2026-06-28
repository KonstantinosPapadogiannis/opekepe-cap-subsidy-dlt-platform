#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 1α: Εγκατάσταση LXC + bridge networking στο laptop (Debian Linux)
# Τρέξε ως: sudo ./01-install-lxc.sh
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/../lib/colors.sh"
source "$SCRIPT_DIR/../lib/config.sh"
require_root

step "Εγκατάσταση LXC packages"
apt-get update -qq
apt-get install -y \
    lxc lxc-templates lxcfs \
    bridge-utils \
    iptables \
    dnsmasq \
    curl wget gnupg2 \
    apparmor apparmor-utils \
    debootstrap

step "Ενεργοποίηση cgroups v2 (απαιτείται για LXC)"
# Ελέγχουμε αν είναι ήδη ενεργό
if ! grep -q "cgroup2" /proc/mounts; then
    warn "Πρέπει να ενεργοποιηθεί το cgroup v2 στο GRUB"
    GRUB_FILE="/etc/default/grub"
    if ! grep -q "systemd.unified_cgroup_hierarchy=1" "$GRUB_FILE"; then
        sed -i 's/GRUB_CMDLINE_LINUX_DEFAULT="/GRUB_CMDLINE_LINUX_DEFAULT="systemd.unified_cgroup_hierarchy=1 /' "$GRUB_FILE"
        update-grub
        warn "Χρειάζεται REBOOT για να εφαρμοστεί το cgroup v2. Τρέξε ξανά μετά το reboot."
    fi
fi

step "Ρύθμιση lxcbr0 bridge (${LXC_BRIDGE_IP})"
cat > /etc/lxc/lxc.conf <<EOF
lxc.lxcpath = /var/lib/lxc
EOF

# Δημιουργία bridge με dnsmasq
cat > /etc/default/lxc-net <<EOF
USE_LXC_BRIDGE="true"
LXC_BRIDGE="${LXC_BRIDGE_NAME}"
LXC_ADDR="${LXC_BRIDGE_IP}"
LXC_NETMASK="255.0.0.0"
LXC_NETWORK="${LXC_BRIDGE}"
LXC_DHCP_RANGE="10.0.100.1,10.0.200.254"
LXC_DHCP_MAX="500"
LXC_IPV6_ENABLE="false"
EOF

systemctl enable lxc-net
systemctl restart lxc-net || true

step "IP forwarding"
cat > /etc/sysctl.d/99-opekepe-lxc.conf <<EOF
net.ipv4.ip_forward = 1
net.ipv4.conf.all.forwarding = 1
net.bridge.bridge-nf-call-iptables = 0
EOF
sysctl -p /etc/sysctl.d/99-opekepe-lxc.conf

step "AppArmor για LXC"
# Επιτρέπουμε nested Docker μέσα σε LXC
cat > /etc/lxc/default.conf <<EOF
lxc.net.0.type = veth
lxc.net.0.link = ${LXC_BRIDGE_NAME}
lxc.net.0.flags = up
lxc.net.0.hwaddr = 00:16:3e:xx:xx:xx
lxc.apparmor.profile = generated
lxc.apparmor.allow_nesting = 1
EOF

step "Ρύθμιση subuid/subgid για unprivileged containers"
# Χρησιμοποιούμε privileged containers για Docker nesting — απλούστερο
echo "Θα χρησιμοποιήσουμε privileged LXC containers (required for nested Docker)"

step "Ορισμός LXC default template directory"
mkdir -p /var/lib/lxc

success "LXC εγκαταστάθηκε επιτυχώς!"
echo ""
echo "Επόμενο βήμα: ./02-create-containers.sh"

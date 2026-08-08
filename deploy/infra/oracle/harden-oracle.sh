#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# harden-oracle.sh — θωράκιση του ίδιου του satellite VM.
#
# Ο Oracle είναι το ΜΟΝΟ μηχάνημα του συστήματος με δημόσια IP. Τα έξι μηχανήματα
# των φορέων δεν έχουν καμία εκτεθειμένη θύρα — φτάνονται μόνο μέσα από το tunnel.
# Άρα κάθε επίθεση από το διαδίκτυο ξεκινάει εδώ, και ό,τι δεν χρειάζεται να είναι
# ανοιχτό πρέπει να είναι κλειστό.
#
# Τι κάνει, και γιατί το καθένα:
#   1. Firewall: μόνο 80/443 (πύλη) και 51820/udp (tunnel). Τίποτε άλλο, ούτε ICMP
#      redirects. Η SSH μένει ανοιχτή αλλά περιορισμένη — δες --ssh-from.
#   2. SSH: χωρίς κωδικούς, χωρίς root login. Ένα δημόσιο VM με password auth
#      δέχεται brute force από την πρώτη ώρα.
#   3. sysctl: anti-spoof, χωρίς source routing/redirects, SYN cookies.
#   4. Αυτόματα security updates. Ένα μηχάνημα που ξεχνιέται για μήνες είναι
#      επικίνδυνο ακριβώς επειδή ξεχνιέται.
#   5. fail2ban για nginx + sshd.
#
# Χρήση:
#   sudo ./harden-oracle.sh --domain <FQDN>
#   sudo ./harden-oracle.sh --domain <FQDN> --ssh-from 1.2.3.4   # κλείδωμα SSH
#   sudo ./harden-oracle.sh --check                              # μόνο αναφορά
#
# ⚠ Το --ssh-from κλειδώνει την SSH σε μία διεύθυνση. Αν η δική σου IP αλλάζει,
#   ΜΗΝ το χρησιμοποιήσεις χωρίς δεύτερο τρόπο πρόσβασης (Oracle Cloud console).
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail
export PATH="/usr/sbin:/sbin:${PATH}"

DOMAIN=""; SSH_FROM=""; MODE="apply"

RED=$'\033[0;31m'; GRN=$'\033[0;32m'; YEL=$'\033[1;33m'; BLU=$'\033[0;34m'; BLD=$'\033[1m'; NC=$'\033[0m'
info() { echo -e "${BLU}[INFO]${NC}  $*"; }
ok()   { echo -e "${GRN}[OK]${NC}    $*"; }
warn() { echo -e "${YEL}[WARN]${NC}  $*"; }
bad()  { echo -e "${RED}[✗]${NC}    $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step() { echo -e "\n${BLD}${BLU}>>> $*${NC}"; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain)   DOMAIN="$2"; shift 2 ;;
    --ssh-from) SSH_FROM="$2"; shift 2 ;;
    --check)    MODE="check"; shift ;;
    *) die "Άγνωστο όρισμα: $1" ;;
  esac
done

WG_PORT=51820

# ── --check ───────────────────────────────────────────────────────────────────
if [[ "$MODE" == "check" ]]; then
  echo -e "\n${BLD}harden-oracle — έλεγχος${NC}"
  fails=0
  _c() { if eval "$2" >/dev/null 2>&1; then ok "$1"; else bad "$1"; fails=$((fails+1)); fi; }

  _c "ufw ενεργό"                     "ufw status | grep -qi '^Status: active'"
  _c "θύρα 443 ανοιχτή"               "ufw status | grep -q '443'"
  _c "SSH χωρίς κωδικούς"             "sshd -T 2>/dev/null | grep -q '^passwordauthentication no'"
  _c "SSH χωρίς root login"           "sshd -T 2>/dev/null | grep -qE '^permitrootlogin (no|prohibit-password)'"
  _c "SYN cookies"                    "[ \"\$(sysctl -n net.ipv4.tcp_syncookies)\" = 1 ]"
  _c "χωρίς ICMP redirects"           "[ \"\$(sysctl -n net.ipv4.conf.all.accept_redirects)\" = 0 ]"
  _c "unattended-upgrades"            "systemctl is-enabled unattended-upgrades"
  _c "fail2ban"                       "systemctl is-active fail2ban"
  _c "nginx server_tokens off"        "nginx -T 2>/dev/null | grep -q 'server_tokens off'"

  echo ""
  echo "  Θύρες που ακούνε δημόσια:"
  ss -tulnH 2>/dev/null | awk '{print "    " $1, $5}' | grep -vE '127\.0\.0|::1|10\.10\.0' | sort -u

  [[ $fails -eq 0 ]] && { echo -e "\n  ${GRN}καθαρό${NC}"; exit 0; }
  echo -e "\n  ${RED}${fails} πρόβλημα(τα)${NC} — sudo $0 --domain <FQDN>"; exit 1
fi

[[ $EUID -eq 0 ]] || die "Τρέξε με sudo."
export DEBIAN_FRONTEND=noninteractive

# ── 1. Firewall ───────────────────────────────────────────────────────────────
step "Firewall (ufw)"
apt-get update -qq && apt-get install -y ufw >/dev/null

# ── Η παγίδα του Oracle Cloud ─────────────────────────────────────────────────
# Τα Ubuntu images του Oracle Cloud έρχονται με προεγκατεστημένους κανόνες
# iptables που τελειώνουν σε REJECT, και τους φορτώνουν από /etc/iptables/. Αυτοί
# προηγούνται των chains του ufw: ανοίγεις 443 στο ufw, το `ufw status` το δείχνει
# ανοιχτό, και το πακέτο απορρίπτεται ούτως ή άλλως. Είναι από τα πιο συχνά
# «γιατί δεν φορτώνει η σελίδα» σε αυτή την πλατφόρμα, και δεν αφήνει ίχνος στο ufw.
if iptables -S INPUT 2>/dev/null | grep -qE '^-A INPUT -j REJECT'; then
  warn "Βρέθηκαν προεγκατεστημένοι κανόνες iptables με REJECT (τυπικό των Oracle Cloud images)."
  warn "  Προηγούνται του ufw: το 443 θα φαίνεται ανοιχτό και θα απορρίπτεται."
  if [[ -f /etc/iptables/rules.v4 ]]; then
    cp -a /etc/iptables/rules.v4 "/etc/iptables/rules.v4.bak.$(date +%s)"
    # Αφαιρούμε ΜΟΝΟ τα καθολικά REJECT· ό,τι άλλο έχει βάλει η πλατφόρμα μένει.
    iptables -S INPUT | grep -E '^-A INPUT -j REJECT' | sed 's/^-A/-D/' | while read -r r; do
      # shellcheck disable=SC2086
      iptables $r 2>/dev/null || true
    done
    iptables-save > /etc/iptables/rules.v4
    ok "τα καθολικά REJECT αφαιρέθηκαν (backup: /etc/iptables/rules.v4.bak.*)· το ufw αποφασίζει πλέον"
  else
    warn "  Δεν βρέθηκε /etc/iptables/rules.v4 — αφαίρεσέ τα χειροκίνητα αν το 443 δεν απαντά."
  fi
fi

# Η σειρά έχει σημασία: πρώτα επιτρέπουμε SSH, μετά κλείνουμε τα πάντα. Αντίστροφα
# κλειδώνεσαι έξω από μηχάνημα στο οποίο μπαίνεις μόνο με SSH.
if [[ -n "$SSH_FROM" ]]; then
  ufw allow from "$SSH_FROM" to any port 22 proto tcp comment 'ssh (locked)' >/dev/null
  warn "SSH ΜΟΝΟ από ${SSH_FROM} — βεβαιώσου ότι έχεις console πρόσβαση αν χάσεις αυτή την IP"
else
  ufw allow 22/tcp comment 'ssh' >/dev/null
  warn "SSH ανοιχτή σε όλους. Με σταθερή IP: --ssh-from <IP>"
fi

ufw allow 80/tcp            comment 'http (acme + redirect)' >/dev/null
ufw allow 443/tcp           comment 'https (farmer portal)'  >/dev/null
ufw allow "${WG_PORT}/udp"  comment 'wireguard tunnel'       >/dev/null
ufw allow in  on wg0 >/dev/null 2>&1 || true
ufw allow out on wg0 >/dev/null 2>&1 || true

ufw default deny incoming  >/dev/null
ufw default allow outgoing >/dev/null
ufw --force enable >/dev/null
ok "ufw: 80, 443, ${WG_PORT}/udp, ssh — τα υπόλοιπα κλειστά"

# ── 2. SSH ────────────────────────────────────────────────────────────────────
step "SSH"
mkdir -p /etc/ssh/sshd_config.d
cat > /etc/ssh/sshd_config.d/99-opekepe-hardening.conf <<'SSHD'
# OPEKEPE-HLF Oracle satellite — παράγεται από harden-oracle.sh
# Δημόσιο VM: password auth δέχεται brute force από την πρώτη ώρα.
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
PermitEmptyPasswords no
MaxAuthTries 3
LoginGraceTime 20
X11Forwarding no
AllowAgentForwarding no
AllowTcpForwarding no
ClientAliveInterval 300
ClientAliveCountMax 2
SSHD

if grep -qrsE '^\s*ssh-(rsa|ed25519|ecdsa)|^\s*ecdsa-sha2' /home/*/.ssh/authorized_keys /root/.ssh/authorized_keys 2>/dev/null; then
  if sshd -t 2>/dev/null; then
    systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null || true
    ok "SSH: μόνο κλειδιά, χωρίς root login"
  else
    rm -f /etc/ssh/sshd_config.d/99-opekepe-hardening.conf
    die "Το sshd απέρριψε το config — αναιρέθηκε, καμία αλλαγή."
  fi
else
  # Κρίσιμο: χωρίς εγκατεστημένο δημόσιο κλειδί, το PasswordAuthentication no
  # σημαίνει ότι δεν ξαναμπαίνεις. Καλύτερα να μην θωρακιστεί η SSH παρά να
  # κλειδωθεί ο operator έξω από μηχάνημα σε cloud.
  rm -f /etc/ssh/sshd_config.d/99-opekepe-hardening.conf
  warn "ΔΕΝ βρέθηκε authorized_keys — η θωράκιση SSH ΠΑΡΑΛΕΙΦΘΗΚΕ."
  warn "  Βάλε πρώτα το δημόσιο κλειδί σου (ssh-copy-id) και ξανατρέξε."
fi

# ── 3. sysctl ─────────────────────────────────────────────────────────────────
step "Kernel (sysctl)"
cat > /etc/sysctl.d/99-opekepe-oracle.conf <<'SYSCTL'
# OPEKEPE-HLF Oracle satellite — παράγεται από harden-oracle.sh
net.ipv4.tcp_syncookies=1
net.ipv4.conf.all.accept_redirects=0
net.ipv4.conf.default.accept_redirects=0
net.ipv4.conf.all.send_redirects=0
net.ipv4.conf.all.accept_source_route=0
net.ipv4.conf.default.accept_source_route=0
net.ipv6.conf.all.accept_redirects=0
net.ipv6.conf.all.accept_source_route=0
net.ipv4.conf.all.rp_filter=1
net.ipv4.conf.default.rp_filter=1
net.ipv4.icmp_echo_ignore_broadcasts=1
net.ipv4.conf.all.log_martians=1
kernel.kptr_restrict=2
kernel.dmesg_restrict=1
SYSCTL
# Το ip_forward ΔΕΝ μπαίνει εδώ επίτηδες: ο satellite δεν δρομολογεί τίποτα προς
# το mesh. Αν κάποτε χρειαστεί, θα είναι συνειδητή απόφαση, όχι κληρονομιά.
sysctl --system >/dev/null 2>&1
ok "sysctl εφαρμόστηκε"

# ── 4. Αυτόματα security updates ──────────────────────────────────────────────
step "Unattended security upgrades"
apt-get install -y unattended-upgrades >/dev/null
cat > /etc/apt/apt.conf.d/20auto-upgrades <<'APT'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
APT
systemctl enable --now unattended-upgrades >/dev/null 2>&1 || true
ok "unattended-upgrades ενεργά"

# ── 5. fail2ban ───────────────────────────────────────────────────────────────
step "fail2ban"
apt-get install -y fail2ban >/dev/null
cat > /etc/fail2ban/jail.d/opekepe.conf <<'F2B'
[DEFAULT]
bantime  = 1h
findtime = 10m
maxretry = 5

[sshd]
enabled = true

[nginx-http-auth]
enabled = true

[nginx-limit-req]
enabled = true
# Πιάνει όποιον χτυπάει επίμονα τα rate limits — ιδίως το /taxisnet/oauth/login,
# που είναι το μόνο σημείο όπου υποβάλλονται διαπιστευτήρια.
F2B
systemctl enable --now fail2ban >/dev/null 2>&1 || true
ok "fail2ban ενεργό (sshd + nginx)"

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "  ${BLD}Oracle θωρακισμένος${NC}${DOMAIN:+  — ${DOMAIN}}"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "  Επαλήθευση:  sudo $0 --check"
echo ""
echo "  ⚠ Το firewall του ίδιου του Oracle Cloud (Security List / NSG) είναι"
echo "    ΞΕΧΩΡΙΣΤΟ στρώμα και δεν το αγγίζει αυτό το script. Άνοιξε εκεί μόνο"
echo "    80/tcp, 443/tcp, ${WG_PORT}/udp — και κλείσε ό,τι άλλο είναι ανοιχτό."

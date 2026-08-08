#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# duckdns-update.sh — κρατάει τη DuckDNS εγγραφή του satellite συγχρονισμένη.
#
# ΤΡΕΞΕ ΣΤΟ ORACLE VM, μία φορά. Στήνει systemd timer που ανανεώνει την εγγραφή.
#
# Γιατί χρειάζεται: η δημόσια IP μιας Oracle Cloud VM είναι ephemeral αν δεν έχει
# δεσμευτεί ρητά — αλλάζει σε stop/start ή σε συντήρηση της πλατφόρμας. Τη στιγμή
# που θα αλλάξει, το domain δείχνει σε νεκρή διεύθυνση: η πύλη πέφτει για τους
# αγρότες, ΚΑΙ η ανανέωση του certificate αποτυγχάνει σιωπηλά (το ACME challenge
# χτυπάει την παλιά IP), οπότε 90 μέρες μετά λήγει και το cert. Ένας timer των 5
# λεπτών κάνει και τα δύο προβλήματα ανύπαρκτα.
#
# Το tunnel ΔΕΝ επηρεάζεται από αλλαγή IP — το WireGuard endpoint roaming το
# καλύπτει, αρκεί ο satellite να στέλνει (PersistentKeepalive=25, το βάζει το
# join-mesh). Αυτό εδώ αφορά μόνο τη δημόσια πλευρά.
#
# Χρήση:
#   sudo ./duckdns-update.sh --domain opekepe-agro --token <duckdns-token>
#   systemctl status duckdns-update.timer
#   journalctl -u duckdns-update.service -n 20
#
# Το <domain> είναι ΜΟΝΟ το subdomain, χωρίς το .duckdns.org.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SUB=""; TOKEN=""
RED=$'\033[0;31m'; GRN=$'\033[0;32m'; YEL=$'\033[1;33m'; BLD=$'\033[1m'; NC=$'\033[0m'
ok()   { echo -e "${GRN}[OK]${NC}    $*"; }
warn() { echo -e "${YEL}[WARN]${NC}  $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step() { echo -e "\n${BLD}>>> $*${NC}"; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) SUB="${2%%.duckdns.org}"; shift 2 ;;
    --token)  TOKEN="$2"; shift 2 ;;
    *) die "Χρήση: $0 --domain <sub> --token <token>" ;;
  esac
done

[[ -n "$SUB"   ]] || die "Λείπει --domain (μόνο το subdomain, χωρίς .duckdns.org)"
[[ -n "$TOKEN" ]] || die "Λείπει --token"
[[ $EUID -eq 0 ]] || die "Τρέξε με sudo."

# Το token είναι διαπιστευτήριο: όποιος το έχει ξαναδείχνει το domain όπου θέλει.
# Μπαίνει σε αρχείο 0600 του root, ΠΟΤΕ σε γραμμή εντολής μέσα στο unit (θα
# φαινόταν σε κάθε `ps` και σε κάθε systemctl show).
step "Αποθήκευση διαπιστευτηρίου"
install -d -m 700 /etc/opekepe
printf 'DUCKDNS_SUB=%s\nDUCKDNS_TOKEN=%s\n' "$SUB" "$TOKEN" > /etc/opekepe/duckdns.env
chmod 600 /etc/opekepe/duckdns.env
ok "/etc/opekepe/duckdns.env (0600, root)"

step "Εγκατάσταση updater"
cat > /usr/local/bin/duckdns-update <<'SH'
#!/bin/sh
# Παράγεται από duckdns-update.sh — μην το επεξεργαστείς.
set -eu
. /etc/opekepe/duckdns.env
# Χωρίς παράμετρο ip: το DuckDNS χρησιμοποιεί τη διεύθυνση από την οποία ήρθε το
# αίτημα, που είναι ακριβώς αυτή που πρέπει να καταχωρηθεί.
resp=$(curl -fsS --max-time 20 \
  "https://www.duckdns.org/update?domains=${DUCKDNS_SUB}&token=${DUCKDNS_TOKEN}&ip=") || {
    echo "duckdns: το αίτημα απέτυχε" >&2; exit 1; }
case "$resp" in
  OK) echo "duckdns: ${DUCKDNS_SUB}.duckdns.org ενημερωμένο" ;;
  *)  echo "duckdns: το DuckDNS απάντησε '${resp}' — έλεγξε subdomain/token" >&2; exit 1 ;;
esac
SH
chmod 755 /usr/local/bin/duckdns-update

cat > /etc/systemd/system/duckdns-update.service <<'UNIT'
[Unit]
Description=DuckDNS record update (OPEKEPE-HLF satellite)
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/usr/local/bin/duckdns-update
# Το unit δεν χρειάζεται τίποτα από το σύστημα πέρα από δίκτυο και ένα αρχείο.
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
NoNewPrivileges=true
UNIT

cat > /etc/systemd/system/duckdns-update.timer <<'UNIT'
[Unit]
Description=DuckDNS record update every 5 minutes

[Timer]
OnBootSec=1min
OnUnitActiveSec=5min
Persistent=true

[Install]
WantedBy=timers.target
UNIT

systemctl daemon-reload
systemctl enable --now duckdns-update.timer >/dev/null
ok "timer ενεργός (κάθε 5 λεπτά)"

step "Πρώτη εκτέλεση"
if /usr/local/bin/duckdns-update; then
  ok "η εγγραφή ενημερώθηκε"
else
  die "Η ενημέρωση απέτυχε — έλεγξε subdomain και token."
fi

echo ""
echo "  Έλεγχος:   systemctl status duckdns-update.timer"
echo "  Ιστορικό:  journalctl -u duckdns-update.service -n 20"

#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# setup-nginx-ssl.sh — Nginx + Let's Encrypt στον Oracle satellite, production.
#
# ΤΡΕΞΕ ΣΤΟ ORACLE VM. Προϋπόθεση: ο satellite είναι στο mesh
# (sudo ../wg/setup-node.sh oracle && sudo ../wg/join-mesh.sh oracle).
#
#   /api/farmer/  → backend ΟΠΕΚΕΠΕ,  πάνω από το tunnel
#   /taxisnet/    → IdP ΑΑΔΕ,          πάνω από το tunnel
#   /api/         → 404, εδώ, χωρίς να φύγει τίποτα
#
# ── Το μοντέλο απειλής ────────────────────────────────────────────────────────
# Αυτό είναι το ΜΟΝΟ δημόσιο μηχάνημα του συστήματος, και ο browser του αγρότη
# κρατάει το ιδιωτικό του κλειδί: η ροή self-custody υπογράφει τοπικά και στέλνει
# μόνο υπογραφές. Άρα η πιο ακριβή απώλεια δεν είναι «έπεσε ο server» — είναι XSS
# που διαβάζει το κλειδί, ή clickjacking που βάζει τον αγρότη να υπογράψει κάτι
# που δεν βλέπει. Γι' αυτό το CSP εδώ είναι default-src 'none' και το
# frame-ancestors 'none': δεν είναι διακοσμητικά headers, είναι ο έλεγχος που
# προστατεύει το κλειδί.
#
# Τα certs βγαίνουν με `certonly --webroot`, ΟΧΙ με το nginx plugin: το plugin
# ξαναγράφει το vhost και θα έσβηνε τις ρυθμίσεις TLS αυτού του αρχείου στην πρώτη
# ανανέωση. Έτσι το config παραμένει δικό μας και οι ανανεώσεις δεν το αγγίζουν.
#
# Χρήση:
#   sudo ./setup-nginx-ssl.sh --domain <FQDN> --email <mail>
#   sudo ./setup-nginx-ssl.sh --domain <FQDN> --self-signed      # demo, χωρίς DNS
#   sudo ./setup-nginx-ssl.sh --domain <FQDN> --email <m> --staging   # δοκιμή LE
#   sudo ./setup-nginx-ssl.sh --domain <FQDN> --check   # μόνο έλεγχος ανανέωσης,
#                                                       # δεν αλλάζει τίποτα
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/../wg/nodes.conf"
SAT_NAME="${SAT_NAME:-oracle}"
PORTAL_DIR="${PORTAL_DIR:-/opt/opekepe/farmer-portal}"
WEBROOT="/var/www/acme"

DOMAIN=""; EMAIL=""; MODE="letsencrypt"; STAGING=""
SKIP_DNS_CHECK="${SKIP_DNS_CHECK:-}"

RED=$'\033[0;31m'; GRN=$'\033[0;32m'; YEL=$'\033[1;33m'; BLU=$'\033[0;34m'; BLD=$'\033[1m'; NC=$'\033[0m'
info() { echo -e "${BLU}[INFO]${NC}  $*"; }
ok()   { echo -e "${GRN}[OK]${NC}    $*"; }
warn() { echo -e "${YEL}[WARN]${NC}  $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step() { echo -e "\n${BLD}${BLU}>>> $*${NC}"; }

# ── verifyRenewal — «θα ζει το πιστοποιητικό σε 90 μέρες;» ────────────────────
# Συνάρτηση και όχι inline, ώστε να τρέχει και ΜΟΝΗ της (--check): η εγκατάσταση
# γίνεται μία φορά, η ερώτηση επανέρχεται κάθε τρίμηνο και σε κάθε νέο μηχάνημα.
# Δεν αγγίζει τίποτα — μόνο διαβάζει και δοκιμάζει.
verifyRenewal() {
  # ── Δύο ΔΙΑΦΟΡΕΤΙΚΑ ερωτήματα, και χρειάζονται και τα δύο ────────────────────
  # (1) «Θα πετύχαινε η ανανέωση;» → dry-run: δοκιμάζει το ACME challenge στο
  #     staging, χωρίς να ξοδεύει από το όριο εκδόσεων.
  # (2) «Θα την ξεκινήσει κανείς;» → timer/cron. Ένα dry-run που περνάει σε
  #     μηχάνημα χωρίς χρονοδιακόπτη δίνει ψεύτικη ασφάλεια: το πιστοποιητικό
  #     λήγει κανονικά στις 90 μέρες, και η πύλη πέφτει για ΟΛΟΥΣ ταυτόχρονα,
  #     χωρίς καμία προειδοποίηση και χωρίς να έχει αλλάξει τίποτα.
  certbot renew --dry-run >/dev/null 2>&1 && ok "auto-renewal επαληθεύτηκε (dry-run)" \
    || warn "το 'certbot renew --dry-run' απέτυχε — το cert ΘΑ λήξει σε 90 μέρες"

  # Το πακέτο βάζει είτε systemd timer (Debian/Ubuntu με systemd) είτε cron.
  # Δέχομαι οποιοδήποτε από τα δύο· απαιτώ όμως να υπάρχει ένα.
  local RENEW_TRIGGER=""
  if systemctl list-timers --all --no-legend 2>/dev/null | grep -qi certbot \
     && systemctl is-enabled certbot.timer >/dev/null 2>&1; then
    RENEW_TRIGGER="systemd timer ($(systemctl list-timers --no-legend certbot.timer 2>/dev/null | awk '{print $1, $2}'))"
  elif [[ -f /etc/cron.d/certbot ]]; then
    RENEW_TRIGGER="cron (/etc/cron.d/certbot)"
  fi

  if [[ -n "$RENEW_TRIGGER" ]]; then
    ok "χρονοδιακόπτης ανανέωσης: ${RENEW_TRIGGER}"
  else
    warn "ΔΕΝ βρέθηκε χρονοδιακόπτης ανανέωσης — το dry-run περνάει αλλά τίποτα δεν θα το τρέξει."
    warn "  ενεργοποίηση:  sudo systemctl enable --now certbot.timer"
    warn "  έλεγχος:       systemctl list-timers | grep certbot"
  fi

  # Πόσο μας μένει — ένας αριθμός που δεν χρειάζεται ερμηνεία.
  local EXP DAYS
  if EXP=$(openssl x509 -enddate -noout -in "/etc/letsencrypt/live/${DOMAIN}/cert.pem" 2>/dev/null | cut -d= -f2); then
    DAYS=$(( ( $(date -d "$EXP" +%s) - $(date +%s) ) / 86400 ))
    if   [[ $DAYS -lt 10 ]]; then warn "το πιστοποιητικό λήγει σε ${DAYS} ημέρες (${EXP}) — ΕΠΕΙΓΟΝ"
    elif [[ $DAYS -lt 30 ]]; then warn "το πιστοποιητικό λήγει σε ${DAYS} ημέρες (${EXP})"
    else ok "το πιστοποιητικό λήγει σε ${DAYS} ημέρες (${EXP})"; fi
  else
    warn "δεν βρέθηκε cert για ${DOMAIN} στο /etc/letsencrypt/live/ (χρειάζεται root;)"
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain)      DOMAIN="$2"; shift 2 ;;
    --email)       EMAIL="$2";  shift 2 ;;
    --self-signed) MODE="self-signed"; shift ;;
    --staging)     STAGING="--staging"; shift ;;
    --skip-dns-check) SKIP_DNS_CHECK=1; shift ;;
    # Μόνο έλεγχος ανανέωσης, χωρίς καμία αλλαγή: τρέχει σε οποιοδήποτε μηχάνημα,
    # οποτεδήποτε, χωρίς να ξαναστήσει nginx ή να ξαναζητήσει πιστοποιητικό.
    --check)       MODE_CHECK=1; shift ;;
    *) die "Άγνωστο όρισμα: $1" ;;
  esac
done

# Τα ορίσματα ελέγχονται ΠΡΙΝ το sudo: ένα «τρέξε με sudo» σε κάποιον που απλώς
# ξέχασε το --domain τον στέλνει να ξανατρέξει λάθος εντολή με περισσότερα δικαιώματα.
# ── Το domain δηλώνεται. ΔΕΝ έχει default ─────────────────────────────────────
# Η προηγούμενη έκδοση είχε default `farmers.opekepe.gr`. Το opekepe.gr είναι το
# πραγματικό domain του φορέα και δεν το ελέγχουμε: το Let's Encrypt απαιτεί
# απόδειξη ελέγχου της ζώνης, οπότε η έκδοση θα αποτύγχανε — και ένα σύστημα που
# σερβίρει πύλη πολιτών σε domain άλλου οργανισμού δεν είναι κάτι που πρέπει να
# προκύπτει από default τιμή. Δήλωσέ το ρητά, και δήλωσε δικό σου.
[[ -n "$DOMAIN" ]] || die "Λείπει --domain <FQDN>.
  Πρέπει να είναι domain που ΕΛΕΓΧΕΙΣ (δική σου ζώνη DNS). Το Let's Encrypt
  επαληθεύει τον έλεγχο· χωρίς αυτόν η έκδοση αποτυγχάνει."
[[ "$DOMAIN" =~ ^[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?$ ]] || die "Μη έγκυρο domain: ${DOMAIN}"

if [[ "${MODE_CHECK:-0}" == 1 ]]; then
  echo -e "\n${BLD}Έλεγχος ανανέωσης TLS — ${DOMAIN}${NC}"
  command -v certbot >/dev/null || die "δεν υπάρχει certbot σε αυτό το μηχάνημα"
  # Χωρίς root το dry-run και το /etc/letsencrypt δεν διαβάζονται, και ο έλεγχος θα
  # έβγαζε προειδοποιήσεις για δικά του δικαιώματα σαν να ήταν ευρήματα.
  [[ $EUID -eq 0 ]] || die "ο έλεγχος θέλει root: sudo $0 --domain ${DOMAIN} --check"
  verifyRenewal
  exit 0
fi
[[ "$MODE" == "self-signed" || -n "$EMAIL" ]] || die "Λείπει --email (το Let's Encrypt το απαιτεί)."

[[ $EUID -eq 0 ]] || die "Τρέξε με sudo."
[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε $NODES_CONF — τρέχεις μέσα από το repo;"

# ── Upstreams από το nodes.conf (SSOT) ────────────────────────────────────────
declare -A OVERLAY
# The row's full shape is spelled out even where only some fields are used —
# the names ARE the column documentation, and a `_` would hide which is which.
# shellcheck disable=SC2034
while read -r kw org home overlay iid iface ssh; do
  [[ "$kw" == "NODE" ]] && OVERLAY["$org"]="$overlay"
done < "$NODES_CONF"

LINKS=$(awk -v s="$SAT_NAME" '$1=="SAT" && $2==s {print $5; exit}' "$NODES_CONF")
[[ -n "$LINKS" ]] || die "Ο satellite '$SAT_NAME' δεν υπάρχει στο $NODES_CONF"

API_UP=""; TAX_UP=""
while IFS= read -r pair; do
  org="${pair%%:*}"; port="${pair##*:}"
  addr="${OVERLAY[$org]:-}"
  [[ -n "$addr" ]] || die "Το link '$pair' δείχνει σε άγνωστο org '$org'"
  case "$org" in
    opekepe) API_UP="${addr}:${port}" ;;
    aade)    TAX_UP="${addr}:${port}" ;;
    *)       warn "link προς '$org' — άγνωστη διαδρομή, παραλείπεται" ;;
  esac
done < <(tr ',' '\n' <<< "$LINKS")

[[ -n "$API_UP" ]] || die "Λείπει link προς opekepe — χωρίς αυτό δεν υπάρχει /api/farmer"
[[ -n "$TAX_UP" ]] || warn "Λείπει link προς aade — το /taxisnet δεν θα σερβιριστεί, το login αγρότη ΘΑ σπάσει"

echo -e "\n${BLD}Oracle satellite — nginx (production)${NC}"
echo "  domain:        ${DOMAIN}"
echo "  /api/farmer/ → ${API_UP}"
echo "  /taxisnet/   → ${TAX_UP:-—}"
echo "  root:          ${PORTAL_DIR}"
echo "  cert:          ${MODE}${STAGING:+ (staging)}"

# ── Preflight 1: δείχνει το DNS σε ΑΥΤΟ το μηχάνημα; ──────────────────────────
# Χωρίς αυτό το certbot αποτυγχάνει με μήνυμα για το ACME challenge που δεν λέει
# «το DNS σου δείχνει αλλού». Και πιάνει αυτόματα την περίπτωση domain που δεν
# ελέγχεις: δεν θα λύνεται ποτέ σε αυτή τη VM.
if [[ "$MODE" == "letsencrypt" && -z "$SKIP_DNS_CHECK" ]]; then
  step "Έλεγχος DNS"
  MY_IP4=$(curl -4 -sf --max-time 8 https://api.ipify.org 2>/dev/null || true)
  RESOLVED=$(getent ahostsv4 "$DOMAIN" 2>/dev/null | awk '{print $1; exit}')
  if [[ -z "$RESOLVED" ]]; then
    die "Το ${DOMAIN} δεν λύνεται. Φτιάξε πρώτα την A εγγραφή προς ${MY_IP4:-τη δημόσια IP αυτής της VM}."
  elif [[ -n "$MY_IP4" && "$RESOLVED" != "$MY_IP4" ]]; then
    die "Το ${DOMAIN} λύνεται σε ${RESOLVED}, αλλά αυτή η VM είναι ${MY_IP4}.
  Το ACME challenge θα χτυπήσει τον ${RESOLVED} και θα αποτύχει.
  Διόρθωσε την A εγγραφή, ή --skip-dns-check αν ξέρεις τι κάνεις (split-horizon κ.λπ.)."
  else
    ok "${DOMAIN} → ${RESOLVED}"
  fi
fi

# ── Preflight 2: είναι πάνω το tunnel; ────────────────────────────────────────
step "Έλεγχος tunnel προς τα upstreams"
for up in "$API_UP" ${TAX_UP:+$TAX_UP}; do
  h="${up%%:*}"; p="${up##*:}"
  if timeout 4 bash -c "cat </dev/null >/dev/tcp/${h}/${p}" 2>/dev/null; then
    ok "${up} απαντά"
  else
    warn "${up} ΔΕΝ απαντά — sudo ../wg/join-mesh.sh ${SAT_NAME}, και στον host: sudo ../wg/satellite-guard.sh"
  fi
done

step "Εγκατάσταση nginx + certbot"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y nginx certbot >/dev/null
mkdir -p "$PORTAL_DIR" "$WEBROOT/.well-known/acme-challenge"
chown -R www-data:www-data "$WEBROOT"
ok "nginx + certbot"

# ── Φάση 1: HTTP-only vhost, ώστε να περάσει το ACME challenge ────────────────
step "vhost (φάση 1 — HTTP, για το ACME)"
cat > /etc/nginx/sites-available/farmer-portal <<NGINX
server {
    listen 80; listen [::]:80;
    server_name ${DOMAIN};
    location ^~ /.well-known/acme-challenge/ { root ${WEBROOT}; default_type "text/plain"; }
    location / { return 301 https://\$host\$request_uri; }
}
NGINX
ln -sf /etc/nginx/sites-available/farmer-portal /etc/nginx/sites-enabled/farmer-portal
rm -f /etc/nginx/sites-enabled/default
nginx -t >/dev/null || die "nginx config invalid (φάση 1)"
systemctl enable nginx >/dev/null 2>&1 || true
systemctl restart nginx
ok "nginx σε HTTP"

# ── Πιστοποιητικό ─────────────────────────────────────────────────────────────
CERT_DIR="/etc/letsencrypt/live/${DOMAIN}"
if [[ "$MODE" == "letsencrypt" ]]; then
    step "Let's Encrypt (certonly --webroot)"

    # Η τεκμηριωμένη ροή είναι «--staging πρώτα, μετά αληθινό» — και σκοντάφτει στο
    # --keep-until-expiring παρακάτω: το staging πιστοποιητικό είναι ολοκαίνουργιο,
    # οπότε το certbot το θεωρεί έγκυρο και δεν ζητάει άλλο. Το μηχάνημα καταλήγει
    # να σερβίρει σε πολίτες πιστοποιητικό που κανένας browser δεν εμπιστεύεται,
    # ενώ κάθε βήμα της εγκατάστασης έχει τυπώσει [OK]. Σβήνουμε τη staging σειρά
    # πριν ζητήσουμε αληθινό — δεν χάνεται τίποτα, το staging cert είναι άχρηστο.
    RENEWAL_CONF="/etc/letsencrypt/renewal/${DOMAIN}.conf"
    if [[ -z "${STAGING}" && -f "${RENEWAL_CONF}" ]] && grep -q 'acme-staging' "${RENEWAL_CONF}"; then
        warn "Υπάρχει STAGING πιστοποιητικό για ${DOMAIN} — διαγράφεται ώστε να εκδοθεί αληθινό."
        certbot delete --cert-name "$DOMAIN" --non-interactive >/dev/null 2>&1 || true
    fi

    certbot certonly --webroot -w "$WEBROOT" -d "$DOMAIN" \
        --non-interactive --agree-tos -m "$EMAIL" ${STAGING} \
        --keep-until-expiring \
        || die "Το certbot απέτυχε. Έλεγξε: A εγγραφή → αυτή η VM, θύρα 80 ανοιχτή προς το διαδίκτυο."
    CRT="${CERT_DIR}/fullchain.pem"; KEY="${CERT_DIR}/privkey.pem"; TRUST="${CERT_DIR}/chain.pem"
    ok "certificate"

    # Reload μετά από κάθε ανανέωση. Χωρίς αυτό το nginx κρατάει το παλιό cert
    # στη μνήμη και λήγει σιωπηλά 90 μέρες αργότερα.
    mkdir -p /etc/letsencrypt/renewal-hooks/deploy
    printf '#!/bin/sh\nsystemctl reload nginx\n' > /etc/letsencrypt/renewal-hooks/deploy/reload-nginx.sh
    chmod +x /etc/letsencrypt/renewal-hooks/deploy/reload-nginx.sh
    ok "renewal hook"
else
    step "Self-signed (--self-signed)"
    mkdir -p /etc/nginx/ssl
    openssl req -x509 -nodes -days 825 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 \
        -keyout /etc/nginx/ssl/farmer.key -out /etc/nginx/ssl/farmer.crt \
        -subj "/CN=${DOMAIN}" -addext "subjectAltName=DNS:${DOMAIN}" >/dev/null 2>&1
    chmod 600 /etc/nginx/ssl/farmer.key
    CRT="/etc/nginx/ssl/farmer.crt"; KEY="/etc/nginx/ssl/farmer.key"; TRUST=""
    warn "self-signed — ο browser θα προειδοποιήσει. ΜΟΝΟ για demo, ποτέ για πολίτες."
fi

# Resolver για OCSP stapling — από το ίδιο το σύστημα, χωρίς εξάρτηση σε τρίτο DNS.
RESOLVER=$(awk '/^nameserver/{print $2; exit}' /etc/resolv.conf 2>/dev/null || true)
RESOLVER="${RESOLVER:-127.0.0.53}"

# ── HTTP/2: δύο συντακτικά, ανάλογα με την έκδοση ─────────────────────────────
# Στο nginx 1.25.1 το `http2 on;` αντικατέστησε την παράμετρο `http2` του listen.
# Δεν είναι απλώς προτίμηση ύφους: σε παλαιότερο nginx το νέο συντακτικό ΔΕΝ
# αγνοείται — σκάει με `unknown directive "http2"`, το `nginx -t` αποτυγχάνει και
# το reload δεν γίνεται ποτέ. Δηλαδή το μηχάνημα έμενε σε HTTP αφού είχε ήδη
# εκδοθεί το πιστοποιητικό, στο τελευταίο βήμα ολόκληρης της διαδικασίας.
# Το Ubuntu 22.04 (η τυπική εικόνα του Oracle Cloud) δίνει nginx 1.18.
NGINX_VER="$(nginx -v 2>&1 | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1 || true)"
NGINX_VER="${NGINX_VER:-0.0.0}"
_ver_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -1)" = "$2" ]; }
if _ver_ge "$NGINX_VER" 1.25.1; then
    LISTEN_443='listen 443 ssl; listen [::]:443 ssl;'
    HTTP2_LINE='http2 on;'
else
    LISTEN_443='listen 443 ssl http2; listen [::]:443 ssl http2;'
    HTTP2_LINE="# http2 δηλώνεται στο listen (nginx ${NGINX_VER} < 1.25.1)"
fi

# ── Φάση 2: το πραγματικό vhost ───────────────────────────────────────────────
step "vhost (φάση 2 — HTTPS + θωράκιση)"
info "nginx ${NGINX_VER} → ${HTTP2_LINE%% *} $( _ver_ge "$NGINX_VER" 1.25.1 && echo '(νέο συντακτικό)' || echo '(παλιό συντακτικό στο listen)')"
cat > /etc/nginx/conf.d/farmer-portal-limits.conf <<NGINX
# Παράγεται από setup-nginx-ssl.sh. Οι zones ζουν σε http{} scope.
limit_req_zone  \$binary_remote_addr zone=fp_static:10m rate=30r/s;
limit_req_zone  \$binary_remote_addr zone=fp_api:10m    rate=10r/s;
limit_req_zone  \$binary_remote_addr zone=fp_login:10m  rate=1r/s;
limit_conn_zone \$binary_remote_addr zone=fp_conn:10m;
NGINX

cat > /etc/nginx/sites-available/farmer-portal <<NGINX
# farmer-portal — Oracle satellite. Παράγεται από setup-nginx-ssl.sh.
# ΜΗΝ το επεξεργαστείς: ξαναγράφεται σε κάθε εκτέλεση.
#
# Ό,τι δεν υπάρχει εδώ δεν υπάρχει καθόλου. Κανένα Fabric gRPC, κανένας peer,
# κανένας orderer, καμία CouchDB — ο satellite δεν έχει καν κλειδιά γι' αυτά.

server {
    listen 80; listen [::]:80;
    server_name ${DOMAIN};
    location ^~ /.well-known/acme-challenge/ { root ${WEBROOT}; default_type "text/plain"; }
    location / { return 301 https://\$host\$request_uri; }
}

server {
    ${LISTEN_443}
    ${HTTP2_LINE}
    server_name ${DOMAIN};

    ssl_certificate     ${CRT};
    ssl_certificate_key ${KEY};
$( [[ -n "${TRUST}" ]] && cat <<TLS
    ssl_trusted_certificate ${TRUST};
    ssl_stapling on;
    ssl_stapling_verify on;
    resolver ${RESOLVER} valid=300s;
    resolver_timeout 5s;
TLS
)
    # TLS 1.2+1.3 μόνο. Οι επιλεγμένοι μηχανισμοί είναι όλοι ECDHE (forward
    # secrecy) και AEAD· δεν χρειάζεται dhparam επειδή δεν επιτρέπεται DHE.
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES256-GCM-SHA384:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-RSA-CHACHA20-POLY1305;
    ssl_prefer_server_ciphers off;
    ssl_session_cache shared:fp_ssl:10m;
    ssl_session_timeout 1d;
    ssl_session_tickets off;

    server_tokens off;

    root ${PORTAL_DIR};
    index index.html;

    # ── Headers ─────────────────────────────────────────────────────────────
    # Ο browser του αγρότη κρατάει το ΙΔΙΩΤΙΚΟ ΤΟΥ ΚΛΕΙΔΙ: η ροή self-custody
    # υπογράφει τοπικά. Άρα το CSP δεν είναι τυπικό — είναι ο έλεγχος που
    # εμποδίζει ένα XSS να το εξαγάγει, και το frame-ancestors εμποδίζει
    # clickjacking που θα έβαζε τον αγρότη να υπογράψει κάτι που δεν βλέπει.
    # default-src 'none': ό,τι δεν επιτρέπεται ρητά, απαγορεύεται.
    # 'unsafe-inline' μόνο στα styles (Tailwind/motion εισάγουν inline styles)·
    # ΠΟΤΕ στα scripts. Γραμματοσειρές είναι τοπικές (@fontsource), οπότε δεν
    # χρειάζεται κανένα εξωτερικό origin — και δεν επιτρέπεται κανένα.
    add_header Content-Security-Policy "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; manifest-src 'self'; worker-src 'self'; upgrade-insecure-requests" always;
    add_header Strict-Transport-Security "max-age=15768000; includeSubDomains" always;
    add_header X-Content-Type-Options "nosniff" always;
    add_header X-Frame-Options "DENY" always;
    # no-referrer: ο κωδικός εξουσιοδότησης OAuth ταξιδεύει στο URL του callback.
    # Οποιαδήποτε διαρροή Referer θα τον έδινε σε τρίτο origin.
    add_header Referrer-Policy "no-referrer" always;
    add_header Permissions-Policy "accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=(), interest-cohort=()" always;
    add_header Cross-Origin-Opener-Policy "same-origin" always;
    add_header Cross-Origin-Resource-Policy "same-origin" always;
    add_header Cross-Origin-Embedder-Policy "require-corp" always;

    limit_conn fp_conn 40;
    client_max_body_size 12m;
    client_body_timeout  20s;
    client_header_timeout 20s;
    send_timeout 30s;

    # ── SPA ─────────────────────────────────────────────────────────────────
    location / {
        limit_req zone=fp_static burst=50 nodelay;
        try_files \$uri \$uri/ /index.html;
    }

    # Ο ΔΕΙΚΤΗΣ προς τα assets δεν μπαίνει ποτέ σε cache.
    #
    # Τα ονόματα των assets φέρουν content hash, οπότε κάθε rebuild τα αλλάζει και
    # το παλιό αρχείο παύει να υπάρχει. Χωρίς ρητή κεφαλίδα εδώ, ο browser εφαρμόζει
    # HEURISTIC caching στο index.html (ποσοστό της ηλικίας του Last-Modified) και
    # συνεχίζει να ζητά τα ΠΕΡΣΙΝΑ ονόματα — που πλέον απαντούν 404. Η πύλη τότε
    # φορτώνει χωρίς στυλ ή δεν φορτώνει καθόλου, και ο πολίτης δεν έχει κανέναν
    # τρόπο να το διορθώσει πέρα από hard reload που δεν ξέρει ότι χρειάζεται.
    #
    # `expires -1` και ΟΧΙ `add_header Cache-Control`: μια οποιαδήποτε add_header σε
    # αυτό το επίπεδο ΑΚΥΡΩΝΕΙ την κληρονομιά ΟΛΩΝ των add_header του server block —
    # δηλαδή θα έσβηνε CSP, HSTS και nosniff ακριβώς από το έγγραφο που τα χρειάζεται
    # περισσότερο. Το `expires` είναι άλλη οδηγία και δεν επηρεάζει την κληρονομιά.
    location = /index.html {
        expires -1;
    }

    location ~* \.(js|css|png|jpg|jpeg|svg|ico|woff2?|ttf|eot)\$ {
        expires 30d;
        add_header Cache-Control "public, immutable";
        access_log off;
    }

    # Κρυφά αρχεία και backup: ποτέ.
    location ~ /\. { deny all; }
    location ~ ~\$  { deny all; }

    # ── ΑΠΑΓΟΡΕΥΣΗ: ό,τι δεν είναι πύλη αγρότη δεν φεύγει από εδώ ───────────
    # Το backend εξαιρεί ρητά από το Keycloak τα /api/farmer/, /oauth/ ΚΑΙ
    # /api/internal/ (internal/httpapi/authn.go). Οι δύο πρώτες είναι σχεδίαση —
    # ο αγρότης δεν έχει staff SSO. Η τρίτη είναι κλήσεις backend-προς-backend
    # μέσα στο mesh και δεν προοριζόταν ποτέ για το δημόσιο διαδίκτυο.
    # Ένα σκέτο location /api/ θα τις έβγαζε όλες έξω μαζί με τα /api/admin/*,
    # που θα απαντούσαν 401 — δηλαδή η ασφάλεια θα κρεμόταν από μία μεταβλητή
    # περιβάλλοντος σε άλλο μηχάνημα. Allowlist, όχι blanket proxy.
    location /api/ { return 404; }

    location /api/farmer/ {
        limit_req zone=fp_api burst=20 nodelay;
        limit_except GET POST OPTIONS { deny all; }
        proxy_pass http://${API_UP};
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Connection        "";
        proxy_connect_timeout 10s;
        proxy_send_timeout    60s;
        proxy_read_timeout   120s;
        proxy_buffering on;
    }
NGINX

if [[ -n "$TAX_UP" ]]; then
cat >> /etc/nginx/sites-available/farmer-portal <<NGINX

    # ── /taxisnet → IdP της ΑΑΔΕ ────────────────────────────────────────────
    # Ο αγρότης ΑΝΑΚΑΤΕΥΘΥΝΕΤΑΙ εδώ για ΑΦΜ+κωδικό, άρα ο browser πρέπει να το
    # φτάνει — αλλά χωρίς ποτέ να μάθει ότι από πίσω υπάρχει overlay διεύθυνση.
    location /taxisnet/ {
        limit_req zone=fp_api burst=20 nodelay;
        proxy_pass http://${TAX_UP}/;
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Connection        "";
        proxy_connect_timeout 10s;
        proxy_read_timeout    60s;
    }

    # Το ΜΟΝΟ σημείο όπου υποβάλλονται διαπιστευτήρια. Πολύ αυστηρότερο όριο:
    # 1 r/s με burst 5 σταματάει credential stuffing χωρίς να ενοχλεί άνθρωπο που
    # πληκτρολόγησε λάθος κωδικό δύο φορές.
    location = /taxisnet/oauth/login {
        limit_req zone=fp_login burst=5 nodelay;
        limit_except POST { deny all; }
        proxy_pass http://${TAX_UP}/oauth/login;
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_connect_timeout 10s;
        proxy_read_timeout    30s;
    }
NGINX
fi

cat >> /etc/nginx/sites-available/farmer-portal <<NGINX

    # Υγεία ΤΟΥ SATELLITE — όχι proxy προς τα μέσα. Ένα δημόσιο /health που
    # απαντούσε από το backend του ΟΠΕΚΕΠΕ θα έλεγε στον κάθε περαστικό αν το
    # εσωτερικό δίκτυο είναι πάνω.
    location = /healthz {
        access_log off;
        default_type text/plain;
        return 200 "ok\n";
    }
}
NGINX

nginx -t || die "nginx config invalid (φάση 2) — δεν έγινε reload, το προηγούμενο config τρέχει ακόμα."
systemctl reload nginx
ok "nginx ενεργό με TLS + θωράκιση"

if [[ "$MODE" == "letsencrypt" ]]; then
  verifyRenewal
fi

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "  ${BLD}https://${DOMAIN}${NC}"
echo "  /api/farmer/ → ${API_UP}     /api/* άλλο → 404"
[[ -n "$TAX_UP" ]] && echo "  /taxisnet/   → ${TAX_UP}"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "  Επόμενα:"
echo "    sudo ./harden-oracle.sh --domain ${DOMAIN}"
echo "    sudo ./build-portal.sh  --domain ${DOMAIN}"
echo ""
echo "  ⚠ Στο backend της ΑΑΔΕ πρέπει να δηλωθεί το callback, αλλιώς το login"
echo "    αγρότη απορρίπτεται (το prod allowlist είναι ΑΚΡΙΒΩΣ ό,τι δηλώνεται):"
echo "      OAUTH_REDIRECT_URIS=https://${DOMAIN}/register/callback"

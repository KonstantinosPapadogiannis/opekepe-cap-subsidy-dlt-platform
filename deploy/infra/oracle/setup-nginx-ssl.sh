#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# setup-nginx-ssl.sh — Nginx + Let's Encrypt στον Oracle satellite.
#
# ΤΡΕΞΕ ΣΤΟ ORACLE VM. Προϋπόθεση: ο satellite είναι στο mesh
# (sudo ../wg/setup-node.sh oracle && sudo ../wg/join-mesh.sh oracle).
#
# Τι σερβίρει:
#   /            → το στατικό build του farmer-portal (build-portal.sh)
#   /api/        → backend ΟΠΕΚΕΠΕ, πάνω από το tunnel
#   /taxisnet/   → Taxisnet IdP της ΑΑΔΕ, πάνω από το tunnel
#
# Γιατί δύο upstreams: το login του αγρότη είναι OAuth REDIRECT του browser στον
# Taxisnet. Αν ο browser σταλεί απευθείας εκεί, πρέπει να φτάσει διεύθυνση
# 10.10.0.x — που ο πολίτης δεν έχει, και που δεν επιτρέπεται να μαθαίνει. Κάνοντας
# proxy και τα δύο κάτω από το ίδιο δημόσιο domain, ο browser δεν βλέπει ποτέ το
# overlay: μιλάει μόνο στον Oracle.
#
# Οι διευθύνσεις ΔΕΝ γράφονται εδώ — διαβάζονται από το wg/nodes.conf, την ίδια
# γραμμή SAT που παράγει και τα κλειδιά του tunnel και τους κανόνες firewall. Η
# προηγούμενη έκδοση αυτού του script είχε καρφωμένο 10.99.0.2 (laptop WireGuard IP
# του v2 mesh) και 10.0.1.1 — διευθύνσεις που δεν υπάρχουν από τότε που το v2
# αποσύρθηκε. Καρφωμένη τοπολογία σε τρία αρχεία σημαίνει τρεις ευκαιρίες απόκλισης.
#
# Χρήση:
#   sudo ./setup-nginx-ssl.sh                        # Let's Encrypt
#   sudo ./setup-nginx-ssl.sh --domain X --email Y
#   sudo ./setup-nginx-ssl.sh --no-ssl               # self-signed (demo χωρίς DNS)
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/../wg/nodes.conf"
SAT_NAME="${SAT_NAME:-oracle}"

DOMAIN="${OPEKEPE_DOMAIN:-farmers.opekepe.gr}"
EMAIL="${OPEKEPE_EMAIL:-}"
USE_SSL=true
PORTAL_DIR="${PORTAL_DIR:-/opt/opekepe/farmer-portal}"

RED=$'\033[0;31m'; GRN=$'\033[0;32m'; YEL=$'\033[1;33m'; BLU=$'\033[0;34m'; BLD=$'\033[1m'; NC=$'\033[0m'
info() { echo -e "${BLU}[INFO]${NC}  $*"; }
ok()   { echo -e "${GRN}[OK]${NC}    $*"; }
warn() { echo -e "${YEL}[WARN]${NC}  $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step() { echo -e "\n${BLD}${BLU}>>> $*${NC}"; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) DOMAIN="$2"; shift 2 ;;
    --email)  EMAIL="$2";  shift 2 ;;
    --no-ssl) USE_SSL=false; shift ;;
    *) die "Άγνωστο όρισμα: $1" ;;
  esac
done

[[ $EUID -eq 0 ]] || die "Τρέξε με sudo."
[[ -f "$NODES_CONF" ]] || die "Δεν βρέθηκε $NODES_CONF — τρέχεις μέσα από το repo;"

# ── Upstreams από το nodes.conf (SSOT) ────────────────────────────────────────
declare -A OVERLAY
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
    *)       warn "link προς '$org' — δεν αντιστοιχεί σε γνωστή διαδρομή, παραλείπεται" ;;
  esac
done < <(tr ',' '\n' <<< "$LINKS")

[[ -n "$API_UP" ]] || die "Λείπει link προς opekepe στο nodes.conf — χωρίς αυτό δεν υπάρχει /api"
[[ -n "$TAX_UP" ]] || warn "Λείπει link προς aade — το /taxisnet δεν θα σερβιριστεί, το login αγρότη θα σπάσει"

echo -e "\n${BLD}Oracle satellite — nginx${NC}"
echo "  domain:    ${DOMAIN}"
echo "  /api/      → ${API_UP}"
echo "  /taxisnet/ → ${TAX_UP:-—}"
echo "  root:      ${PORTAL_DIR}"

# ── Το tunnel πρέπει να είναι πάνω, αλλιώς το nginx σηκώνεται σε κενό ──────────
step "Έλεγχος tunnel προς τα upstreams"
for up in "$API_UP" ${TAX_UP:+$TAX_UP}; do
  h="${up%%:*}"; p="${up##*:}"
  if timeout 4 bash -c "cat </dev/null >/dev/tcp/${h}/${p}" 2>/dev/null; then
    ok "${up} απαντά"
  else
    warn "${up} ΔΕΝ απαντά — σήκωσε το mesh (sudo ../wg/join-mesh.sh ${SAT_NAME})"
    warn "  και βεβαιώσου ότι ο host έχει τρέξει: sudo ../wg/satellite-guard.sh"
  fi
done

step "Εγκατάσταση nginx + certbot"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y nginx certbot python3-certbot-nginx >/dev/null
mkdir -p "$PORTAL_DIR"
ok "nginx + certbot"

# ── vhost ─────────────────────────────────────────────────────────────────────
step "Nginx vhost"
cat > /etc/nginx/sites-available/farmer-portal <<NGINX
# farmer-portal — Oracle satellite. Παράγεται από setup-nginx-ssl.sh, μην το
# επεξεργαστείς χειροκίνητα (ξαναγράφεται σε κάθε εκτέλεση).
#
# Ό,τι ΔΕΝ υπάρχει εδώ δεν υπάρχει καθόλου: κανένα Fabric gRPC, κανένας peer,
# κανένας orderer, καμία CouchDB. Ο satellite έχει κλειδιά μόνο για δύο hosts και
# ο satellite-guard τους αφήνει να απαντήσουν μόνο σε μία θύρα ο καθένας.

limit_req_zone \$binary_remote_addr zone=fp_general:10m rate=30r/s;
limit_req_zone \$binary_remote_addr zone=fp_api:10m     rate=10r/s;

server {
    listen 80;
    listen [::]:80;
    server_name ${DOMAIN};

    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 301 https://\$host\$request_uri; }
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name ${DOMAIN};

    root ${PORTAL_DIR};
    index index.html;

    add_header X-Frame-Options SAMEORIGIN always;
    add_header X-Content-Type-Options nosniff always;
    add_header Referrer-Policy strict-origin-when-cross-origin always;

    client_max_body_size 12m;

    # ── farmer-portal (SPA) ──────────────────────────────────────────────────
    location / {
        limit_req zone=fp_general burst=50 nodelay;
        try_files \$uri \$uri/ /index.html;
    }

    # ── ΑΠΑΓΟΡΕΥΣΗ: ό,τι δεν είναι /api/farmer/ δεν φεύγει ποτέ από εδώ ──────
    # Το backend εξαιρεί ΡΗΤΑ από το Keycloak τα /api/farmer/, /oauth/ και
    # /api/internal/ (internal/httpapi/authn.go). Οι δύο πρώτες εξαιρέσεις είναι
    # σχεδίαση — ο αγρότης δεν έχει staff SSO, η εξουσιοδότησή του είναι η
    # κρυπτογραφική υπογραφή self-custody. Η ΤΡΙΤΗ δεν προοριζόταν ποτέ για το
    # δημόσιο διαδίκτυο: είναι κλήσεις backend-προς-backend μέσα στο mesh.
    #
    # Ένα σκέτο `location /api/` θα τις έβγαζε ΟΛΕΣ έξω, μαζί με τα /api/admin/*.
    # Τα admin θα απαντούσαν 401 όσο το AUTH_ENABLED είναι true — δηλαδή η ασφάλεια
    # θα κρεμόταν από μία μεταβλητή περιβάλλοντος σε άλλο μηχάνημα, και κάθε
    # μελλοντικό /api/internal/ route θα γινόταν σιωπηλά δημόσιο.
    #
    # Allowlist αντί για blanket proxy: το farmer-portal καλεί ΜΟΝΟ /api/farmer/*.
    location /api/ { return 404; }

    # ── /api/farmer/ → backend ΟΠΕΚΕΠΕ, πάνω από το tunnel ──────────────────
    # Same-origin: το portal καλεί /api/farmer/…, οπότε κανένα CORS δεν χρειάζεται
    # και καμία overlay διεύθυνση δεν διαρρέει στον browser.
    location /api/farmer/ {
        limit_req zone=fp_api burst=20 nodelay;
        proxy_pass http://${API_UP};
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_connect_timeout 10s;
        proxy_read_timeout   120s;
    }
NGINX

if [[ -n "$TAX_UP" ]]; then
cat >> /etc/nginx/sites-available/farmer-portal <<NGINX

    # ── /taxisnet → IdP της ΑΑΔΕ, πάνω από το tunnel ────────────────────────
    # Ο αγρότης ΑΝΑΚΑΤΕΥΘΥΝΕΤΑΙ εδώ για να δώσει ΑΦΜ+κωδικό. Το VITE_TAXISNET_URL
    # του build δείχνει σε αυτό το path, ώστε ο browser να μη γνωρίζει ποτέ ότι από
    # πίσω υπάρχει μηχάνημα της ΑΑΔΕ σε overlay διεύθυνση.
    location /taxisnet/ {
        limit_req zone=fp_api burst=20 nodelay;
        proxy_pass http://${TAX_UP}/;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_connect_timeout 10s;
        proxy_read_timeout    60s;
    }
NGINX
fi

cat >> /etc/nginx/sites-available/farmer-portal <<NGINX

    location ~* \.(js|css|png|jpg|jpeg|svg|ico|woff2?|ttf|eot)\$ {
        expires 30d;
        add_header Cache-Control "public, immutable";
        access_log off;
    }

    # Υγεία ΤΟΥ SATELLITE — όχι proxy προς τα μέσα. Ένα δημόσιο /health που
    # απαντούσε από το backend του ΟΠΕΚΕΠΕ θα έλεγε στον κάθε περαστικό αν το
    # εσωτερικό δίκτυο είναι πάνω.
    location = /healthz { return 200 "ok\n"; add_header Content-Type text/plain; access_log off; }
}
NGINX

ln -sf /etc/nginx/sites-available/farmer-portal /etc/nginx/sites-enabled/farmer-portal
rm -f /etc/nginx/sites-enabled/default

# ── Πιστοποιητικό ─────────────────────────────────────────────────────────────
if $USE_SSL; then
    step "Let's Encrypt (${DOMAIN})"
    [[ -n "$EMAIL" ]] || die "Χρειάζεται --email (ή OPEKEPE_EMAIL) για το Let's Encrypt."
    # Το nginx πρέπει να σηκωθεί με HTTP πρώτα για το ACME challenge· το vhost
    # παραπάνω κρατάει το .well-known ΕΞΩ από το redirect ακριβώς γι' αυτό.
    mkdir -p /var/www/html
    nginx -t || die "nginx config invalid"
    systemctl reload nginx || systemctl start nginx
    certbot --nginx -d "$DOMAIN" --non-interactive --agree-tos -m "$EMAIL" --redirect \
        || die "Το certbot απέτυχε — ελέγξε ότι το ${DOMAIN} δείχνει στη δημόσια IP αυτού του VM."
    ok "certificate εγκαταστάθηκε"
    certbot renew --dry-run >/dev/null 2>&1 && ok "auto-renewal επαληθεύτηκε" \
        || warn "το 'certbot renew --dry-run' απέτυχε — το cert ΘΑ λήξει σε 90 μέρες"
else
    step "Self-signed certificate (--no-ssl)"
    mkdir -p /etc/nginx/ssl
    openssl req -x509 -nodes -days 825 -newkey rsa:2048 \
        -keyout /etc/nginx/ssl/farmer.key -out /etc/nginx/ssl/farmer.crt \
        -subj "/CN=${DOMAIN}" >/dev/null 2>&1
    sed -i "/listen \[::\]:443 ssl;/a\\    ssl_certificate     /etc/nginx/ssl/farmer.crt;\n    ssl_certificate_key /etc/nginx/ssl/farmer.key;" \
        /etc/nginx/sites-available/farmer-portal
    warn "self-signed — ο browser θα δείξει προειδοποίηση. Μόνο για demo."
fi

step "Επανεκκίνηση nginx"
nginx -t || die "nginx config invalid"
systemctl enable nginx >/dev/null 2>&1 || true
systemctl restart nginx
ok "nginx ενεργό"

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo -e "  ${BLD}https://${DOMAIN}${NC}"
echo "  /api/      → ${API_UP}"
[[ -n "$TAX_UP" ]] && echo "  /taxisnet/ → ${TAX_UP}"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "  Επόμενο: ./build-portal.sh --domain ${DOMAIN}"

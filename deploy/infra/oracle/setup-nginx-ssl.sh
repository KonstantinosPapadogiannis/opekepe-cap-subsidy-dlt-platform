#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Βήμα 6: Oracle VM — Nginx + Let's Encrypt SSL + farmer-portal
#
# ΤΡΕΞΕ ΣΤΟ ORACLE VM (ΟΧΙ στο laptop)
# Προϋποθέσεις: setup-oracle.sh (WireGuard) έχει τρέξει ήδη
#
# Χρήση: sudo ./setup-nginx-ssl.sh [--domain farmers.opekepe.gr] [--no-ssl]
#        --no-ssl: χρήση self-signed cert (για demo χωρίς domain)
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail

# ─── Config ───────────────────────────────────────────────────────────────────
DOMAIN="${OPEKEPE_DOMAIN:-farmers.opekepe.gr}"
EMAIL="${OPEKEPE_EMAIL:-ananaaa8888@gmail.com}"
USE_SSL=true
OPEKEPE_BACKEND_WG="10.99.0.2"   # Laptop WireGuard IP
OPEKEPE_BACKEND_PORT=8090
FARMER_PORTAL_DIR="/opt/opekepe/farmer-portal"
WG_LXC_OPEKEPE="10.0.1.1"

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BLUE='\033[0;34m'; BOLD='\033[1m'; NC='\033[0m'
info()    { echo -e "${BLUE}[INFO]${NC}  $*"; }
success() { echo -e "${GREEN}[OK]${NC}    $*"; }
warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
die()     { echo -e "${RED}[ERROR]${NC} $*" >&2; exit 1; }
step()    { echo -e "\n${BOLD}${BLUE}>>> $*${NC}"; }

[[ $EUID -eq 0 ]] || die "Τρέξε ως root (sudo $0)"

# Parse args
while [[ $# -gt 0 ]]; do
    case "$1" in
        --domain) DOMAIN="$2"; shift 2 ;;
        --no-ssl) USE_SSL=false; shift ;;
        *) shift ;;
    esac
done

step "Εγκατάσταση Nginx + Certbot"
apt-get update -qq
apt-get install -y nginx certbot python3-certbot-nginx

step "Δημιουργία farmer-portal directory"
mkdir -p "$FARMER_PORTAL_DIR"

# ─── Nginx config (HTTP πρώτα, μετά SSL) ──────────────────────────────────────
step "Nginx config (HTTP — πριν SSL)"
cat > /etc/nginx/sites-available/farmer-portal <<EOF
# ─── farmer-portal — Oracle Cloud VM ─────────────────────────────────────────
# Public: HTTPS :443 (${DOMAIN})
# Backend proxy: → 10.99.0.2:${OPEKEPE_BACKEND_PORT} (μέσω WireGuard)
# Farmer portal: static React build
# ─────────────────────────────────────────────────────────────────────────────

# Rate limiting — προστασία από abuse
limit_req_zone \$binary_remote_addr zone=api:10m rate=10r/s;
limit_req_zone \$binary_remote_addr zone=general:10m rate=30r/s;

server {
    listen 80;
    server_name ${DOMAIN};

    # Redirect HTTP → HTTPS
    return 301 https://\$host\$request_uri;
}

server {
    listen 443 ssl http2;
    server_name ${DOMAIN};

    # SSL — Certbot θα το ενημερώσει αυτόματα
    ssl_certificate     /etc/letsencrypt/live/${DOMAIN}/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/${DOMAIN}/privkey.pem;
    include             /etc/letsencrypt/options-ssl-nginx.conf;
    ssl_dhparam         /etc/letsencrypt/ssl-dhparams.pem;

    # Security headers
    add_header Strict-Transport-Security "max-age=63072000; includeSubDomains; preload" always;
    add_header X-Frame-Options DENY always;
    add_header X-Content-Type-Options nosniff always;
    add_header Referrer-Policy strict-origin-when-cross-origin always;
    add_header Content-Security-Policy "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self';" always;

    root ${FARMER_PORTAL_DIR};
    index index.html;

    # ─── Static farmer-portal ─────────────────────────────────────────────────
    location / {
        limit_req zone=general burst=50 nodelay;
        try_files \$uri \$uri/ /index.html;
    }

    # ─── API proxy → OPEKEPE backend (μέσω WireGuard) ────────────────────────
    # ΣΗΜΑΝΤΙΚΟ: Το backend είναι στο 10.99.0.2:${OPEKEPE_BACKEND_PORT} (laptop WG IP)
    # Fabric gRPC ΠΟΤΕ δεν εκτίθεται εδώ
    location /api/ {
        limit_req zone=api burst=20 nodelay;

        proxy_pass http://${OPEKEPE_BACKEND_WG}:${OPEKEPE_BACKEND_PORT};
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 120s;
        proxy_connect_timeout 10s;

        # CORS (για Chrome Extension)
        add_header Access-Control-Allow-Origin "https://${DOMAIN}" always;
        add_header Access-Control-Allow-Methods "GET, POST, PUT, OPTIONS" always;
        add_header Access-Control-Allow-Headers "Authorization, Content-Type" always;
        if (\$request_method = 'OPTIONS') {
            return 204;
        }
    }

    # ─── Health check (εσωτερικό) ─────────────────────────────────────────────
    location /health {
        proxy_pass http://${OPEKEPE_BACKEND_WG}:${OPEKEPE_BACKEND_PORT}/health;
        access_log off;
    }

    # ─── Static assets ────────────────────────────────────────────────────────
    location ~* \.(js|css|png|jpg|jpeg|svg|ico|woff2?|ttf|eot)\$ {
        expires 30d;
        add_header Cache-Control "public, immutable";
        access_log off;
    }

    # ─── Logs ─────────────────────────────────────────────────────────────────
    access_log /var/log/nginx/farmer-portal-access.log;
    error_log  /var/log/nginx/farmer-portal-error.log warn;
}
EOF

ln -sf /etc/nginx/sites-available/farmer-portal /etc/nginx/sites-enabled/farmer-portal
rm -f /etc/nginx/sites-enabled/default

# ─── SSL ──────────────────────────────────────────────────────────────────────
if [[ "$USE_SSL" == "true" ]]; then
    step "Let's Encrypt SSL για ${DOMAIN}"
    warn "Βεβαιώσου ότι το DNS ${DOMAIN} δείχνει στη δημόσια IP αυτού του VM"
    warn "Πάτα Enter για να συνεχίσεις ή Ctrl+C για να ακυρώσεις..."
    read -r

    # Πρώτα χρειαζόμαστε HTTP για verification — temporary plain config
    cat > /etc/nginx/sites-available/farmer-portal-tmp <<'TMP'
server {
    listen 80;
    server_name _;
    root /var/www/html;
    location /.well-known/ { try_files $uri $uri/ =404; }
}
TMP
    ln -sf /etc/nginx/sites-available/farmer-portal-tmp /etc/nginx/sites-enabled/farmer-portal
    nginx -t && systemctl restart nginx

    certbot certonly --nginx \
        -d "${DOMAIN}" \
        --non-interactive \
        --agree-tos \
        --email "${EMAIL}" \
        --redirect

    # Ενεργοποίηση production config
    ln -sf /etc/nginx/sites-available/farmer-portal /etc/nginx/sites-enabled/farmer-portal
    rm -f /etc/nginx/sites-available/farmer-portal-tmp

    # Auto-renewal
    systemctl enable certbot.timer
    systemctl start certbot.timer
    success "Let's Encrypt SSL ρυθμίστηκε. Auto-renewal: active"
else
    step "Self-signed SSL (demo mode)"
    openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
        -keyout /etc/ssl/private/farmer-portal.key \
        -out /etc/ssl/certs/farmer-portal.crt \
        -subj "/CN=${DOMAIN}/O=OPEKEPE/C=GR"

    # Update nginx για self-signed
    sed -i \
        -e "s|/etc/letsencrypt/live/${DOMAIN}/fullchain.pem|/etc/ssl/certs/farmer-portal.crt|" \
        -e "s|/etc/letsencrypt/live/${DOMAIN}/privkey.pem|/etc/ssl/private/farmer-portal.key|" \
        -e '/include.*options-ssl-nginx/d' \
        -e '/ssl_dhparam/d' \
        /etc/nginx/sites-available/farmer-portal
    warn "Self-signed cert — browsers θα εμφανίσουν warning. ΟΚ για demo."
fi

step "Test Nginx config"
nginx -t

step "Ενεργοποίηση Nginx"
systemctl enable nginx
systemctl restart nginx

step "Logrotate για Nginx"
cat > /etc/logrotate.d/farmer-portal <<'LOGROTATE'
/var/log/nginx/farmer-portal*.log {
    daily
    missingok
    rotate 14
    compress
    delaycompress
    notifempty
    create 0640 www-data adm
    sharedscripts
    postrotate
        nginx -s reopen
    endscript
}
LOGROTATE

step "Φωτιά test — WireGuard connectivity"
if ping -c 2 -W 3 "${OPEKEPE_BACKEND_WG}" &>/dev/null; then
    success "WireGuard tunnel OK — μπορώ να φτάσω τον laptop (${OPEKEPE_BACKEND_WG})"
    if curl -sf --max-time 5 "http://${OPEKEPE_BACKEND_WG}:${OPEKEPE_BACKEND_PORT}/health" &>/dev/null; then
        success "OPEKEPE backend OK — http://${OPEKEPE_BACKEND_WG}:${OPEKEPE_BACKEND_PORT}/health"
    else
        warn "Backend δεν απαντά — ίσως δεν τρέχει ακόμα"
    fi
else
    warn "Δεν μπορώ να φτάσω τον laptop μέσω WireGuard — ελέγξε το tunnel"
fi

echo ""
success "Oracle VM Nginx setup OK!"
echo ""
info "Επόμενα βήματα:"
echo "  1. Ανέβασε το farmer-portal build:"
echo "     rsync -avz --delete farmer-portal/dist/ ubuntu@<oracle-ip>:${FARMER_PORTAL_DIR}/"
echo "  2. Test: curl -I https://${DOMAIN}/"
echo "  3. Test API: curl https://${DOMAIN}/api/health"

#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Build farmer-portal και ανέβασμα στο Oracle VM
# Τρέξε ΑΠΟ ΤΟ LAPTOP (ΟΧΙ από Oracle VM)
#
# Χρήση: ./deploy-portal.sh <oracle-public-ip>
# ─────────────────────────────────────────────────────────────────────────────
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/../lib/colors.sh"
source "$SCRIPT_DIR/../lib/config.sh"

ORACLE_IP="${1:-$ORACLE_PUBLIC_IP}"
[[ -z "$ORACLE_IP" ]] && die "Χρήση: $0 <oracle-public-ip>\n  ή: set ORACLE_PUBLIC_IP στο deploy/lib/config.sh"

PORTAL_DIR="${PROJECT_ROOT}/frontends/farmer-portal"
REMOTE_DIR="/opt/opekepe/farmer-portal"
SSH_USER="ubuntu"

step "Build farmer-portal (production)"
cd "$PORTAL_DIR"

# Production .env
cat > .env.production <<EOF
VITE_API_BASE=https://${ORACLE_DOMAIN}/api
VITE_MOCK_MODE=false
VITE_APP_TITLE=OPEKEPE Αγρότης Portal
EOF

npm ci
npm run build
success "Build ολοκληρώθηκε: ${PORTAL_DIR}/dist/"

step "Rsync στο Oracle VM (${SSH_USER}@${ORACLE_IP}:${REMOTE_DIR}/)"
rsync -avz --delete \
    --exclude '*.map' \
    "${PORTAL_DIR}/dist/" \
    "${SSH_USER}@${ORACLE_IP}:${REMOTE_DIR}/"

step "Επαλήθευση deployment"
curl -sf --max-time 10 "https://${ORACLE_DOMAIN}/" | grep -q "OPEKEPE" && \
    success "farmer-portal live στο https://${ORACLE_DOMAIN}/" || \
    warn "Δεν επαληθεύτηκε — ελέγξε SSL και Nginx"

success "Deploy ολοκληρώθηκε!"
info "URL: https://${ORACLE_DOMAIN}/"

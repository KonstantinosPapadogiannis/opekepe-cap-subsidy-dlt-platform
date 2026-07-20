#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ddns-update.sh — DuckDNS updater + WireGuard endpoint re-resolver
#
# Εκτελείται κάθε 60s από το systemd timer wg-ddns.timer (ως root).
#
# Τι κάνει:
#   1. Διαβάζει /etc/wireguard/duckdns.conf (token + subdomain)
#   2. Παίρνει το τρέχον WAN IP
#   3. Αν άλλαξε → ενημερώνει DuckDNS API
#   4. Για κάθε [Peer] με DuckDNS hostname endpoint → DNS resolve + wg set
#
# State: /run/opekepe-hlf/last-wan-ip (ephemeral, cleared on reboot)
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

DDNS_CONF="/etc/wireguard/duckdns.conf"
WG_CONF="/etc/wireguard/wg0.conf"
WG_IFACE="wg0"
STATE_DIR="/run/opekepe-hlf"
WAN_CACHE="${STATE_DIR}/last-wan-ip"
LOG_TAG="opekepe-ddns"

_log()  { logger -t "$LOG_TAG" -- "$*"; }
_info() { _log "INFO  $*"; }
_warn() { _log "WARN  $*"; }
_err()  { _log "ERROR $*"; }

# ── Sanity checks ─────────────────────────────────────────────────────────────
[[ -f "$DDNS_CONF" ]] || { _err "duckdns.conf not found: $DDNS_CONF"; exit 0; }
[[ -f "$WG_CONF"   ]] || { _warn "wg0.conf not found — WireGuard not configured yet"; exit 0; }

# shellcheck source=/dev/null
source "$DDNS_CONF"

[[ -n "${DUCKDNS_TOKEN:-}"     ]] || { _err "DUCKDNS_TOKEN not set in $DDNS_CONF"; exit 0; }
[[ -n "${DUCKDNS_SUBDOMAIN:-}" ]] || { _err "DUCKDNS_SUBDOMAIN not set in $DDNS_CONF"; exit 0; }

mkdir -p "$STATE_DIR"

# ── Re-resolve peer endpoints ─────────────────────────────────────────────────
# WireGuard ΔΕΝ κάνει αυτόματο DNS re-resolution μετά το startup.
# Αυτή η συνάρτηση διαβάζει wg0.conf για DuckDNS hostname endpoints
# και ενημερώνει live το running tunnel.
# Same-LAN peers (LAN IP endpoint π.χ. 192.168.x.x) αφήνονται ως έχουν.
reresolve_peers() {
    wg show "$WG_IFACE" &>/dev/null || return 0

    local current_pubkey="" in_peer=false

    while IFS= read -r line; do
        if [[ "$line" =~ ^\[Peer\] ]]; then
            in_peer=true; current_pubkey=""; continue
        fi
        if [[ "$line" =~ ^\[Interface\] ]]; then
            in_peer=false; current_pubkey=""; continue
        fi
        $in_peer || continue

        # Collect pubkey
        if [[ "$line" =~ ^[[:space:]]*PublicKey[[:space:]]*=[[:space:]]*(.+) ]]; then
            current_pubkey="${BASH_REMATCH[1]// /}"
            continue
        fi

        # Endpoint με hostname (*.duckdns.org ξεκινά με γράμμα, όχι ψηφίο)
        if [[ "$line" =~ ^[[:space:]]*Endpoint[[:space:]]*=[[:space:]]*([a-zA-Z][^:[:space:]]+):([0-9]+) ]]; then
            local hostname="${BASH_REMATCH[1]}" port="${BASH_REMATCH[2]}"
            [[ -n "$current_pubkey" ]] || continue

            local new_ip
            new_ip=$(getent hosts "$hostname" 2>/dev/null | awk '{print $1; exit}') || true
            [[ -n "$new_ip" ]] || { _warn "DNS lookup failed: $hostname"; continue; }

            # Σύγκρισε με το ήδη configured endpoint
            local cur
            cur=$(wg show "$WG_IFACE" endpoints 2>/dev/null | \
                  awk -v pk="$current_pubkey" '$1==pk {print $2; exit}') || cur=""

            if [[ "$cur" != "${new_ip}:${port}" ]]; then
                wg set "$WG_IFACE" peer "$current_pubkey" endpoint "${new_ip}:${port}" 2>/dev/null && \
                    _info "peer $hostname: ${cur:-none} → ${new_ip}:${port}" || \
                    _warn "wg set failed: $hostname"
            fi
        fi
    done < "$WG_CONF"
}

# ── Βρες τρέχον WAN IP ────────────────────────────────────────────────────────
WAN_IP=""
for svc in "https://api.ipify.org" "https://checkip.amazonaws.com" "https://ifconfig.me"; do
    WAN_IP=$(curl -sf --max-time 5 "$svc" 2>/dev/null | tr -d ' \n') && break || true
done

if [[ -z "$WAN_IP" || ! "$WAN_IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    _warn "Δεν μπόρεσα να πάρω WAN IP — no internet? Κάνω μόνο re-resolve."
    reresolve_peers
    exit 0
fi

# ── Σύγκρισε με cached ────────────────────────────────────────────────────────
LAST_IP=$(cat "$WAN_CACHE" 2>/dev/null || echo "")

if [[ "$WAN_IP" == "$LAST_IP" ]]; then
    # IP δεν άλλαξε — μόνο re-resolve σε case που peer άλλαξε IP
    reresolve_peers
    exit 0
fi

_info "WAN IP άλλαξε: ${LAST_IP:-none} → ${WAN_IP}"

# ── Ενημέρωσε DuckDNS ────────────────────────────────────────────────────────
DUCK_RESP=$(curl -sf --max-time 10 \
    "https://www.duckdns.org/update?domains=${DUCKDNS_SUBDOMAIN}&token=${DUCKDNS_TOKEN}&ip=${WAN_IP}" \
    2>/dev/null || echo "ERROR")

if [[ "$DUCK_RESP" == "OK" ]]; then
    echo "$WAN_IP" > "$WAN_CACHE"
    _info "DuckDNS OK: ${DUCKDNS_SUBDOMAIN}.duckdns.org → ${WAN_IP}"
else
    _warn "DuckDNS update failed (resp: ${DUCK_RESP}) — θα ξαναδοκιμάσω στο επόμενο run"
fi

# ── Re-resolve peers (ανεξαρτήτως αν πέτυχε το DuckDNS update) ───────────────
reresolve_peers

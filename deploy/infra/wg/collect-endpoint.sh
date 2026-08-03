#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# collect-endpoint.sh — τρέχει ΤΟΠΙΚΑ σε κάθε κόμβο, ΜΕΤΑ το setup-node.sh.
#
#   ./collect-endpoint.sh <org>
#
# Τυπώνει ΜΙΑ γραμμή:   <org>   <public_key>   [<prefix>::<iid>]:<port>
#
# Αυτή τη γραμμή τη δίνεις out-of-band (Signal/USB/paste) στους υπόλοιπους — μπαίνει
# αυτούσια στο κοινό peers.conf. Το endpoint υπολογίζεται από το ΤΡΕΧΟΝ /64 prefix
# της κάρτας (τα prefixes είναι δυναμικά — γι' αυτό ΔΕΝ τα διαβάζουμε από nodes.conf).
#
# Ξανατρέξ' το όποτε αλλάξει ο πάροχος το prefix σου (renumber) → νέα γραμμή → resync.
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

ORG="${1:?Χρήση: $0 <org>  (opekepe|ministry|euobserver|aade|regional|bank)}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NODES_CONF="${SCRIPT_DIR}/nodes.conf"
KEYS_DIR="/etc/wireguard/keys"

[[ -f "$NODES_CONF" ]] || { echo "ERR: δεν βρέθηκε $NODES_CONF" >&2; exit 1; }

# ── nodes.conf: iid + iface για το org ─────────────────────────────────────────
read -r _ _org _home _overlay IID LAN_IFACE _ssh < <(
    awk -v o="$ORG" '$1=="NODE" && $2==o {print; exit}' "$NODES_CONF")
[[ -n "${IID:-}" ]] || { echo "ERR: άγνωστο org '$ORG' στο nodes.conf" >&2; exit 1; }
IID_SUFFIX="${IID#::}"
WG_PORT=$(awk '$1=="WG_PORT"{print $2; exit}' "$NODES_CONF"); WG_PORT="${WG_PORT:-51820}"

# ── iface: nodes.conf value, αλλιώς auto-detect (τα ονόματα αλλάζουν) ───────────
IFACE="$LAN_IFACE"
if [[ -z "$IFACE" || ! -d "/sys/class/net/$IFACE" ]]; then
    IFACE=$(ip route get 1.1.1.1 2>/dev/null | grep -oP 'dev \K\S+' || true)
fi
[[ -d "/sys/class/net/$IFACE" ]] || { echo "ERR: δεν βρέθηκε iface (nodes.conf='$LAN_IFACE')" >&2; exit 1; }

# ── public key (φτιαγμένο από setup-node.sh) ───────────────────────────────────
PUB="$KEYS_DIR/${ORG}-public.key"
[[ -f "$PUB" ]] || { echo "ERR: λείπει $PUB — τρέξε πρώτα: sudo ./setup-node.sh $ORG" >&2; exit 1; }
PUBKEY=$(cat "$PUB")

# ── τρέχον global /64 prefix της κάρτας (όχι fe80/fc00) ─────────────────────────
PREFIX=$(ip -6 route show dev "$IFACE" 2>/dev/null \
         | grep -oiP '^[0-9a-f:]+::/64' | grep -viE '^fe80|^f[cd]' | head -1 | sed 's|::/64||' || true)
[[ -n "$PREFIX" ]] || {
    echo "ERR: κανένα global IPv6 /64 στην $IFACE — δεν υπάρχει routable IPv6 εδώ." >&2
    echo "     (Σε phone hotspot αυτό συχνά σημαίνει ότι το serverless mesh ΔΕΝ γίνεται.)" >&2
    exit 2
}

ENDPOINT="[${PREFIX}::${IID_SUFFIX}]:${WG_PORT}"

# ── Η γραμμή για το κοινό peers.conf ───────────────────────────────────────────
printf '%-12s  %-44s  %s\n' "$ORG" "$PUBKEY" "$ENDPOINT"

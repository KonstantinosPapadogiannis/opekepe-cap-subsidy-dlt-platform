#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# drive-showcase.sh — drive ONE full farmer lifecycle on-chain so every org portal
# (and the integration/E2E suites) has real, deterministic data to render/assert on.
#
# WHY: seed-all.sh only loads policy + AADE citizens + external registries. It does
# NOT register any farmer on-chain or submit any ΕΑΕ — that is the farmer's own
# self-custody wallet flow, which cannot run headless. This script bridges that gap
# by REUSING the system's own automation: after it injects farmer + entitlement
# request + application through OPEKEPE's demo-seed endpoints, the aade/regional/
# ministry backends auto-verify, the ministry auto-approves the allocation, OPEKEPE
# issues the entitlements, aade/regional auto-validate the ΕΑΕ, and the orchestrator
# drives assessment → approval → payment order. We only inject 3 writes and poll.
#
# IDEMPOTENT: if farmer 449470347 already exists on-chain it is a no-op (safe to call
# on every `stack.sh up`).
#
# The showcase farmer is 449470347 (Ιωάννης Κωνσταντίνου), a compliant PROFESSIONAL
# citizen from seed-all.sh with 3 LPIS parcels = 54.12 ha → 54 entitlements. Its ΑΦΜ
# is the one asserted by tests/integration/entitlement_flow_test.go and
# tests/e2e/specs/farmer/dashboard.spec.ts — keep all three in sync.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

KEYCLOAK_URL="${KEYCLOAK_URL:-http://localhost:8080}"
OPEKEPE_URL="${OPEKEPE_URL:-http://localhost:8090}"
COUCH_URL="${COUCH_URL:-http://localhost:5984}"
COUCH_AUTH="${COUCH_AUTH:-admin:adminpw}"

AFM="${SHOWCASE_AFM:-449470347}"
NAME="Ιωάννης Κωνσταντίνου"
BIRTH=1966
PERIOD="2023-2027"
ENT_DB="subsidychannel_entitlement-chaincode"

log()  { printf '[showcase] %s\n' "$*"; }
warn() { printf '[showcase] WARN: %s\n' "$*" >&2; }

# ── idempotency guard: farmer already on-chain? ────────────────────────────────
if curl -s "${OPEKEPE_URL}/api/farmer/profile?afm=${AFM}" 2>/dev/null | grep -q '"farmerId"'; then
  log "farmer ${AFM} already on-chain — nothing to drive (idempotent no-op)."
  exit 0
fi

OTOK=$(curl -s -X POST "${KEYCLOAK_URL}/realms/opekepe/protocol/openid-connect/token" \
  -d grant_type=password -d client_id=opekepe-portal -d username=m.papadaki -d password=opekepe2026 \
  | python3 -c "import sys,json;print(json.load(sys.stdin).get('access_token',''))" 2>/dev/null)
[ -n "${OTOK}" ] || { warn "could not mint opekepe token — is Keycloak up?"; exit 1; }

post() { # post <path> <json>
  curl -s -X POST "${OPEKEPE_URL}$1" -H "Authorization: Bearer ${OTOK}" \
    -H 'Content-Type: application/json' -d "$2"
}

log "1/4 register farmer ${AFM} (${NAME})"
post /api/admin/seed/farmer "$(python3 -c "import json;print(json.dumps({'farmerId':'${AFM}','fabricId':'farmer_${AFM}','fullName':'${NAME}','category':'PROFESSIONAL','birthYear':${BIRTH}},ensure_ascii=False))")" >/dev/null

log "2/4 submit entitlement request (3 parcels = 54.12 ha)"
post /api/admin/seed/entitlement-request "$(python3 -c "import json;print(json.dumps({'farmerId':'${AFM}','kapPeriod':'${PERIOD}','declaredParcels':[{'parcelId':'GR_GR_3885_0053_001','hectares':13.45,'landUseCode':'AC'},{'parcelId':'GR_GR_4022_0114_002','hectares':19.39,'landUseCode':'PG'},{'parcelId':'GR_GR_4159_0175_003','hectares':21.28,'landUseCode':'PG'}]},ensure_ascii=False))")" >/dev/null

log "3/4 waiting for auto entitlement issuance …"
issued=0
for _ in $(seq 1 40); do
  active=$(curl -s -u "${COUCH_AUTH}" "${COUCH_URL}/${ENT_DB}/ENT_SUMMARY::${AFM}::${PERIOD}" 2>/dev/null \
    | python3 -c "import sys,json
try: print(json.load(sys.stdin).get('activeCount',''))
except: print('')" 2>/dev/null)
  if [ -n "${active}" ] && [ "${active}" != "None" ]; then
    log "    ✓ entitlements issued: activeCount=${active}"; issued=1; break
  fi
  sleep 3
done
[ "${issued}" = "1" ] || { warn "entitlements not issued in time — aborting before ΕΑΕ"; exit 1; }

log "4/4 submit ΕΑΕ application (BISS) — orchestrator drives to payment order"
post /api/admin/seed/application "$(python3 -c "import json;print(json.dumps({'farmerId':'${AFM}','submissionYear':2026,'kapPeriod':'${PERIOD}','declaredParcels':[{'parcelId':'GR_GR_3885_0053_001','declaredHa':13.45,'eligibleSchemes':['BISS']},{'parcelId':'GR_GR_4022_0114_002','declaredHa':19.39,'eligibleSchemes':['BISS']},{'parcelId':'GR_GR_4159_0175_003','declaredHa':21.28,'eligibleSchemes':['BISS']}],'totalDeclaredHa':54.12,'requestedSchemes':['BISS']},ensure_ascii=False))")" >/dev/null

# Poll until a payment order exists (or give up gracefully — the farmer + entitlements
# are already useful even if the ΕΑΕ is still mid-flight).
for _ in $(seq 1 50); do
  n=$(curl -s -H "Authorization: Bearer ${OTOK}" "${OPEKEPE_URL}/api/payment-orders" 2>/dev/null \
    | python3 -c "import sys,json
try: d=json.load(sys.stdin); print(len(d) if isinstance(d,list) else 0)
except: print(0)" 2>/dev/null)
  if [ "${n:-0}" -ge 1 ]; then log "    ✓ payment order issued (${n} total) — lifecycle complete."; break; fi
  sleep 3
done

log "done — farmer ${AFM} lifecycle driven (all org portals now carry real data)."

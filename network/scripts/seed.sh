#!/bin/bash
# seed.sh — Σπέρνει το blockchain με test data (αγρότες, αιτήματα δικαιωμάτων, ΕΑΕ αιτήσεις).
#
# Προϋπόθεση: το network πρέπει να τρέχει (./network.sh up).
# Χρήση:
#   ./seed.sh all              # Policy + Farmers + Entitlement Requests + Subsidy Applications
#   ./seed.sh policy           # Μόνο CAP-2026-v1 policy
#   ./seed.sh farmers          # Μόνο εγγραφή αγροτών (CA + on-chain)
#   ./seed.sh entitlements     # Μόνο υποβολή αιτημάτων δικαιωμάτων
#   ./seed.sh applications     # Μόνο υποβολή ΕΑΕ αιτήσεων
#   ./seed.sh status           # Query κατάσταση κάθε αγρότη
#   ./seed.sh farmer <afm>     # Query ένα συγκεκριμένο αγρότη

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
MOCK_DATA_DIR="${NETWORK_DIR}/mock-data"

source "${SCRIPT_DIR}/lib/utils.sh"
set -a; source "${NETWORK_DIR}/.env"; set +a

# ─── Fabric binaries path ─────────────────────────────────────────────────────
ROOT_DIR="$(cd "${NETWORK_DIR}/.." && pwd)"
for bin_path in "${ROOT_DIR}/bin" "${ROOT_DIR}/fabric-samples/bin"; do
  [ -d "${bin_path}" ] && export PATH="${bin_path}:${PATH}" && break
done

export FABRIC_CFG_PATH="${NETWORK_DIR}"
export CHANNEL_NAME="${CHANNEL_NAME:-subsidychannel}"

# ─── MSP / TLS paths ──────────────────────────────────────────────────────────
OPEKEPE_TLS="${NETWORK_DIR}/organizations/opekepeMSP/peers/peer0.opekepe/tls"
OPEKEPE_ADMIN="${NETWORK_DIR}/organizations/opekepeMSP/users/Admin@opekepe/msp"
MINISTRY_TLS="${NETWORK_DIR}/organizations/ministryMSP/peers/peer0.ministry/tls"
ORDERER_TLS="${NETWORK_DIR}/organizations/opekepeMSP/orderers/orderer0.opekepe/tls"
ORDERER_ADDR="localhost:${ORDERER_OPEKEPE_PORT:-7050}"
ORDERER_HOSTNAME="orderer0.opekepe"

# ─── Peer env (OPEKEPE admin) ─────────────────────────────────────────────────
set_opekepe_env() {
  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_LOCALMSPID=OpekepeMSP
  export CORE_PEER_TLS_ROOTCERT_FILE="${OPEKEPE_TLS}/ca.crt"
  export CORE_PEER_MSPCONFIGPATH="${OPEKEPE_ADMIN}"
  export CORE_PEER_ADDRESS="localhost:${PEER_OPEKEPE_PORT:-7051}"
}

# ─── Invoke helper (OPEKEPE only — single-org endorsement) ───────────────────
invoke_opekepe() {
  local chaincode=$1 func=$2 args=$3
  set_opekepe_env
  peer chaincode invoke \
    -C "${CHANNEL_NAME}" \
    -n "${chaincode}" \
    -c "{\"function\":\"${func}\",\"Args\":[${args}]}" \
    --peerAddresses "localhost:${PEER_OPEKEPE_PORT:-7051}" \
      --tlsRootCertFiles "${OPEKEPE_TLS}/ca.crt" \
    -o "${ORDERER_ADDR}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --tls --cafile "${ORDERER_TLS}/ca.crt" \
    --waitForEvent 2>&1 | grep -E "Chaincode invoke successful|Error|ERRO" || true
}

# ─── Invoke helper (AND OPEKEPE + Ministry — dual endorsement) ───────────────
invoke_opekepe_ministry() {
  local chaincode=$1 func=$2 args=$3
  set_opekepe_env
  peer chaincode invoke \
    -C "${CHANNEL_NAME}" \
    -n "${chaincode}" \
    -c "{\"function\":\"${func}\",\"Args\":[${args}]}" \
    --peerAddresses "localhost:${PEER_OPEKEPE_PORT:-7051}" \
      --tlsRootCertFiles "${OPEKEPE_TLS}/ca.crt" \
    --peerAddresses "localhost:${PEER_MINISTRY_PORT:-10051}" \
      --tlsRootCertFiles "${MINISTRY_TLS}/ca.crt" \
    -o "${ORDERER_ADDR}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --tls --cafile "${ORDERER_TLS}/ca.crt" \
    --waitForEvent 2>&1 | grep -E "Chaincode invoke successful|Error|ERRO" || true
}

# ─── Query helper ─────────────────────────────────────────────────────────────
query_opekepe() {
  local chaincode=$1 func=$2 args=$3
  set_opekepe_env
  peer chaincode query \
    -C "${CHANNEL_NAME}" \
    -n "${chaincode}" \
    -c "{\"function\":\"${func}\",\"Args\":[${args}]}" \
    2>/dev/null | python3 -m json.tool 2>/dev/null || echo "(no result or not JSON)"
}

# ─── Escape JSON for shell argument ──────────────────────────────────────────
json_arg() {
  # Wraps a JSON blob in shell-safe single quotes for use as a chaincode arg.
  printf '%s' "$1" | python3 -c "import sys,json; print(json.dumps(sys.stdin.read()))"
}

# =============================================================================
# 1. POLICY
# =============================================================================

seed_policy() {
  section "Seeding CAP-2026-v1 Policy (AND OPEKEPE + Ministry endorsement)"

  local policy_file="${NETWORK_DIR}/policies/cap-2026-v1.json"
  if [ ! -f "${policy_file}" ]; then
    error "Policy file not found: ${policy_file}"
    exit 1
  fi

  # Check if already exists
  set_opekepe_env
  local existing
  existing=$(peer chaincode query \
    -C "${CHANNEL_NAME}" \
    -n policy-chaincode \
    -c '{"function":"PolicyContract:GetActivePolicy","Args":[]}' 2>/dev/null || echo "")

  if [ -n "${existing}" ] && echo "${existing}" | grep -q "CAP-2026"; then
    info "  Policy CAP-2026-v1 already exists — skipping."
    return 0
  fi

  local policy_json
  policy_json=$(cat "${policy_file}")
  local policy_arg
  policy_arg=$(json_arg "${policy_json}")

  info "  Creating policy CAP-2026-v1 on policy-chaincode..."
  invoke_opekepe_ministry "policy-chaincode" "PolicyContract:CreatePolicy" "${policy_arg}"
  info "  ✓ Policy created."
}

# =============================================================================
# 2. FARMERS
# =============================================================================

# Αγρότες: AFM | FullName | Category | BirthYear
declare -A FARMER_NAME=( [800123456]="Νικόλαος Παπαδόπουλος" [600345678]="Δημήτρης Αλεξίου" [700234567]="Ελένη Γεωργίου" [711456789]="Σοφία Χαλκιά" [722567890]="Γιώργος Μαυρίδης" [633678901]="Αντώνης Βλαχάκης" [211789012]="Μαρία Κωνσταντίνου" )
declare -A FARMER_CAT=( [800123456]="PROFESSIONAL" [600345678]="YOUNG" [700234567]="PROFESSIONAL" [711456789]="YOUNG" [722567890]="PROFESSIONAL" [633678901]="PROFESSIONAL" [211789012]="PROFESSIONAL" )
declare -A FARMER_YEAR=( [800123456]=1975 [600345678]=2001 [700234567]=1982 [711456789]=1999 [722567890]=1969 [633678901]=1972 [211789012]=1985 )
declare -A FARMER_SCENARIO=( [800123456]="HAPPY_PATH_PROFESSIONAL" [600345678]="HAPPY_PATH_YOUNG" [700234567]="PENALTY_15PCT" [711456789]="YOUNG_ORGANIC" [722567890]="TAX_REJECTION" [633678901]="ESCALATION_MINISTRY" [211789012]="PAYMENT_FAILURE" )

FARMER_AFMS=(800123456 600345678 700234567 711456789 722567890 633678901 211789012)

seed_farmers() {
  section "Seeding Farmers (CA registration + on-chain)"

  source "${SCRIPT_DIR}/lib/farmer.sh"

  for afm in "${FARMER_AFMS[@]}"; do
    local name="${FARMER_NAME[$afm]}"
    local cat="${FARMER_CAT[$afm]}"
    local year="${FARMER_YEAR[$afm]}"
    local scenario="${FARMER_SCENARIO[$afm]}"

    info ""
    info "  ─── ${name} (AFM: ${afm}) [${scenario}] ───"
    _farmer_register_ca    "${afm}" "${name}" "${cat}" "${year}" || warn "    CA registration failed or already exists — continuing."
    _farmer_register_chain "${afm}" "${name}" "${cat}" "${year}" || warn "    On-chain registration failed or already exists — continuing."
    info "  ✓ Farmer ${afm} seeded."
  done
}

# =============================================================================
# 3. ENTITLEMENT REQUESTS
# =============================================================================

seed_entitlement_requests() {
  section "Seeding Entitlement Requests (ΚΑΠ περίοδος 2023-2027)"

  # ── Αγρότης 1: Νικόλαος Παπαδόπουλος ── HAPPY_PATH_PROFESSIONAL ──────────
  info "  Submitting: Νικόλαος Παπαδόπουλος (800123456) — 45.20 ha cotton+durum"
  _submit_entitlement_request '{"farmerId":"800123456","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_LA_4101_0012_001","hectares":22.50,"landUseCode":"AC"},{"parcelId":"GR_LA_4101_0023_001","hectares":12.70,"landUseCode":"AC"},{"parcelId":"GR_LA_4101_0045_001","hectares":10.00,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmRvXpNY8b3jfkHGzDpTKqR7wCLMnY4A9sXvUm5bE2PcNf","maaIpfsHashes":["QmTcYkLpWq2MnXbRfD8sJvNmG7hPeAcQz9kUr3wE5iVoBs"],"taxDeclarationIpfs":"QmNfGbKwLm8XzTvPcAqD5sYrHnJ3eUoMi7kWxCpR2vQtBg","insuranceCertIpfs":"QmUxKcPmRn7YzWqBsGvDfHjL4tEaNoQi9kCr5mV8pTwXeZ","titleDeedIpfsHashes":["QmWpJsLkMn9XzYrQcBtDfGvH5uEaNoMi8kCr7mV2pTwXeA","QmVqKrPmRn6YzTsQcBtDfGwH4uEaNpMi9kCr5mV8pTwYeB","QmXtNrKmLn8YzWqBsDfGvH3uFaNpMi7kCr5mV2pTwXeC"],"topographicIpfsHashes":["QmZpKsLmMn7XzYrQcBtDfGvH5uEaNoMi6kCr4mV9pTwXeD","QmAqJsLkMn8XzTrQcBtDfGvH6uEaNoMi5kCr3mV7pTwYeE"],"degreeIpfs":""}}'

  # ── Αγρότης 2: Δημήτρης Αλεξίου ── HAPPY_PATH_YOUNG ──────────────────────
  info "  Submitting: Δημήτρης Αλεξίου (600345678) — 18.50 ha wheat+protein (YOUNG)"
  _submit_entitlement_request '{"farmerId":"600345678","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_KI_5601_0234_001","hectares":12.00,"landUseCode":"AC"},{"parcelId":"GR_KI_5601_0235_001","hectares":6.50,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmBsKpLnMn9XzYrQcBtDfGvH5uEaNoMi8kCr6mV3pTwXeF","maaIpfsHashes":["QmCrJqLkNn7XzTrQcBtDfGvH4uFaNoMi7kCr5mV9pTwYeG"],"taxDeclarationIpfs":"QmDtKrPmRn8YzWsQcBtDfGwH3uEaNpMi6kCr4mV8pTwXeH","insuranceCertIpfs":"QmEuLrKmLn9XzYrQcBsDfGvH5uEaNoMi5kCr3mV7pTwXeI","titleDeedIpfsHashes":["QmFvMsJkMn7XzTsQcBtDfGvH6uFaNpMi4kCr2mV6pTwYeJ","QmGwNtLmMn8YzWqBtDfGvH4uEaNoMi9kCr7mV5pTwXeK"],"topographicIpfsHashes":["QmHxKsPmRn6YzTrQcBsDfGwH3uFaNpMi8kCr6mV4pTwXeL"],"degreeIpfs":"QmIyJqLkNn9XzYrQcBtDfGvH5uEaNoMi3kCr5mV9pTwYeM"}}'

  # ── Αγρότης 3: Ελένη Γεωργίου ── PENALTY_15PCT ───────────────────────────
  info "  Submitting: Ελένη Γεωργίου (700234567) — 30.00 ha olives (validated: 25.50)"
  _submit_entitlement_request '{"farmerId":"700234567","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_ME_2901_0078_001","hectares":8.50,"landUseCode":"PC"},{"parcelId":"GR_ME_2901_0079_001","hectares":10.00,"landUseCode":"PC"},{"parcelId":"GR_ME_2901_0080_001","hectares":7.00,"landUseCode":"AC"},{"parcelId":"GR_ME_2901_0081_001","hectares":4.50,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmJzKtLmNn8XzTrQcBtDfGvH4uFaNoMi9kCr8mV3pTwXeN","maaIpfsHashes":["QmKaLsKkMn9YzWsQcBsDfGwH5uEaNpMi7kCr2mV6pTwYeO"],"taxDeclarationIpfs":"QmLbMrPmRn7XzYrQcBtDfGvH3uFaNoMi6kCr5mV9pTwXeP","insuranceCertIpfs":"QmMcNtKmLn8YzTsQcBsDfGvH4uEaNoMi5kCr4mV8pTwXeQ","titleDeedIpfsHashes":["QmNdOuJkMn9XzWqBtDfGvH6uFaNpMi4kCr3mV7pTwYeR","QmOePvLmMn7YzTrQcBtDfGwH3uEaNoMi9kCr8mV2pTwXeS","QmPfQwKkNn8XzYsQcBsDfGvH5uFaNpMi8kCr7mV5pTwXeT","QmQgRxJmLn9YzWrQcBtDfGvH4uEaNoMi3kCr6mV4pTwYeU"],"topographicIpfsHashes":["QmRhSyKmMn7XzTsQcBsDfGwH3uFaNpMi7kCr5mV9pTwXeV","QmSiTzLkNn8YzWqBtDfGvH5uEaNoMi6kCr4mV8pTwYeW","QmTjUaJmMn9XzTrQcBtDfGvH4uFaNpMi5kCr3mV7pTwXeX"],"degreeIpfs":""}}'

  # ── Αγρότης 4: Σοφία Χαλκιά ── YOUNG_ORGANIC ─────────────────────────────
  info "  Submitting: Σοφία Χαλκιά (711456789) — 22.00 ha organic (YOUNG)"
  _submit_entitlement_request '{"farmerId":"711456789","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_HE_7101_0156_001","hectares":8.00,"landUseCode":"PC"},{"parcelId":"GR_HE_7101_0157_001","hectares":7.50,"landUseCode":"AC"},{"parcelId":"GR_HE_7101_0158_001","hectares":6.50,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmUkVbKmNn8YzTsQcBtDfGvH3uFaNoMi9kCr8mV2pTwXeY","maaIpfsHashes":["QmVlWcLmMn9XzWrQcBsDfGwH4uEaNpMi7kCr2mV5pTwYeZ"],"taxDeclarationIpfs":"QmWmXdJkNn7YzTrQcBtDfGvH5uFaNoMi6kCr5mV8pTwXeA2","insuranceCertIpfs":"QmXnYeKmLn8XzWsQcBsDfGvH3uEaNoMi5kCr4mV7pTwXeB2","titleDeedIpfsHashes":["QmYoZfJmMn9YzTsQcBtDfGwH4uFaNpMi4kCr3mV6pTwYeC2","QmZpAgLmNn7XzWrQcBsDfGvH6uEaNoMi9kCr8mV5pTwXeD2","QmAqBhKkNn8YzTrQcBtDfGvH4uFaNpMi8kCr7mV4pTwXeE2"],"topographicIpfsHashes":["QmBrCiJmLn9XzWsQcBsDfGwH3uEaNoMi3kCr6mV9pTwYeF2","QmCsDjKmMn7YzTrQcBtDfGvH5uFaNpMi7kCr5mV8pTwXeG2"],"degreeIpfs":"QmDtEkLkNn8XzWqBtDfGvH4uEaNoMi6kCr4mV7pTwYeH2"}}'

  # ── Αγρότης 5: Γιώργος Μαυρίδης ── TAX_REJECTION ────────────────────────
  info "  Submitting: Γιώργος Μαυρίδης (722567890) — 12.00 ha (θα απορριφθεί από AADE)"
  _submit_entitlement_request '{"farmerId":"722567890","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_AC_1301_0345_001","hectares":7.00,"landUseCode":"AC"},{"parcelId":"GR_AC_1301_0346_001","hectares":5.00,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmEuFlKmNn9YzTsQcBtDfGvH3uFaNoMi5kCr3mV6pTwXeI2","maaIpfsHashes":["QmFvGmLmMn7XzWrQcBsDfGwH5uEaNpMi9kCr8mV5pTwYeJ2"],"taxDeclarationIpfs":"QmGwHnJkNn8YzTrQcBtDfGvH4uFaNoMi8kCr7mV4pTwXeK2","insuranceCertIpfs":"QmHxIoKmLn9XzWsQcBsDfGvH3uEaNoMi7kCr6mV9pTwXeL2","titleDeedIpfsHashes":["QmIyJpJmMn7YzTsQcBtDfGwH4uFaNpMi6kCr5mV8pTwYeM2","QmJzKqLmNn8XzWrQcBsDfGvH5uEaNoMi5kCr4mV7pTwXeN2"],"topographicIpfsHashes":["QmKaLrKkNn9YzTrQcBtDfGvH3uFaNpMi4kCr3mV6pTwXeO2"],"degreeIpfs":""}}'

  # ── Αγρότης 6: Αντώνης Βλαχάκης ── ESCALATION_MINISTRY ──────────────────
  info "  Submitting: Αντώνης Βλαχάκης (633678901) — 210.50 ha cotton (escalation)"
  _submit_entitlement_request '{"farmerId":"633678901","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_KA_6401_0012_001","hectares":55.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0013_001","hectares":48.50,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0014_001","hectares":42.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0015_001","hectares":35.00,"landUseCode":"AC"},{"parcelId":"GR_KA_6401_0016_001","hectares":30.00,"landUseCode":"AC"}],"documents":{"identityIpfs":"QmLbMsKmNn8YzWsQcBtDfGvH4uFaNoMi9kCr8mV3pTwXeP2","maaIpfsHashes":["QmMcNtLmMn9XzTrQcBsDfGwH5uEaNpMi7kCr2mV6pTwYeQ2"],"taxDeclarationIpfs":"QmNdOuJkNn7YzWrQcBtDfGvH3uFaNoMi6kCr5mV9pTwXeR2","insuranceCertIpfs":"QmOePvKmLn8XzTsQcBsDfGvH4uEaNoMi5kCr4mV8pTwXeS2","titleDeedIpfsHashes":["QmPfQwJmMn9YzWsQcBtDfGwH4uFaNpMi4kCr3mV7pTwYeT2","QmQgRxLmNn7XzTrQcBsDfGvH6uEaNoMi9kCr8mV2pTwXeU2","QmRhSyKkNn8YzWrQcBtDfGvH4uFaNpMi8kCr7mV5pTwXeV2","QmSiTzJmLn9XzTsQcBsDfGwH3uEaNoMi3kCr6mV4pTwYeW2","QmTjUaKmMn7YzWsQcBtDfGvH5uFaNpMi7kCr5mV9pTwXeX2"],"topographicIpfsHashes":["QmUkVbLkNn8XzTrQcBsDfGvH4uEaNoMi6kCr4mV8pTwXeY2","QmVlWcJmMn9YzWsQcBtDfGwH4uFaNpMi5kCr3mV7pTwYeZ2","QmWmXdKmNn7XzTsQcBsDfGvH6uEaNoMi9kCr8mV6pTwXeA3","QmXnYeLkNn8YzWrQcBtDfGvH3uFaNpMi8kCr7mV5pTwYeB3","QmYoZfJmMn9XzTsQcBsDfGwH4uEaNoMi3kCr6mV4pTwXeC3"],"degreeIpfs":""}}'

  # ── Αγρότης 7: Μαρία Κωνσταντίνου ── PAYMENT_FAILURE ────────────────────
  info "  Submitting: Μαρία Κωνσταντίνου (211789012) — 28.30 ha (bank failure)"
  _submit_entitlement_request '{"farmerId":"211789012","kapPeriod":"2023-2027","declaredParcels":[{"parcelId":"GR_EU_0801_0567_001","hectares":10.50,"landUseCode":"AC"},{"parcelId":"GR_EU_0801_0568_001","hectares":9.80,"landUseCode":"AC"},{"parcelId":"GR_EU_0801_0569_001","hectares":8.00,"landUseCode":"PC"}],"documents":{"identityIpfs":"QmZpAgKmNn8YzWsQcBtDfGvH5uFaNoMi9kCr8mV3pTwXeD3","maaIpfsHashes":["QmAqBhLmNn9XzTrQcBsDfGwH4uEaNpMi7kCr2mV6pTwYeE3"],"taxDeclarationIpfs":"QmBrCiJkNn7YzWrQcBtDfGvH3uFaNoMi6kCr5mV9pTwXeF3","insuranceCertIpfs":"QmCsDjKmLn8XzTsQcBsDfGvH4uEaNoMi5kCr4mV8pTwXeG3","titleDeedIpfsHashes":["QmDtEkJmMn9YzWsQcBtDfGwH4uFaNpMi4kCr3mV7pTwYeH3","QmEuFlLmNn7XzTrQcBsDfGvH6uEaNoMi9kCr8mV2pTwXeI3","QmFvGmKkNn8YzWrQcBtDfGvH4uFaNpMi8kCr7mV5pTwXeJ3"],"topographicIpfsHashes":["QmGwHnJmLn9XzTsQcBsDfGwH3uEaNoMi3kCr6mV4pTwYeK3","QmHxIoKmMn7YzWsQcBtDfGvH5uFaNpMi7kCr5mV9pTwXeL3"],"degreeIpfs":""}}'

  info ""
  info "✓ Όλα τα entitlement requests υποβλήθηκαν."
}

_submit_entitlement_request() {
  local req_json=$1
  local req_arg
  req_arg=$(json_arg "${req_json}")
  invoke_opekepe "entitlement-chaincode" "EntitlementRequestContract:SubmitEntitlementRequest" "${req_arg}" || true
}

# =============================================================================
# 4. SUBSIDY APPLICATIONS (ΕΑΕ 2026)
# =============================================================================

seed_subsidy_applications() {
  section "Seeding Subsidy Applications (ΕΑΕ 2026)"

  # ── Αγρότης 1: Νικόλαος Παπαδόπουλος ──
  info "  Submitting ΕΑΕ: Νικόλαος Παπαδόπουλος (800123456) — BISS+CRISS+CIS-COTTON+CIS-DURUM"
  _submit_application '{"farmerId":"800123456","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_LA_4101_0012_001","declaredHa":22.50,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-COTTON"]},{"parcelId":"GR_LA_4101_0023_001","declaredHa":12.70,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_LA_4101_0045_001","declaredHa":10.00,"cropCode":"DURUM_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CIS-DURUM"]}],"requestedSchemes":["BISS","CRISS","CIS-COTTON","CIS-DURUM"]}'

  # ── Αγρότης 2: Δημήτρης Αλεξίου ──
  info "  Submitting ΕΑΕ: Δημήτρης Αλεξίου (600345678) — BISS+CRISS+CIS-YF+CIS-PROTEIN"
  _submit_application '{"farmerId":"600345678","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_KI_5601_0234_001","declaredHa":12.00,"cropCode":"SOFT_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-YF"]},{"parcelId":"GR_KI_5601_0235_001","declaredHa":6.50,"cropCode":"PROTEIN_PEA","landUseType":"AC","eligibleSchemes":["BISS","CIS-PROTEIN","CIS-YF"]}],"requestedSchemes":["BISS","CRISS","CIS-YF","CIS-PROTEIN"]}'

  # ── Αγρότης 3: Ελένη Γεωργίου ──
  info "  Submitting ΕΑΕ: Ελένη Γεωργίου (700234567) — BISS+CRISS+CIS-PROTEIN (30 ha declared)"
  _submit_application '{"farmerId":"700234567","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_ME_2901_0078_001","declaredHa":8.50,"cropCode":"OLIVE","landUseType":"PC","eligibleSchemes":["BISS"]},{"parcelId":"GR_ME_2901_0079_001","declaredHa":10.00,"cropCode":"OLIVE","landUseType":"PC","eligibleSchemes":["BISS","CRISS"]},{"parcelId":"GR_ME_2901_0080_001","declaredHa":7.00,"cropCode":"PROTEIN_PEA","landUseType":"AC","eligibleSchemes":["BISS","CIS-PROTEIN"]},{"parcelId":"GR_ME_2901_0081_001","declaredHa":4.50,"cropCode":"SOFT_WHEAT","landUseType":"AC","eligibleSchemes":["BISS"]}],"requestedSchemes":["BISS","CRISS","CIS-PROTEIN"]}'

  # ── Αγρότης 4: Σοφία Χαλκιά ──
  info "  Submitting ΕΑΕ: Σοφία Χαλκιά (711456789) — BISS+ECO-ORGANIC+ORG-MAINTAIN+CIS-YF"
  _submit_application '{"farmerId":"711456789","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_HE_7101_0156_001","declaredHa":8.00,"cropCode":"OLIVE_ORGANIC","landUseType":"PC","eligibleSchemes":["BISS","ECO-ORGANIC","ORG-MAINTAIN","CIS-YF"]},{"parcelId":"GR_HE_7101_0157_001","declaredHa":7.50,"cropCode":"SOFT_WHEAT_ORGANIC","landUseType":"AC","eligibleSchemes":["BISS","ECO-ORGANIC","CIS-YF"]},{"parcelId":"GR_HE_7101_0158_001","declaredHa":6.50,"cropCode":"VEGETABLE_ORGANIC","landUseType":"AC","eligibleSchemes":["BISS","ECO-ORGANIC","CIS-YF"]}],"requestedSchemes":["BISS","ECO-ORGANIC","ORG-MAINTAIN","CIS-YF"]}'

  # ── Αγρότης 5: Γιώργος Μαυρίδης ──
  info "  Submitting ΕΑΕ: Γιώργος Μαυρίδης (722567890) — BISS+CRISS (θα απορριφθεί)"
  _submit_application '{"farmerId":"722567890","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_AC_1301_0345_001","declaredHa":7.00,"cropCode":"SOFT_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CRISS"]},{"parcelId":"GR_AC_1301_0346_001","declaredHa":5.00,"cropCode":"CORN","landUseType":"AC","eligibleSchemes":["BISS"]}],"requestedSchemes":["BISS","CRISS"]}'

  # ── Αγρότης 6: Αντώνης Βλαχάκης ──
  info "  Submitting ΕΑΕ: Αντώνης Βλαχάκης (633678901) — BISS+CRISS+CIS-COTTON+CIS-DURUM (escalation)"
  _submit_application '{"farmerId":"633678901","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_KA_6401_0012_001","declaredHa":55.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0013_001","declaredHa":48.50,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0014_001","declaredHa":42.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0015_001","declaredHa":35.00,"cropCode":"COTTON","landUseType":"AC","eligibleSchemes":["BISS","CIS-COTTON"]},{"parcelId":"GR_KA_6401_0016_001","declaredHa":30.00,"cropCode":"DURUM_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CIS-DURUM"]}],"requestedSchemes":["BISS","CRISS","CIS-COTTON","CIS-DURUM"]}'

  # ── Αγρότης 7: Μαρία Κωνσταντίνου ──
  info "  Submitting ΕΑΕ: Μαρία Κωνσταντίνου (211789012) — BISS+CRISS+CIS-DURUM (bank failure)"
  _submit_application '{"farmerId":"211789012","kapPeriod":"2023-2027","submissionYear":2026,"declaredParcels":[{"parcelId":"GR_EU_0801_0567_001","declaredHa":10.50,"cropCode":"DURUM_WHEAT","landUseType":"AC","eligibleSchemes":["BISS","CRISS","CIS-DURUM"]},{"parcelId":"GR_EU_0801_0568_001","declaredHa":9.80,"cropCode":"CORN","landUseType":"AC","eligibleSchemes":["BISS","CRISS"]},{"parcelId":"GR_EU_0801_0569_001","declaredHa":8.00,"cropCode":"OLIVE","landUseType":"PC","eligibleSchemes":["BISS"]}],"requestedSchemes":["BISS","CRISS","CIS-DURUM"]}'

  info ""
  info "✓ Όλες οι ΕΑΕ αιτήσεις υποβλήθηκαν."
  info "  Το επόμενο βήμα είναι να τρέξουν τα backends (Plan 6) για να συνεχιστεί η ροή."
}

_submit_application() {
  local app_json=$1
  local app_arg
  app_arg=$(json_arg "${app_json}")
  invoke_opekepe "subsidy-chaincode" "ApplicationContract:RegisterApplication" "${app_arg}" || true
}

# =============================================================================
# 5. STATUS QUERIES
# =============================================================================

seed_status() {
  section "Κατάσταση αγροτών στο World State"

  for afm in "${FARMER_AFMS[@]}"; do
    local name="${FARMER_NAME[$afm]}"
    local scenario="${FARMER_SCENARIO[$afm]}"
    echo ""
    echo "─── ${name} (${afm}) [${scenario}] ───"

    echo "  [Farmer profile]"
    query_opekepe "entitlement-chaincode" "FarmerContract:GetFarmer" "\"${afm}\""

    echo "  [Entitlement request]"
    query_opekepe "entitlement-chaincode" "EntitlementQueryContract:GetFarmerEntitlements" \
      "\"${afm}\",\"2023-2027\""
  done
}

query_farmer() {
  local afm=$1
  echo "─── Farmer ${afm} ───"
  echo "[Farmer profile]"
  query_opekepe "entitlement-chaincode" "FarmerContract:GetFarmer" "\"${afm}\""
  echo "[Entitlement summary]"
  query_opekepe "entitlement-chaincode" "EntitlementQueryContract:GetFarmerEntitlements" "\"${afm}\",\"2023-2027\""
}

# =============================================================================
# DISPATCH
# =============================================================================

case "${1:-help}" in
  all)
    seed_policy
    seed_farmers
    seed_entitlement_requests
    seed_subsidy_applications
    ;;
  policy)
    seed_policy
    ;;
  farmers)
    seed_farmers
    ;;
  entitlements)
    seed_entitlement_requests
    ;;
  applications)
    seed_subsidy_applications
    ;;
  status)
    seed_status
    ;;
  farmer)
    [ -z "${2:-}" ] && { error "Usage: seed.sh farmer <afm>"; exit 1; }
    query_farmer "${2}"
    ;;
  help|*)
    echo ""
    echo "  Χρήση: seed.sh <command>"
    echo ""
    echo "  Εντολές:"
    echo "    all           Policy + Farmers + Entitlement Requests + ΕΑΕ Applications"
    echo "    policy        Μόνο CAP-2026-v1 policy (AND OPEKEPE+Ministry)"
    echo "    farmers       Εγγραφή 7 αγροτών (CA + on-chain)"
    echo "    entitlements  Υποβολή αιτημάτων δικαιωμάτων ΚΑΠ 2023-2027"
    echo "    applications  Υποβολή ΕΑΕ αιτήσεων 2026"
    echo "    status        Query κατάσταση κάθε αγρότη"
    echo "    farmer <afm>  Query ένα συγκεκριμένο αγρότη"
    echo ""
    echo "  Αγρότες:"
    echo "    800123456  Νικόλαος Παπαδόπουλος  PROFESSIONAL  Σενάριο: HAPPY_PATH"
    echo "    600345678  Δημήτρης Αλεξίου        YOUNG         Σενάριο: HAPPY_PATH_YOUNG"
    echo "    700234567  Ελένη Γεωργίου          PROFESSIONAL  Σενάριο: PENALTY_15PCT"
    echo "    711456789  Σοφία Χαλκιά            YOUNG         Σενάριο: YOUNG_ORGANIC"
    echo "    722567890  Γιώργος Μαυρίδης        PROFESSIONAL  Σενάριο: TAX_REJECTION"
    echo "    633678901  Αντώνης Βλαχάκης        PROFESSIONAL  Σενάριο: ESCALATION_MINISTRY"
    echo "    211789012  Μαρία Κωνσταντίνου      PROFESSIONAL  Σενάριο: PAYMENT_FAILURE"
    echo ""
    ;;
esac

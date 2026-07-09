#!/bin/bash
# farmer-enroll.sh — Εκτελείται από τον ΑΓΡΟΤΗ τοπικά για να αποκτήσει Fabric ταυτότητα.
#
# Τι κάνει:
#   1. Παράγει keypair ΤΟΠΙΚΑ (το private key δεν φεύγει ποτέ από αυτό το μηχάνημα)
#   2. Στέλνει CSR στην OPEKEPE CA
#   3. Αποθηκεύει certificate + private key στον τοπικό φάκελο wallet/
#
# Προϋποθέσεις:
#   - Να έχεις εγκατεστημένο το fabric-ca-client binary
#   - Να έχεις λάβει από τον OPEKEPE admin: FABRIC_ID, CA_URL, CA_CERT
#
# Χρήση:
#   ./farmer-enroll.sh \
#     --fabric-id farmer_123456789 \
#     --ca-url    https://farmer_123456789:tmppassword@localhost:7054 \
#     --ca-cert   /path/to/ca-cert.pem \
#     [--wallet-dir ./my-wallet]

set -euo pipefail

# ─── Defaults ─────────────────────────────────────────────────────────────────

FABRIC_ID=""
CA_URL=""
CA_CERT=""
WALLET_DIR=""

# ─── Parse args ───────────────────────────────────────────────────────────────

while [[ $# -gt 0 ]]; do
  case "$1" in
    --fabric-id)  FABRIC_ID="$2";  shift 2 ;;
    --ca-url)     CA_URL="$2";     shift 2 ;;
    --ca-cert)    CA_CERT="$2";    shift 2 ;;
    --wallet-dir) WALLET_DIR="$2"; shift 2 ;;
    *)
      echo "Unknown flag: $1"
      echo "Usage: $0 --fabric-id <ID> --ca-url <URL> --ca-cert <CERT> [--wallet-dir <DIR>]"
      exit 1
      ;;
  esac
done

# ─── Validate ─────────────────────────────────────────────────────────────────

if [ -z "${FABRIC_ID}" ] || [ -z "${CA_URL}" ] || [ -z "${CA_CERT}" ]; then
  echo ""
  echo "  Χρήση:"
  echo "    $0 --fabric-id farmer_<ΑΦΜ> --ca-url <URL_με_credentials> --ca-cert <path/to/ca-cert.pem>"
  echo ""
  echo "  Παράδειγμα:"
  echo "    $0 \\"
  echo "      --fabric-id farmer_123456789 \\"
  echo "      --ca-url    https://farmer_123456789:abc123@localhost:7054 \\"
  echo "      --ca-cert   /tmp/opekepe-ca-cert.pem"
  echo ""
  exit 1
fi

if [ ! -f "${CA_CERT}" ]; then
  echo "ERROR: CA cert not found: ${CA_CERT}"
  exit 1
fi

WALLET_DIR="${WALLET_DIR:-${HOME}/.opekepe-wallet/${FABRIC_ID}}"

# ─── Enroll ───────────────────────────────────────────────────────────────────

echo ""
echo "══ OPEKEPE-HLF Farmer Enrollment ══"
echo ""
echo "  Fabric ID  : ${FABRIC_ID}"
echo "  Wallet dir : ${WALLET_DIR}"
echo "  CA cert    : ${CA_CERT}"
echo ""

mkdir -p "${WALLET_DIR}"

# Το keypair παράγεται εδώ τοπικά από το fabric-ca-client.
# Το private key αποθηκεύεται στο WALLET_DIR/keystore/ και δεν φεύγει πουθενά.
fabric-ca-client enroll \
  -u "${CA_URL}" \
  --caname "ca.opekepe" \
  --tls.certfiles "${CA_CERT}" \
  -M "${WALLET_DIR}" \
  2>&1

echo ""
echo "  ✓ Enrollment ολοκληρώθηκε."
echo ""
echo "  Αρχεία ταυτότητάς σου:"
echo "    Private key  : ${WALLET_DIR}/keystore/   ← μην το μοιραστείς ποτέ"
echo "    Certificate  : ${WALLET_DIR}/signcerts/"
echo "    CA cert      : ${WALLET_DIR}/cacerts/"
echo ""
echo "  Για να υπογράψεις transactions θα χρειαστείς:"
echo "    CORE_PEER_MSPCONFIGPATH=${WALLET_DIR}"
echo ""

# ─── NodeOUs config.yaml (απαιτείται από peer CLI για OU classification) ──────

CA_CERT_FILENAME=$(ls "${WALLET_DIR}/cacerts/" | head -1)
cat > "${WALLET_DIR}/config.yaml" <<EOF
NodeOUs:
  Enable: true
  ClientOUIdentifier:
    Certificate: cacerts/${CA_CERT_FILENAME}
    OrganizationalUnitIdentifier: client
  PeerOUIdentifier:
    Certificate: cacerts/${CA_CERT_FILENAME}
    OrganizationalUnitIdentifier: peer
  AdminOUIdentifier:
    Certificate: cacerts/${CA_CERT_FILENAME}
    OrganizationalUnitIdentifier: admin
  OrdererOUIdentifier:
    Certificate: cacerts/${CA_CERT_FILENAME}
    OrganizationalUnitIdentifier: orderer
EOF
echo "  ✓ config.yaml (NodeOUs) δημιουργήθηκε."

# ─── Permissions: private key μόνο ο ιδιοκτήτης ──────────────────────────────

if [ -d "${WALLET_DIR}/keystore" ]; then
  chmod 700 "${WALLET_DIR}/keystore"
  find "${WALLET_DIR}/keystore" -type f -exec chmod 600 {} \;
  echo "  ✓ Permissions hardened (keystore: 700, keys: 600)"
fi

echo ""

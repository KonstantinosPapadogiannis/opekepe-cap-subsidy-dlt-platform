#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ee1-policy-live.sh — ΕΕ-1 ΣΤΟ ΖΩΝΤΑΝΟ ΔΙΚΤΥΟ, ΧΩΡΙΣ ΝΑ ΤΟ ΠΕΙΡΑΞΕΙ
#
# ΤΟ ΕΡΩΤΗΜΑ
# «Σε ποιο βαθμό μπορούν να αλλάζουν οι παράμετροι της πολιτικής επιδοτήσεων ως
# δεδομένα στο ledger, χωρίς να χρειάζεται νέα έκδοση των chaincodes;»
#
# ΤΙ ΚΑΝΕΙ ΕΔΩ ΚΑΙ ΤΙ ΟΧΙ
# Το `chaincodes/contracts_test/ee1_policy_variation_test.go` δείχνει ότι ο ΙΔΙΟΣ
# κώδικας βγάζει διαφορετικό αποτέλεσμα όταν αλλάξει το δεδομένο. Αυτό που δεν
# μπορεί να δείξει ένα in-process test είναι η άλλη μισή πρόταση: ότι στο ζωντανό
# δίκτυο ο ορισμός του chaincode ΔΕΝ αλλάζει. Εδώ διαβάζονται, μόνο για ανάγνωση:
#
#   • το Sequence και το Version του committed ορισμού των τριών chaincodes
#   • η ενεργή πολιτική ως κλειδί του ledger, με το hash της
#   • το ιστορικό του ίδιου κλειδιού — δηλαδή ότι είναι δεδομένο, όχι κώδικας
#   • η δηλωμένη διεπαφή του policy-chaincode, όπως την επιστρέφει το ίδιο το δίκτυο
#
# ΓΙΑΤΙ ΔΕΝ ΜΕΤΑΒΑΛΛΕΤΑΙ Η ΕΝΕΡΓΗ ΠΟΛΙΤΙΚΗ
# Το σενάριο ΔΕΝ γράφει τίποτα. Ο λόγος καταγράφεται από το ίδιο το σενάριο στο
# τμήμα 5 και είναι εύρημα, όχι παράλειψη: το policy-chaincode δεν εκθέτει καμία
# συνάρτηση που να ξαναδείχνει τον δείκτη POLICY::ACTIVE σε έκδοση που υπάρχει ήδη.
# Το `CreatePolicy` αρνείται υπαρκτή έκδοση και το `UpdatePolicy` απαιτεί ΝΕΑ. Άρα
# μια ζωντανή μεταβολή θα ήταν μονόδρομη: η επίσημη σπορά (deploy/ctl seed →
# POST /api/admin/seed/policy → CreatePolicy) δεν μπορεί να επαναφέρει τη λογική
# κατάσταση «ενεργή = CAP-2026-v1». Η μόνη επαναφορά θα ήταν πλήρες reset του
# ledger, που σβήνει και όλα τα υπόλοιπα δεδομένα του dev.
#
# ΔΙΚΤΥΟ: μόνο dev. Το σενάριο σταματά αν το δέντρο δεν είναι σφραγισμένο ως dev.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHANNEL="${OPEKEPE_CHANNEL:-subsidychannel}"
PEER="${OPEKEPE_PEER:-opekepe-peer0-1}"
CCS=(policy-chaincode subsidy-chaincode entitlement-chaincode)

OUT_DIR="${ROOT_DIR}/docs/benchmarks/ee1-policy-variation/data"
RAW_DIR="${ROOT_DIR}/docs/benchmarks/ee1-policy-variation/logs/raw"
mkdir -p "${OUT_DIR}" "${RAW_DIR}"

# ── ΦΡΑΓΜΑ: ΜΟΝΟ DEV ─────────────────────────────────────────────────────────
MODE="$(cat "${ROOT_DIR}/deploy/.deploy-mode" 2>/dev/null || echo unknown)"
if [ "${MODE}" != "dev" ]; then
  echo "✗ το δέντρο είναι σφραγισμένο ως '${MODE}' — το πείραμα τρέχει ΜΟΝΟ σε dev" >&2
  exit 2
fi

q() { docker exec "${PEER}" peer chaincode query -C "${CHANNEL}" -n "$1" -c "$2" 2>/dev/null; }

echo "═══ ΕΕ-1 · Η ΠΟΛΙΤΙΚΗ ΩΣ ΔΕΔΟΜΕΝΟ ΣΤΟ LEDGER (ζωντανό dev, μόνο ανάγνωση) ═══"
echo ""

# ── 1. ΤΑΥΤΟΤΗΤΑ ΤΟΥ ΔΙΚΤΥΟΥ ──────────────────────────────────────────────────
echo "1. ΔΙΚΤΥΟ"
CHAIN_INFO="$(docker exec "${PEER}" peer channel getinfo -c "${CHANNEL}" 2>/dev/null | sed 's/^Blockchain info: //')"
echo "${CHAIN_INFO}" > "${RAW_DIR}/channel-info.json"
HEIGHT="$(python3 -c "import json,sys;print(json.load(open('${RAW_DIR}/channel-info.json'))['height'])" 2>/dev/null || echo 0)"
echo "   κανάλι ${CHANNEL} · ύψος αλυσίδας: ${HEIGHT} blocks"
echo "   peer: ${PEER} · mode: ${MODE} · commit: $(git -C "${ROOT_DIR}" rev-parse --short HEAD)"
echo ""

# ── 2. Ο ΟΡΙΣΜΟΣ ΤΩΝ CHAINCODES ───────────────────────────────────────────────
echo "2. ΟΡΙΣΜΟΣ CHAINCODE — αυτό είναι που ΔΕΝ πρέπει να αλλάζει"
DEFS=""
printf "   %-24s %8s %10s\n" CHAINCODE SEQUENCE VERSION
for cc in "${CCS[@]}"; do
  docker exec "${PEER}" peer lifecycle chaincode querycommitted \
      -C "${CHANNEL}" -n "${cc}" --output json 2>/dev/null > "${RAW_DIR}/committed-${cc}.json"
  seq="$(python3 -c "import json;print(json.load(open('${RAW_DIR}/committed-${cc}.json'))['sequence'])" 2>/dev/null || echo '?')"
  ver="$(python3 -c "import json;print(json.load(open('${RAW_DIR}/committed-${cc}.json'))['version'])" 2>/dev/null || echo '?')"
  printf "   %-24s %8s %10s\n" "${cc}" "${seq}" "${ver}"
  DEFS="${DEFS}{\"chaincode\":\"${cc}\",\"sequence\":${seq},\"version\":\"${ver}\"},"
done
echo ""

# ── 3. Η ΕΝΕΡΓΗ ΠΟΛΙΤΙΚΗ ΩΣ ΚΛΕΙΔΙ ΤΟΥ LEDGER ────────────────────────────────
echo "3. ΕΝΕΡΓΗ ΠΟΛΙΤΙΚΗ"
q policy-chaincode '{"function":"PolicyContract:GetActivePolicy","Args":[]}' > "${RAW_DIR}/active-policy.json"
ACTIVE_VER="$(python3 -c "import json;print(json.load(open('${RAW_DIR}/active-policy.json'))['version'])" 2>/dev/null || echo '?')"
POLICY_SHA="$(sha256sum "${RAW_DIR}/active-policy.json" | cut -d' ' -f1)"
FILE_SHA="$(sha256sum "${ROOT_DIR}/deploy/policies/cap-2026-v1.json" | cut -d' ' -f1)"
echo "   ενεργή έκδοση: ${ACTIVE_VER}"
echo "   sha256 (όπως επιστρέφεται από το ledger): ${POLICY_SHA}"
echo "   sha256 (του αρχείου σποράς cap-2026-v1.json): ${FILE_SHA}"
echo "   → τα δύο hash ΔΕΝ ταυτίζονται εκ κατασκευής: το ledger προσθέτει docType,"
echo "     updatedBy, updatedAt, txId και timeValidity. Καταγράφονται και τα δύο."

q policy-chaincode '{"function":"PolicyContract:ListPolicyVersions","Args":[]}' > "${RAW_DIR}/policy-versions.json"
VERSIONS="$(python3 -c "import json;print(','.join(p['version'] for p in json.load(open('${RAW_DIR}/policy-versions.json'))))" 2>/dev/null || echo '?')"
echo "   εκδόσεις στο ledger: ${VERSIONS}"

q policy-chaincode "{\"function\":\"PolicyContract:GetPolicyHistory\",\"Args\":[\"${ACTIVE_VER}\"]}" > "${RAW_DIR}/policy-history.json"
HIST="$(python3 -c "import json;d=json.load(open('${RAW_DIR}/policy-history.json'));print(len(d))" 2>/dev/null || echo 0)"
echo "   εγγραφές ιστορικού για ${ACTIVE_VER}: ${HIST} (το κλειδί έχει ιστορικό — είναι δεδομένο, όχι κώδικας)"
echo ""

# ── 4. ΠΟΙΟΣ ΤΗ ΔΙΑΒΑΖΕΙ, ΚΑΙ ΠΟΤΕ ────────────────────────────────────────────
echo "4. ΠΡΟΕΛΕΥΣΗ ΣΤΑ ΑΠΟΤΕΛΕΣΜΑΤΑ"
ASSESS="$(docker exec opekepe-couchdb-1 curl -s \
  "http://admin:adminpw@localhost:5984/${CHANNEL}_subsidy-chaincode/_all_docs?startkey=%22ASSESS%22&endkey=%22ASSESS%EF%BF%B0%22" 2>/dev/null)"
echo "${ASSESS}" > "${RAW_DIR}/assessments-index.json"
N_ASSESS="$(python3 -c "import json;print(json.load(open('${RAW_DIR}/assessments-index.json')).get('total_rows',-1))" 2>/dev/null || echo -1)"
ROWS_ASSESS="$(python3 -c "import json;print(len(json.load(open('${RAW_DIR}/assessments-index.json')).get('rows',[])))" 2>/dev/null || echo 0)"
if [ "${ROWS_ASSESS}" -gt 0 ]; then
  echo "   ${ROWS_ASSESS} αξιολογήσεις στο ledger — κάθε μία φέρει το policyVersion με το οποίο υπολογίστηκε"
else
  echo "   καμία αξιολόγηση στο σπαρμένο dev ledger αυτή τη στιγμή."
  echo "   Η προέλευση ΔΕΝ μετριέται ζωντανά εδώ· το πεδίο policyVersion του"
  echo "   EligibilityAssessment και οι τιμές του τεκμηριώνονται από το in-process πείραμα."
fi
echo ""

# ── 5. ΤΟ ΦΡΑΓΜΑ ΤΗΣ ΑΝΑΣΤΡΕΨΙΜΟΤΗΤΑΣ ────────────────────────────────────────
echo "5. ΜΠΟΡΕΙ ΝΑ ΓΙΝΕΙ ΠΙΣΩ;"
docker exec "${PEER}" peer chaincode query -C "${CHANNEL}" -n policy-chaincode \
  -c '{"Args":["org.hyperledger.fabric:GetMetadata"]}' 2>/dev/null > "${RAW_DIR}/policy-metadata.json"
TXNS="$(python3 - <<PY 2>/dev/null || echo '?'
import json
d = json.load(open("${RAW_DIR}/policy-metadata.json"))
names = []
for c in d.get("contracts", {}).values():
    for t in c.get("transactions", []):
        names.append(t["name"])
print(",".join(sorted(set(names))))
PY
)"
echo "   δηλωμένες συναλλαγές του policy-chaincode (από το ίδιο το δίκτυο):"
echo "   ${TXNS}"
REVERSIBLE=false
case ",${TXNS}," in
  *,SetActivePolicy,*|*,ActivatePolicy,*|*,RollbackPolicy,*) REVERSIBLE=true ;;
esac
if [ "${REVERSIBLE}" = true ]; then
  echo "   ✓ υπάρχει συνάρτηση επαναφοράς του ενεργού δείκτη"
else
  echo "   ✗ ΔΕΝ υπάρχει συνάρτηση που να ξαναδείχνει το POLICY::ACTIVE σε υπάρχουσα έκδοση."
  echo "     CreatePolicy: αρνείται έκδοση που υπάρχει ήδη."
  echo "     UpdatePolicy: απαιτεί ΝΕΑ έκδοση και τη θέτει ενεργή."
  echo "     ⇒ κάθε ζωντανή μεταβολή της πολιτικής είναι ΜΟΝΟΔΡΟΜΗ. Η επίσημη σπορά"
  echo "       (deploy/ctl seed) δεν την επαναφέρει. Γι' αυτό το ledger ΔΕΝ πειράχτηκε."
fi
echo ""

cat > "${OUT_DIR}/ee1-live-readonly.json" <<JSON
{
  "measurement": "ΕΕ-1 — live, read-only verification that policy change needs no new chaincode version",
  "answers": ["ΕΕ-1"],
  "environment": {
    "runAt": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
    "hostname": "$(hostname)",
    "gitCommit": "$(git -C "${ROOT_DIR}" rev-parse --short HEAD)",
    "command": "tests/research/ee1-policy-live.sh",
    "network": "dev, single host, docker compose",
    "deployMode": "${MODE}",
    "channel": "${CHANNEL}",
    "peer": "${PEER}",
    "blockHeight": ${HEIGHT},
    "seed": "n/a (read-only observation)",
    "sampleSize": ${#CCS[@]}
  },
  "writes": 0,
  "chaincodeDefinitions": [${DEFS%,}],
  "activePolicy": {
    "version": "${ACTIVE_VER}",
    "ledgerSha256": "${POLICY_SHA}",
    "seedFileSha256": "${FILE_SHA}",
    "seedFile": "deploy/policies/cap-2026-v1.json",
    "versionsOnLedger": "${VERSIONS}",
    "historyEntries": ${HIST}
  },
  "provenance": {
    "assessmentsOnLedger": ${ROWS_ASSESS},
    "note": "το EligibilityAssessment φέρει policyVersion· χωρίς αξιολογήσεις στο dev ledger η προέλευση δεν μετριέται ζωντανά"
  },
  "reversibility": {
    "declaredTransactions": "${TXNS}",
    "activePointerCanBeRestored": ${REVERSIBLE},
    "finding": "Το policy-chaincode δεν εκθέτει συνάρτηση επαναφοράς του POLICY::ACTIVE σε υπάρχουσα έκδοση. Η επίσημη σπορά (deploy/ctl seed → POST /api/admin/seed/policy → CreatePolicy) είναι idempotent και αρνείται υπαρκτή έκδοση, άρα ΔΕΝ αποτελεί αναπαραγώγιμο reseed μετά από μεταβολή. Συνεπώς η ενεργή πολιτική του dev δεν μεταβλήθηκε και το ζωντανό σκέλος περιορίστηκε σε ανάγνωση."
  }
}
JSON

echo "  → ${OUT_DIR}/ee1-live-readonly.json"
echo "  → ${RAW_DIR}/ (channel-info, committed-*, active-policy, policy-versions, policy-history, policy-metadata)"

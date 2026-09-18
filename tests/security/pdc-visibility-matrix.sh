#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# pdc-visibility-matrix.sh — ΕΕ-3: ΕΠΙΛΕΚΤΙΚΗ ΠΡΟΣΒΑΣΗ ΣΕ ΙΔΙΩΤΙΚΑ ΔΕΔΟΜΕΝΑ
#
# Επεκτείνει το pdc-isolation.sh (που παραμένει ως έχει) σε τρία σημεία:
#
#   1. Απογράφει ΠΟΙΕΣ συλλογές γράφονται πραγματικά από τα συμβόλαια, ώστε καμία
#      ανενεργή συλλογή να μη μετρηθεί ως ενεργή ροή. Η απογραφή προκύπτει από
#      grep πάνω στον κώδικα, όχι από δήλωση μέσα στο σενάριο.
#
#   2. Προσθέτει την κατηγορία `no-peer`: η FarmersMSP είναι client-only οργανισμός
#      (deploy/topology.conf) και δεν έχει peer. Η άρνηση εκεί είναι γεγονός
#      τοπολογίας, ΟΧΙ απόφαση πολιτικής της συλλογής. Το σενάριο προσθέτει και μια
#      δεύτερη μέτρηση για τη FarmersMSP, από ΞΕΝΟ peer, όπου η απόφαση είναι
#      πραγματικά της πολιτικής.
#
#   3. Προσθέτει δεύτερο, ανεξάρτητο στρώμα τεκμηρίωσης: τι ΑΠΟΘΗΚΕΥΕΙ ο peer κάθε
#      φορέα. Στο Fabric η διασπορά ιδιωτικών δεδομένων περιορίζεται στα μέλη της
#      συλλογής — τα μη μέλη παίρνουν μόνο τα hashes. Στη CouchDB αυτό φαίνεται ως
#      δύο ξεχωριστές βάσεις ανά συλλογή: `$$p…` (περιεχόμενο) και `$$h…` (hashes).
#      Το στρώμα αυτό είναι εντελώς read-only και δεν περνά από chaincode.
#
# ΤΙ ΔΕΝ ΑΠΟΔΕΙΚΝΥΕΙ: τα `not-approved` και `no-peer` είναι περιορισμοί ανάπτυξης
# και τοπολογίας. Δεν είναι απόδειξη ότι η πολιτική της συλλογής θα αρνιόταν.
#
# ΕΚΤΕΛΕΣΗ: μόνο στο dev δίκτυο. Καμία εγγραφή στο ledger — αποκλειστικά queries.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHANNEL="${OPEKEPE_CHANNEL:-subsidychannel}"
CC="entitlement-chaincode"
FN="EntitlementQueryContract:GetFarmerParcels"
COLLECTION="entitlement-opekepe-regional-collection"
AFM="${OPEKEPE_PDC_AFM:-449470347}"
KAP="${OPEKEPE_PDC_KAP:-2023-2027}"
COUCH_USER="${OPEKEPE_COUCH_USER:-admin}"
COUCH_PW="${OPEKEPE_COUCH_PW:-adminpw}"

OUT_DIR="${ROOT_DIR}/docs/benchmarks/ee3-visibility/data"
LOG_DIR="${ROOT_DIR}/docs/benchmarks/ee3-visibility/logs"
RAW_DIR="${LOG_DIR}/raw"
mkdir -p "${OUT_DIR}" "${RAW_DIR}"

RUN_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
COMMIT="$(git -C "${ROOT_DIR}" rev-parse --short HEAD)"
HOSTNAME_="$(hostname)"
CMD="bash tests/security/pdc-visibility-matrix.sh"

# Φορείς με peer, με τη σειρά του topology.conf.
PEER_ORGS=(opekepe aade regional ministry bank euobserver)
declare -A MSPOF=(
  [opekepe]=OpekepeMSP [aade]=AADEMSP [regional]=RegionalMSP
  [ministry]=MinistryMSP [bank]=BankMSP [euobserver]=EUObserverMSP
  [farmers]=FarmersMSP
)
# Αναμενόμενο για τη συλλογή που ελέγχεται με chaincode read.
declare -A EXPECT=(
  [opekepe]=read [regional]=read
  [aade]=pdc-denied [ministry]=pdc-denied
  [bank]=not-approved [euobserver]=not-approved
  [farmers]=no-peer
)

echo "═══ ΕΕ-3 · ΕΠΙΛΕΚΤΙΚΗ ΠΡΟΣΒΑΣΗ ΣΕ ΙΔΙΩΤΙΚΑ ΔΕΔΟΜΕΝΑ ═══"
echo "    commit ${COMMIT} · ${RUN_AT} · ${HOSTNAME_}"
echo ""

# ── 0. Απογραφή συλλογών: δηλωμένες έναντι πραγματικά χρησιμοποιούμενων ─────────
echo "── 0. Απογραφή των δηλωμένων συλλογών ────────────────────────────────────"
COLL_ROWS=""
while read -r cfg; do
  cc_dir="$(dirname "${cfg}")"
  cc_name="$(basename "${cc_dir}")"
  while read -r cname cpolicy; do
    # Ποια σταθερά Go δείχνει σε αυτό το όνομα;
    konst="$(grep -rhn "= \"${cname}\"" "${cc_dir}/models/" 2>/dev/null | sed -E 's/.*[[:space:]]([A-Za-z]+)[[:space:]]*=.*/\1/' | head -1)"
    writes=0; reads=0
    if [ -n "${konst}" ]; then
      writes="$(grep -rho "PutPrivateData(\w*\.\?${konst}" "${cc_dir}/contracts/" 2>/dev/null | wc -l)"
      reads="$(grep -rho "GetPrivateData(\w*\.\?${konst}" "${cc_dir}/contracts/" 2>/dev/null | wc -l)"
    fi
    if [ "${writes}" -gt 0 ] || [ "${reads}" -gt 0 ]; then use="active"; else use="declared-only"; fi
    printf "    %-42s %-13s writes=%s reads=%s\n" "${cname}" "${use}" "${writes}" "${reads}"
    COLL_ROWS="${COLL_ROWS}{\"collection\":\"${cname}\",\"chaincode\":\"${cc_name}\",\"policy\":\"${cpolicy}\",\"goConst\":\"${konst}\",\"writeSites\":${writes},\"readSites\":${reads},\"usage\":\"${use}\"},"
  done < <(python3 -c "
import json,sys
for c in json.load(open('${cfg}')):
    print(c['name'], c['policy'].replace(' ',''))
")
done < <(find "${ROOT_DIR}/chaincodes" -name collections_config.json | sort)
echo ""

# ── 0β. Ο ορισμός του chaincode όπως έχει δεσμευτεί στο κανάλι ────────────────
# Ο πίνακας εγκρίσεων εξηγεί ποιοι φορείς φτάνουν καν στον έλεγχο της συλλογής.
DEF_JSON="$(docker exec opekepe-peer0-1 peer lifecycle chaincode querycommitted \
           -C "${CHANNEL}" -n "${CC}" --output json 2>/dev/null)"
printf '%s' "${DEF_JSON}" > "${RAW_DIR}/committed-definition-${CC}.json"
APPROVALS="$(python3 -c "import json,sys;print(json.dumps(json.loads(sys.argv[1])['approvals']))" "${DEF_JSON}")"
echo "── 0β. Εγκρίσεις του ορισμού ${CC} (sequence 1) ──────────────────────────"
python3 -c "
import json,sys
for k,v in sorted(json.loads(sys.argv[1]).items()):
    print('    %-16s %s' % (k, 'ενέκρινε' if v else 'ΔΕΝ ενέκρινε'))
" "${APPROVALS}"
echo ""

# ── 1. Στρώμα Α: ανάγνωση μέσω chaincode ──────────────────────────────────────
echo "── 1. Στρώμα Α · ανάγνωση ${COLLECTION} μέσω ${FN} ───────────────────────"
printf "    %-11s %-13s %-13s %7s  %s\n" ΦΟΡΕΑΣ ΑΝΑΜΕΝΟΜΕΝΟ ΠΡΑΓΜΑΤΙΚΟ BYTES ΕΤΥΜΗΓΟΡΙΑ
FAILED=0
READ_ROWS=""
QUERY="{\"function\":\"${FN}\",\"Args\":[\"${AFM}\",\"${KAP}\"]}"

classify() {  # $1 = raw stdout+stderr, $2 = clean stdout
  local raw="$1" payload="$2"
  if [ -n "${payload}" ] && [ "${payload:0:1}" = "[" ]; then echo read
  elif grep -q "does not have read access permission on privatedata" <<<"${raw}"; then echo pdc-denied
  elif grep -q "has not yet been approved by this org" <<<"${raw}"; then echo not-approved
  else echo unknown; fi
}

for org in "${PEER_ORGS[@]}"; do
  raw="$(docker exec "${org}-peer0-1" peer chaincode query -C "${CHANNEL}" -n "${CC}" -c "${QUERY}" 2>&1)"
  payload="$(docker exec "${org}-peer0-1" peer chaincode query -C "${CHANNEL}" -n "${CC}" -c "${QUERY}" 2>/dev/null)"
  printf '%s' "${raw}" > "${RAW_DIR}/layerA-${org}.txt"
  actual="$(classify "${raw}" "${payload}")"
  want="${EXPECT[$org]}"
  if [ "${actual}" = "${want}" ]; then verdict="OK"; else verdict="ΑΠΟΚΛΙΣΗ"; FAILED=$((FAILED+1)); fi
  printf "    %-11s %-13s %-13s %7s  %s\n" "${org}" "${want}" "${actual}" "${#payload}" "${verdict}"
  err1="$(grep -o "does not have read access permission on privatedata\|has not yet been approved by this org" <<<"${raw}" | head -1)"
  READ_ROWS="${READ_ROWS}{\"org\":\"${org}\",\"msp\":\"${MSPOF[$org]}\",\"ownPeer\":true,\"expected\":\"${want}\",\"actual\":\"${actual}\",\"payloadBytes\":${#payload},\"reason\":\"${err1}\"},"
done

# FarmersMSP: client-only. Δεν υπάρχει peer να ρωτηθεί.
org=farmers
if docker ps --format '{{.Names}}' | grep -q "^${org}-peer0-1$"; then actual=unknown; else actual=no-peer; fi
want="${EXPECT[$org]}"
if [ "${actual}" = "${want}" ]; then verdict="OK"; else verdict="ΑΠΟΚΛΙΣΗ"; FAILED=$((FAILED+1)); fi
printf "    %-11s %-13s %-13s %7s  %s\n" "${org}" "${want}" "${actual}" 0 "${verdict}"
READ_ROWS="${READ_ROWS}{\"org\":\"farmers\",\"msp\":\"FarmersMSP\",\"ownPeer\":false,\"expected\":\"${want}\",\"actual\":\"${actual}\",\"payloadBytes\":0,\"reason\":\"client-only org: no peer in deploy/topology.conf\"},"

# FarmersMSP από ΞΕΝΟ peer — εκεί αποφασίζει η πολιτική της συλλογής, όχι η τοπολογία.
FARMER_MSP_DIR="${ROOT_DIR}/deploy/organizations/farmersMSP/users/Admin@farmers/msp"
CROSS_ACTUAL="not-run"
if [ -d "${FARMER_MSP_DIR}" ] && [ -x "${ROOT_DIR}/fabric-samples/bin/peer" ]; then
  raw="$(PATH="${ROOT_DIR}/fabric-samples/bin:${PATH}" \
     FABRIC_CFG_PATH="${ROOT_DIR}/deploy" FABRIC_LOGGING_SPEC=ERROR \
     CORE_PEER_TLS_ENABLED=true CORE_PEER_LOCALMSPID=FarmersMSP \
     CORE_PEER_TLS_ROOTCERT_FILE="${ROOT_DIR}/deploy/organizations/opekepeMSP/peers/peer0.opekepe/tls/ca.crt" \
     CORE_PEER_MSPCONFIGPATH="${FARMER_MSP_DIR}" \
     CORE_PEER_ADDRESS=localhost:7051 \
     peer chaincode query -C "${CHANNEL}" -n "${CC}" -c "${QUERY}" 2>&1)"
  printf '%s' "${raw}" > "${RAW_DIR}/layerA-farmers-via-opekepe-peer.txt"
  payload=""
  [ "${raw:0:1}" = "[" ] && payload="${raw}"
  CROSS_ACTUAL="$(classify "${raw}" "${payload}")"
  printf "    %-11s %-13s %-13s %7s  %s\n" "farmers→opekepe" "pdc-denied" "${CROSS_ACTUAL}" "${#payload}" "πληροφοριακό"
  READ_ROWS="${READ_ROWS}{\"org\":\"farmers\",\"msp\":\"FarmersMSP\",\"ownPeer\":false,\"viaPeerOf\":\"opekepe\",\"expected\":\"pdc-denied\",\"actual\":\"${CROSS_ACTUAL}\",\"payloadBytes\":${#payload},\"reason\":\"client-only identity querying another org's peer\"},"
fi
echo ""

# ── 2. Στρώμα Β: τι αποθηκεύει ο peer κάθε φορέα ──────────────────────────────
echo "── 2. Στρώμα Β · διασπορά — τι κρατά η CouchDB κάθε φορέα ────────────────"
printf "    %-11s %-42s %-10s %-10s\n" ΦΟΡΕΑΣ ΣΥΛΛΟΓΗ ΠΕΡΙΕΧΟΜ. HASHES
STORE_ROWS=""
ALL_COLLECTIONS="$(python3 -c "
import json,glob,os
for f in sorted(glob.glob('${ROOT_DIR}/chaincodes/*/collections_config.json')):
    cc=os.path.basename(os.path.dirname(f))
    for c in json.load(open(f)): print(cc, c['name'])
")"
for org in "${PEER_ORGS[@]}"; do
  dbs="$(docker exec "${org}-couchdb-1" curl -s -u "${COUCH_USER}:${COUCH_PW}" \
        http://127.0.0.1:5984/_all_dbs 2>/dev/null)"
  printf '%s' "${dbs}" > "${RAW_DIR}/layerB-${org}-alldbs.json"
  while read -r cc cname; do
    [ -z "${cname}" ] && continue
    pdb="${CHANNEL}_${cc}\$\$p${cname}"
    hdb="${CHANNEL}_${cc}\$\$h${cname}"
    has_p=no; has_h=no
    grep -qF "${CHANNEL}_${cc}\$\$p${cname}" <<<"${dbs}" && has_p=yes
    grep -qF "${CHANNEL}_${cc}\$\$h${cname}" <<<"${dbs}" && has_h=yes
    ndocs=null
    if [ "${has_p}" = yes ]; then
      enc="$(python3 -c "import urllib.parse,sys;print(urllib.parse.quote(sys.argv[1],safe=''))" "${CHANNEL}_${cc}\$\$p${cname}")"
      ndocs="$(docker exec "${org}-couchdb-1" curl -s -u "${COUCH_USER}:${COUCH_PW}" \
              "http://127.0.0.1:5984/${enc}" 2>/dev/null \
              | python3 -c "import sys,json;print(json.load(sys.stdin).get('doc_count',0))" 2>/dev/null || echo null)"
    fi
    printf "    %-11s %-42s %-10s %-10s\n" "${org}" "${cname}" "${has_p}" "${has_h}"
    STORE_ROWS="${STORE_ROWS}{\"org\":\"${org}\",\"msp\":\"${MSPOF[$org]}\",\"chaincode\":\"${cc}\",\"collection\":\"${cname}\",\"storesContent\":\"${has_p}\",\"storesHashes\":\"${has_h}\",\"privateDocs\":${ndocs}},"
  done <<<"${ALL_COLLECTIONS}"
done
echo ""

# ── 3. Artifacts ───────────────────────────────────────────────────────────────
SEQ="$(docker exec opekepe-peer0-1 peer lifecycle chaincode querycommitted -C "${CHANNEL}" 2>/dev/null | tr '\n' ';')"

cat > "${OUT_DIR}/ee3-visibility-matrix.json" <<JSON
{
  "measurement": "ΕΕ-3 — selective access to private data (PDC policy, per-org approval, topology)",
  "answers": ["ΕΕ-3"],
  "environment": {
    "runAt": "${RUN_AT}",
    "hostname": "${HOSTNAME_}",
    "gitCommit": "${COMMIT}",
    "command": "${CMD}",
    "network": "dev (all orgs on one machine) — NOT the production mesh",
    "channel": "${CHANNEL}",
    "committedChaincodes": "${SEQ}",
    "seed": "n/a (deterministic probe, no randomness)",
    "sampleSize": 1
  },
  "committedDefinitionApprovals": ${APPROVALS},
  "probe": {
    "chaincode": "${CC}",
    "function": "${FN}",
    "collection": "${COLLECTION}",
    "collectionPolicy": "OR('OpekepeMSP.member','RegionalMSP.member')",
    "farmerId": "${AFM}",
    "kapPeriod": "${KAP}"
  },
  "categories": {
    "read": "the collection policy admits this org and the private payload is returned",
    "pdc-denied": "the org runs the chaincode; Fabric refuses the private read by collection policy",
    "not-approved": "the org never approved the chaincode definition — the collection check is never reached (deployment limit, not a PDC decision)",
    "no-peer": "the org has no peer at all — it cannot host private data (topology limit, not a PDC decision)"
  },
  "scope": {
    "measuredFlow": "entitlement verification — ENT_PRIVATE::<afm>_<kap>::TAX written to entitlement-opekepe-aade-collection and ::LAND written to entitlement-opekepe-regional-collection; the LAND record is the one actually read back through chaincode",
    "notMeasured": "opekepe-aade-collection and opekepe-regional-collection hold no data in the currently seeded ledger: the seeded application is still at SUBMITTED, so validation_contract.go has not written to them. Their write path exists in code and is covered by unit tests, but this run does NOT measure live isolation for them.",
    "inactive": "opekepe-bank-collection is declared in collections_config.json but has no PutPrivateData/GetPrivateData call site anywhere in the contracts. It is not an active private flow and is not presented as one.",
    "notPrivate": "Only the ΑΑΔΕ tax record and the Regional land record are private. The application itself, its status, the parcel claims, the campaign and the policy live in the shared world state, readable by every org on the channel."
  },
  "collections": [${COLL_ROWS%,}],
  "layerA_chaincodeRead": [${READ_ROWS%,}],
  "layerB_dissemination": [${STORE_ROWS%,}],
  "deviations": ${FAILED}
}
JSON

{
  echo "org,msp,layer,collection,result,payloadBytes,storesContent,storesHashes,privateDocs"
  python3 - "${OUT_DIR}/ee3-visibility-matrix.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
for r in d['layerA_chaincodeRead']:
    org=r['org']+('-via-'+r['viaPeerOf'] if 'viaPeerOf' in r else '')
    print(f"{org},{r['msp']},A,{d['probe']['collection']},{r['actual']},{r['payloadBytes']},,,")
for r in d['layerB_dissemination']:
    print(f"{r['org']},{r['msp']},B,{r['collection']},,,{r['storesContent']},{r['storesHashes']},{r['privateDocs']}")
PY
} > "${OUT_DIR}/ee3-visibility-matrix.csv"

echo "── Αποτέλεσμα ────────────────────────────────────────────────────────────"
if [ "${FAILED}" -eq 0 ]; then
  echo "    OK — καμία απόκλιση από το αναμενόμενο (${#PEER_ORGS[@]} φορείς με peer + FarmersMSP)"
else
  echo "    ${FAILED} ΑΠΟΚΛΙΣΕΙΣ — η επιλεκτική πρόσβαση ΔΕΝ ισχύει όπως δηλώνεται"
fi
echo "    → ${OUT_DIR}/ee3-visibility-matrix.json"
echo "    → ${OUT_DIR}/ee3-visibility-matrix.csv"
echo "    → ${RAW_DIR}/"
exit "${FAILED}"

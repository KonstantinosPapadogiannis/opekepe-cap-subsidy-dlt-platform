#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# pdc-isolation.sh — ΕΠΙΛΕΚΤΙΚΗ ΟΡΑΤΟΤΗΤΑ: ΑΠΟΔΕΙΞΗ, ΟΧΙ ΔΗΛΩΣΗ
#
# ΤΙ ΚΕΝΟ ΚΛΕΙΝΕΙ
# ──────────────
# Το σύστημα ορίζει 5 ιδιωτικές συλλογές (PDC) ώστε επτά φορείς να μοιράζονται ένα
# κανάλι βλέποντας διαφορετικά δεδομένα. Τα unit tests επαλήθευαν ΜΟΝΟ ότι τα
# δεδομένα προσγειώνονται στη σωστή συλλογή:
#
#     if stub.PrivateData[CollectionAADE]["TAX_PRIVATE::"+appID] == nil { … }
#
# Κανένα δεν αποδείκνυε ότι ΜΗ-ΜΕΛΟΣ δεν μπορεί να διαβάσει — και **δεν μπορεί** να
# το αποδείξει: το mock stub είναι ένα σκέτο map χωρίς αποτίμηση πολιτικής. Η
# απομόνωση είναι εγγύηση του Fabric, οπότε ελέγχεται μόνο σε ζωντανό δίκτυο.
#
# ΤΟ ΠΕΙΡΑΜΑ
# Ίδιο ερώτημα, ίδια ορίσματα, από τον peer ΚΑΘΕ φορέα. Το `GetFarmerParcels`
# διαβάζει το `entitlement-opekepe-regional-collection`, του οποίου η πολιτική είναι
# `OR('OpekepeMSP.member', 'RegionalMSP.member')`.
#
# ΔΥΟ ΣΤΡΩΜΑΤΑ — και το σενάριο τα ΞΕΧΩΡΙΖΕΙ, γιατί αλλιώς το αποτέλεσμα παραπλανά:
#
#   1. ΣΥΛΛΟΓΗ    ο φορέας τρέχει το chaincode αλλά η πολιτική PDC τον αρνείται
#                 → «tx creator does not have read access permission on privatedata»
#   2. ΚΩΔΙΚΑΣ    ο φορέας δεν ενέκρινε καν τον ορισμό του chaincode (docs/22,
#                 απομόνωση κώδικα ανά φορέα) → «has not yet been approved by this org»
#
# Η πρώτη μέτρηση αυτού του σεναρίου έδειξε «όλοι αρνήθηκαν» και έμοιαζε επιτυχία.
# Ήταν λάθος: η Τράπεζα αρνιόταν για τον λόγο 2, δηλαδή δεν έφτανε ΠΟΤΕ στον έλεγχο
# της συλλογής. Ένα test που δεν ξεχωρίζει τα δύο θα έμενε πράσινο ακόμη και με
# ολότελα ανοιχτές συλλογές.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHANNEL="${OPEKEPE_CHANNEL:-subsidychannel}"
CC="entitlement-chaincode"
FN="EntitlementQueryContract:GetFarmerParcels"
COLLECTION="entitlement-opekepe-regional-collection"

# Ο αγρότης του showcase έχει επαληθευμένη γη, άρα η συλλογή ΔΕΝ είναι κενή: αν ήταν,
# το «μέλος διαβάζει» θα ήταν κενό και μη διακρίσιμο από άρνηση.
AFM="${OPEKEPE_PDC_AFM:-449470347}"
KAP="${OPEKEPE_PDC_KAP:-2023-2027}"

# Αναμενόμενο ανά φορέα, από την πολιτική της συλλογής και τις εγκρίσεις chaincode.
declare -A EXPECT=(
  [opekepe]=read [regional]=read
  [aade]=pdc-denied [ministry]=pdc-denied
  [bank]=not-approved
)
ORDER=(opekepe regional aade ministry bank)

OUT_DIR="${ROOT_DIR}/docs/benchmarks/ee3-visibility/data"
mkdir -p "${OUT_DIR}"

echo "═══ ΕΠΙΛΕΚΤΙΚΗ ΟΡΑΤΟΤΗΤΑ · $COLLECTION ═══"
echo "    ερώτημα: ${FN}(${AFM}, ${KAP})"
echo "    πολιτική: OR('OpekepeMSP.member', 'RegionalMSP.member')"
echo ""
printf "    %-10s %-14s %-14s %8s  %s\n" ΦΟΡΕΑΣ ΑΝΑΜΕΝΟΜΕΝΟ ΠΡΑΓΜΑΤΙΚΟ BYTES ΕΤΥΜΗΓΟΡΙΑ

FAILED=0
ROWS=""
for org in "${ORDER[@]}"; do
  raw="$(docker exec "${org}-peer0-1" peer chaincode query -C "${CHANNEL}" -n "${CC}" \
        -c "{\"function\":\"${FN}\",\"Args\":[\"${AFM}\",\"${KAP}\"]}" 2>&1)"
  payload="$(docker exec "${org}-peer0-1" peer chaincode query -C "${CHANNEL}" -n "${CC}" \
        -c "{\"function\":\"${FN}\",\"Args\":[\"${AFM}\",\"${KAP}\"]}" 2>/dev/null)"

  if [ -n "${payload}" ] && [ "${payload:0:1}" = "[" ]; then
    actual=read
  elif grep -q "does not have read access permission on privatedata" <<<"${raw}"; then
    actual=pdc-denied
  elif grep -q "has not yet been approved by this org" <<<"${raw}"; then
    actual=not-approved
  else
    actual=unknown
  fi

  want="${EXPECT[$org]}"
  if [ "${actual}" = "${want}" ]; then verdict="✓"; else verdict="✗ ΑΠΟΚΛΙΣΗ"; FAILED=$((FAILED+1)); fi
  printf "    %-10s %-14s %-14s %8s  %s\n" "${org}" "${want}" "${actual}" "${#payload}" "${verdict}"
  ROWS="${ROWS}{\"org\":\"${org}\",\"expected\":\"${want}\",\"actual\":\"${actual}\",\"payloadBytes\":${#payload}},"
done

cat > "${OUT_DIR}/pdc-isolation-summary.json" <<JSON
{
  "measurement": "private data collection isolation",
  "answers": ["EE-3 (Part B)"],
  "environment": {
    "runAt": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
    "hostname": "$(hostname)",
    "channel": "${CHANNEL}",
    "gitCommit": "$(git -C "${ROOT_DIR}" rev-parse --short HEAD)"
  },
  "probe": {
    "chaincode": "${CC}",
    "function": "${FN}",
    "collection": "${COLLECTION}",
    "collectionPolicy": "OR('OpekepeMSP.member', 'RegionalMSP.member')",
    "farmerId": "${AFM}",
    "kapPeriod": "${KAP}"
  },
  "layers": {
    "pdc-denied": "org runs the chaincode; Fabric refuses the private read by collection policy",
    "not-approved": "org never approved the chaincode definition (docs/22 per-org code isolation) — never reaches the collection check"
  },
  "results": [${ROWS%,}],
  "deviations": ${FAILED}
}
JSON

echo ""
if [ "${FAILED}" -eq 0 ]; then
  echo "✓ και τα δύο στρώματα συμπεριφέρονται όπως ορίζει η πολιτική"
else
  echo "✗ ${FAILED} αποκλίσεις — η επιλεκτική ορατότητα ΔΕΝ ισχύει όπως δηλώνεται"
fi
echo "  → ${OUT_DIR}/pdc-isolation-summary.json"
exit "${FAILED}"

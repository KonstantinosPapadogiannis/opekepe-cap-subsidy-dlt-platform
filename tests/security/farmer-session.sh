#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# farmer-session.sh — η ΝΟΜΙΜΗ διαδρομή του αγρότη, από άκρη σε άκρη.
#
# Το pentest.sh αποδεικνύει ότι οι διαδρομές /api/farmer/* ΑΠΟΡΡΙΠΤΟΥΝ όποιον δεν
# έχει session. Αυτό εδώ αποδεικνύει το άλλο μισό, που είναι εξίσου κρίσιμο και
# πολύ πιο εύκολο να σπάσει σιωπηλά: ότι ο ΠΡΑΓΜΑΤΙΚΟΣ αγρότης εξακολουθεί να
# μπαίνει. Ένας έλεγχος ιδιοκτησίας που κλειδώνει έξω και τον ιδιοκτήτη δεν είναι
# ασφάλεια — είναι διακοπή υπηρεσίας, και φαίνεται ίδιος στα logs.
#
# Η ροή είναι ΑΚΡΙΒΩΣ αυτή του wallet-extension:
#
#   ① ο ΟΠΕΚΕΠΕ καταχωρεί το ΑΦΜ στο FarmersMSP CA με το ΑΦΜ ως cert attribute
#   ② ο αγρότης κάνει enroll ΜΟΝΟΣ του (CSR από το wallet· το ιδιωτικό κλειδί
#      δεν φεύγει ποτέ από τη συσκευή του)
#   ③ ζητάει challenge  → nonce
#   ④ το υπογράφει με το ΔΙΚΟ του κλειδί → session token δεμένο στο ΑΦΜ ΤΟΥ
#      ΠΙΣΤΟΠΟΙΗΤΙΚΟΥ (όχι σε ό,τι γράφει το query string)
#   ⑤ διαβάζει τον δικό του φάκελο
#
# ΤΙ ΑΓΓΙΖΕΙ: καταχωρεί μια ΠΕΤΑΜΕΝΗ ταυτότητα CA (τυχαίο ΑΦΜ 9xxxxxxxx, εκτός
# του εύρους που παράγει ο generator) και την ΑΝΑΚΑΛΕΙ στο τέλος. Καμία εγγραφή
# στο ledger, καμία μεταβολή σε πραγματικό αγρότη.
#
# ΠΡΟΫΠΟΘΕΣΕΙΣ: το stack πάνω (./deploy/ctl up) + fabric-ca-client στο PATH.
# ═══════════════════════════════════════════════════════════════════════════════
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
DEPLOY_DIR="${ROOT_DIR}/deploy"

OPEKEPE_URL="${OPEKEPE_URL:-http://localhost:8090}"
# ΚΑΙΝΟΥΡΓΙΟ ΑΦΜ σε κάθε εκτέλεση, στο εύρος 9xxxxxxxx που ο generator δεν αγγίζει.
# Δεν είναι διακοσμητικό: το cleanup ΑΝΑΚΑΛΕΙ την ταυτότητα (η διαγραφή είναι
# απενεργοποιημένη στο CA), και μια ανακληθείσα ταυτότητα δεν ξανακάνει enroll —
# άρα ένα σταθερό ΑΦΜ θα έκανε το τεστ να δουλεύει ΜΙΑ φορά και μετά ποτέ.
TEST_AFM="${TEST_AFM:-9$(od -An -N4 -tu4 </dev/urandom | tr -d ' ' | tail -c 9 | head -c 8)}"
# Ο "άλλος" αγρότης: το ΑΦΜ που θα προσπαθήσουμε να διαβάσουμε με ξένο session.
VICTIM_AFM="${VICTIM_AFM:-449470347}"

# ─── προϋποθέσεις ─────────────────────────────────────────────────────────────
# utils.sh ΠΡΩΤΑ, helpers ΜΕΤΑ: η βιβλιοθήκη του deploy ορίζει τα δικά της
# ok()/warn()/die(), και ό,τι οριστεί μετά το source είναι αυτό που ισχύει. Με
# την αντίστροφη σειρά, το ok() του utils.sh έπαιρνε τη θέση του δικού μας — και
# ο μετρητής των επιτυχιών έμενε στο μηδέν ενώ η οθόνη γέμιζε ✓.
# shellcheck source=/dev/null
source "${DEPLOY_DIR}/lib/utils.sh" >/dev/null 2>&1 || {
  echo "  δεν βρέθηκε το deploy/lib/utils.sh — τρέχεις από άλλο δέντρο;" >&2; exit 1; }

pass=0; findings=0; high=0
ok()      { printf '  [OK]      %s\n' "$1"; pass=$((pass + 1)); }
finding() {
  printf '  [FINDING:%s] %s\n' "$1" "$2"
  findings=$((findings + 1))
  case "$1" in HIGH|CRITICAL) high=$((high + 1)) ;; esac
  return 0
}
skip() { printf '  [SKIP]    %s\n' "$1"; }

command -v fabric-ca-client >/dev/null 2>&1 || {
  export PATH="${ROOT_DIR}/fabric-samples/bin:${PATH}"; }
command -v fabric-ca-client >/dev/null 2>&1 || {
  skip "fabric-ca-client δεν βρέθηκε — ο αγρότης δεν μπορεί να κάνει enroll"; exit 0; }

curl -sf --connect-timeout 3 "${OPEKEPE_URL}/health" >/dev/null 2>&1 || {
  skip "ο connector του ΟΠΕΚΕΠΕ δεν απαντά στο ${OPEKEPE_URL} — το stack είναι κάτω"; exit 0; }

CA_CERT="$(ca_cert_path farmers)"
CA_ADMIN="${DEPLOY_DIR}/organizations/$(topo_msp_dir farmers)/ca-admin/msp"
CA_URL="https://$(ca_endpoint farmers)"
CANAME="$(ca_name farmers)"
[ -d "${CA_ADMIN}" ] || { skip "ο admin του FarmersMSP CA δεν έχει γίνει enroll"; exit 0; }
curl -sk --cacert "${CA_CERT}" --max-time 3 "${CA_URL}/cainfo" >/dev/null 2>&1 || {
  finding "HIGH" "το ca.farmers δεν απαντά — ΚΑΝΕΝΑΣ νέος αγρότης δεν μπορεί να μπει στο σύστημα"
  echo; echo "  ${pass} OK · ${findings} findings"; exit 1; }

WALLET="$(mktemp -d)"
FABRIC_ID="farmer_${TEST_AFM}"
cleanup() {
  # ΑΝΑΚΛΗΣΗ, όχι διαγραφή. Το FarmersMSP CA τρέχει με απενεργοποιημένη τη
  # διαγραφή ταυτοτήτων (Error 56: "Identity removal is disabled") — και σωστά:
  # ένα μητρώο πολιτών δεν σβήνει ιστορικό, το ακυρώνει. Η ανάκληση κάνει το
  # πιστοποιητικό άχρηστο και το γράφει στη CRL, που είναι ακριβώς ό,τι συμβαίνει
  # και σε έναν πραγματικό αγρότη που αποχωρεί.
  fabric-ca-client revoke -e "${FABRIC_ID}" -r cessationofoperation \
    --caname "${CANAME}" --tls.certfiles "${CA_CERT}" \
    --url "${CA_URL}" --mspdir "${CA_ADMIN}" >/dev/null 2>&1 \
    && printf '  [clean]   η δοκιμαστική ταυτότητα %s ανακλήθηκε\n' "${FABRIC_ID}" \
    || printf '  [note]    η δοκιμαστική ταυτότητα %s ΔΕΝ ανακλήθηκε — ανάκλησέ την με το χέρι\n' "${FABRIC_ID}"
  rm -rf "${WALLET}"
}
trap cleanup EXIT

# ─── ① + ② εγγραφή και enroll ─────────────────────────────────────────────────
echo "════════════════════════════════════════════════════════════"
echo "1) Ο αγρότης αποκτά ταυτότητα (ΑΦΜ ${TEST_AFM}, πεταμένη)"
echo "════════════════════════════════════════════════════════════"
SECRET="tmp-$(openssl rand -hex 8)"
reg_out="$(fabric-ca-client register --caname "${CANAME}" --tls.certfiles "${CA_CERT}" \
  --id.name "${FABRIC_ID}" --id.secret "${SECRET}" --id.type client \
  --id.attrs "afm=${TEST_AFM}:ecert,category=PROFESSIONAL:ecert,role=farmer:ecert,hf.Revoker=false" \
  --url "${CA_URL}" --mspdir "${CA_ADMIN}" 2>&1)"
if echo "${reg_out}" | grep -q "already registered"; then
  fabric-ca-client identity modify "${FABRIC_ID}" --secret "${SECRET}" \
    --caname "${CANAME}" --tls.certfiles "${CA_CERT}" \
    --url "${CA_URL}" --mspdir "${CA_ADMIN}" >/dev/null 2>&1
fi
if ! enroll_out="$(fabric-ca-client enroll -u "https://${FABRIC_ID}:${SECRET}@$(ca_endpoint farmers)" \
     --caname "${CANAME}" --tls.certfiles "${CA_CERT}" \
     -M "${WALLET}/msp" --enrollment.attrs "afm" 2>&1)"; then
  finding "HIGH" "ο αγρότης δεν μπόρεσε να κάνει enroll: $(echo "${enroll_out}" | grep -i error | tail -1)"
  echo; echo "  ${pass} OK · ${findings} findings"; exit 1
fi
CERT_FILE="$(find "${WALLET}/msp/signcerts" -name '*.pem' | head -1)"
KEY_FILE="$(find "${WALLET}/msp/keystore" -name '*_sk' | head -1)"
[ -s "${CERT_FILE}" ] && [ -s "${KEY_FILE}" ] \
  && ok "enroll → πιστοποιητικό + ιδιωτικό κλειδί στο wallet" \
  || { finding "HIGH" "το enroll δεν παρήγαγε ζεύγος κλειδιών"; exit 1; }

openssl x509 -in "${CERT_FILE}" -noout -text 2>/dev/null | grep -q "\"afm\":\"${TEST_AFM}\"" \
  && ok "το ΑΦΜ είναι ενσωματωμένο στο πιστοποιητικό ως attribute" \
  || finding "HIGH" "το πιστοποιητικό δεν φέρει το ΑΦΜ — ο connector δεν έχει από πού να το διαβάσει"

# ─── ③ + ④ challenge → υπογραφή → session ────────────────────────────────────
echo
echo "════════════════════════════════════════════════════════════"
echo "2) Challenge → υπογραφή με το ΔΙΚΟ του κλειδί → session"
echo "════════════════════════════════════════════════════════════"
# ΤΙ ΥΠΟΓΡΑΦΕΤΑΙ: sessionPrefix + nonce — ΟΧΙ σκέτο το nonce.
#
# Το πρόθεμα είναι domain separation: κάνει αδύνατο να χρησιμοποιηθεί το challenge
# ως γενικό signing oracle, και ταιριάζει ΑΚΡΙΒΩΣ με ό,τι υπογράφει το wallet
# (frontends/wallet-extension/background.js, σταθερά SESSION_PREFIX) και με ό,τι
# επαληθεύει ο connector (backends/opekepe/farmer_session.go, sessionPrefix).
SESSION_PREFIX='opekepe-farmer-session:'
_sign() { printf '%s%s' "${SESSION_PREFIX}" "$1" | openssl dgst -sha256 -sign "${KEY_FILE}" | base64 -w0; }
_session() {   # _session <nonce> <signature-b64> → σώμα απάντησης
  jq -nc --rawfile cert "${CERT_FILE}" --arg n "$1" --arg s "$2" \
     '{cert:$cert, nonce:$n, signature:$s}' \
    | curl -s -X POST -H 'Content-Type: application/json' -d @- "${OPEKEPE_URL}/api/farmer/session"
}
command -v jq >/dev/null 2>&1 || { skip "jq δεν είναι εγκατεστημένο"; exit 0; }

NONCE="$(curl -s -X POST "${OPEKEPE_URL}/api/farmer/session/challenge" | jq -r '.nonce // empty')"
[ -n "${NONCE}" ] && ok "challenge → nonce" || finding "HIGH" "δεν εκδόθηκε challenge"

RESP="$(_session "${NONCE}" "$(_sign "${NONCE}")")"
TOKEN="$(echo "${RESP}" | jq -r '.token // empty')"
BOUND="$(echo "${RESP}" | jq -r '.afm   // empty')"
if [ -z "${TOKEN}" ]; then
  finding "CRITICAL" "ο νόμιμος αγρότης ΔΕΝ πήρε session: ${RESP}"
  echo; echo "  ${pass} OK · ${findings} findings"; exit 1
fi
ok "υπογεγραμμένο nonce → session token"
[ "${BOUND}" = "${TEST_AFM}" ] \
  && ok "το token δέθηκε στο ΑΦΜ ${BOUND} — από το πιστοποιητικό" \
  || finding "CRITICAL" "το token δέθηκε στο ΑΦΜ '${BOUND}' αντί για ${TEST_AFM}"

# ─── ⑤ διαβάζει τον ΔΙΚΟ του φάκελο ──────────────────────────────────────────
echo
echo "════════════════════════════════════════════════════════════"
echo "3) Ο ιδιοκτήτης διαβάζει τα δικά του — 401 εδώ = κλειδωμένος έξω"
echo "════════════════════════════════════════════════════════════"
_get() { curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer ${TOKEN}" "${OPEKEPE_URL}$1"; }
for route in /api/farmer/profile /api/farmer/parcels /api/farmer/my-applications \
             /api/farmer/entitlements /api/farmer/entitlement-request /api/farmer/policy; do
  c="$(_get "${route}")"
  # 200 = έχει δεδομένα · 404 = το chaincode λέει «δεν υπάρχει τέτοια εγγραφή».
  # Και τα δύο σημαίνουν ότι το session έγινε δεκτό, που είναι το ζητούμενο εδώ.
  case "${c}" in
    200|404) ok "GET ${route} → ${c} (το session έγινε δεκτό)" ;;
    401|403) finding "HIGH" "GET ${route} → ${c} — ο ΙΔΙΟΚΤΗΤΗΣ αποκλείστηκε από τα δικά του" ;;
    *)       finding "MEDIUM" "GET ${route} → ${c} (αναπάντεχο)" ;;
  esac
done

# ─── και ΔΕΝ διαβάζει τα ξένα ─────────────────────────────────────────────────
echo
echo "════════════════════════════════════════════════════════════"
echo "4) Με το ΙΔΙΟ token, ο φάκελος ΑΛΛΟΥ αγρότη (ΑΦΜ ${VICTIM_AFM})"
echo "════════════════════════════════════════════════════════════"
body="$(curl -s -H "Authorization: Bearer ${TOKEN}" "${OPEKEPE_URL}/api/farmer/profile?afm=${VICTIM_AFM}")"
who="$(echo "${body}" | jq -r '.farmerId // empty' 2>/dev/null)"
if [ "${who}" = "${VICTIM_AFM}" ]; then
  finding "CRITICAL" "το ?afm= παρακάμπτει τον έλεγχο ιδιοκτησίας — διέρρευσε ο φάκελος του ${VICTIM_AFM}"
elif [ "${who}" = "${TEST_AFM}" ]; then
  ok "το ?afm= αγνοήθηκε· επιστράφηκε ο ΔΙΚΟΣ του φάκελος"
else
  ok "δεν επιστράφηκε ξένος φάκελος (η απάντηση δεν φέρει farmerId)"
fi

# Το nonce είναι μιας χρήσης: μια υποκλαπείσα υπογραφή δεν ξαναδουλεύει.
echo "${RESP}" >/dev/null
c="$(_session "${NONCE}" "$(_sign "${NONCE}")" | jq -r '.token // empty')"
[ -z "${c}" ] && ok "replay του ίδιου nonce → απορρίφθηκε" \
              || finding "HIGH" "το nonce ξαναδούλεψε — υποκλαπείσα υπογραφή = μόνιμη πρόσβαση"

# ─── ⑥ Η ΑΛΛΗ απόδειξη: Taxisnet ─────────────────────────────────────────────
#
# Ένας αγρότης αποδεικνύει ποιος είναι με ΔΥΟ τρόπους, και η πύλη χρησιμοποιεί
# τον δεύτερο: ο πολίτης συνδέεται στην ΑΑΔΕ και το portal κρατά ΕΚΕΙΝΟ το token.
#
# Όταν οι διαδρομές /api/farmer/* δέχονταν ΜΟΝΟ το wallet session, η πύλη έσπασε
# ολόκληρη: κάθε ανάγνωση 401 → ο interceptor έσβηνε το αποθηκευμένο ΑΦΜ → η
# σελίδα έπεφτε σε placeholder και έδειχνε «δεν υπάρχει αίτηση» ενώ η αίτηση ήταν
# κανονικά στο ledger. Η άμυνα δούλευε και έκλεινε έξω τον ιδιοκτήτη.
# Το πρόθεμα δεν είναι διακοσμητικό: μια υπογραφή πάνω στο ΣΚΕΤΟ nonce πρέπει να
# απορρίπτεται, αλλιώς το challenge είναι γενικό signing oracle — «υπόγραψε αυτή
# την τυχαία συμβολοσειρά» με έγκυρη υπογραφή αγρότη στο τέλος.
NONCE3="$(curl -s -X POST "${OPEKEPE_URL}/api/farmer/session/challenge" | jq -r '.nonce // empty')"
RAW_SIG="$(printf '%s' "${NONCE3}" | openssl dgst -sha256 -sign "${KEY_FILE}" | base64 -w0)"
if [ -z "$(_session "${NONCE3}" "${RAW_SIG}" | jq -r '.token // empty')" ]; then
  ok "υπογραφή ΧΩΡΙΣ το domain prefix → απορρίφθηκε"
else
  finding "HIGH" "υπογραφή σκέτου nonce έγινε δεκτή — το challenge είναι signing oracle"
fi

echo
echo "════════════════════════════════════════════════════════════"
echo "5) Η ΑΛΛΗ απόδειξη — σύνδεση Taxisnet (αυτό στέλνει η πύλη)"
echo "════════════════════════════════════════════════════════════"
CITIZENS="${DEPLOY_DIR}/.taxisnet-citizens"
if [ ! -r "${CITIZENS}" ] || ! command -v jq >/dev/null 2>&1; then
  skip "δεν υπάρχουν seeded λογαριασμοί Taxisnet — παραλείπεται"
else
  # ΟΧΙ ο ίδιος με το "θύμα": αλλιώς το ?afm= δείχνει στον ΕΑΥΤΟ του και ο έλεγχος
  # διαρροής συγκρίνει τον φάκελό του με τον φάκελό του — πάντα «διαρροή», ποτέ αληθινή.
  read -r C_AFM C_PASS _ < <(grep -vE '^[[:space:]]*#|^[[:space:]]*$' "${CITIZENS}" \
    | awk -v v="${VICTIM_AFM}" '$1 != v {print; exit}')
  RU="http://localhost:8181/register/callback"
  VER="$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=')"
  CHAL="$(printf '%s' "${VER}" | openssl dgst -sha256 -binary | base64 | tr '+/' '-_' | tr -d '=')"
  JAR="$(mktemp)"
  RUE="$(printf '%s' "${RU}" | sed 's|:|%3A|g; s|/|%2F|g')"
  curl -s -c "${JAR}" "http://localhost:8182/oauth/authorize?response_type=code&client_id=farmer-portal&redirect_uri=${RUE}&state=x&code_challenge=${CHAL}&code_challenge_method=S256" >/dev/null 2>&1
  CSRF="$(awk '$6=="taxisnet_csrf"{print $7}' "${JAR}")"
  LOC="$(curl -s -b "${JAR}" -o /dev/null -w '%{redirect_url}' -X POST "http://localhost:8182/oauth/login" \
    --data-urlencode "afm=${C_AFM}" --data-urlencode "password=${C_PASS}" --data-urlencode "csrf_token=${CSRF}" \
    --data-urlencode "client_id=farmer-portal" --data-urlencode "redirect_uri=${RU}" --data-urlencode "state=x" \
    --data-urlencode "code_challenge=${CHAL}" --data-urlencode "code_challenge_method=S256" 2>/dev/null)"
  OCODE="$(printf '%s' "${LOC}" | sed -n 's/.*[?&]code=\([^&]*\).*/\1/p')"
  TXTOK="$(curl -s -X POST http://localhost:8182/oauth/token -H 'Content-Type: application/x-www-form-urlencoded' \
    --data-urlencode "grant_type=authorization_code" --data-urlencode "code=${OCODE}" \
    --data-urlencode "client_id=farmer-portal" --data-urlencode "redirect_uri=${RU}" \
    --data-urlencode "code_verifier=${VER}" 2>/dev/null | jq -r '.access_token // empty')"
  rm -f "${JAR}"
  if [ -z "${TXTOK}" ]; then
    finding "HIGH" "η σύνδεση Taxisnet του πολίτη ${C_AFM} απέτυχε — η πύλη δεν μπορεί να αυθεντικοποιήσει κανέναν"
  else
    ok "σύνδεση Taxisnet ως ${C_AFM} → token"
    for route in /api/farmer/profile /api/farmer/parcels /api/farmer/my-applications /api/farmer/entitlement-request; do
      c="$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer ${TXTOK}" "${OPEKEPE_URL}${route}")"
      case "${c}" in
        200|404) ok "GET ${route} με Taxisnet token → ${c}" ;;
        401|403) finding "HIGH" "GET ${route} με Taxisnet token → ${c} — η ΠΥΛΗ είναι κλειδωμένη έξω" ;;
        *)       finding "MEDIUM" "GET ${route} με Taxisnet token → ${c}" ;;
      esac
    done
    # Και η τρύπα παραμένει κλειστή: το ?afm= δεν διαβάζεται ούτε σε αυτή τη διαδρομή.
    who="$(curl -s -H "Authorization: Bearer ${TXTOK}" "${OPEKEPE_URL}/api/farmer/profile?afm=${VICTIM_AFM}" | jq -r '.farmerId // empty' 2>/dev/null)"
    if [ "${who}" = "${VICTIM_AFM}" ]; then
      finding "CRITICAL" "με Taxisnet token το ?afm= διέρρευσε τον φάκελο του ${VICTIM_AFM}"
    else
      ok "με Taxisnet token το ?afm= εξακολουθεί να αγνοείται"
    fi
  fi
fi

echo
echo "════════════════════════════════════════════════════════════"
printf '  %d OK · %d findings (%d HIGH/CRITICAL)\n' "${pass}" "${findings}" "${high}"
echo "════════════════════════════════════════════════════════════"
[ "${high}" -eq 0 ]

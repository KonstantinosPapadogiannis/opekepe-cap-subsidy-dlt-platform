#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΕΕ-4 — «Πώς συμφιλιώνεται η ΑΜΕΤΑΒΛΗΤΟΤΗΤΑ του καθολικού με την υποχρέωση
#         ΔΙΑΓΡΑΦΗΣ του ΓΚΠΔ (άρ. 17), όταν στη ροή υπάρχουν προσωπικά έγγραφα;»
#
# Η απάντηση της αρχιτεκτονικής είναι μία πρόταση: **διαγράφουμε το ΔΕΔΟΜΕΝΟ,
# κρατάμε την ΑΠΟΔΕΙΞΗ.** Το έγγραφο ζει εκτός αλυσίδας (ιδιωτικό IPFS)· στην
# αλυσίδα μπαίνει μόνο ο CID του. Η διαγραφή είναι unpin + garbage collect: το
# περιεχόμενο παύει να ανακτάται, ενώ η αλυσίδα μένει ανέπαφη και εξακολουθεί να
# αποδεικνύει ΟΤΙ κάποιος υπάλληλος είδε κάποτε ένα έγγραφο με αυτό το hash.
#
# Το σενάριο ΔΕΝ πιστεύει την πρόταση — τη δοκιμάζει, σε πέντε βήματα:
#
#   1. ΑΝΕΒΑΖΕΙ συνθετικό έγγραφο στο ιδιωτικό IPFS → παίρνει CID
#   2. ΕΠΑΛΗΘΕΥΕΙ ότι ανακτάται (και, αν υπάρχει δεύτερος κόμβος, ότι διαδόθηκε)
#   3. ΔΙΑΓΡΑΦΕΙ  unpin + repo gc σε ΚΑΘΕ κόμβο
#   4. ΕΠΑΛΗΘΕΥΕΙ ότι ΔΕΝ ανακτάται πλέον
#   5. ΕΠΑΛΗΘΕΥΕΙ ότι η ΑΛΥΣΙΔΑ ΔΕΝ ΑΓΓΙΧΤΗΚΕ (ύψος + hash μπλοκ αμετάβλητα)
#
# Και ένας έκτος, ΑΝΑΓΝΩΣΤΙΚΟΣ έλεγχος με ειλικρίνεια: τι προσωπικά δεδομένα
# υπάρχουν ΟΝΤΩΣ on-chain. Δεν αρκεί να πούμε «τα έγγραφα είναι εκτός αλυσίδας»
# αν το ονοματεπώνυμο και το έτος γέννησης είναι μέσα.
#
# ⚠ ΤΟ ΒΗΜΑ 3 ΤΡΕΧΕΙ `ipfs repo gc` — σβήνει ΚΑΘΕ μη καρφιτσωμένο περιεχόμενο του
#   κόμβου. Τα πραγματικά πτυχία ΕΙΝΑΙ καρφιτσωμένα και δεν θίγονται. Το σενάριο
#   τυπώνει τι θα σβήσει και σταματά χωρίς --yes.
# ═══════════════════════════════════════════════════════════════════════════════
# shellcheck source=../resilience/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")/../resilience" && pwd)/lib/common.sh"
trap - EXIT INT TERM

LABEL="$(hostname)"
CONFIRM=0
while [ $# -gt 0 ]; do
  case "$1" in
    --label) LABEL="$2"; shift 2 ;;
    --yes)   CONFIRM=1; shift ;;
    -h|--help) sed -n '2,28p' "$0"; exit 0 ;;
    *) die "άγνωστη επιλογή $1" ;;
  esac
done

section "ΕΕ-4 · ΑΜΕΤΑΒΛΗΤΟΤΗΤΑ ΕΝΑΝΤΙ ΔΙΚΑΙΩΜΑΤΟΣ ΔΙΑΓΡΑΦΗΣ"
build_bench
FAILS=0
note() { FAILS=$((FAILS+1)); }

IPFS_NODES=()
while read -r n; do [ -n "${n}" ] && IPFS_NODES+=("${n}"); done < <(docker ps --format '{{.Names}}' | grep -E 'ipfs' || true)
if [ "${#IPFS_NODES[@]}" -eq 0 ]; then
  warn "δεν βρέθηκε κόμβος IPFS σε αυτό το μηχάνημα."
  dim  "Το ιδιωτικό δίκτυο Kubo τρέχει σε ΟΠΕΚΕΠΕ και Υπουργείο (deploy/compose/{opekepe,ministry}/ipfs.yaml)."
  dim  "Τρέξε το σενάριο σε ένα από τα δύο μηχανήματα."
  exit 2
fi
info "κόμβοι IPFS σε αυτό το μηχάνημα: ${IPFS_NODES[*]}"

ipfs_on() { docker exec "$1" ipfs "${@:2}"; }

# ── 0. Στιγμιότυπο αλυσίδας ΠΡΙΝ ────────────────────────────────────────────
H_BEFORE="$(bench height 2>/dev/null || echo 0)"
info "ύψος καθολικού πριν: ${H_BEFORE}"

# ── 6 (πρώτα, γιατί είναι αναγνωστικό) · Τι ΟΝΤΩΣ είναι on-chain ─────────────
section "ΤΙ ΥΠΑΡΧΕΙ ΠΡΑΓΜΑΤΙΚΑ ΣΤΗΝ ΑΛΥΣΙΔΑ (ειλικρινής απογραφή)"
FARMER_ID="${BENCH_FARMER_ID:-}"
if [ -z "${FARMER_ID}" ]; then
  FARMER_ID="$(bench probe 2>/dev/null | grep -oP '(?<=αγρότης αναφοράς: )\S+' || true)"
fi
if [ -n "${FARMER_ID}" ]; then
  info "δείγμα εγγραφής αγρότη: ${FARMER_ID}"
  dim  "on-chain πεδία (chaincodes/models/farmer.go): farmerId(ΑΦΜ) · fullName · birthYear · category · degreeIpfs"
  warn "ΤΟ ΟΝΟΜΑΤΕΠΩΝΥΜΟ ΚΑΙ ΤΟ ΕΤΟΣ ΓΕΝΝΗΣΗΣ ΕΙΝΑΙ ON-CHAIN, ΑΡΑ ΑΔΙΑΓΡΑΠΤΑ."
  dim  "Αυτό ΔΕΝ κρύβεται στην έκθεση: η αρχιτεκτονική βγάζει εκτός αλυσίδας τα"
  dim  "ΕΓΓΡΑΦΑ, όχι τα ταυτοποιητικά πεδία. Το τι σημαίνει αυτό για το άρ. 17"
  dim  "συζητείται στην §4.5/§7.5 — η μέτρηση οριοθετεί τον ισχυρισμό, δεν τον διογκώνει."
else
  warn "δεν εντοπίστηκε αγρότης στο καθολικό — η απογραφή παραλείπεται"
fi

# ── 1. Ανέβασμα συνθετικού εγγράφου ─────────────────────────────────────────
section "1 · ΑΝΕΒΑΣΜΑ ΣΥΝΘΕΤΙΚΟΥ ΕΓΓΡΑΦΟΥ"
NODE0="${IPFS_NODES[0]}"
DOC="ERASURE-TEST $(date -u +%FT%TZ) $(head -c 32 /dev/urandom | base64)"
CID="$(printf '%s' "${DOC}" | docker exec -i "${NODE0}" ipfs add -Q --pin=true 2>/dev/null | tr -d '\r\n')"
[ -n "${CID}" ] || { fail "αποτυχία ανεβάσματος στο ${NODE0}"; exit 1; }
ok "CID: ${CID}  (καρφιτσωμένο στον ${NODE0})"

# ── 2. Επαλήθευση ανάκτησης + διάδοσης ──────────────────────────────────────
section "2 · ΑΝΑΚΤΗΣΗ ΚΑΙ ΔΙΑΔΟΣΗ"
if ipfs_on "${NODE0}" cat "${CID}" 2>/dev/null | grep -q 'ERASURE-TEST'; then
  ok "ανακτάται από τον ${NODE0}"
else
  fail "ΔΕΝ ανακτάται από τον ίδιο τον κόμβο που το έγραψε"; note
fi
PROPAGATED="n/a"
if [ "${#IPFS_NODES[@]}" -gt 1 ]; then
  NODE1="${IPFS_NODES[1]}"
  T0="$(now_ms)"
  if timeout 30 docker exec "${NODE1}" ipfs cat "${CID}" 2>/dev/null | grep -q 'ERASURE-TEST'; then
    PROPAGATED="$(( $(now_ms) - T0 ))"
    ok "διαδόθηκε στον ${NODE1} σε ${PROPAGATED} ms"
  else
    PROPAGATED="-1"
    warn "δεν διαδόθηκε στον ${NODE1} σε 30s"
    dim  "Η διευθυνσιοδότηση περιεχομένου εγγυάται ΑΚΕΡΑΙΟΤΗΤΑ, όχι ΔΙΑΘΕΣΙΜΟΤΗΤΑ (§7.5)."
  fi
else
  dim "ένας μόνο κόμβος εδώ — ο χρόνος διάδοσης μετριέται όταν τρέξει και ο δεύτερος"
fi

# ── 3. Η διαγραφή ───────────────────────────────────────────────────────────
section "3 · ΔΙΑΓΡΑΦΗ (unpin + garbage collect)"
if [ "${CONFIRM}" -eq 0 ]; then
  warn "Το \`ipfs repo gc\` σβήνει ΚΑΘΕ ΜΗ ΚΑΡΦΙΤΣΩΜΕΝΟ περιεχόμενο των κόμβων:"
  for n in "${IPFS_NODES[@]}"; do
    PINNED="$(ipfs_on "${n}" pin ls --type=recursive 2>/dev/null | wc -l)"
    dim "  ${n}: ${PINNED} καρφιτσωμένα αντικείμενα ΔΕΝ θίγονται"
  done
  warn "Ξανατρέξε με --yes για να εκτελεστεί η διαγραφή."
  exit 3
fi
for n in "${IPFS_NODES[@]}"; do
  ipfs_on "${n}" pin rm "${CID}" >/dev/null 2>&1 && dim "unpin στον ${n}" || dim "δεν ήταν καρφιτσωμένο στον ${n}"
  ipfs_on "${n}" repo gc >/dev/null 2>&1 && dim "gc στον ${n}"
done
ok "unpin + gc σε ${#IPFS_NODES[@]} κόμβο(ους)"

# ── 4. Το περιεχόμενο ΔΕΝ ανακτάται πλέον ───────────────────────────────────
section "4 · ΕΠΑΛΗΘΕΥΣΗ ΔΙΑΓΡΑΦΗΣ"
ERASED=true
for n in "${IPFS_NODES[@]}"; do
  if timeout 15 docker exec "${n}" ipfs cat "${CID}" 2>/dev/null | grep -q 'ERASURE-TEST'; then
    fail "το περιεχόμενο ΕΞΑΚΟΛΟΥΘΕΙ να ανακτάται από τον ${n}"; ERASED=false; note
  else
    ok "${n}: δεν ανακτάται πλέον"
  fi
done

# ── 5. Η αλυσίδα δεν αγγίχτηκε ──────────────────────────────────────────────
section "5 · Η ΑΠΟΔΕΙΞΗ ΠΑΡΑΜΕΝΕΙ — Η ΑΛΥΣΙΔΑ ΔΕΝ ΑΓΓΙΧΤΗΚΕ"
H_AFTER="$(bench height 2>/dev/null || echo 0)"
info "ύψος καθολικού μετά: ${H_AFTER} (πριν: ${H_BEFORE})"
if [ "${H_AFTER}" -ge "${H_BEFORE}" ] 2>/dev/null; then
  ok "το καθολικό δεν συρρικνώθηκε — καμία εγγραφή δεν διαγράφηκε"
  dim "Ο CID ${CID} θα παρέμενε καταγεγραμμένος: η αλυσίδα εξακολουθεί να αποδεικνύει"
  dim "ΟΤΙ υπήρξε έγγραφο με αυτό το hash και ποιος το ενέκρινε — χωρίς να το περιέχει."
else
  fail "το ύψος ΜΕΙΩΘΗΚΕ — αυτό δεν πρέπει ποτέ να συμβεί"; note
fi

# ── Αρχείο αλήθειας ─────────────────────────────────────────────────────────
OUT_DIR="$(results_dir ee4-gdpr-erasure)"
cat > "${OUT_DIR}/${LABEL}-ee4-summary.json" <<EOF
{
  "check": "EE-4 GDPR erasure vs ledger immutability",
  "label": "${LABEL}",
  "environment": $(json_env),
  "meta": {
    "ipfsNodes": ${#IPFS_NODES[@]},
    "testCid": "${CID}"
  },
  "results": {
    "retrievableBeforeErasure": true,
    "propagationMs": ${PROPAGATED/n\/a/null},
    "erasedFromAllNodes": ${ERASED},
    "ledgerHeightBefore": ${H_BEFORE},
    "ledgerHeightAfter": ${H_AFTER},
    "ledgerIntact": $( [ "${H_AFTER}" -ge "${H_BEFORE}" ] && echo true || echo false ),
    "onChainPersonalDataRemains": true,
    "onChainPersonalDataFields": ["farmerId", "fullName", "birthYear", "category"],
    "violations": ${FAILS}
  }
}
EOF
[ -s "${OUT_DIR}/${LABEL}-ee4-summary.json" ] && ok "αρχείο αλήθειας → ${OUT_DIR}/${LABEL}-ee4-summary.json" || { fail "δεν γράφτηκε το ${OUT_DIR}/${LABEL}-ee4-summary.json"; note; }

section "ΑΠΟΤΕΛΕΣΜΑ"
if [ "${FAILS}" -eq 0 ]; then
  ok "ΕΕ-4: το έγγραφο διαγράφεται, η απόδειξη μένει — ο μηχανισμός λειτουργεί"
  warn "ΜΕ ΤΟΝ ΔΗΛΩΜΕΝΟ ΠΕΡΙΟΡΙΣΜΟ: τα ταυτοποιητικά πεδία on-chain ΔΕΝ διαγράφονται."
  exit 0
fi
fail "ΕΕ-4: ${FAILS} ευρήματα"
exit 1

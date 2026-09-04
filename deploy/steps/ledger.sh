#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: ledger — ΟΙ PEERS ΚΑΙ Η ΒΑΣΗ ΚΑΤΑΣΤΑΣΗΣ.
#
#   CouchDB υγιής → peer πάνω → το peer δέχεται αιτήματα → join στο κανάλι
#
# Τρεις πραγματικοί έλεγχοι στη θέση ενός `sleep 10`:
#
#   1. CouchDB HEALTHY, όχι απλώς ξεκινημένη. Το peer ανοίγει το ledger του πάνω
#      της· αν ακόμα κάνει recovery, το peer «ξεκινά» και μετά αρνείται σιωπηλά.
#   2. Το peer ΔΕΧΕΤΑΙ ΑΙΤΗΜΑΤΑ με την ταυτότητα admin του φορέα του. Έλεγχος
#      θύρας δεν αρκεί, και το /healthz του peer είναι μόνιμα 503 εδώ (το
#      docker.sock σκόπιμα δεν είναι mounted, γιατί το chaincode τρέχει ως CCaaS).
#   3. Το peer ΕΧΕΙ το κανάλι, όχι απλώς σφυγμό.
#
# Κάθε έλεγχος ονομάζει τον κόμβο που απέτυχε. Ένα σιωπηλό timeout δεν ξεχωρίζει
# το «ξεκινά ακόμα» από το «απορρίπτει αυτή την ταυτότητα».
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="CouchDB + peers up and joined to the channel"

step_ledger_up() {
  local org
  # ΚΑΙ ΟΙ ΔΥΟ ΕΙΚΟΝΕΣ ΤΩΡΑ, όχι η καθεμιά πριν από τη γραμμή της: το peer image
  # το ζητά το compose εκατόν είκοσι δευτερόλεπτα αργότερα, αφού έχει ήδη
  # περιμένει το couchdb. Ένα κατέβασμα που θα αποτύχει καλύτερα να αποτύχει πριν
  # από την αναμονή, όχι μετά.
  for org in $(step_orgs_with peer); do ensureServiceImages "${org}" couchdb peer0; done
  section "Starting the state databases"
  for org in $(step_orgs_with peer); do dc "${org}" up -d couchdb; done
  for org in $(step_orgs_with peer); do
    wait_couch "${org}" 120 || { gate_fail; die "couchdb.${org} never became healthy"; }
  done
  ok "state databases healthy"

  section "Starting the peers"
  for org in $(step_orgs_with peer); do dc "${org}" up -d peer0; done
  for org in $(step_orgs_with peer); do
    wait_peer "${org}" 90 || { gate_fail; die "peer0.${org} is not accepting requests"; }
    ok "peer0.${org} accepting requests"
  done

  section "Joining the peers to ${CHANNEL_NAME}"
  if [ "${MODE}" = prod ]; then
    # ΕΔΩ, όχι στο `ordering`: ο peer μόλις ξεκίνησε λίγες γραμμές πιο πάνω.
    #
    # Το join ζούσε στο `ordering` (joinLocal), δηλαδή ένα βήμα ΠΡΙΝ υπάρξει ο
    # peer — κατάλοιπο της εποχής που το `org.sh up` σήκωνε ολόκληρο το stack
    # πριν από κάθε join. Εδώ ο peer αποδεδειγμένα δέχεται αιτήματα (wait_peer
    # παραπάνω), άρα ένα «connection refused» σημαίνει πραγματικό πρόβλημα και
    # όχι λάθος σειρά.
    #
    # Το retry μένει και είναι σκόπιμο: ο peer κατεβάζει το genesis block ΑΠΟ
    # τους consenters, που ζουν σε ΑΛΛΩΝ ανθρώπων τα μηχανήματα. Δεν υπάρχει
    # φράγμα να περιμένεις — υπάρχει φραγμένη επανάληψη στην παροδική κλάση
    # σφαλμάτων, που αυτοθεραπεύεται χωρίς κανέναν συντονισμό.
    for org in $(step_orgs_with peer); do
      retry_join_peer "${org}" joinPeer \
        || { gate_fail; die "peer0.${org} could not join ${CHANNEL_NAME}"; }
    done
  else
    joinAllPeers
  fi
  for org in $(step_orgs_with peer); do
    wait_peer_joined "${org}" 90 || { gate_fail; die "peer0.${org} did not join ${CHANNEL_NAME}"; }
    ok "peer0.${org} joined ${CHANNEL_NAME}"
  done
}

step_ledger_gate() {
  local org
  for org in $(step_orgs_with peer); do
    wait_peer_joined "${org}" 4 || return 1
  done
  return 0
}

step_ledger_down() {
  local org
  for org in $(step_orgs_with peer); do
    dc "${org}" stop peer0 couchdb 2>/dev/null || true
  done
}

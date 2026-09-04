#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: ordering — ΟΙ CONSENTERS ΚΑΙ ΤΟ ΓΕΝΕΣΙΟΥΡΓΟ ΜΠΛΟΚ.
#
#   orderers πάνω → συναρμολόγηση genesis → join των consenters στο κανάλι
#
# Προηγείται του ledger επειδή ένα peer κατεβάζει το genesis block ΑΠΟ τους
# consenters: πρέπει να υπάρχει απαρτία SmartBFT που ήδη κρατά το κανάλι.
# Αυτή ακριβώς την εξάρτηση κάλυπτε το `sleep 5` που διαγράφηκε — μια ευχή αντί
# για έλεγχο. Εδώ επιβεβαιώνεται: wait_channel_on_orderer ανά consenter.
#
# Το genesis το συναρμολογεί ΜΟΝΟ ο orchestrator, γιατί χρειάζεται το δημόσιο
# υλικό ΟΛΩΝ. Στην παραγωγή αυτό είναι φράγμα μεταξύ μηχανημάτων: κανείς άλλος
# δεν μπορεί να το φτιάξει, και κανείς δεν μπορεί να συνεχίσει χωρίς αυτό.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="orderers up, genesis block, consenters joined to the channel"

step_ordering_up() {
  local org
  section "Starting the SmartBFT consenters"
  # ΕΔΩ ΕΜΦΑΝΙΖΕΤΑΙ ΠΡΩΤΗ Η ΕΙΚΟΝΑ ΠΟΥ ΛΕΙΠΕΙ. Είναι το πρώτο βήμα που σηκώνει
  # container χωρίς να τον χτίζει, οπότε ήταν και το πρώτο που έδειχνε στον
  # operator το ωμό «Error Head https://registry-…» του compose, χωρίς επανάληψη
  # και χωρίς να πει τι να κοιτάξει.
  for org in $(step_orgs_with orderer); do ensureServiceImages "${org}" orderer0; done
  for org in $(step_orgs_with orderer); do dc "${org}" up -d orderer0; done
  for org in $(step_orgs_with orderer); do
    wait_orderer_admin "${org}" 90 || { gate_fail; die "orderer0.${org} never answered its admin endpoint"; }
    ok "orderer0.${org} answering"
  done

  if [ "${MODE}" = prod ]; then
    _genesis_prod
  else
    section "Channel genesis"
    assembleGenesis
    joinAllOrderers
  fi

  for org in $(step_orgs_with orderer); do
    wait_channel_on_orderer "${org}" 60 || { gate_fail; die "orderer0.${org} did not join ${CHANNEL_NAME}"; }
    ok "orderer0.${org} is a consenter on ${CHANNEL_NAME}"
  done
}

step_ordering_gate() {
  local org
  for org in $(step_orgs_with orderer); do
    wait_channel_on_orderer "${org}" 4 || return 1
  done
  # An org without an orderer still depends on this step having happened somewhere:
  # the genesis block must exist locally before its peer can join.
  [ -n "$(step_orgs_with orderer)" ] || wait_artifact "${DEPLOY_DIR}/channel-artifacts/${CHANNEL_NAME}.block" 2 || return 1
  return 0
}

step_ordering_down() {
  local org
  for org in $(step_orgs_with orderer); do dc "${org}" stop orderer0 2>/dev/null || true; done
}

# _genesis_prod — one machine assembles, everyone else waits for the artifact.
#
# This is a REAL cross-machine gate, not an announcement: the genesis block either
# is on this disk or it is not, and no amount of coordination protocol makes that
# more true. A machine cannot probe another org's orderer to find out — that would
# need their client certificate, which the trust model deliberately withholds.
_genesis_prod() {
  local me orch
  me="$(step_orgs)"; orch="$(topo_orchestrator)"
  if [ "${me}" = "${orch}" ]; then
    section "Assembling the channel genesis block (orchestrator only)"
    assembleGenesis
    "${DEPLOY_DIR}/org/exchange.sh" publish \
      || warn "genesis assembled but not published — run './org/exchange.sh publish'"
  else
    # ΔΥΟ ΔΙΑΔΡΟΜΕΣ ΓΙΑ ΤΟ ΙΔΙΟ ΜΠΛΟΚ — και μόνο ο orchestrator είχε ποτέ και τις δύο.
    #
    #   channel-artifacts/<channel>.block   εδώ το ΓΡΑΦΕΙ το assembleGenesis, και
    #                                       εδώ το ΔΙΑΒΑΖΕΙ το join
    #   exchange/<channel>.block            εδώ το ΠΑΙΡΝΕΙ κάθε μέλος με το
    #                                       `exchange.sh pull`
    #
    # Ένα μέλος έχει λοιπόν το μπλοκ, αλλά ΟΧΙ εκεί που το ψάχνει το join — και
    # το βήμα του έλεγε «δεν έφτασε το genesis, κάνε pull» ενώ το κρατούσε ήδη,
    # όσες φορές κι αν ξανάκανε pull. Το `org.sh join` έκανε ακριβώς αυτή τη
    # μεταφορά με το ίδιο σκεπτίδιο γραμμένο δίπλα του· χάθηκε όταν η εκκίνηση
    # μετακόμισε στα ονομαστικά βήματα.
    local received="${DEPLOY_DIR}/exchange/${CHANNEL_NAME}.block"
    if [ -f "${received}" ] && { [ ! -f "${GENESIS_BLOCK}" ] || ! cmp -s "${received}" "${GENESIS_BLOCK}"; }; then
      mkdir -p "${CHANNEL_ARTIFACTS}"
      cp "${received}" "${GENESIS_BLOCK}"
      info "genesis block staged → channel-artifacts/${CHANNEL_NAME}.block"
    fi
    wait_artifact "${GENESIS_BLOCK}" 3 || {
      error "the genesis block has not arrived on this machine."
      error "It is assembled by ${orch} from every org's PUBLIC bundle, then published."
      die   "Wait for ${orch}, then run:  ./org/exchange.sh pull"
    }
  fi
  # ΜΟΝΟ ο consenter μπαίνει εδώ — ο peer ΟΧΙ.
  #
  # Το `joinLocal` έκανε και τα δύο, και αυτό ήταν σωστό όσο η εκκίνηση ήταν
  # `org.sh up` (σήκωνε ΟΛΟ το stack) και μετά `org.sh join`. Με τα ονομαστικά
  # βήματα ο peer ξεκινά στο ΕΠΟΜΕΝΟ βήμα (`ledger`: `up -d peer0`), οπότε εδώ
  # δεν υπάρχει ακόμη τίποτα να δεχτεί το join: το `peer channel join` έβρισκε
  # connection refused, το retry_join_peer το κατέτασσε (σωστά) ως παροδικό,
  # ξαναδοκίμαζε 6 φορές επί 10΄΄ και το βήμα πέθαινε με «peer0.<org> could not
  # join» — σε ΚΑΘΕ φορέα, συμπεριλαμβανομένων όσων δεν έχουν καν orderer.
  #
  # Το peer join ανήκει στο `ledger`, δίπλα στην εκκίνηση του peer· εκεί έχει
  # μεταφερθεί, και είναι η ίδια θέση που έχει ήδη στο dev (joinAllPeers).
  [ -f "${GENESIS_BLOCK}" ] || die "genesis block not at ${GENESIS_BLOCK} — pull it from the orchestrator first"
  _assert_ca_root_matches "${me}"
  if topo_has_orderer "${me}"; then
    require_cmd osnadmin
    joinOrderer "${me}"
  fi
}

# _assert_ca_root_matches <org> — η ταυτότητά μου είναι ΑΚΟΜΗ αυτή που μπήκε στο κανάλι;
#
# Το κανάλι φτιάχτηκε με το ΔΗΜΟΣΙΕΥΜΕΝΟ CA root αυτού του φορέα. Αν στο μεταξύ
# ξαναπαράχθηκε το crypto (reset και νέο enrol μετά το genesis), ο φορέας κρατά
# άλλη ρίζα από αυτήν που ξέρει το κανάλι: τίποτα από όσα υπογράφει δεν γίνεται
# δεκτό, και το σφάλμα μιλά για «unknown MSP» — δηλαδή δείχνει σε λάθος μέρος.
#
# Ο έλεγχος υπήρχε στο org.sh::join και χάθηκε όταν η εκκίνηση μετακόμισε στα
# ονομαστικά βήματα. Είναι φθηνός και τρέχει στο ΠΡΩΤΟ σημείο όπου η ταυτότητα
# συναντά το κανάλι, ώστε η αστοχία να ονομάζεται εκεί που γεννιέται.
_assert_ca_root_matches() {
  local org="$1" msp_dir mspid local_root published_root
  msp_dir="$(topo_msp_dir "${org}")"; mspid="$(topo_msp_id "${org}")"
  # `|| true` και στα δύο: κατάλογος cacerts που λείπει κάνει το ls να βγει
  # non-zero, και υπό pipefail/set -e αυτό θα ακύρωνε σιωπηλά το βήμα — ακριβώς
  # την περίπτωση «δεν υπάρχει ακόμη» που η επόμενη γραμμή είναι γραμμένη να δεχτεί.
  local_root=$(ls "${DEPLOY_DIR}/organizations/${msp_dir}/msp/cacerts/"*.pem 2>/dev/null | head -1 || true)
  published_root=$(ls "${DEPLOY_DIR}/exchange/${mspid}/msp/cacerts/"*.pem 2>/dev/null | head -1 || true)
  [ -n "${local_root}" ] && [ -n "${published_root}" ] || return 0
  cmp -s "${local_root}" "${published_root}" && return 0
  error "This machine's CA root no longer matches the one published for ${mspid}."
  error "The channel was created with the published root, so nothing this org signs"
  error "will be accepted. That happens when crypto is regenerated AFTER the genesis"
  error "block was built."
  error "Tell the orchestrator: either the channel is rebuilt (GENESIS_FORCE=1, then"
  error "every org re-joins), or this org's MSP is updated in the channel config."
  die "CA root mismatch — refusing to join with an identity the channel cannot verify"
}

#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/channel.sh — channel lifecycle (genesis assembly + join).
# Sourced by deploy/ctl through steps/ordering.sh and steps/ledger.sh. Requires utils.sh
# sourced + org env loaded.
#
#   assembleGenesis   Runs ONCE on the orchestrator (which already holds every
#                     org's PUBLIC bundle in exchange/ — exported by crypto.sh).
#                     Renders configtx.yaml from topology.conf + the bundles and
#                     runs configtxgen. Reads PUBLIC material only.  The genesis
#                     block bakes ROLE-STANDARD endpoints (orderer0.<org>:7050,
#                     peer0.<org>:7051) — identical in dev and prod, because the
#                     container ports are role-standard in both and dev's
#                     fabric-public resolves the cross-org FQDNs.
#
#   join*             Host-run osnadmin / peer CLIs. The ONLY dev/prod difference
#                     is the endpoint they dial (utils.sh resolvers):
#                       • prod — org.sh calls joinLocal <self> on each VM.
#                       • dev  — network.sh calls joinAllOrderers then joinAllPeers
#                                for every org from the one host.
# ═══════════════════════════════════════════════════════════════════════════════

EXCHANGE_DIR="${DEPLOY_DIR}/exchange"
ORGANIZATIONS_DIR="${DEPLOY_DIR}/organizations"
CHANNEL_ARTIFACTS="${DEPLOY_DIR}/channel-artifacts"
GENESIS_BLOCK="${CHANNEL_ARTIFACTS}/${CHANNEL_NAME}.block"
CONFIGTX_OUT="${DEPLOY_DIR}/configtx.yaml"
CHANNEL_PROFILE="SubsidyChannel"

# ─── configtx.yaml generation (orchestrator) ──────────────────────────────────
# One Organizations entry (with a YAML anchor &<MSPID>) per org. MSPDir + consenter
# certs point at the PUBLIC bundles under exchange/, relative to FABRIC_CFG_PATH
# (= DEPLOY_DIR), exactly how configtxgen resolves them.
_orgAnchor() {
  local org=$1 mspid endorse_role="peer"
  mspid="$(topo_msp_id "${org}")"
  # role=citizen (FarmersMSP) runs NO peer → its Endorsement sub-policy references
  # `.member` (never used in practice; farmers don't endorse) and it declares NO
  # AnchorPeers. It is still a full Application org (Readers/Writers/Admins) so its
  # members can submit transactions (Writers) — that is the whole point.
  topo_is_citizen "${org}" && endorse_role="member"
  cat <<EOF

  - &${mspid}
    Name: ${mspid}
    ID: ${mspid}
    MSPDir: exchange/${mspid}/msp
    Policies:
      Readers:
        Type: Signature
        Rule: "OR('${mspid}.member')"
      Writers:
        Type: Signature
        Rule: "OR('${mspid}.member')"
      Admins:
        Type: Signature
        Rule: "OR('${mspid}.admin')"
      Endorsement:
        Type: Signature
        Rule: "OR('${mspid}.${endorse_role}')"
EOF
  if topo_has_orderer "${org}"; then
    cat <<EOF
    OrdererEndpoints:
      - orderer0.${org}:${ORDERER_PORT}
EOF
  fi
  if ! topo_is_citizen "${org}"; then
    cat <<EOF
    AnchorPeers:
      - Host: peer0.${org}
        Port: ${PEER_PORT}
EOF
  fi
}

# Emit `- *<MSPID>` refs. $1=orderer → only orderer orgs; $1=all → every org.
_orgRefs() {
  local mode=$1 org
  for org in $(topo_orgs); do
    [ "${mode}" = orderer ] && { topo_has_orderer "${org}" || continue; }
    printf '        - *%s\n' "$(topo_msp_id "${org}")"
  done
}

# SmartBFT ConsenterMapping — one entry per orderer org, ID from topology.conf.
_consenterMapping() {
  local org mspid id
  for org in $(topo_orgs); do
    topo_has_orderer "${org}" || continue
    mspid="$(topo_msp_id "${org}")"; id="$(topo_consenter "${org}")"
    cat <<EOF
        - ID: ${id}
          Host: orderer0.${org}
          Port: ${ORDERER_PORT}
          MSPID: ${mspid}
          Identity: exchange/${mspid}/orderer/signcert.pem
          ClientTLSCert: exchange/${mspid}/orderer/tls-server.crt
          ServerTLSCert: exchange/${mspid}/orderer/tls-server.crt
EOF
  done
}

# ─── ΜΗΧΑΝΙΣΜΟΣ ΣΥΝΑΙΝΕΣΗΣ — ΠΑΡΑΜΕΤΡΟΠΟΙΗΜΕΝΟΣ ΓΙΑ ΤΟ ΠΕΙΡΑΜΑ Μ-3 ────────────
#
# Το δίκτυο τρέχει SmartBFT (`BFT`) και αυτό ΔΕΝ αλλάζει: η προεπιλογή κάθε
# μεταβλητής παρακάτω είναι ΑΚΡΙΒΩΣ η τιμή που είχε το configtx πριν από αυτή την
# αλλαγή, οπότε ένα κανονικό `ctl up` παράγει byte-για-byte το ίδιο genesis.
#
# Ο λόγος που υπάρχουν οι μεταβλητές είναι το ερευνητικό ερώτημα ΕΕ-2: «τι
# κοστίζει η βυζαντινή ανοχή έναντι της ανοχής απλών αστοχιών». Η απάντηση
# απαιτεί ΔΕΥΤΕΡΟ, ΠΑΝΟΜΟΙΟΤΥΠΟ δίκτυο όπου το ΜΟΝΟ που αλλάζει είναι
# `OrdererType: BFT` → `etcdraft`. Χωρίς παραμετροποίηση εδώ, το πείραμα θα
# απαιτούσε χειροκίνητη επεξεργασία ενός παραγόμενου αρχείου — δηλαδή μια
# διαφορά που δεν την παράγει σενάριο και άρα χάνεται στο επόμενο redeploy.
#
#   OPEKEPE_ORDERER_TYPE      BFT (προεπιλογή) | etcdraft
#   OPEKEPE_BATCH_TIMEOUT     2s      — κυριαρχεί στην καθυστέρηση σε χαμηλό φορτίο
#   OPEKEPE_MAX_MESSAGE_COUNT 10      — πότε κόβεται το μπλοκ από πλήθος
#
# Τα δύο τελευταία εξυπηρετούν τη §10.5 (ευαισθησία σε παραμέτρους διάταξης).
#
# ── ΚΑΙ ΔΥΟ ΑΚΟΜΗ, ΓΙΑ ΤΗ ΣΑΡΩΣΗ ΤΟΥ SmartBFT ────────────────────────────────
#
#   OPEKEPE_REQUEST_BATCH_MAX_INTERVAL  50ms  — ΤΟ ΠΑΤΩΜΑ ΤΗΣ ΚΑΘΥΣΤΕΡΗΣΗΣ
#   OPEKEPE_REQUEST_BATCH_MAX_COUNT     100   — δεύτερος άξονας της σάρωσης
#
# Γιατί χρειάζονται. Η μέτρηση Μ-1 σε παραγωγή έδειξε commit 123 ms, δηλαδή 16
# φορές ΜΙΚΡΟΤΕΡΟ από το BatchTimeout: 2s — η πρόβλεψη ότι σε αραιό φορτίο
# κυριαρχεί το BatchTimeout ΔΙΑΨΕΥΣΤΗΚΕ. Ο πραγματικός ένοχος βρέθηκε μέσα στο
# ConsensusType.metadata του ζωντανού config block: το RequestBatchMaxInterval
# των 50ms κόβει την παρτίδα πολύ πριν προλάβει το BatchTimeout του καναλιού.
#
# Σήμερα αυτό είναι ΜΙΑ παρατήρηση σε ένα σημείο. Μια σάρωση πάνω από
# 10/50/200/500 ms την κάνει ΚΑΜΠΥΛΗ, και το BatchTimeout μένει σταθερό στα 2s
# — αυτό ακριβώς είναι το νόημα του πειράματος, όχι λεπτομέρεια εκτέλεσης.
#
# ΠΡΟΣΟΧΗ ΣΤΗ ΣΥΓΚΡΙΣΗ BFT↔Raft: στο etcdraft την παρτίδα την κόβουν όντως τα
# BatchTimeout/MaxMessageCount, στο BFT όχι. Δύο renders που «μοιάζουν
# ταυτόσημα» σε αυτά τα δύο πεδία έχουν στην πράξη ΔΙΑΦΟΡΕΤΙΚΟ ενεργό παράθυρο
# παρτίδας. Όποιος εξισώνει τα δύο δίκτυα, τα εξισώνει ως προς το ΕΝΕΡΓΟ
# παράθυρο, όχι ως προς το ονομαστικό.
_ordererConsensusBlock() {
  local otype="${OPEKEPE_ORDERER_TYPE:-BFT}"
  local btimeout="${OPEKEPE_BATCH_TIMEOUT:-2s}"
  local maxmsg="${OPEKEPE_MAX_MESSAGE_COUNT:-10}"
  local rbmi="${OPEKEPE_REQUEST_BATCH_MAX_INTERVAL:-50ms}"
  local rbmc="${OPEKEPE_REQUEST_BATCH_MAX_COUNT:-100}"

  echo "Orderer: &OrdererDefaults"
  echo "  OrdererType: ${otype}"

  case "${otype}" in
    BFT)
      # Οι δύο πρώτες τιμές είναι μεταβλητές, οι υπόλοιπες όχι: το δεύτερο
      # heredoc μένει quoted ώστε καμία άλλη γραμμή να μην μπορεί να
      # αντικατασταθεί κατά λάθος από το περιβάλλον.
      cat <<YAML
  SmartBFT:
    RequestBatchMaxCount: ${rbmc}
    RequestBatchMaxInterval: ${rbmi}
YAML
      cat <<'YAML'
    RequestForwardTimeout: 2s
    RequestComplainTimeout: 20s
    RequestAutoRemoveTimeout: 3m0s
    ViewChangeResendInterval: 5s
    ViewChangeTimeout: 20s
    LeaderHeartbeatTimeout: 1m0s
    CollectTimeout: 1s
    IncomingMessageBufferSize: 200
    RequestPoolSize: 100
    LeaderHeartbeatCount: 10
YAML
      ;;
    etcdraft)
      # Οι τιμές είναι οι προεπιλογές του Fabric για Raft — ΣΚΟΠΙΜΑ αναλλοίωτες.
      # Το πείραμα Μ-3 συγκρίνει «BFT όπως το τρέχουμε» με «Raft όπως θα το
      # έτρεχε κανείς», όχι δύο ρυθμίσεις που κουρδίσαμε εμείς.
      echo "  EtcdRaft:"
      echo "    Consenters:"
      _etcdraftConsenters
      cat <<'YAML'
    Options:
      TickInterval: 500ms
      ElectionTick: 10
      HeartbeatTick: 1
      MaxInflightBlocks: 5
      SnapshotIntervalSize: 16 MB
YAML
      ;;
    *)
      die "OPEKEPE_ORDERER_TYPE=${otype}: δεκτά μόνο BFT ή etcdraft"
      ;;
  esac

  echo "  BatchTimeout: ${btimeout}"
  cat <<YAML
  BatchSize:
    MaxMessageCount: ${maxmsg}
    AbsoluteMaxBytes: 99 MB
    PreferredMaxBytes: 512 KB
YAML
}

# Raft consenters — ίδιοι κόμβοι με το BFT ConsenterMapping, αλλά ΧΩΡΙΣ ID/MSPID/
# Identity: το Raft δεν ξέρει ποιος υπογράφει, μόνο ποιος απαντά. Η ίδια η μορφή
# του αρχείου δείχνει τη διαφορά μοντέλου εμπιστοσύνης που μετράει το ΕΕ-2.
_etcdraftConsenters() {
  local org mspid
  for org in $(topo_orgs); do
    topo_has_orderer "${org}" || continue
    mspid="$(topo_msp_id "${org}")"
    cat <<EOF
      - Host: orderer0.${org}
        Port: ${ORDERER_PORT}
        ClientTLSCert: exchange/${mspid}/orderer/tls-server.crt
        ServerTLSCert: exchange/${mspid}/orderer/tls-server.crt
EOF
  done
}

_renderConfigtx() {
  local org
  {
    echo "---"
    echo "# GENERATED by deploy/lib/channel.sh::assembleGenesis on $(date -u +%FT%TZ)"
    echo "# Source: deploy/topology.conf + deploy/exchange/<MSPID>/ public bundles."
    echo "# Do not edit by hand — re-run genesis assembly on the orchestrator."
    echo "Organizations:"
    for org in $(topo_orgs); do _orgAnchor "${org}"; done

    cat <<'YAML'

Capabilities:
  Channel: &ChannelCapabilities
    V3_0: true
  Orderer: &OrdererCapabilities
    V2_0: true
  Application: &ApplicationCapabilities
    V2_5: true

Application: &ApplicationDefaults
  Organizations:
  Policies:
    Readers:
      Type: ImplicitMeta
      Rule: "ANY Readers"
    Writers:
      Type: ImplicitMeta
      Rule: "ANY Writers"
    Admins:
      Type: ImplicitMeta
      Rule: "MAJORITY Admins"
    LifecycleEndorsement:
      Type: ImplicitMeta
      Rule: "MAJORITY Endorsement"
    Endorsement:
      Type: ImplicitMeta
      Rule: "MAJORITY Endorsement"
  Capabilities:
    <<: *ApplicationCapabilities

YAML

    _ordererConsensusBlock

    cat <<'YAML'
  Policies:
    Readers:
      Type: ImplicitMeta
      Rule: "ANY Readers"
    Writers:
      Type: ImplicitMeta
      Rule: "ANY Writers"
    Admins:
      Type: ImplicitMeta
      Rule: "MAJORITY Admins"
    BlockValidation:
      Type: ImplicitMeta
      Rule: "ANY Writers"
  Capabilities:
    <<: *OrdererCapabilities

Channel: &ChannelDefaults
  Policies:
    Readers:
      Type: ImplicitMeta
      Rule: "ANY Readers"
    Writers:
      Type: ImplicitMeta
      Rule: "ANY Writers"
    Admins:
      Type: ImplicitMeta
      Rule: "MAJORITY Admins"
  Capabilities:
    <<: *ChannelCapabilities

Profiles:

  SubsidyChannel:
    <<: *ChannelDefaults
    Orderer:
      <<: *OrdererDefaults
      Organizations:
YAML
    _orgRefs orderer
    # Το ConsenterMapping είναι δομή ΑΠΟΚΛΕΙΣΤΙΚΑ του SmartBFT (κάθε consenter έχει
    # ID και ταυτότητα υπογραφής, γιατί το BFT πρέπει να ξέρει ΠΟΙΟΣ είπε τι). Το
    # Raft δηλώνει τους κόμβους του μέσα στο Orderer.EtcdRaft.Consenters — αν
    # μείνει και το mapping, το configtxgen απορρίπτει το προφίλ.
    if [ "${OPEKEPE_ORDERER_TYPE:-BFT}" = "BFT" ]; then
      echo "      ConsenterMapping:"
      _consenterMapping
    fi
    echo "    Application:"
    echo "      <<: *ApplicationDefaults"
    echo "      Organizations:"
    _orgRefs all
  } > "${CONFIGTX_OUT}"
}

# ─── assembleGenesis (orchestrator only) ──────────────────────────────────────
assembleGenesis() {
  require_cmd configtxgen
  section "Assembling genesis block for '${CHANNEL_NAME}'"

  # Every org must have staged its PUBLIC bundle into exchange/ first
  # (dev: generateAllCrypto did this locally; prod: shipped from each VM).
  local org mspid missing=0
  for org in $(topo_orgs); do
    mspid="$(topo_msp_id "${org}")"
    [ -d "${EXCHANGE_DIR}/${mspid}/msp" ] || {
      error "missing public bundle: exchange/${mspid}/msp — enroll ${org} and stage its bundle"; missing=1; }
    if topo_has_orderer "${org}"; then
      [ -f "${EXCHANGE_DIR}/${mspid}/orderer/tls-server.crt" ] || {
        error "missing orderer TLS in bundle: exchange/${mspid}/orderer/tls-server.crt"; missing=1; }
      [ -f "${EXCHANGE_DIR}/${mspid}/orderer/signcert.pem" ] || {
        error "missing orderer signcert in bundle: exchange/${mspid}/orderer/signcert.pem"; missing=1; }
    fi
  done
  [ "${missing}" -eq 0 ] || die "collect all public bundles into exchange/ before assembling genesis"

  _renderConfigtx
  ok "configtx.yaml rendered → $(basename "${CONFIGTX_OUT}")"

  mkdir -p "${CHANNEL_ARTIFACTS}"

  # ── ΤΟ GENESIS ΓΡΑΦΕΤΑΙ ΜΙΑ ΦΟΡΑ. ΠΟΤΕ ΞΑΝΑ. ────────────────────────────────
  #
  # Το configtxgen ΔΕΝ είναι ντετερμινιστικό: δύο εκτελέσεις πάνω στην ΙΔΙΑ
  # ρύθμιση παράγουν μπλοκ με διαφορετικά bytes. Και το genesis δεν είναι ένα
  # αρχείο ρυθμίσεων — είναι η ΤΑΥΤΟΤΗΤΑ του καναλιού: όποιος κάνει join με άλλο
  # μπλοκ βρίσκεται σε ΑΛΛΟ κανάλι, με το ίδιο όνομα.
  #
  # Χωρίς αυτόν τον φρουρό, ένα δεύτερο `ctl up ordering` στον orchestrator —
  # που είναι ό,τι πιο φυσικό κάνει κανείς όταν κάτι πήγε στραβά — ξανάκοβε το
  # μπλοκ και το δημοσίευε. Ο orderer του είχε ήδη κάνει join με το ΠΡΟΗΓΟΥΜΕΝΟ
  # (και απαντούσε «cannot join: channel already exists», που διαβάζεται σαν
  # επιτυχία), ενώ τα μέλη κατέβαζαν το ΚΑΙΝΟΥΡΙΟ. Το αποτέλεσμα δεν είναι
  # θορυβώδες σφάλμα: είναι μια κοινοπραξία που δεν σχηματίζει ποτέ απαρτία, με
  # μηνύματα που δείχνουν σε TLS και ταυτότητες.
  #
  # Η επανέκδοση είναι ΠΡΑΓΜΑΤΙΚΗ επιλογή, όχι ατύχημα: απαιτεί να ξεχάσουν το
  # κανάλι ΟΛΟΙ οι consenters. Γι' αυτό ζητείται ρητά.
  if [ -f "${GENESIS_BLOCK}" ] && [ -z "${GENESIS_FORCE:-}" ]; then
    ok "genesis block already exists — kept (sha256 $(sha256sum "${GENESIS_BLOCK}" | cut -c1-12))"
    info "it is the channel's identity: re-cutting it would strand every node that already joined"
    info "to deliberately re-cut:  GENESIS_FORCE=1 ./deploy/ctl up ordering   (then EVERY org re-pulls and re-joins)"
    return 0
  fi

  FABRIC_CFG_PATH="${DEPLOY_DIR}" configtxgen \
    -profile   "${CHANNEL_PROFILE}" \
    -channelID "${CHANNEL_NAME}" \
    -outputBlock "${GENESIS_BLOCK}" \
    || die "configtxgen failed"
  ok "genesis block → channel-artifacts/${CHANNEL_NAME}.block (sha256 $(sha256sum "${GENESIS_BLOCK}" | cut -c1-12))"

  # Publish into exchange/ so ship/build-and-ship.sh can distribute it to every VM.
  cp "${GENESIS_BLOCK}" "${EXCHANGE_DIR}/${CHANNEL_NAME}.block"
  ok "genesis published → exchange/${CHANNEL_NAME}.block"
}

# ─── join primitives (mode-aware endpoint from utils.sh) ──────────────────────
joinOrderer() {
  local org=$1 msp_dir tls ep
  msp_dir="$(topo_msp_dir "${org}")"
  tls="${ORGANIZATIONS_DIR}/${msp_dir}/orderers/orderer0.${org}/tls"
  ep="$(orderer_admin_address "${org}")"
  info "osnadmin join orderer0.${org} (${ep})..."
  # Idempotent: operators re-run join — after a partial rollout, a restart, or
  # because the last run scrolled past. Fabric reports an already-joined orderer
  # as HTTP 405, which under `set -e` aborts the whole command and looks like a
  # failure. Already being a consenter is the desired state.
  local out
  if out=$(osnadmin channel join \
      --channelID    "${CHANNEL_NAME}" \
      --config-block "${GENESIS_BLOCK}" \
      -o "${ep}" \
      --ca-file     "${tls}/ca.crt" \
      --client-cert "${tls}/server.crt" \
      --client-key  "${tls}/server.key" 2>&1); then
    echo "${out}"
  elif echo "${out}" | grep -q "channel already exists"; then
    info "orderer0.${org} is already a consenter on '${CHANNEL_NAME}' — nothing to do"
  else
    echo "${out}" >&2
    die "osnadmin join failed for orderer0.${org}"
  fi
}

joinPeer() {
  local org=$1 mspid msp_dir ep
  mspid="$(topo_msp_id "${org}")"; msp_dir="$(topo_msp_dir "${org}")"
  ep="$(peer_address "${org}")"
  info "peer channel join peer0.${org} (${ep})..."
  # Same idempotency as joinOrderer: a peer that already holds the ledger reports
  # "ledger [<channel>] already exists", which is success in disguise.
  local out
  if out=$(CORE_PEER_TLS_ENABLED=true \
    CORE_PEER_LOCALMSPID="${mspid}" \
    CORE_PEER_TLS_ROOTCERT_FILE="${ORGANIZATIONS_DIR}/${msp_dir}/peers/peer0.${org}/tls/ca.crt" \
    CORE_PEER_MSPCONFIGPATH="${ORGANIZATIONS_DIR}/${msp_dir}/users/Admin@${org}/msp" \
    CORE_PEER_ADDRESS="${ep}" \
    peer channel join -b "${GENESIS_BLOCK}" 2>&1); then
    echo "${out}"
  elif echo "${out}" | grep -q "ledger \[${CHANNEL_NAME}\] already exists"; then
    info "peer0.${org} has already joined '${CHANNEL_NAME}' — nothing to do"
  else
    echo "${out}" >&2
    die "peer channel join failed for peer0.${org}"
  fi
}

# ─── prod: joinLocal <org> (this VM joins ITSELF) ─────────────────────────────
joinLocal() {
  local org=$1
  [ -f "${GENESIS_BLOCK}" ] || die "genesis block not at ${GENESIS_BLOCK} — ship it from the orchestrator first"
  section "Joining ${org} to '${CHANNEL_NAME}' (self, on this VM)"
  if topo_has_orderer "${org}"; then
    require_cmd osnadmin
    joinOrderer "${org}"
    # ASSERT the join landed instead of sleeping in the hope that it did. The old
    # `sleep 3` was both slower than necessary on a healthy machine and useless on
    # a slow one — and it could not tell the difference between the two.
    wait_channel_on_orderer "${org}" 60 \
      || { gate_fail; die "orderer0.${org} did not join ${CHANNEL_NAME}"; }
    ok "orderer0.${org} is a consenter on ${CHANNEL_NAME}"
  fi
  require_cmd peer

  # A peer fetches the genesis block FROM the consenters, and a SmartBFT quorum
  # must already hold the channel for that to work. In production those consenters
  # are on OTHER PEOPLE'S MACHINES, which this one cannot probe — asking would
  # require their client certificate, which the trust model deliberately withholds.
  # So there is no barrier to wait on: there is a bounded retry on the transient
  # error class, which self-heals with no coordination at all.
  retry_join_peer "${org}" joinPeer || die "peer0.${org} could not join ${CHANNEL_NAME}"
  ok "${org} joined the channel"
}

# ─── dev: join every org from the one host ────────────────────────────────────
joinAllOrderers() {
  [ -f "${GENESIS_BLOCK}" ] || die "genesis block not at ${GENESIS_BLOCK}"
  require_cmd osnadmin
  section "Joining all orderers to '${CHANNEL_NAME}'"
  local org
  for org in $(topo_orderer_orgs); do joinOrderer "${org}"; done
}

joinAllPeers() {
  [ -f "${GENESIS_BLOCK}" ] || die "genesis block not at ${GENESIS_BLOCK}"
  require_cmd peer
  section "Joining all peers to '${CHANNEL_NAME}'"
  # The old `sleep 5` here was labelled "waiting for orderer leader". It was
  # guessing at a real dependency: a peer cannot fetch the genesis block until a
  # SmartBFT quorum holds the channel. retry_join_peer waits for the actual
  # condition instead — it retries only the transient error class, gives up
  # immediately on a genuine error, and treats "already joined" as success.
  local org
  for org in $(topo_orgs); do
    topo_is_citizen "${org}" && continue   # client-only org (FarmersMSP) has no peer
    retry_join_peer "${org}" joinPeer || die "peer0.${org} could not join ${CHANNEL_NAME}"
  done
}

# channelInfo — block height per peer + installed chaincodes.
#
# ── ΓΙΑΤΙ ΔΥΟ ΠΗΓΕΣ ΚΑΙ ΟΧΙ ΜΙΑ ──────────────────────────────────────────────
#
# Το `peer channel getinfo` ΑΠΑΙΤΕΙ το Admin MSP του φορέα που ρωτάς: υπογράφεις
# ως εκείνος. Στο dev όλα τα κλειδιά είναι στον ίδιο δίσκο, άρα ρωτάς όλους. Στο
# prod όμως κάθε μηχάνημα κρατά ΜΟΝΟ το δικό του — αυτό ΕΙΝΑΙ το μοντέλο
# εμπιστοσύνης. Η παλιά έκδοση ρωτούσε και τους έξι με ό,τι είχε τοπικά, έπαιρνε
# άρνηση υπογραφής, και την τύπωνε ως «(peer0.aade not on channel yet)»: το
# εργαλείο διάγνωσης ανέφερε νεκρό ένα υγιέστατο κανάλι, σε ένα σημείο όπου ο
# operator δεν έχει τρόπο να διασταυρώσει.
#
# Ό,τι ΔΕΝ μπορεί να ρωτηθεί απευθείας, ρωτιέται μέσω του discovery service ΤΟΥ
# ΔΙΚΟΥ ΜΟΥ peer: το gossip ήδη μεταφέρει MSPID, endpoint, ύψος μπλοκ και
# εγκατεστημένα chaincodes για κάθε μέλος του καναλιού, και η ερώτηση γίνεται με
# τη ΔΙΚΗ μου ταυτότητα. Καμία απάντηση δεν είναι «δεν ξέρω».
channelInfo() {
  require_cmd peer
  section "Channel '${CHANNEL_NAME}' — block height per peer"
  local org direct=""
  for org in $(topo_orgs); do
    topo_is_citizen "${org}" && continue   # client-only org (FarmersMSP) has no peer
    _have_admin_msp "${org}" || continue
    info "peer0.${org} ($(peer_address "${org}")):"
    # shellcheck disable=SC2046
    env $(_peerEnv "${org}") peer channel getinfo -c "${CHANNEL_NAME}" 2>/dev/null \
      || warn "  (peer0.${org} not on channel yet)"
    direct="${direct} ${org}"
  done
  [ -n "${direct}" ] || { warn "no Admin MSP on this machine — nothing can be asked directly"; return 0; }
  _channelMembers "${direct# }"
}

# _have_admin_msp <org> — does THIS machine hold that org's admin signing key?
# The only honest test of "may I ask this peer as myself", and the same one in
# both modes: dev holds every org's, prod holds exactly one.
_have_admin_msp() {
  local org="$1" msp_dir; msp_dir="$(topo_msp_dir "${org}")"
  [ -d "${ORGANIZATIONS_DIR}/${msp_dir}/users/Admin@${org}/msp/signcerts" ]
}

# _channelMembers <orgs-already-shown> — the REST of the channel, via discovery.
#
# `discover peers` asks my own peer what its gossip view holds. Endpoints come
# back as the peer's configured address, so an org is matched by MSPID (its
# identity in the channel) rather than by hostname.
_channelMembers() {
  local shown="$1" tlsca key cert out
  command -v discover >/dev/null 2>&1 || return 0
  tlsca="${ORGANIZATIONS_DIR}/$(topo_msp_dir "${ORG:-$(topo_orchestrator)}")/peers/peer0.${ORG:-$(topo_orchestrator)}/tls/ca.crt"
  local me="${ORG:-$(topo_orchestrator)}" msp_dir
  msp_dir="$(topo_msp_dir "${me}")"
  key="$(echo "${ORGANIZATIONS_DIR}/${msp_dir}/users/Admin@${me}/msp/keystore/"*)"
  cert="$(echo "${ORGANIZATIONS_DIR}/${msp_dir}/users/Admin@${me}/msp/signcerts/"*)"
  [ -r "${key}" ] && [ -r "${cert}" ] || return 0

  out="$(discover --peerTLSCA "${tlsca}" --userKey "${key}" --userCert "${cert}" \
          --MSP "$(topo_msp_id "${me}")" peers \
          --server "$(peer_address "${me}")" --channel "${CHANNEL_NAME}" 2>/dev/null)" || {
    warn "discovery from peer0.${me} did not answer — the rest of the channel is unknown from here"
    return 0
  }

  local skip="" o
  for o in ${shown}; do skip="${skip} $(topo_msp_id "${o}")"; done
  echo -e "\n  ── the rest of the channel, as peer0.${me} sees it (gossip) ──"
  echo "${out}" | awk -v skip="${skip} " '
    function v(s) { sub(/^[^:]*:[ \t]*/, "", s); gsub(/[",]/, "", s); gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
    function flush() {
      if (msp == "" || index(skip, " " msp " ") > 0) return
      printf "  %-16s %-24s height %-6s %s\n", msp, ep, h, cc
    }
    /"MSPID"[ \t]*:/        { flush(); msp = v($0); h = ""; ep = ""; cc = ""; incc = 0 }
    /"LedgerHeight"[ \t]*:/ { h  = v($0) }
    /"Endpoint"[ \t]*:/     { ep = v($0) }
    /"Chaincodes"[ \t]*:/   { incc = 1; next }
    incc && /\]/            { incc = 0; next }
    incc                    { gsub(/[",\t ]/, "", $0); if ($0 != "") cc = cc (cc ? " " : "") $0 }
    END                     { flush() }
  '
}

#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# wait.sh — ΟΙ ΠΥΛΕΣ (readiness gates) του bootstrap. Μία υλοποίηση, δύο drivers.
#
# Κάθε φάση της εκκίνησης τελειώνει με μια ΠΥΛΗ: έναν πραγματικό έλεγχο ότι το
# επόμενο βήμα μπορεί να ξεκινήσει. Πριν από αυτό το αρχείο, τη δουλειά αυτή την
# έκαναν τρία σταθερά `sleep` και κείμενο σε headers — δηλαδή μια ευχή.
#
# Η ΔΙΑΦΟΡΑ ΜΕΤΑΞΥ sleep ΚΑΙ ΠΥΛΗΣ:
#   sleep 10   «υποθέτω ότι σε 10 δευτερόλεπτα θα είναι έτοιμο»
#              — σε αργό μηχάνημα αποτυγχάνει, σε γρήγορο σπαταλά χρόνο, και σε
#                καμία περίπτωση δεν ξέρει αν πέτυχε.
#   πύλη       «ρωτάω μέχρι να απαντήσει, και αν δεν απαντήσει λέω ΓΙΑΤΙ»
#
# ΚΑΘΕ ΠΥΛΗ ΤΥΠΩΝΕΙ ΤΟ ΤΕΛΕΥΤΑΙΟ ΣΦΑΛΜΑ ΟΤΑΝ ΛΗΞΕΙ Ο ΧΡΟΝΟΣ. Ένα σιωπηλό timeout
# δεν ξεχωρίζει το «ξεκινά ακόμα» από το «σηκώθηκε αλλά απορρίπτει αυτή την
# ταυτότητα» από το «η θύρα δεν είναι προσβάσιμη» — τρία εντελώς διαφορετικά
# προβλήματα που μοιάζουν ίδια όταν το probe καταπίνει την έξοδό του.
#
# Οι πύλες είναι ΚΑΘΑΡΕΣ ΣΥΝΑΡΤΗΣΕΙΣ (0 = πέρασε, 1 = όχι) και ΔΕΝ κάνουν die:
# ο caller αποφασίζει αν μια αποτυχία σταματά το bootstrap ή απλώς βάφεται κόκκινη
# σε έναν πίνακα κατάστασης (`stack.sh status`, `org.sh gates`).
#
# Sourced από: deploy/ctl (και άρα από κάθε βήμα) · org/org.sh · org/doctor.sh
# ═══════════════════════════════════════════════════════════════════════════════

# WAIT_LAST holds the last failure text, for the caller to print.
WAIT_LAST=""

# _wait_until <label> <timeout_s> <interval_s> -- <cmd...>
# Polls cmd until it succeeds. Captures its output so a failure can be explained.
_wait_until() {
  local label="$1" timeout="$2" interval="$3"; shift 3
  [ "${1:-}" = "--" ] && shift
  local deadline=$((SECONDS + timeout))
  WAIT_LAST=""
  while :; do
    if WAIT_LAST="$("$@" 2>&1)"; then return 0; fi
    if [ "${SECONDS}" -ge "${deadline}" ]; then
      WAIT_LAST="${label}: still not ready after ${timeout}s. Last error:
$(echo "${WAIT_LAST}" | grep -vE '^\s*$' | tail -3 | sed 's/^/    /')"
      return 1
    fi
    sleep "${interval}"
  done
}

# gate_fail — print WAIT_LAST through the standard logger. Callers that treat a
# gate as fatal do: `gate_x ... || { gate_fail; die "..."; }`
gate_fail() { [ -n "${WAIT_LAST}" ] && echo "${WAIT_LAST}" >&2; return 0; }

# ─── phase 0 · platform ───────────────────────────────────────────────────────

wait_docker() { _wait_until "docker daemon" "${1:-30}" 1 -- docker info; }

# wait_public_net — the shared consortium bridge must exist before any org starts.
wait_public_net() { _wait_until "fabric-public network" "${1:-10}" 1 -- docker network inspect fabric-public; }

# wait_mesh <ip> — (prod) this machine actually holds its consortium address.
# Promoted from an inline check in org/exchange.sh: every other gate below is
# meaningless if the overlay is down, so it belongs first and by name.
wait_mesh() {
  local ip="$1"
  _wait_until "wireguard overlay ${ip}" "${2:-20}" 1 -- bash -c "ip -4 addr show wg0 2>/dev/null | grep -qF '${ip}'"
}

# ─── generic building blocks ──────────────────────────────────────────────────

wait_http() {
  local url="$1"
  _wait_until "HTTP ${url}" "${2:-60}" 1 -- curl -fsS -k --max-time 3 -o /dev/null "${url}"
}

wait_tcp() {
  local host="$1" port="$2"
  _wait_until "TCP ${host}:${port}" "${3:-30}" 1 -- timeout 2 bash -c "echo > /dev/tcp/${host}/${port}"
}

# wait_container_healthy <project> <service> [timeout]
# Reads docker's own healthcheck verdict — the same signal compose's
# `depends_on: condition: service_healthy` uses, so a gate here and a dependency
# there can never disagree.
wait_container_healthy() {
  local proj="$1" svc="$2"
  _wait_until "${proj}/${svc} healthy" "${3:-120}" 2 -- bash -c "
    cid=\$(docker ps -q --filter label=com.docker.compose.project=${proj} --filter label=com.docker.compose.service=${svc} | head -1)
    [ -n \"\${cid}\" ] || { echo 'container not running'; exit 1; }
    st=\$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}nohealthcheck{{end}}' \"\${cid}\")
    [ \"\${st}\" = healthy ] || [ \"\${st}\" = nohealthcheck ] || {
      docker inspect -f '{{range .State.Health.Log}}{{.Output}}{{end}}' \"\${cid}\" | tail -2
      echo \"status=\${st}\"; exit 1; }"
}

# wait_artifact <path> [timeout] — a file that another MACHINE produces.
#
# This is the only honest cross-machine gate in production. An org cannot probe
# another org's peer (that needs THAT org's client certificate, which the trust
# model deliberately withholds), but it CAN verify that the artifact it is waiting
# for has arrived: the genesis block, the chaincode package ids. Everything else
# across machines is an announcement, not a proof — see exchange.sh rollcall.
wait_artifact() {
  local path="$1"
  _wait_until "artifact $(basename "${path}")" "${2:-5}" 1 -- test -s "${path}"
}

# ─── phase 1 · external plane ─────────────────────────────────────────────────

wait_db()       { wait_container_healthy "$1" db "${2:-120}"; }

# wait_registry <org> — the org's external system is SERVING.
#
# Its healthcheck is /v1/ready, which means "database reachable AND schema
# applied" — not merely "the process is listening". That distinction is the whole
# reason this gate exists: a connector that starts against a freshly-created empty
# database would answer "not in the registry" for every farmer and write those
# rejections to an immutable ledger.
wait_registry() { wait_container_healthy "$1" registry "${2:-120}"; }

wait_keycloak() {
  local realm="${1:-opekepe}" url="${KEYCLOAK_URL:-http://keycloak:8080}"
  wait_http "${url}/realms/${realm}/.well-known/openid-configuration" "${2:-90}"
}

# ─── phase 2 · identity ───────────────────────────────────────────────────────

# wait_ca <org> — the org's CA answers /cainfo over TLS.
# Moved here from lib/crypto.sh::_waitForCA so both drivers share one probe.
wait_ca() {
  local org="$1" ca_cert="$2" ep
  ep="$(ca_endpoint "${org}")"
  _wait_until "CA ${ep}" "${3:-60}" 2 -- bash -c \
    "[ -s '${ca_cert}' ] && curl -sk --cacert '${ca_cert}' --max-time 2 'https://${ep}/cainfo' >/dev/null"
}

# wait_bundle <mspid> — this org's PUBLIC material has arrived in exchange/.
wait_bundle() {
  wait_artifact "${DEPLOY_DIR}/exchange/$1/msp/cacerts" "${2:-5}"
}

# ─── phases 3-4 · ordering and ledger ─────────────────────────────────────────

# _peerEnv <org> — the admin identity env for a `peer` CLI call against this org.
_peerEnv() {
  local org="$1" msp_dir
  msp_dir="$(topo_msp_dir "${org}")"
  echo "CORE_PEER_TLS_ENABLED=true"
  echo "CORE_PEER_LOCALMSPID=$(topo_msp_id "${org}")"
  echo "CORE_PEER_TLS_ROOTCERT_FILE=${DEPLOY_DIR}/organizations/${msp_dir}/peers/peer0.${org}/tls/ca.crt"
  echo "CORE_PEER_MSPCONFIGPATH=${DEPLOY_DIR}/organizations/${msp_dir}/users/Admin@${org}/msp"
  echo "CORE_PEER_ADDRESS=$(peer_address "${org}")"
}

# wait_peer <org> — the peer ACCEPTS REQUESTS from this org's admin identity.
#
# Deliberately a real client call, not a port check and not /healthz: the peer's
# operations health endpoint is permanently 503 in this deployment (docker.sock is
# not mounted into it, by design, because chaincode runs as CCaaS). A TCP probe
# would pass while the peer rejects every request, which is the failure this gate
# exists to catch.
wait_peer() {
  local org="$1"
  # _peerEnv prints one KEY=VALUE per line and every one of them must become a
  # SEPARATE argument to `env` — the word splitting here is the mechanism, not an
  # accident. Quoting it would hand `env` a single argument containing newlines.
  # shellcheck disable=SC2046
  _wait_until "peer0.${org}" "${2:-60}" 1 -- env $(_peerEnv "${org}") peer channel list
}

# wait_peer_joined <org> — the peer has the channel, not merely a pulse.
wait_peer_joined() {
  local org="$1"
  _wait_until "peer0.${org} joined ${CHANNEL_NAME}" "${2:-60}" 2 -- bash -c \
    "env $(_peerEnv "${org}" | tr '\n' ' ') peer channel list 2>&1 | grep -qx '${CHANNEL_NAME}'"
}

_ordererTLS() { echo "${DEPLOY_DIR}/organizations/$(topo_msp_dir "$1")/orderers/orderer0.$1/tls"; }

# wait_orderer_admin <org> — the consenter's admin endpoint answers.
wait_orderer_admin() {
  local org="$1" tls; tls="$(_ordererTLS "${org}")"
  _wait_until "orderer0.${org} admin" "${2:-60}" 1 -- osnadmin channel list \
    -o "$(orderer_admin_address "${org}")" --ca-file "${tls}/ca.crt" \
    --client-cert "${tls}/server.crt" --client-key "${tls}/server.key"
}

# wait_channel_on_orderer <org> — this consenter is a CONSENTER, not a follower.
#
# Replaces `sleep 3` in channel.sh::joinLocal, which slept in the hope the join
# had landed. Asserting the outcome is both faster and correct.
#
# ── ΓΙΑΤΙ ΔΕΝ ΑΡΚΕΙ ΤΟ ΟΝΟΜΑ ΤΟΥ ΚΑΝΑΛΙΟΥ ───────────────────────────────────
#
# Η πύλη έψαχνε μόνο αν εμφανίζεται το `${CHANNEL_NAME}` στη λίστα. Ένας orderer
# όμως απαριθμεί το κανάλι και ως ΑΠΛΟΣ FOLLOWER — δηλαδή κρατά αντίγραφο του
# ledger αλλά ΔΕΝ συμμετέχει στη συναίνεση:
#
#     { "name": "subsidychannel", "status": "active",
#       "consensusRelation": "follower",   ← το κανάλι υπάρχει, η ψήφος όχι
#       "height": 20 }
#
# Αν γίνουν ΟΛΟΙ followers (π.χ. ξανα-εκδόθηκαν τα TLS πιστοποιητικά που καρφώνει
# το genesis), κανείς δεν είναι leader, κανείς δεν σερβίρει το κανάλι στους
# άλλους, και το σύμπλεγμα κλειδώνει. Οι αναγνώσεις συνεχίζουν να δουλεύουν από
# τα ledger των peers, ο πίνακας βγαίνει ολόπρασινος, και το σφάλμα εμφανίζεται
# ώρες αργότερα στην πρώτη εγγραφή ως «channel does not exist» — που δείχνει
# προς τελείως λάθος κατεύθυνση.
#
# Άρα η πύλη ρωτά ΣΥΓΚΕΚΡΙΜΕΝΑ για το κανάλι και απαιτεί `consensusRelation`
# **consenter**. Ένας follower είναι ΚΟΚΚΙΝΟΣ, γιατί δεν μπορεί να διατάξει τίποτα.
wait_channel_on_orderer() {
  local org="$1" tls; tls="$(_ordererTLS "${org}")"
  _wait_until "orderer0.${org} consenter in ${CHANNEL_NAME}" "${2:-60}" 2 -- bash -c \
    "osnadmin channel list -o '$(orderer_admin_address "${org}")' --channelID '${CHANNEL_NAME}' \
       --ca-file '${tls}/ca.crt' --client-cert '${tls}/server.crt' --client-key '${tls}/server.key' 2>&1 \
     | grep -q '\"consensusRelation\": \"consenter\"'"
}

wait_couch() { wait_container_healthy "$1" couchdb "${2:-120}"; }

# ─── phase 5 · contracts ──────────────────────────────────────────────────────

# wait_cc_ready <project> <service> — the CCaaS container is listening on :9999.
#
# Probed from the host via the container's bridge IP because the chaincode image
# is distroless: no shell, no wget, so it can carry no compose healthcheck. That
# is why chaincode readiness is a SHELL gate only and must never appear in a
# `depends_on: service_healthy` — it would wait forever.
# Moved here from network.sh::_waitCCReady, generalised off the dev-only dc_net.
wait_cc_ready() {
  local proj="$1" svc="$2"
  _wait_until "${svc} (${proj})" "${3:-60}" 1 -- bash -c "
    cid=\$(docker ps -q --filter label=com.docker.compose.project=${proj} --filter label=com.docker.compose.service=${svc} | head -1)
    [ -n \"\${cid}\" ] || { echo 'chaincode container not running'; exit 1; }
    ip=\$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' \"\${cid}\" | head -c 15)
    [ -n \"\${ip}\" ] || { echo 'no bridge IP yet'; exit 1; }
    timeout 1 bash -c \"echo > /dev/tcp/\${ip}/9999\""
}

# wait_cc_committed <org> <chaincode> — the definition is committed on the channel.
wait_cc_committed() {
  local org="$1" cc="$2"
  _wait_until "${cc} committed" "${3:-60}" 2 -- bash -c \
    "env $(_peerEnv "${org}" | tr '\n' ' ') peer lifecycle chaincode querycommitted \
       --channelID '${CHANNEL_NAME}' --name '${cc}' 2>&1 | grep -q 'Version:'"
}

# wait_policy_seeded <org> — is the active CAP policy on the ledger?
#
# Asked of the LEDGER through the peer CLI, not of a connector's REST API. The
# REST route requires a staff bearer token, and a bootstrap gate has no identity
# to present — a gate that needs credentials is a gate that will be disabled.
# The ledger is also the honest place to ask: the question is about on-chain
# state, not about whether some HTTP service happens to be up.
# The marker is the document TYPE, not a field name: docType is what the
# chaincode keys the record by, so it cannot drift when the policy schema gains
# or loses a field.
wait_policy_seeded() {
  local org="$1"
  _wait_until "active CAP policy on ${CHANNEL_NAME}" "${2:-30}" 2 -- bash -c \
    "env $(_peerEnv "${org}" | tr '\n' ' ') peer chaincode query -C '${CHANNEL_NAME}' \
       -n policy-chaincode -c '{\"function\":\"PolicyContract:GetActivePolicy\",\"Args\":[]}' 2>&1 \
     | grep -q eligibility_policy"
}

# ─── phases 6-7 · connectors and portals ──────────────────────────────────────

wait_backend() { wait_container_healthy "$1" backend "${2:-120}"; }

# wait_backend_chain <org> — the connector can read the CHANNEL, not just breathe.
#
# Why this is separate from wait_backend: a connector's /ready reports "registry
# reachable AND peer reachable", which is what compose gates on. /ready/chain adds
# "the channel answers a query". Those must stay separate, because on a REBOOT of
# a healthy machine the connector races its own peer's ledger replay — if the
# compose healthcheck demanded chain readiness, the backend would sit permanently
# unhealthy, `restart: unless-stopped` would NOT restart it (a failing healthcheck
# alone never does), and doctor.sh would report a red stack that is perfectly fine.
#
# So: compose uses /ready. The phase 5→6 gate and seeding use /ready/chain.
wait_backend_chain() {
  local org="$1" port
  port="$(backend_url "${org}")"
  wait_http "${port}/ready/chain" "${2:-120}"
}

wait_portal() { wait_http "$1" "${2:-60}"; }

# ─── retry helpers (self-healing, no coordination) ────────────────────────────

# retry_join_peer <org> <join-fn> — bounded retry of a peer channel join.
#
# Replaces `sleep 5` ("waiting for orderer leader") in channel.sh::joinAllPeers.
# The real dependency is that a SmartBFT quorum must have joined the channel
# before a peer can fetch the genesis block — and in production those consenters
# are on other people's machines, which this machine cannot probe. A barrier is
# therefore impossible; a bounded retry on the transient error class is both
# possible and correct, and it self-heals without any coordination.
retry_join_peer() {
  local org="$1" fn="$2" i out
  for i in $(seq 1 6); do
    if out="$("${fn}" "${org}" 2>&1)"; then
      [ -n "${out}" ] && echo "${out}"
      return 0
    fi
    # "already exists"/"already joined" is success in disguise — the idempotent
    # join path in channel.sh already treats it so; mirror that here.
    if echo "${out}" | grep -qiE 'already exists|already joined'; then return 0; fi
    if ! echo "${out}" | grep -qiE 'no Raft leader|not ready|connection refused|unavailable|deadline exceeded|forbidden'; then
      echo "${out}" >&2
      return 1   # a real error — retrying will not help
    fi
    warn "join ${org}: consortium not ready yet (attempt ${i}/6) — retrying in 10s"
    sleep 10
  done
  echo "${out}" >&2
  return 1
}

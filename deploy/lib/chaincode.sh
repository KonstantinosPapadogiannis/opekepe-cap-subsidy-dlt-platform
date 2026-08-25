#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/chaincode.sh — chaincode lifecycle (build · package · install ·
# approve · commit). Sourced by deploy/ctl through steps/contracts.sh, in both modes.
# Requires utils.sh sourced + org env loaded.
#
# CCaaS model: every org runs its own copy of each chaincode as a standalone
# container reachable at <name>-cc:9999 on its org-net. Because the connection.json
# address is the SAME for every org, the package tar — and therefore the package
# ID — is IDENTICAL across the consortium, so one approve per org suffices.
#
#   ccBuildImages     go build + docker build (parametric chaincodes/Dockerfile).
#   ccPackageAll      reproducible CCaaS packages → package IDs + collections into
#                     exchange/chaincode/ (dev: local; prod: shipped to every org).
#   ccInstallApprove  install (if this org endorses) + approve, against OWN peer.
#   ccCommitAll       commit all 3 defs, gathering endorsements ACROSS peers.
#
# The ONLY dev/prod difference is the endpoint the host CLI dials (utils.sh
# resolvers). TLS roots come from the PUBLIC bundles under exchange/ (dev stages
# them locally via crypto.sh::exportPublicBundle) — never a private key.
# ═══════════════════════════════════════════════════════════════════════════════

CC_VERSION="1.0"

# How long the CLI waits for a submitted transaction to show up as committed.
# The default 30s assumes a datacentre: here a block has to be agreed by SmartBFT
# consenters sitting in different houses, over WireGuard on consumer uplinks, and
# then delivered back. Over that transport 30s expires while the transaction is
# perfectly fine — the CLI reports "timed out waiting for txid on all peers", the
# approval IS recorded, and `set -e` then abandons the remaining chaincodes. Slow
# is not the same as failed; give it room and let a real failure be a real failure.
CC_WAIT_TIMEOUT="${CC_WAIT_TIMEOUT:-180s}"
# Chaincode Go sources — the repo tree in BOTH modes. Prod used to read a copy
# staged under deploy/build/ by the central ship script; every machine now holds
# the whole repo (self-deployable), so there is one path and no staging step.
CHAINCODE_SRC="${CHAINCODE_SRC:-$(cd "${DEPLOY_DIR}/.." && pwd)/chaincodes}"
EXCHANGE_DIR="${DEPLOY_DIR}/exchange"
CC_EXCHANGE="${EXCHANGE_DIR}/chaincode"
ORGANIZATIONS_DIR="${DEPLOY_DIR}/organizations"

ENT_POLICY="OR('OpekepeMSP.peer','AADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer')"
SUB_POLICY="OR('OpekepeMSP.peer','AADEMSP.peer','RegionalMSP.peer','MinistryMSP.peer','BankMSP.peer')"
POL_POLICY="AND('OpekepeMSP.peer','MinistryMSP.peer')"

# org-sets per chaincode (space separated org keys)
POLICY_INSTALL="opekepe ministry"
POLICY_APPROVE="opekepe aade regional ministry bank"
ENT_ORGS="opekepe aade regional ministry"
SUB_ORGS="opekepe aade regional ministry bank"

# Orderer used to submit approve/commit txs (the orchestrator's) — mode-aware
# endpoint, FQDN TLS override (orderer cert always carries orderer0.<org> SAN).
_ordererEndpoint() { orderer_endpoint "$(topo_orchestrator)"; }
_ordererHost()     { echo "orderer0.$(topo_orchestrator)"; }
_ordererCA()       { ls "${EXCHANGE_DIR}/$(topo_msp_id "$(topo_orchestrator)")/msp/tlscacerts/"*.pem | head -1; }

# TLS root cert for an org's peer, from its public bundle (== its peer tls ca.crt).
_peerTLSRoot() { ls "${EXCHANGE_DIR}/$1/msp/tlscacerts/"*.pem | head -1; }

# Own-peer CORE_PEER_* env (install/approve against the local peer).
_ownPeerEnv() {
  local org=$1 mspid msp_dir
  mspid="$(topo_msp_id "${org}")"; msp_dir="$(topo_msp_dir "${org}")"
  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_LOCALMSPID="${mspid}"
  export CORE_PEER_TLS_ROOTCERT_FILE="${ORGANIZATIONS_DIR}/${msp_dir}/peers/peer0.${org}/tls/ca.crt"
  export CORE_PEER_MSPCONFIGPATH="${ORGANIZATIONS_DIR}/${msp_dir}/users/Admin@${org}/msp"
  CORE_PEER_ADDRESS="$(peer_address "${org}")"; export CORE_PEER_ADDRESS
}

_pkgId() { peer lifecycle chaincode calculatepackageid "${CC_EXCHANGE}/packages/$1.tar.gz" 2>/dev/null; }

# _nextSeq — a chaincode definition's sequence must strictly increase on every
# redefinition (even a no-op re-approve of unchanged content), and is scoped
# per chaincode NAME on the channel — not shared across the three namespaces.
# Query what's currently committed and return committed+1, or 1 if nothing is
# committed yet (fresh channel).
#
# $2 picks WHOSE peer to ask, defaulting to the orchestrator's for the approve and
# commit paths. Committed definitions are channel state, identical on every joined
# peer, so any of them is an equally valid source — but only the orchestrator holds
# the orchestrator's admin MSP. Read-only callers running on a member's machine
# (cc-status) must pass their OWN org, or the peer CLI is pointed at opekepe's
# address with an MSP path that does not exist on that disk, and the query fails
# for a reason that has nothing to do with the chaincode being asked about.
# NB: this exports CORE_PEER_* — callers that need their own env afterwards have to
# re-assert it (see _approve).
_nextSeq() {
  local cc_name=$1 org=${2:-$(topo_orchestrator)} out seq
  _ownPeerEnv "${org}"
  if out=$(peer lifecycle chaincode querycommitted --channelID "${CHANNEL_NAME}" --name "${cc_name}" 2>&1); then
    seq=$(echo "${out}" | grep -oE 'Sequence: [0-9]+' | grep -oE '[0-9]+')
    echo "$(( seq + 1 ))"
  else
    echo 1
  fi
}

# ─── build ─────────────────────────────────────────────────────────────────────
# The compile runs inside the builder stage, so `docker` is the only prerequisite —
# no Go toolchain on the host. That is what lets independently-owned machines each
# build their own CCaaS containers.
#
# --network=host for the same reason the step builders use it: on several of
# these machines the build container cannot reach the Go module proxy through
# docker's default bridge, and `go mod download` dies with a bare exit 1.
ccBuildImages() {
  require_cmd docker
  section "Building chaincode images"
  # Οι βάσεις (golang + distroless) στο τοπικό store ΠΡΩΤΑ. Χωρίς αυτό το βήμα το
  # `load metadata` της distroless ρωτάει το gcr.io σε κάθε build — και πεθαίνει
  # όταν ο resolver δεν απαντά ακόμη, ακόμη κι όταν όλο το build είναι CACHED.
  ensureBaseImages "${CHAINCODE_SRC}/Dockerfile"
  local cc
  for cc in policy-chaincode entitlement-chaincode subsidy-chaincode; do
    local img="opekepe-hlf-${cc%-chaincode}-cc:1.0"
    [ -d "${CHAINCODE_SRC}/${cc}" ] || die "chaincode source missing: ${CHAINCODE_SRC}/${cc}"
    info "docker build ${img}"
    docker build --network=host -t "${img}" --build-arg "CC_NAME=${cc}" \
      -f "${CHAINCODE_SRC}/Dockerfile" "${CHAINCODE_SRC}" >/dev/null || die "docker build failed: ${img}"
  done
}

# ─── package (reproducible) ────────────────────────────────────────────────────
#
# META-INF/statedb/couchdb/indexes/*.json (if the chaincode source carries any) is
# copied into the SAME staging dir as connection.json before code.tar.gz is built,
# not into the outer package — the peer creates CouchDB indexes from what it finds
# inside code.tar.gz, the same place it would look for src/ on a non-CCaaS package.
# Adding/changing an index file changes code.tar.gz's bytes, hence the package ID:
# that is a real redefinition (new install + approve + commit at a bumped
# sequence), not a same-ID container swap — see CC_FORCE_REDEFINE in _approve().
_packageCCaaS() {
  local cc_name=$1 service_addr=$2
  local stage="${CC_EXCHANGE}/stage"; rm -rf "${stage}"; mkdir -p "${stage}" "${CC_EXCHANGE}/packages"
  echo "{\"address\":\"${service_addr}\",\"dial_timeout\":\"10s\",\"tls_required\":false}" > "${stage}/connection.json"
  local src_meta="${CHAINCODE_SRC}/${cc_name}/META-INF"
  local tar_extra=""
  if [ -d "${src_meta}" ]; then
    cp -r "${src_meta}" "${stage}/META-INF"
    tar_extra="META-INF"
  fi
  # shellcheck disable=SC2086
  ( cd "${stage}" && SOURCE_DATE_EPOCH=0 tar --sort=name --mtime='@0' -czf code.tar.gz connection.json ${tar_extra} )
  echo "{\"type\":\"ccaas\",\"label\":\"${cc_name}_${CC_VERSION}\"}" > "${stage}/metadata.json"
  ( cd "${stage}" && SOURCE_DATE_EPOCH=0 tar --sort=name --mtime='@0' -czf "${CC_EXCHANGE}/packages/${cc_name}.tar.gz" metadata.json code.tar.gz )
  rm -rf "${stage}"
}

ccPackageAll() {
  require_cmd peer
  [ "${BUILD_CC_IMAGES:-yes}" = "yes" ] && ccBuildImages
  section "Packaging chaincodes (CCaaS)"
  mkdir -p "${CC_EXCHANGE}/collections"
  _packageCCaaS policy-chaincode      policy-cc:9999
  _packageCCaaS entitlement-chaincode entitlement-cc:9999
  _packageCCaaS subsidy-chaincode     subsidy-cc:9999

  # publish collection configs so every org can pass them to approve/commit
  cp "${CHAINCODE_SRC}/entitlement-chaincode/collections_config.json" "${CC_EXCHANGE}/collections/entitlement.json"
  cp "${CHAINCODE_SRC}/subsidy-chaincode/collections_config.json"     "${CC_EXCHANGE}/collections/subsidy.json"

  cat > "${CC_EXCHANGE}/package-ids.env" <<EOF
POLICY_CC_PACKAGE_ID=$(_pkgId policy-chaincode)
ENTITLEMENT_CC_PACKAGE_ID=$(_pkgId entitlement-chaincode)
SUBSIDY_CC_PACKAGE_ID=$(_pkgId subsidy-chaincode)
EOF
  ok "packages + IDs published → exchange/chaincode/package-ids.env"
  cat "${CC_EXCHANGE}/package-ids.env"
}

# packageIdsFile — path the driver feeds to compose as an extra --env-file so the
# CCaaS containers run with the REAL package IDs (not the :pending placeholder).
packageIdsFile() { echo "${CC_EXCHANGE}/package-ids.env"; }

# ─── per-org: install + approve for self ──────────────────────────────────────
_inList() { case " $1 " in *" $2 "*) return 0;; *) return 1;; esac; }

_install() {
  local cc_name=$1 out
  info "install ${cc_name} on peer0.${ORG_CC}"
  # On a redeploy where this chaincode's content didn't change, the package ID
  # (content hash) is identical to what's already on the peer — install then
  # fails with "already successfully installed", which is not a real error.
  if out=$(peer lifecycle chaincode install "${CC_EXCHANGE}/packages/${cc_name}.tar.gz" 2>&1); then
    echo "${out}"
  elif echo "${out}" | grep -q "already successfully installed"; then
    info "${cc_name} already installed on peer0.${ORG_CC} (unchanged) — skipping"
  else
    echo "${out}" >&2
    die "install ${cc_name} on peer0.${ORG_CC} failed"
  fi
}

# _committedSeqIfApproved — the committed sequence of $1 IF $2 (an MSP id) is
# recorded as having approved it, else empty. The basis for making approve and
# commit idempotent on a channel that is already fully deployed.
#
# The trailing `|| true` is load-bearing under `set -euo pipefail`. On a FRESH
# channel querycommitted exits non-zero ("chaincode definition not found") — the
# expected answer to "is this already committed?", not a failure. pipefail
# propagates it, the caller's `live=$(...)` inherits it, and set -e then kills the
# whole run with NO output at all: cc-deploy stops dead right after the first
# install, printing nothing about approve. Empty output already means "not
# committed"; the exit status must not also mean "abort".
_committedSeqIfApproved() {
  peer lifecycle chaincode querycommitted --channelID "${CHANNEL_NAME}" \
    --name "$1" --output json 2>/dev/null \
  | python3 -c "import json,sys
try:
    d = json.load(sys.stdin)
except Exception:
    sys.exit(0)
if d.get('approvals', {}).get('$2'):
    print(d.get('sequence', ''))" 2>/dev/null || true
}

_approve() {
  local cc_name=$1 policy=$2 col=${3:-}
  local colflag=""; [ -n "${col}" ] && colflag="--collections-config ${col}"

  # Re-running cc-deploy on an already-deployed channel must be a no-op. Operators
  # replay the runbook whenever an earlier step is retried, and under CCaaS a
  # chaincode CODE change never needs a new sequence anyway — the package is just a
  # connection.json, so its ID does not move with the source. Only a policy or
  # collections change genuinely warrants a redefinition; CC_FORCE_REDEFINE=1 is
  # the deliberate way to ask for one.
  #
  # Without this guard the run ends one of two bad ways: it dies on Fabric's
  # "attempted to redefine the current committed sequence (1)" — and because that
  # kills ccInstallApprove at the FIRST chaincode, the other two never get their
  # install/approve at all — or, once _nextSeq is asked correctly, it approves
  # committed+1 and leaves a pending redefinition of byte-identical content that
  # nobody will ever commit.
  _ownPeerEnv "${ORG_CC}"
  local mspid live
  mspid="$(topo_msp_id "${ORG_CC}")"
  live="$(_committedSeqIfApproved "${cc_name}" "${mspid}")"
  if [ -n "${live}" ] && [ -z "${CC_FORCE_REDEFINE:-}" ]; then
    info "${cc_name}: already committed at sequence ${live}, approved by ${ORG_CC} — nothing to do"
    return 0
  fi

  # Ask OUR OWN peer for the next sequence. _nextSeq defaults to the orchestrator's
  # peer, whose admin MSP does not exist on a member's disk — the query would fail
  # there and silently yield 1, i.e. the already-committed sequence.
  local seq; seq="$(_nextSeq "${cc_name}" "${ORG_CC}")"
  # _nextSeq exports CORE_PEER_* for whichever org it asked — restore ours.
  _ownPeerEnv "${ORG_CC}"
  info "approve ${cc_name} for ${ORG_CC} (seq ${seq})"
  # Idempotent, like install and join. Re-approving the SAME definition is
  # rejected with "attempted to redefine uncommitted sequence (N) ... with
  # unchanged content" — which means the approval this org needed is already
  # recorded, i.e. exactly the desired state. Operators re-run cc-deploy after a
  # partial rollout or a dropped tunnel, and aborting there would leave the
  # remaining chaincodes unapproved for no reason.
  local out
  if out=$(peer lifecycle chaincode approveformyorg \
      -o "$(_ordererEndpoint)" --ordererTLSHostnameOverride "$(_ordererHost)" \
      --channelID "${CHANNEL_NAME}" --name "${cc_name}" --version "${CC_VERSION}" \
      --package-id "$(_pkgId "${cc_name}")" --sequence "${seq}" \
      --signature-policy "${policy}" --tls --cafile "$(_ordererCA)" ${colflag} \
      --waitForEventTimeout "${CC_WAIT_TIMEOUT}" 2>&1); then
    echo "${out}"
  elif echo "${out}" | grep -q "attempted to redefine uncommitted sequence"; then
    info "${cc_name} already approved by ${ORG_CC} at sequence ${seq} — nothing to do"
  elif echo "${out}" | grep -q "attempted to redefine the current committed sequence"; then
    # Belt and braces behind the guard above: same desired state, reached by a path
    # where querycommitted could not answer (e.g. this peer is not on the channel).
    info "${cc_name} is already committed at sequence ${seq} — ${ORG_CC} has nothing to approve"
  elif echo "${out}" | grep -q "timed out waiting for txid"; then
    # The transaction was submitted; we simply stopped watching. It may well have
    # committed — re-running is safe and will report it as already approved.
    echo "${out}" >&2
    die "approve ${cc_name}: gave up waiting after ${CC_WAIT_TIMEOUT}. The transaction may still commit — re-run './org.sh cc-deploy'"
  else
    echo "${out}" >&2
    die "approve ${cc_name} for ${ORG_CC} failed"
  fi
}

# ΤΡΕΙΣ ΕΙΣΟΔΟΙ, ΜΙΑ ΥΛΟΠΟΙΗΣΗ. Η εκκίνηση καλεί ccInstallApprove και δεν χρειάζεται
# να ξέρει τίποτε άλλο· ο χειριστής που θέλει να δει — ή να επαναλάβει — ΕΝΑ σκέλος
# καλεί ccInstall ή ccApprove ('./org.sh cc-install', './org.sh cc-approve'). Οι
# λίστες φορέων ανά συμβόλαιο μένουν σε ένα σημείο, οπότε το σπασμένο και το ενιαίο
# μονοπάτι δεν μπορούν να αποκλίνουν.
#
# Το install ΔΕΝ είναι προϋπόθεση του approve: το approve δεσμεύεται στο package ID,
# που υπάρχει από το packaging και μόνο. Γι' αυτό κάθε σκέλος τρέχει ολόκληρο (όλα τα
# installs, μετά όλα τα approvals) αντί να πλέκονται ανά συμβόλαιο — ισοδύναμη σειρά,
# και η έξοδος διαβάζεται ως ένα βήμα του κύκλου ζωής αντί για έξι εναλλασσόμενα.
_ccPreflight() {
  require_cmd peer
  [ -f "${CC_EXCHANGE}/package-ids.env" ] || die "package-ids.env missing — run cc-package (orchestrator) first"
  ORG_CC="$1"
  _ownPeerEnv "$1"
}

# _ccNone — ο φορέας δεν παίζει ρόλο σε κανένα από τα τρία συμβόλαια. Χωρίς αυτό
# ο EU Observer (ελεγκτής) και η FarmersMSP (πελάτης) έβλεπαν επικεφαλίδα, καμία
# γραμμή, και ένα "done" — έξοδος που διαβάζεται σαν επιτυχημένο install αντί για
# "εδώ δεν υπάρχει τίποτα να γίνει".
_ccNone() {
  local org=$1
  _inList "${POLICY_APPROVE}" "${org}" && return 1
  _inList "${ENT_ORGS}"       "${org}" && return 1
  _inList "${SUB_ORGS}"       "${org}" && return 1
  info "${org} (role=$(topo_role "${org}")) runs no chaincode — nothing to do here"
  return 0
}

ccInstall() {
  local org=$1
  _ccPreflight "${org}"
  section "Chaincode install for ${org}"
  _ccNone "${org}" && return 0
  _inList "${POLICY_INSTALL}" "${org}" && _install policy-chaincode
  _inList "${ENT_ORGS}"       "${org}" && _install entitlement-chaincode
  _inList "${SUB_ORGS}"       "${org}" && _install subsidy-chaincode
  ok "${org} install done"
}

ccApprove() {
  local org=$1
  _ccPreflight "${org}"
  section "Chaincode approve for ${org}"
  _ccNone "${org}" && return 0
  _inList "${POLICY_APPROVE}" "${org}" && _approve policy-chaincode "${POL_POLICY}"
  _inList "${ENT_ORGS}" "${org}" \
    && _approve entitlement-chaincode "${ENT_POLICY}" "${CC_EXCHANGE}/collections/entitlement.json"
  _inList "${SUB_ORGS}" "${org}" \
    && _approve subsidy-chaincode "${SUB_POLICY}" "${CC_EXCHANGE}/collections/subsidy.json"
  ok "${org} approve done"
}

ccInstallApprove() { ccInstall "$1"; ccApprove "$1"; }

# ─── orchestrator: commit (endorsement gathering across peers) ────────────────
_commit() {
  local cc_name=$1 policy=$2 col=$3; shift 3
  local peer_args="" org mspid
  for org in "$@"; do
    mspid="$(topo_msp_id "${org}")"
    peer_args+=" --peerAddresses $(peer_address "${org}") --tlsRootCertFiles $(_peerTLSRoot "${mspid}")"
  done
  local colflag=""; [ -n "${col}" ] && colflag="--collections-config ${col}"
  ORG_CC="$(topo_orchestrator)"
  _ownPeerEnv "$(topo_orchestrator)"

  # Already committed → nothing to do. cc-commit is the last step of the runbook
  # and gets replayed whenever an earlier step is retried. Without this it asks to
  # commit committed+1, a sequence no org has approved, and dies with "chaincode
  # definition not agreed to by this org (AADEMSP)" — a message that reads like a
  # consortium-wide disagreement, on a channel where all three definitions are in
  # fact live and every required approval is recorded.
  # `|| true`: on a fresh channel BOTH peer (definition not found) and grep (no
  # match) exit non-zero, and under pipefail + set -e that aborts cc-commit in
  # silence — the section header prints and the shell returns, on a channel where
  # nothing is wrong except that nothing is committed yet. See
  # _committedSeqIfApproved for the same trap on the approve side.
  local live
  live=$(peer lifecycle chaincode querycommitted --channelID "${CHANNEL_NAME}" \
           --name "${cc_name}" 2>/dev/null | grep -oE 'Sequence: [0-9]+' | head -1 || true)
  if [ -n "${live}" ] && [ -z "${CC_FORCE_REDEFINE:-}" ]; then
    info "${cc_name}: already committed (${live}) — nothing to do"
    return 0
  fi

  local seq; seq="$(_nextSeq "${cc_name}")"
  info "commit ${cc_name} (seq ${seq})"
  peer lifecycle chaincode commit \
    -o "$(_ordererEndpoint)" --ordererTLSHostnameOverride "$(_ordererHost)" \
    --channelID "${CHANNEL_NAME}" --name "${cc_name}" --version "${CC_VERSION}" \
    --sequence "${seq}" --signature-policy "${policy}" \
    --tls --cafile "$(_ordererCA)" ${peer_args} ${colflag} \
    --waitForEventTimeout "${CC_WAIT_TIMEOUT}"
}

ccCommitAll() {
  require_cmd peer
  section "Committing chaincode definitions"
  _commit policy-chaincode      "${POL_POLICY}" "" \
          opekepe aade regional ministry
  _commit entitlement-chaincode "${ENT_POLICY}" "${CC_EXCHANGE}/collections/entitlement.json" \
          opekepe aade regional ministry
  _commit subsidy-chaincode     "${SUB_POLICY}" "${CC_EXCHANGE}/collections/subsidy.json" \
          opekepe aade regional ministry bank
  ok "all chaincodes committed"
}

# ─── dev convenience: install+approve every org, then commit ──────────────────
ccInstallApproveAllThenCommit() {
  local org role
  for org in $(topo_orgs); do
    role="$(topo_role "${org}")"
    # euobserver is a read-only observer; farmers (citizen) is client-only with NO
    # peer — neither installs/approves chaincode.
    { [ "${role}" = observer ] || [ "${role}" = citizen ]; } && continue
    ccInstallApprove "${org}"
  done
  ccCommitAll
}

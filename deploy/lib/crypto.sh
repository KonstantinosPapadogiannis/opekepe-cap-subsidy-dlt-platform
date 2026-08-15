#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/crypto.sh — per-org SELF-generated crypto + PUBLIC bundle export.
# Sourced by deploy/ctl through steps/identity.sh, in both modes. Requires utils.sh
# already sourced and the org env loaded.
#
# Trust model: each org enrols ONLY against its OWN CA. Private keys (keystore/*_sk)
# NEVER leave the org. The only material that crosses the consortium bridge is the
# PUBLIC bundle written by exportPublicBundle (CA root, TLS CA root, admin cert,
# and — for orderer orgs — the orderer signing + TLS certs the SmartBFT
# ConsenterMapping needs).
#
#   • prod — org.sh runs enrollSelf <org> for ITSELF on its VM, dialling ca.<org>.
#   • dev  — network.sh runs generateAllCrypto, which loops every org on this ONE
#            host, dialling localhost:<ca-host-port>. SANs already include
#            localhost/127.0.0.1 so the same certs serve host-run CLIs AND
#            container-to-container gRPC on fabric-public.
# Endpoints come from utils.sh (ca_endpoint/ca_name) — the ONLY dev/prod branch.
# ═══════════════════════════════════════════════════════════════════════════════

ORGANIZATIONS_DIR="${DEPLOY_DIR}/organizations"
EXCHANGE_DIR="${DEPLOY_DIR}/exchange"

# ─── helpers ──────────────────────────────────────────────────────────────────
_writeOrgMSPConfig() {
  local msp_dir=$1 ca_cert_name=$2
  cat > "${msp_dir}/config.yaml" <<EOF
NodeOUs:
  Enable: true
  ClientOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: client
  PeerOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: peer
  AdminOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: admin
  OrdererOUIdentifier:
    Certificate: cacerts/${ca_cert_name}
    OrganizationalUnitIdentifier: orderer
EOF
}

_enroll()   { fabric-ca-client enroll -u "$1" --caname "$2" --tls.certfiles "$4" -M "$3" 2>&1; }
_register() {
  fabric-ca-client register --caname "$2" --tls.certfiles "$3" \
    --id.name "$5" --id.secret "$6" --id.type "$7" --url "$1" --mspdir "$4" 2>&1 || true
}

# _waitForCA <ca_cert> <endpoint> — block until the CA cert exists AND the HTTPS
# endpoint answers /cainfo. <endpoint> is host:port (mode-aware, from utils.sh).
_waitForCA() {
  local ca_cert=$1 endpoint=$2
  info "Waiting for CA ${endpoint}..."
  for _ in $(seq 1 30); do [ -s "${ca_cert}" ] && break; sleep 2; done
  [ -s "${ca_cert}" ] || die "CA cert not produced: ${ca_cert}"
  for _ in $(seq 1 30); do
    curl -sk --cacert "${ca_cert}" --max-time 2 "https://${endpoint}/cainfo" >/dev/null 2>&1 && return 0
    sleep 1
  done
  die "CA HTTPS endpoint ${endpoint} not reachable"
}

# ─── enrollSelf <org> ─────────────────────────────────────────────────────────
enrollSelf() {
  local org=$1
  local mspid msp_dir_name ip
  mspid="$(topo_msp_id "${org}")"
  msp_dir_name="$(topo_msp_dir "${org}")"
  ip="$(topo_ip "${org}")"

  # ── ΜΙΑ ΦΟΡΑ. ΠΟΤΕ ΞΑΝΑ. ────────────────────────────────────────────────────
  #
  # Μια δεύτερη εγγραφή δεν είναι «άκυρη επανάληψη» — είναι ΚΑΤΑΣΤΡΟΦΙΚΗ, και με
  # τον χειρότερο τρόπο: σιωπηλά και με καθυστέρηση.
  #
  # Το genesis block ΚΑΡΦΩΝΕΙ το TLS πιστοποιητικό κάθε consenter μέσα στο
  # consenter set. Ένας orderer αποφασίζει αν είναι consenter ή απλός follower
  # ψάχνοντας ΤΟ ΔΙΚΟ ΤΟΥ πιστοποιητικό εκεί μέσα. Αν το ξαναεκδώσεις, το νέο
  # δεν υπάρχει στο block, οπότε ο orderer αυτο-υποβιβάζεται σε follower. Όταν
  # συμβεί σε ΟΛΟΥΣ, κανείς δεν είναι leader, κανείς δεν σερβίρει το κανάλι στους
  # άλλους, και το σύμπλεγμα κλειδώνει σε αδιέξοδο: «My height: 20, latest network
  # height: 0».
  #
  # Και το χειρότερο: τίποτα δεν φαίνεται χαλασμένο. Τα containers είναι Up, οι
  # peers κρατούν το ledger τους και απαντούν σε κάθε ανάγνωση, το `osnadmin
  # channel list` δείχνει το κανάλι. Το σφάλμα εμφανίζεται ΜΟΝΟ την πρώτη φορά
  # που κάποιος πάει να γράψει — και λέει «channel does not exist», που στέλνει
  # τον χειριστή να ψάξει το κανάλι αντί για τα πιστοποιητικά.
  #
  # Ακριβώς αυτό συνέβη μία φορά: ένα `ctl up identity` που έτρεξε για να
  # ξανασηκώσει το CA των αγροτών ξανα-ενέγραψε ΚΑΙ τους τέσσερις orderers.
  #
  # Άρα: αν το MSP υπάρχει ήδη, αυτό το βήμα δεν έχει δουλειά. Ρητό ξεκλείδωμα με
  # FORCE_REENROLL=1 — που είναι σωστό μόνο αφού πρώτα φύγει το genesis (`ctl reset`).
  # Το probe είναι το πιστοποιητικό του Admin: κάθε φορέας έχει έναν, ακόμη και ο
  # φορέας πολιτών που δεν τρέχει peer. (Ο κατάλογος `<MSP>/msp/` ΔΕΝ κάνει —
  # κρατά μόνο cacerts/tlscacerts, ποτέ signcerts.)
  local msp_probe="${ORGANIZATIONS_DIR}/${msp_dir_name}/users/Admin@${org}/msp/signcerts"
  if [ -n "$(ls -A "${msp_probe}" 2>/dev/null)" ] && [ "${FORCE_REENROLL:-0}" != "1" ]; then
    ok "${org} (${mspid}) έχει ήδη ταυτότητες — δεν ξαναεκδίδονται"
    return 0
  fi

  local caname ca_ep
  caname="$(ca_name "${org}")"         # logical CA name (fabric-ca-client --caname)
  ca_ep="$(ca_endpoint "${org}")"      # transport host:port (dev localhost / prod fqdn)

  # SANs: superset covering container gRPC (FQDN + IP) AND host-run CLIs (localhost).
  local sans="peer0.${org},orderer0.${org},ca.${org},${org},${ip},localhost,127.0.0.1"
  local msp_dir="${ORGANIZATIONS_DIR}/${msp_dir_name}"
  local ca_dir="${ORGANIZATIONS_DIR}/fabric-ca/${org}"
  local ca_cert; ca_cert="$(ca_cert_path "${org}")"
  local ca_url="https://${CA_BOOTSTRAP_USER}:${CA_BOOTSTRAP_PASS}@${ca_ep}"

  export FABRIC_CA_CLIENT_HOME="${ORGANIZATIONS_DIR}"
  mkdir -p "${ca_dir}"
  section "Enrolling ${org} (${mspid})"
  _waitForCA "${ca_cert}" "${ca_ep}"
  # Re-enrolment starts from a clean org tree. peers/peer0.<org>/{msp,tls} were
  # written by the peer container as root, so a plain rm stops half-way and the
  # enrol then fails on a tree that is neither old nor new.
  _rmOwned "${msp_dir}"

  # CA bootstrap admin (registrar only)
  local ca_admin_msp="${msp_dir}/ca-admin/msp"; mkdir -p "${ca_admin_msp}"
  _enroll "${ca_url}" "${caname}" "${ca_admin_msp}" "${ca_cert}"
  local ca_cert_fn; ca_cert_fn=$(basename "${ca_admin_msp}/cacerts/"*.pem)

  # Org admin (OU=admin)
  info "register/enroll ${org}admin"
  _register "${ca_url}" "${caname}" "${ca_cert}" "${ca_admin_msp}" "${org}admin" "${org}adminpw" admin
  local admin_msp="${msp_dir}/users/Admin@${org}/msp"; mkdir -p "${admin_msp}"
  _enroll "https://${org}admin:${org}adminpw@${ca_ep}" "${caname}" "${admin_msp}" "${ca_cert}"
  _writeOrgMSPConfig "${admin_msp}" "${ca_cert_fn}"

  # Org admin TLS (osnadmin / mTLS admin ops)
  local atls_msp="${msp_dir}/users/Admin@${org}/tls-msp" atls="${msp_dir}/users/Admin@${org}/tls"
  mkdir -p "${atls}"
  fabric-ca-client enroll -u "https://${org}admin:${org}adminpw@${ca_ep}" \
    --caname "${caname}" --tls.certfiles "${ca_cert}" --enrollment.profile tls \
    --csr.hosts "${sans},Admin@${org}" -M "${atls_msp}" 2>&1
  cp "${atls_msp}/signcerts/"*.pem  "${atls}/client.crt"
  cp "${atls_msp}/keystore/"*_sk    "${atls}/client.key"
  cp "${atls_msp}/tlscacerts/"*.pem "${atls}/ca.crt"

  # Org-level MSP (consumed by configtx.yaml)
  local org_msp="${msp_dir}/msp"; mkdir -p "${org_msp}/cacerts" "${org_msp}/tlscacerts"
  cp "${ca_admin_msp}/cacerts/"*.pem "${org_msp}/cacerts/${ca_cert_fn}"
  cp "${ca_admin_msp}/cacerts/"*.pem "${org_msp}/tlscacerts/${ca_cert_fn}"
  _writeOrgMSPConfig "${org_msp}" "${ca_cert_fn}"

  # role=citizen (FarmersMSP): CLIENT-ONLY org — no peer, no orderer, no backend
  # service identity. It needs ONLY its CA (registrar for αγρότες — the bootstrap
  # admin has hf.Registrar.Attributes=* so it can embed the `afm` attr), the org
  # admin (channel Admins policy + genesis admincert) and the org-level MSP above
  # (consumed by configtx.yaml). Αγρότες enroll-άρουν μόνοι τους μέσω CSR από τον
  # browser (δες lib/farmer.sh register-ca + backend enrollment proxy).
  if topo_is_citizen "${org}"; then
    _fixPermissions
    ok "${org} crypto generated (CA + admin + MSP only — client-only org)"
    return 0
  fi

  # Peer
  info "register/enroll peer0.${org}"
  _register "${ca_url}" "${caname}" "${ca_cert}" "${ca_admin_msp}" "peer0.${org}" peer0pw peer
  local peer_msp="${msp_dir}/peers/peer0.${org}/msp" peer_tls="${msp_dir}/peers/peer0.${org}/tls"
  local peer_tls_msp="${msp_dir}/peers/peer0.${org}/tls-msp"
  mkdir -p "${peer_msp}" "${peer_tls}"
  _enroll "https://peer0.${org}:peer0pw@${ca_ep}" "${caname}" "${peer_msp}" "${ca_cert}"
  cp "${peer_msp}/cacerts/"*.pem "${peer_msp}/cacerts/ca.${org}-cert.pem" 2>/dev/null || true
  _writeOrgMSPConfig "${peer_msp}" "ca.${org}-cert.pem"
  fabric-ca-client enroll -u "https://peer0.${org}:peer0pw@${ca_ep}" \
    --caname "${caname}" --tls.certfiles "${ca_cert}" --enrollment.profile tls \
    --csr.hosts "${sans}" -M "${peer_tls_msp}" 2>&1
  cp "${peer_tls_msp}/signcerts/"*.pem  "${peer_tls}/server.crt"
  cp "${peer_tls_msp}/keystore/"*_sk    "${peer_tls}/server.key"
  cp "${peer_tls_msp}/tlscacerts/"*.pem "${peer_tls}/ca.crt"

  # Orderer (if this org runs one)
  if topo_has_orderer "${org}"; then
    info "register/enroll orderer0.${org}"
    _register "${ca_url}" "${caname}" "${ca_cert}" "${ca_admin_msp}" "orderer0.${org}" orderer0pw orderer
    local ord_msp="${msp_dir}/orderers/orderer0.${org}/msp" ord_tls="${msp_dir}/orderers/orderer0.${org}/tls"
    local ord_tls_msp="${msp_dir}/orderers/orderer0.${org}/tls-msp"
    mkdir -p "${ord_msp}" "${ord_tls}"
    _enroll "https://orderer0.${org}:orderer0pw@${ca_ep}" "${caname}" "${ord_msp}" "${ca_cert}"
    local signcert; signcert=$(ls "${ord_msp}/signcerts/"*.pem 2>/dev/null | head -1)
    [ -n "${signcert}" ] && [ "${signcert}" != "${ord_msp}/signcerts/cert.pem" ] && \
      cp "${signcert}" "${ord_msp}/signcerts/cert.pem"
    cp "${ord_msp}/cacerts/"*.pem "${ord_msp}/cacerts/ca.${org}-cert.pem" 2>/dev/null || true
    _writeOrgMSPConfig "${ord_msp}" "ca.${org}-cert.pem"
    fabric-ca-client enroll -u "https://orderer0.${org}:orderer0pw@${ca_ep}" \
      --caname "${caname}" --tls.certfiles "${ca_cert}" --enrollment.profile tls \
      --csr.hosts "${sans}" -M "${ord_tls_msp}" 2>&1
    cp "${ord_tls_msp}/signcerts/"*.pem  "${ord_tls}/server.crt"
    cp "${ord_tls_msp}/keystore/"*_sk    "${ord_tls}/server.key"
    cp "${ord_tls_msp}/tlscacerts/"*.pem "${ord_tls}/ca.crt"
  fi

  # Backend service identity (client)
  info "register/enroll backend.${org}"
  _register "${ca_url}" "${caname}" "${ca_cert}" "${ca_admin_msp}" "backend.${org}" backendpw client
  local backend_msp="${msp_dir}/users/backend@${org}/msp"; mkdir -p "${backend_msp}"
  _enroll "https://backend.${org}:backendpw@${ca_ep}" "${caname}" "${backend_msp}" "${ca_cert}"
  _writeOrgMSPConfig "${backend_msp}" "${ca_cert_fn}"

  _fixPermissions
  ok "${org} crypto generated (private keys stay local)"
}

# ─── exportPublicBundle <org> ─────────────────────────────────────────────────
# Writes ONLY public material to exchange/<MSPID>/. No keystore, no *.key, no _sk.
exportPublicBundle() {
  local org=$1 mspid msp_dir_name ip
  mspid="$(topo_msp_id "${org}")"; msp_dir_name="$(topo_msp_dir "${org}")"; ip="$(topo_ip "${org}")"
  local src="${ORGANIZATIONS_DIR}/${msp_dir_name}"
  local dst="${EXCHANGE_DIR}/${mspid}"
  rm -rf "${dst}"; mkdir -p "${dst}/msp/cacerts" "${dst}/msp/tlscacerts" "${dst}/admincerts"

  cp "${src}/msp/cacerts/"*.pem    "${dst}/msp/cacerts/"
  cp "${src}/msp/tlscacerts/"*.pem "${dst}/msp/tlscacerts/"
  cp "${src}/msp/config.yaml"      "${dst}/msp/config.yaml"
  cp "${src}/users/Admin@${org}/msp/signcerts/"*.pem "${dst}/admincerts/Admin@${org}-cert.pem"

  if topo_has_orderer "${org}"; then
    mkdir -p "${dst}/orderer"
    cp "${src}/orderers/orderer0.${org}/msp/signcerts/cert.pem" "${dst}/orderer/signcert.pem"
    cp "${src}/orderers/orderer0.${org}/tls/server.crt"         "${dst}/orderer/tls-server.crt"
  fi

  cat > "${dst}/meta.env" <<EOF
ORG=${org}
MSP_ID=${mspid}
MSP_DIR=${msp_dir_name}
IP=${ip}
HAS_ORDERER=$(topo_has_orderer "${org}" && echo yes || echo no)
CONSENTER=$(topo_consenter "${org}")
EOF

  # Defence-in-depth: assert no private key slipped into the bundle.
  if find "${dst}" \( -name '*_sk' -o -name '*.key' \) | grep -q .; then
    die "ABORT: private key found in public bundle ${dst}"
  fi
  ok "public bundle exported → exchange/${mspid}/ (public material only)"
}

# ─── generateAllCrypto (dev: one host generates every org) ─────────────────────
# Enrols each org against its own CA container (localhost:<host-port>) and stages
# its PUBLIC bundle into exchange/, so channel.sh::assembleGenesis runs the SAME
# way as in prod (the orchestrator already has every bundle locally).
generateAllCrypto() {
  local org
  for org in $(topo_orgs); do
    # Load THIS org's dev creds (CA bootstrap user/pass) for the host-run enroll —
    # the same values the CA container was bootstrapped with (from its --env-file).
    # MUST run in a SUBSHELL: the env file also carries this org's *_PUBLISH ports,
    # and an exported CA_PUBLISH/etc. would override the per-org --env-file in every
    # later `docker compose` (shell env beats --env-file) — cross-wiring the ports.
    (
      set -a; # shellcheck disable=SC1090
      source "${DEPLOY_DIR}/env/${MODE}/${org}.env"; set +a
      enrollSelf "${org}"
      exportPublicBundle "${org}"
    )
  done
}

# ─── _fixPermissions ──────────────────────────────────────────────────────────
_fixPermissions() {
  _do() {
    find "${ORGANIZATIONS_DIR}" -type d -name keystore   -exec chmod 700 {} \;
    find "${ORGANIZATIONS_DIR}" -type d ! -name keystore -exec chmod 755 {} \;
    find "${ORGANIZATIONS_DIR}" \( -name '*_sk' -o -name '*.key' \) -exec chmod 600 {} \;
    find "${ORGANIZATIONS_DIR}" \( -name '*.pem' -o -name '*.crt' -o -name '*.yaml' \) -exec chmod 644 {} \;
  }
  if ! _do 2>/dev/null; then
    warn "root-owned CA output — retrying with sudo"
    sudo bash -c "$(declare -f _do); ORGANIZATIONS_DIR='${ORGANIZATIONS_DIR}'; _do"
  fi
}

# ─── cleanCrypto — wipe all derived crypto/channel state (dev AND prod) ───────
# The CA container runs as root and leaves root-owned files under fabric-ca/, so a
# plain rm as the operator fails half-way. Rather than demand sudo, hand the
# problem to the daemon that created it: a throwaway container chowns the tree back
# to this user. Docker is already a hard requirement here, whereas a sudo password
# is not always available (an unattended or remote session has none), so sudo stays
# only as the last resort.
# _rmOwned <path>… — remove paths that may contain container-written files.
# The CA and the peer both run as root and leave root-owned material under
# organizations/, so a plain rm as the operator fails part-way through and leaves
# a half-wiped tree behind — which is worse than not starting, because the next
# command then finds some directories present and others missing. Rather than
# demand a sudo password (an unattended or remote session has none), hand the
# problem to the daemon that created the files: a throwaway container chowns them
# back. sudo stays only as the last resort.
_rmOwned() {
  rm -rf "$@" 2>/dev/null && return 0

  if [ -d "${ORGANIZATIONS_DIR}" ] && command -v docker >/dev/null 2>&1; then
    info "root-owned container output — reclaiming ownership via docker"
    docker run --rm -v "${ORGANIZATIONS_DIR}:/x" alpine:3.20 \
      chown -R "$(id -u):$(id -g)" /x >/dev/null 2>&1 || true
    rm -rf "$@" 2>/dev/null && return 0
  fi

  warn "still not removable — retrying with sudo"
  sudo rm -rf "$@"
}

# The WHOLE organizations/ tree goes, not just the per-org directories: the
# fabric-ca client drops its own config file at the root of it, and leaving that
# one file behind is enough to make the tree look non-empty — which then makes
# org.sh init refuse to start, insisting the machine still holds old state. Both
# modes recreate the directory on their next enrolment, so there is nothing to
# preserve here.
cleanCrypto() {
  _rmOwned "${ORGANIZATIONS_DIR}" "${EXCHANGE_DIR}" \
           "${DEPLOY_DIR}/channel-artifacts" "${DEPLOY_DIR}/configtx.yaml"
}

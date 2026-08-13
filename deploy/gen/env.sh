#!/usr/bin/env bash
# The `while read -r org ip msp_id … vcpu mem_mb` topology loop must name every
# column even though only some are used per iteration — SC2034 can't see that the
# trailing fields are required for positional splitting, not dead assignments.
# shellcheck disable=SC2034
# ═══════════════════════════════════════════════════════════════════════════════
# gen-env.sh — render env/dev/<org>.env from topology.conf (the SSOT).
#
# The per-org compose files hardcode each org's IDENTITY (MSP id, hostnames, image
# tags) — that is what makes them explicit and independently ownable. Everything
# that varies by DEPLOYMENT MODE (host-publish ports, crypto dir, build contexts,
# Keycloak URL, credentials) is supplied through these generated env files, so the
# SAME compose files serve dev here and prod on each VM (prod env is rendered on
# the VM by org/org.sh init).
#
# DEV model: all six orgs share ONE host, so every published port is unique. The
# scheme is a clean formula on the org's row index i (0-based) in topology.conf:
#   CA      7054 + i*1000     peer     7051 + i*1000    orderer 7050 + i*1000
#   couch   5984 + i          peer-ops 9444 + i         ord-adm 7053 + i*1000
#   backend 8090 + i          portal   8175 + i         ord-ops 17050 + i
#   db      5432 + i          registry 8100 + i
# Container ports are ROLE-STANDARD (7054/7051/7050/5984/8090/8100/80) in BOTH
# modes; only the host side of "<host>:<container>" differs. The peer HOST port
# equals the Go connector's registry default (localhost:7051/8051/…) so LOCAL mode
# also works.
#
# The formula itself lives in lib/utils.sh (dev_*_port), NOT here: it used to be
# reimplemented in five places that agreed only by coincidence. This script now
# sources that one implementation, so gen-env.sh, org.sh and the deployment steps
# cannot drift apart. Regression test after any change: re-run and confirm
# `git diff deploy/env/dev/` is EMPTY.
#
# Usage:  ./deploy/tools/gen-env.sh    # (re)generate every env/dev/<org>.env
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=dev
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"; export DEPLOY_DIR
TOPOLOGY="${DEPLOY_DIR}/topology.conf"; export TOPOLOGY
OUT_DIR="${DEPLOY_DIR}/env/dev"

# shellcheck disable=SC1090
source "${DEPLOY_DIR}/versions.env"
# shellcheck disable=SC1091
source "${DEPLOY_DIR}/lib/utils.sh"

mkdir -p "${OUT_DIR}"

i=0
while read -r org ip msp_id msp_dir has_orderer consenter role portal vcpu mem_mb; do
  # skip comments / blank lines
  [[ -z "${org}" || "${org}" == \#* ]] && continue

  realm="${portal%-portal}"                        # opekepe-portal → opekepe, observer-portal → observer
  out="${OUT_DIR}/${org}.env"

  # Η θύρα της πύλης του αγρότη ΔΕΝ είναι νέα σταθερά: είναι η θέση του φορέα
  # πολιτών (FarmersMSP) στον ΙΔΙΟ τύπο row-index με κάθε άλλη θύρα. Ήταν
  # γραμμένη «8181» σε τρία σημεία εδώ και σε μία διεύθυνση επιστροφής — τέσσερα
  # αντίγραφα ενός αριθμού που η γεννήτρια ήδη ξέρει να υπολογίζει.
  farmer_port="$(dev_portal_port farmers)"
  taxisnet_port=$((farmer_port + 1))

  # ── OAUTH_REDIRECT_URIS ─────────────────────────────────────────────────────
  #
  # Ο Taxisnet IdP κάνει ΑΚΡΙΒΗ αντιστοίχιση της διεύθυνσης επιστροφής: ό,τι δεν
  # είναι στη λίστα απορρίπτεται με «invalid redirect_uri», πριν καν δει ο πολίτης
  # φόρμα σύνδεσης. Αυτό είναι σωστό — είναι η άμυνα που εμποδίζει να παραδοθεί
  # ένας authorization code κάπου αλλού.
  #
  # ΤΟ DEV ΕΠΡΕΠΕ ΝΑ ΔΗΛΩΝΕΙ ΤΟ ΔΙΚΟ ΤΟΥ, ΚΑΙ ΔΕΝ ΤΟ ΕΚΑΝΕ. Ο IdP προσθέτει
  # localhost προεπιλογές ΜΟΝΟ όταν τρέχει χωρίς OAUTH_JWT_SECRET· το dev όμως
  # ΟΡΙΖΕΙ μυστικό (σωστά — η εναλλακτική είναι ένα δημοσιευμένο στον κώδικα
  # μυστικό), άρα έπεφτε στον κλάδο «η allowlist είναι ΑΚΡΙΒΩΣ ό,τι δηλώνεις» με
  # δηλωμένη μόνο μια LAN διεύθυνση που κάποιος είχε βάλει κάποτε στο χέρι. Ο
  # browser στο localhost δεν ταίριαζε ΠΟΤΕ, και η σύνδεση του αγρότη έσπαγε στο
  # πρώτο βήμα — με ρύθμιση που διαβάζεται σαν σωστή.
  #
  # Τώρα: η διεύθυνση του dev παράγεται ΠΑΝΤΑ (η γεννήτρια ξέρει τη θύρα), και ό,τι
  # πρόσθεσε ο χειριστής ΠΡΟΣΤΙΘΕΤΑΙ — δεν αντικαθιστά. Δοκιμή από κινητό στο ίδιο
  # δίκτυο θέλει τη LAN διεύθυνση αυτού του μηχανήματος, που καμία γεννήτρια δεν
  # μπορεί να μαντέψει:
  #
  #     OAUTH_REDIRECT_URIS=http://192.168.1.14:8181/register/callback ./gen/env.sh
  #
  # Η τιμή μεταφέρεται στα επόμενα τρεξίματα: ένα regenerated αρχείο που πετάει
  # σιωπηλά μια ρύθμιση που δούλευε είναι ακριβώς η αποτυχία που αποφεύγουμε.
  dev_redirect="http://localhost:${farmer_port}/register/callback"
  prev_redirect=""
  if [ -f "${out}" ]; then
    prev_redirect="$(sed -n 's/^OAUTH_REDIRECT_URIS=//p' "${out}" | tail -1)"
    # Μόνο ΟΙ ΕΠΙΠΛΕΟΝ του χειριστή, όχι η προεπιλογή που βάλαμε εμείς — αλλιώς
    # κάθε τρέξιμο θα την πρόσθετε ξανά και η λίστα θα μεγάλωνε στο άπειρο.
    # `|| true`: όταν η προηγούμενη τιμή ήταν ΜΟΝΟ η προεπιλογή, το grep δεν
    # βρίσκει τίποτα και βγαίνει με 1 — που με `set -e` σκοτώνει τη γεννήτρια στη
    # μέση, αφήνοντας τα env αρχεία μισογραμμένα. Το «τίποτα επιπλέον» είναι
    # φυσιολογική περίπτωση, όχι σφάλμα.
    prev_redirect="$(printf '%s' "${prev_redirect}" | tr ',' '\n' \
      | grep -vFx "${dev_redirect}" | grep -v '^$' | paste -sd, - || true)"
  fi
  extra_redirect="${OAUTH_REDIRECT_URIS:-${prev_redirect}}"
  redirect_uris="${dev_redirect}${extra_redirect:+,${extra_redirect}}"

  {
    echo "# Generated by tools/gen-env.sh from topology.conf — DO NOT EDIT."
    echo "# dev mode: all orgs on one host → unique published ports (row index ${i})."
    echo ""
    echo "# ── identity (reference; compose hardcodes these) ──"
    echo "ORG=${org}"
    echo "MSP_ID=${msp_id}"
    echo "MSP_DIR=${msp_dir}"
    echo "ROLE=${role}"
    echo "REALM=${realm}"
    echo ""
    echo "# ── versions (mirror of versions.env) ──"
    echo "FABRIC_VERSION=${FABRIC_VERSION}"
    echo "CA_VERSION=${CA_VERSION}"
    echo "CHANNEL_NAME=${CHANNEL_NAME}"
    echo ""
    echo "# ── credentials (dev defaults; prod uses org/secrets/*) ──"
    echo "CA_BOOTSTRAP_USER=admin"
    echo "CA_BOOTSTRAP_PASS=adminpw"
    echo "COUCHDB_USER=admin"
    echo "COUCHDB_PASSWORD=adminpw"
    echo ""
    echo "# ── paths / build contexts (relative to --project-directory = deploy/) ──"
    echo "CRYPTO_DIR=./organizations"
    echo "NETWORK_ASSETS=./mock-data"
    echo "BACKENDS_CONTEXT=../backends"      # connector plane (Fabric, no pgx)
    echo "EXTERNAL_CONTEXT=../external"      # external plane (pgx, no Fabric)
    echo "PORTAL_CONTEXT=../frontends/${portal}"
    echo ""
    echo "# ── host publish specs  (<host>:<container>) ──"
    echo "CA_PUBLISH=$(dev_ca_port "${org}"):7054"
    # role=citizen (FarmersMSP) is CLIENT-ONLY: a CA + MSP, no peer/couch/backend/
    # portal/orderer — so it publishes only its CA port (no keycloak/portal either).
    if [[ "${role}" != "citizen" ]]; then
      echo "COUCH_PUBLISH=$(dev_couch_port "${org}"):5984"
      echo "PEER_PUBLISH=$(dev_peer_port "${org}"):7051"
      echo "PEER_OPS_PUBLISH=$(dev_peer_ops_port "${org}"):9444"
      echo "BACKEND_PUBLISH=$(dev_backend_port "${org}"):8090"
      echo "PORTAL_PUBLISH=$(dev_portal_port "${org}"):80"
      if [[ "${has_orderer}" == "yes" ]]; then
        echo "ORDERER_PUBLISH=$(dev_orderer_port "${org}"):7050"
        echo "ORDERER_ADMIN_PUBLISH=$(dev_orderer_admin_port "${org}"):7053"
        echo "ORDERER_OPS_PUBLISH=$(dev_orderer_ops_port "${org}"):17050"
      fi
      # The external plane exists only for orgs that HAVE a sovereign registry.
      # euobserver is an auditor: it reads the ledger and owns no registry of its
      # own, so it gets neither a database nor a registry service. Its absence is
      # declared by the absence of compose/euobserver/database.yaml.
      if [ -f "${DEPLOY_DIR}/compose/${org}/database.yaml" ]; then
        echo ""
        echo "# ── external registry database (per-org sovereign Postgres) ──"
        echo "DB_USER=opekepe"
        echo "DB_PASSWORD=opekepe2026"
        echo "DB_NAME=${org}"
        echo "DB_PUBLISH=$(dev_db_port "${org}"):5432"
        echo ""
      # The registry service that OWNS that database. It is the org's external
      # system — its tax registry, cadastre, core banking — and the connector
      # reaches it only over the org's private network. Published here on the dev
      # host solely so `tools/dev-local.sh backend` (host-run Go binaries) can
      # reach it; in prod org.sh binds it to loopback and nothing else.
      #
      # REGISTRY_TOKEN is a dev-fixed value, exactly like DB_PASSWORD above:
      # both containers read this same file, so they cannot disagree. Prod
      # generates a real per-machine secret (org/secrets/registry.token).
        echo "# ── external registry service (owns the database above) ──"
        echo "REGISTRY_PUBLISH=$(dev_registry_port "${org}"):8100"
        echo "REGISTRY_URL=http://registry.${org}:8100"
        echo "REGISTRY_TOKEN=dev-registry-token-not-a-secret"
      fi
      echo ""
      echo "# ── keycloak / auth (dev: shared instance, realm appended by backend) ──"
      echo "KEYCLOAK_URL=http://keycloak:8080"
      # Two addresses for one Keycloak — where the CONNECTOR dials it, and where
      # the BROWSER does. In dev they are the SAME (both resolve `keycloak` via
      # the /etc/hosts entry the platform step adds), which is exactly why this
      # line was missing: nobody needed the distinction, so nobody rendered it.
      #
      # But every portal's Dockerfile bakes VITE_KEYCLOAK_URL at BUILD time from
      # this variable, and an unset variable does not fall back — it bakes the
      # EMPTY STRING. The SPA's `?? 'http://keycloak:8080'` never fires, because
      # "" is a value. Every dev portal was therefore built pointing its login at
      # the portal's own origin, where no Keycloak lives.
      #
      # Stating it explicitly costs one line and removes a whole class of "login
      # is broken and the config looks right" — plus the compose warning that
      # printed on every single call and taught everyone to ignore warnings.
      echo "KEYCLOAK_URL_PUBLIC=http://keycloak:8080"
      echo "AUTH_ENABLED=true"
      echo "PORTAL_ORIGIN=http://localhost:$(dev_portal_port "${org}")"
      echo "PORTAL_SERVER_NAME=localhost"
    fi
    if [[ "${org}" == "opekepe" ]]; then
      echo ""
      echo "# ── opekepe-only extra portal (public farmer) ──"
      echo "PORTAL_CONTEXT_FARMER=../frontends/farmer-portal"
      echo "PORTAL_PUBLISH_FARMER=${farmer_port}:80"
      echo "FARMER_PORTAL_URL=http://localhost:${farmer_port}"
      echo "SMTP_HOST=mailpit"
      echo "SMTP_PORT=1025"
      echo "MAIL_FROM=noreply@opekepe.gov.gr"
      echo "OAUTH_JWT_SECRET=opekepe-taxisnet-dev-secret-change-in-prod"
    fi
    if [[ "${org}" == "aade" ]]; then
      echo ""
      echo "# ── aade-only taxisnet-mock portal ──"
      echo "PORTAL_CONTEXT_TAXISNET=../frontends/taxisnet-mock-portal"
      echo "PORTAL_PUBLISH_TAXISNET=${taxisnet_port}:80"
      echo "# Taxisnet citizen IdP: local (bcrypt account store) | gsis (scaffold)"
      echo "TAXISNET_MODE=local"
      echo "TAXISNET_BCRYPT_COST=12"
      echo "OAUTH_JWT_SECRET=opekepe-taxisnet-dev-secret-change-in-prod"
      echo "# Ο IdP δέχεται ΜΟΝΟ ακριβείς διευθύνσεις επιστροφής. Η πρώτη είναι η"
      echo "# πύλη του αγρότη σε αυτό το μηχάνημα. Για δοκιμή από κινητό στο ίδιο"
      echo "# δίκτυο πρόσθεσε τη LAN διεύθυνση (προστίθεται, δεν αντικαθιστά):"
      echo "#   OAUTH_REDIRECT_URIS=http://<ip>:${farmer_port}/register/callback ./gen/env.sh"
      echo "OAUTH_REDIRECT_URIS=${redirect_uris}"
    fi
  } > "${out}"
  echo "  wrote ${out#"${DEPLOY_DIR}/"}"
  i=$((i + 1))
done < "${TOPOLOGY}"

# ── private IPFS swarm key (DEV) — one shared PSK for the 2 Kubo nodes ───────────
# Generated ONCE (idempotent): ipfs.opekepe and ipfs.ministry mount this SAME file,
# which is exactly what makes them a single private swarm (LIBP2P_FORCE_PNET). It is
# a secret → gitignored. Prod distributes its own key (deferred, after the mesh).
SWARM_KEY="${DEPLOY_DIR}/compose/shared/swarm.key"
if [ ! -f "${SWARM_KEY}" ]; then
  {
    printf '/key/swarm/psk/1.0.0/\n/base16/\n'
    openssl rand -hex 32
  } > "${SWARM_KEY}"
  chmod 600 "${SWARM_KEY}"
  echo "  wrote compose/shared/swarm.key (new private-swarm PSK)"
else
  echo "  compose/shared/swarm.key exists — kept"
fi

echo "env/dev generated from topology.conf (${i} orgs)."

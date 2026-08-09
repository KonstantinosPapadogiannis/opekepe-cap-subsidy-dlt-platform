#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# run-stack.sh — ΕΝΙΑΙΟ driver για ΟΛΟ το application stack (backends + frontends)
# του dev (unified tree). Ενώνει τα πρώην run-backends.sh + run-frontends.sh σε ένα
# script, με ΣΩΣΤΗ ΛΟΓΙΚΗ ΣΕΙΡΑ: πρώτα τα backends (+ Keycloak + Mailpit) και μετά
# τα frontends — τα portals κάνουν proxy /api στο backend τους, οπότε το backend
# ΠΡΕΠΕΙ να σηκωθεί πρώτο. Το teardown γίνεται αντίστροφα (frontends → backends).
#
#   ./run-stack.sh                     up ΟΛΑ με σειρά: backends → frontends
#   ./run-stack.sh up                  (ίδιο)
#   ./run-stack.sh stop | down         stop ΟΛΑ αντίστροφα: frontends → backends
#
# Πλήρης πρόσβαση στις επιμέρους εντολές (ακριβώς όπως τα παλιά scripts):
#   ./run-stack.sh backend  [cmd] [arg]    (πρώην run-backends.sh)
#   ./run-stack.sh frontend [cmd] [arg]    (πρώην run-frontends.sh)
#
#   backend :  <org> | build [<org>] | stop [<org>] | logs <org> | local [<org>]
#   frontend:  <app> | stop [<app>]  | logs <app>   | local [<app>]
#             (app ∈ opekepe|aade|regional|ministry|bank|observer|farmer|taxisnet)
# ═══════════════════════════════════════════════════════════════════════════════
set -euo pipefail

export MODE=dev
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"; export DEPLOY_DIR
export TOPOLOGY="${DEPLOY_DIR}/topology.conf"
ROOT_DIR="$(cd "${DEPLOY_DIR}/.." && pwd)"
BACKENDS_DIR="${ROOT_DIR}/backends"
FRONTENDS_DIR="${ROOT_DIR}/frontends"

# shellcheck disable=SC1091
source "${DEPLOY_DIR}/versions.env"
source "${DEPLOY_DIR}/lib/utils.sh"
source "${DEPLOY_DIR}/lib/keycloak.sh"
source "${DEPLOY_DIR}/lib/mailpit.sh"
source "${DEPLOY_DIR}/lib/monitoring.sh"

# ═══════════════════════════════════════════════════════════════════════════════
# BACKENDS  (πρώην run-backends.sh)
# ═══════════════════════════════════════════════════════════════════════════════
# Each org's backend is a PER-ORG image (opekepe-hlf-backend-<org>:latest, built
# from backends/<org>/Dockerfile) that runs as the `backend` service inside that
# org's compose project — additive to the fabric network network.sh brought up.

# _hasDB <org> — true if this org ships an external-registry database compose file.
_hasDB() { [ -f "${DEPLOY_DIR}/compose/${1}/database.yaml" ]; }

# _hasIPFS <org> — true if this org ships a DEV-only private IPFS/Kubo node
# (opekepe, ministry). Guarded on MODE=dev so it is inert outside dev.
_hasIPFS() { [ "${MODE}" = "dev" ] && [ -f "${DEPLOY_DIR}/compose/${1}/ipfs.yaml" ]; }

# dc_be <org> … — the backend service (+ its external DB, if any) in this org's
# compose project. database.yaml is merged in when present so `up -d backend`
# starts the DB first (depends_on: db healthy).
dc_be() {
  local org="$1"; shift
  local files=( -f "${DEPLOY_DIR}/compose/${org}/backend.yaml" )
  _hasDB "${org}" && files+=( -f "${DEPLOY_DIR}/compose/${org}/database.yaml" )
  # DEV-only private IPFS/Kubo node (young-farmer diploma store) — additive, merged
  # only for orgs that ship an ipfs.yaml (opekepe, ministry). MODE is hardcoded dev
  # in this script, so a prod deploy never starts Kubo.
  [ "${MODE}" = "dev" ] && [ -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" ] && files+=( -f "${DEPLOY_DIR}/compose/${org}/ipfs.yaml" )
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    --env-file "${DEPLOY_DIR}/versions.env" --env-file "${DEPLOY_DIR}/env/dev/${org}.env" \
    "${files[@]}" "$@"
}

_resolveOrgs() {
  local arg="${1:-}"
  if [ -z "${arg}" ]; then
    # citizen orgs (role=citizen, e.g. farmers) are CA-only — no backend exists.
    local o
    for o in $(topo_orgs); do
      topo_is_citizen "${o}" && continue
      echo "${o}"
    done
  else
    _orgKnown "${arg}" || die "unknown org '${arg}' (valid: $(topo_orgs | tr '\n' ' '))"
    topo_is_citizen "${arg}" && die "org '${arg}' is citizen-only (no backend)"
    echo "${arg}"
  fi
}
_orgKnown() { local o; for o in $(topo_orgs); do [ "$o" = "$1" ] && return 0; done; return 1; }

# _buildOrg <org> — per-org image. --network=host so buildkit reaches the Go proxy.
_buildOrg() {
  local org="$1"
  section "Building backend image opekepe-hlf-backend-${org}"
  docker build --network=host -t "opekepe-hlf-backend-${org}:latest" \
    -f "${BACKENDS_DIR}/${org}/Dockerfile" "${BACKENDS_DIR}" || die "build failed: ${org}"
  ok "opekepe-hlf-backend-${org}:latest built"
}

# ─── Keycloak (shared dev identity provider) ──────────────────────────────────
STARTED_KEYCLOAK=0
STARTED_MAILPIT=0
STARTED_MONITORING=0
kc_up_and_wait() {
  section "Keycloak (identity provider)"
  keycloak_up || { warn "keycloak not started — backends will retry OIDC discovery"; return 0; }
  STARTED_KEYCLOAK=1
  echo -ne "    waiting for realms… "
  if keycloak_wait_ready; then echo "ready"; ok "keycloak up → http://keycloak:8080 (admin/admin)"
  else echo "timeout"; warn "keycloak not ready in ${KEYCLOAK_READY_TIMEOUT}s — backends will retry"; fi
  echo "    browser login needs '127.0.0.1 keycloak' in /etc/hosts"
}
kc_down() { section "Stopping Keycloak"; keycloak_down && ok "keycloak stopped" || warn "keycloak not running"; }

mp_up() {
  section "Mailpit (dev SMTP)"
  mailpit_up && { STARTED_MAILPIT=1; ok "mailpit up → UI http://localhost:8025 · SMTP mailpit:1025"; } \
    || warn "mailpit not started — registration emails will fail"
}
mp_down() { section "Stopping Mailpit"; mailpit_down && ok "mailpit stopped" || true; }

mon_up() {
  section "Monitoring (Prometheus + Grafana)"
  monitoring_up && { STARTED_MONITORING=1; ok "monitoring up → Prometheus http://localhost:9090 · Grafana http://localhost:3000 (admin/admin)"; } \
    || warn "monitoring not started"
}
mon_down() { section "Stopping monitoring"; monitoring_down && ok "monitoring stopped" || true; }

run_backends() {
  local CMD="${1:-}"
  case "${CMD}" in
    build)
      for org in $(_resolveOrgs "${2:-}"); do _buildOrg "${org}"; done ;;

    stop)
      section "Stopping backend containers"
      for org in $(_resolveOrgs "${2:-}"); do
        dc_be "${org}" stop backend 2>/dev/null && ok "backend.${org} stopped" || warn "backend.${org} not running"
        _hasDB "${org}" && dc_be "${org}" stop db 2>/dev/null && ok "external DB ${org} stopped" || true
        _hasIPFS "${org}" && dc_be "${org}" stop ipfs 2>/dev/null && ok "ipfs.${org} stopped" || true
      done
      [ -z "${2:-}" ] && kc_down
      [ -z "${2:-}" ] && mp_down
      [ -z "${2:-}" ] && mon_down
      ;;

    logs)
      org="${2:-}"; [ -n "${org}" ] || die "usage: run-stack.sh backend logs <org>"
      dc_be "${org}" logs -f backend ;;

    local)
      # run the Go binaries directly on the host (dev convenience).
      export OPEKEPE_NETWORK_DIR="${OPEKEPE_NETWORK_DIR:-${DEPLOY_DIR}}"
      mapfile -t TARGETS < <(_resolveOrgs "${2:-}")
      [ -z "${2:-}" ] && kc_up_and_wait
      [ -z "${2:-}" ] && mp_up
      [ -z "${2:-}" ] && mon_up
      section "Starting Go backends on the host"
      declare -A PORT DBPORT
      local_i=0
      for org in $(topo_orgs); do PORT[$org]=$((8090 + local_i)); DBPORT[$org]=$((5432 + local_i)); local_i=$((local_i+1)); done
      PIDS=()
      cleanup() { section "Shutting down"; for p in "${PIDS[@]:-}"; do kill "$p" 2>/dev/null || true; done; wait 2>/dev/null || true; [ ${STARTED_KEYCLOAK} -eq 1 ] && kc_down; [ ${STARTED_MAILPIT} -eq 1 ] && mp_down; [ ${STARTED_MONITORING} -eq 1 ] && mon_down; }
      trap cleanup INT TERM EXIT
      for org in "${TARGETS[@]}"; do
        ( cd "${BACKENDS_DIR}" && go build -o "bin/${org}" "./${org}" ) || die "build failed: ${org}"
        # Bring up this org's external-registry DB (container) and point the host
        # binary at it via the published port. Orgs without a database.yaml run on
        # the mock fixtures (DATABASE_URL empty).
        dburl=""
        if _hasDB "${org}"; then
          dc_be "${org}" up -d db >/dev/null 2>&1 && ok "external DB ${org} up (localhost:${DBPORT[$org]})" \
            || warn "external DB ${org} not started — backend will use fixtures"
          dburl="postgres://opekepe:opekepe2026@localhost:${DBPORT[$org]}/${org}?sslmode=disable"
        fi
        _hasIPFS "${org}" && { dc_be "${org}" up -d ipfs >/dev/null 2>&1 && ok "ipfs.${org} up (private swarm)" || true; }
        API_PORT="${PORT[$org]}" DATABASE_URL="${dburl}" "${BACKENDS_DIR}/bin/${org}" &
        PIDS+=($!); ok "${org} started (API_PORT=${PORT[$org]}, pid $!)"
      done
      echo "  CTRL-C to stop all."; wait ;;

    ""|*)
      # default (or bare <org>): build + start backend container(s)
      ARG="${CMD}"
      mapfile -t TARGETS < <(_resolveOrgs "${ARG}")
      for org in "${TARGETS[@]}"; do _buildOrg "${org}"; done
      [ -z "${ARG}" ] && kc_up_and_wait
      [ -z "${ARG}" ] && mp_up
      [ -z "${ARG}" ] && mon_up
      section "Starting backend containers"
      for org in "${TARGETS[@]}"; do
        _hasIPFS "${org}" && { dc_be "${org}" up -d ipfs >/dev/null 2>&1 && ok "ipfs.${org} up (private swarm)" || warn "ipfs.${org} not started"; }
        dc_be "${org}" up -d backend && ok "backend.${org} started"
      done
      echo ""; ok "Backends up — curl http://localhost:8090/health  ·  ./run-stack.sh backend logs opekepe"
      ;;
  esac
}

# ═══════════════════════════════════════════════════════════════════════════════
# FRONTENDS  (πρώην run-frontends.sh)
# ═══════════════════════════════════════════════════════════════════════════════
# In the unified tree each org owns its portal(s) inside its OWN compose project.
# The dev overlay (overlays/dev/portal.yaml) mounts nginx.dev.conf so the
# same portal images serve plain HTTP on the dev host. Each portal proxies /api →
# its org's backend, so the browser is same-origin (no CORS).

# app → owning org · compose service · Vite dir · dev-port · proxy backend port
#   (proxy ports mirror backend local mode: 8090 + org row index)
declare -A APP_ORG=( [opekepe]=opekepe [aade]=aade [regional]=regional [ministry]=ministry
                     [bank]=bank [observer]=euobserver [farmer]=opekepe [taxisnet]=aade )
declare -A APP_SVC=( [opekepe]=portal [aade]=portal [regional]=portal [ministry]=portal
                     [bank]=portal [observer]=portal [farmer]=portal-farmer [taxisnet]=portal-taxisnet )
declare -A APP_DIR=( [opekepe]=opekepe-portal [aade]=aade-portal [regional]=regional-portal
                     [ministry]=ministry-portal [bank]=bank-portal [observer]=observer-portal
                     [farmer]=farmer-portal [taxisnet]=taxisnet-mock-portal )
declare -A DEV_PORT=( [farmer]=5174 [opekepe]=5175 [aade]=5176 [regional]=5177
                      [ministry]=5178 [bank]=5179 [observer]=5180 [taxisnet]=5182 )
declare -A PROXY_PORT=( [opekepe]=8090 [aade]=8091 [regional]=8092 [ministry]=8093
                        [bank]=8094 [observer]=8095 [farmer]=8090 [taxisnet]=8091 )

ALL_APPS=(opekepe aade regional ministry bank observer farmer taxisnet)

# dc_front <org> … — this org's frontend services + dev (HTTP) overlay.
#
# Overlay selection mirrors utils.sh::org_compose_files, which is the single
# definition of which fragments an org's stack is made of. The per-org
# overlays/dev/<org>.frontend.yaml files this used to name are gone: they only
# ever differed by a `name:` line that compose ignores anyway, so they were
# folded into one portal.yaml — and every `-f` here pointed at a path that no
# longer exists, which compose reports per org while the driver still prints
# its success line, so the run "succeeds" having started no portal at all.
dc_front() {
  local org="$1"; shift
  local overlays=( -f "${DEPLOY_DIR}/overlays/dev/portal.yaml" )
  # Only the org whose recipe actually defines the public farmer portal gets its
  # fragment — naming a service no base file defines makes compose try to create
  # an incomplete one.
  if grep -q '^  portal-farmer:' "${DEPLOY_DIR}/compose/${org}/frontend.yaml"; then
    overlays+=( -f "${DEPLOY_DIR}/overlays/dev/portal-farmer.yaml" )
  fi
  docker compose -p "${org}" --project-directory "${DEPLOY_DIR}" \
    --env-file "${DEPLOY_DIR}/versions.env" --env-file "${DEPLOY_DIR}/env/dev/${org}.env" \
    -f "${DEPLOY_DIR}/compose/${org}/frontend.yaml" \
    "${overlays[@]}" "$@"
}

_resolveApps() {
  local arg="${1:-}"
  if [ -z "${arg}" ]; then printf '%s\n' "${ALL_APPS[@]}"; else
    local a; for a in "${ALL_APPS[@]}"; do [ "$a" = "${arg}" ] && { echo "${arg}"; return 0; }; done
    die "unknown app '${arg}' (valid: ${ALL_APPS[*]})"
  fi
}

run_frontends() {
  local CMD="${1:-}"
  case "${CMD}" in
    stop)
      section "Stopping portal containers"
      for app in $(_resolveApps "${2:-}"); do
        dc_front "${APP_ORG[$app]}" rm -sf "${APP_SVC[$app]}" 2>/dev/null && ok "${app} stopped" || warn "${app} not running"
      done ;;

    logs)
      app="${2:-}"; [ -n "${app}" ] || die "usage: run-stack.sh frontend logs <app>"
      _resolveApps "${app}" >/dev/null
      dc_front "${APP_ORG[$app]}" logs -f "${APP_SVC[$app]}" ;;

    local)
      mapfile -t TARGETS < <(_resolveApps "${2:-}")
      section "Frontends — local mode (Vite dev servers)"
      for app in "${TARGETS[@]}"; do
        dir="${FRONTENDS_DIR}/${APP_DIR[$app]}"
        [ -d "${dir}/node_modules" ] || { warn "${app}: npm install…"; ( cd "${dir}" && npm install ) || die "npm install failed: ${app}"; }
      done
      PIDS=()
      cleanup() { section "Shutting down dev servers"; for p in "${PIDS[@]:-}"; do kill -- "-${p}" 2>/dev/null || kill "${p}" 2>/dev/null || true; done; wait 2>/dev/null || true; }
      trap cleanup INT TERM EXIT
      for app in "${TARGETS[@]}"; do
        dir="${FRONTENDS_DIR}/${APP_DIR[$app]}"
        setsid env VITE_API_BASE=/api VITE_MOCK_MODE=false \
          VITE_DEV_PROXY="http://localhost:${PROXY_PORT[$app]}" \
          bash -c "cd '${dir}' && exec npm run dev" &
        PIDS+=($!); ok "${app} → http://localhost:${DEV_PORT[$app]}  [api→:${PROXY_PORT[$app]}] (pid $!)"
      done
      echo "  CTRL-C to stop all."; wait ;;

    ""|*)
      # default (or bare <app>): build + start portal container(s)
      ARG="${CMD}"
      mapfile -t TARGETS < <(_resolveApps "${ARG}")
      section "Building + starting portal containers"
      for app in "${TARGETS[@]}"; do
        dc_front "${APP_ORG[$app]}" up -d --build "${APP_SVC[$app]}" && ok "${app} started"
      done
      echo ""
      ok "Portals (HTTP) — the matching org stack + backend must be up (./network.sh up)."
      echo "  e.g. opekepe → http://localhost:8175   ·   ./run-stack.sh frontend logs opekepe"
      ;;
  esac
}

# ═══════════════════════════════════════════════════════════════════════════════
# DISPATCH — combined, με λογική σειρά (backend πρώτα, μετά frontend)
# ═══════════════════════════════════════════════════════════════════════════════
case "${1:-}" in
  backend|backends)   shift; run_backends "$@" ;;
  frontend|frontends) shift; run_frontends "$@" ;;

  stop|down)
    # teardown ΑΝΤΙΣΤΡΟΦΑ: frontends πρώτα, μετά backends (+ Keycloak/Mailpit).
    run_frontends stop "${2:-}"
    run_backends  stop "${2:-}"
    ;;

  ""|up)
    # bring-up με ΣΩΣΤΗ ΣΕΙΡΑ: backends (+ Keycloak + Mailpit) → μετά frontends.
    run_backends ""
    run_frontends ""
    echo ""
    ok "Stack up — υπάλληλοι :8175..8180 · αγρότης :8181 · Taxisnet :8182 · Mailpit :8025 · Grafana :3000"
    ;;

  help|-h|--help)
    grep '^#' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' | head -n 26 ;;

  *)
    die "unknown command '$1' — δες: ./run-stack.sh help" ;;
esac

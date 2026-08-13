#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# devloop.sh — ΤΡΕΞΙΜΟ ΣΤΟΝ HOST, ΕΚΤΟΣ CONTAINER. Ο βρόχος ανάπτυξης.
#
# ── ΓΙΑΤΙ ΥΠΑΡΧΕΙ, ΑΦΟΥ ΥΠΑΡΧΕΙ ΤΟ `ctl rebuild` ──────────────────────────────
#
# Επειδή κάνουν διαφορετικό πράγμα, και η διαφορά μετράει καθημερινά:
#
#   ctl rebuild aade backend   →  ξαναχτίζει image, αντικαθιστά container.
#                                 ~60 δευτερόλεπτα. Δεν μπορείς να βάλεις
#                                 debugger, δεν έχεις hot reload.
#   ctl dev backend aade       →  `go build` + το binary τρέχει ΕΔΩ.
#                                 ~2 δευτερόλεπτα, με delve, με stdout μπροστά σου.
#
#   ctl dev portal aade        →  Vite με HMR: αλλάζεις React, ο browser
#                                 ανανεώνεται. Το container θα ήθελε rebuild της
#                                 nginx εικόνας για κάθε χαρακτήρα.
#
# Ό,τι χρειάζεται (μητρώα, peers, κανάλι) τρέχει κανονικά σε containers — ΜΟΝΟ η
# υπηρεσία που δουλεύεις βγαίνει έξω. Γι' αυτό το βήμα `external` πρέπει να έχει
# τρέξει: το binary βρίσκει το μητρώο του στη δημοσιευμένη θύρα loopback.
#
# Ήταν ξεχωριστό script 173 γραμμών, από τις οποίες ~120 ξανάγραφαν βοηθούς που
# ήδη υπήρχαν στο lib/ (ανάλυση φορέων, χάρτες θυρών, κλήσεις compose) — και ένας
# από αυτούς είχε ήδη διπλογραφτεί. Εδώ έμεινε μόνο ό,τι είναι πραγματικά δικό
# του: το χτίσιμο, το τρέξιμο, και το καθάρισμα των διεργασιών στο Ctrl-C.
# ═══════════════════════════════════════════════════════════════════════════════

# dev_backend [org…] — run the connectors as host processes.
dev_backend() {
  local orgs=() org
  if [ $# -gt 0 ]; then orgs=("$@"); else mapfile -t orgs < <(step_orgs_with peer); fi

  local pids=()
  # shellcheck disable=SC2317
  _cleanup() { section "Stopping"; local p; for p in "${pids[@]:-}"; do kill "${p}" 2>/dev/null || true; done; wait 2>/dev/null || true; }
  trap _cleanup INT TERM EXIT

  for org in "${orgs[@]}"; do
    _org_exists "${org}" || die "unknown organisation '${org}'"
    ( cd "${ROOT_DIR}/backends" && go build -o "bin/${org}" "./${org}" ) || die "build failed: ${org}"

    # The connector needs its organisation's registry. It runs in its container
    # (owning the database); the host process reaches it on the published port.
    # Doing this here rather than in a runbook line is deliberate: forgetting it
    # is the single likeliest way to lose a morning to "why is it refusing to start".
    local regurl=""
    if [ -f "${DEPLOY_DIR}/compose/${org}/registry.yaml" ]; then
      dc "${org}" up -d registry >/dev/null 2>&1 || true
      wait_registry "${org}" 60 || { gate_fail; die "the ${org} registry is not serving"; }
      regurl="$(registry_url "${org}")"
    fi
    has_service "${org}" ipfs && dc "${org}" up -d ipfs >/dev/null 2>&1

    API_PORT="$(dev_backend_port "${org}")" \
    REGISTRY_URL="${regurl}" \
    REGISTRY_TOKEN="$(_dev_registry_token "${org}")" \
      "${ROOT_DIR}/backends/bin/${org}" &
    pids+=($!)
    ok "${org} on $(backend_url "${org}")  (pid $!)"
  done
  info "Ctrl-C stops them all."
  wait
}

# dev_portal [app…] — run the portals as Vite dev servers with hot reload.
dev_portal() {
  local apps=() app
  if [ $# -gt 0 ]; then apps=("$@"); else mapfile -t apps < <(_dev_all_portals); fi

  local pids=()
  # shellcheck disable=SC2317
  _cleanup() { section "Stopping dev servers"; local p; for p in "${pids[@]:-}"; do kill -- "-${p}" 2>/dev/null || kill "${p}" 2>/dev/null || true; done; wait 2>/dev/null || true; }
  trap _cleanup INT TERM EXIT

  for app in "${apps[@]}"; do
    local dir org
    dir="${ROOT_DIR}/frontends/$(_dev_portal_dir "${app}")"
    [ -d "${dir}" ] || die "no such portal: ${app}"
    org="$(_dev_portal_org "${app}")"
    [ -d "${dir}/node_modules" ] || { warn "${app}: npm install…"; ( cd "${dir}" && npm install ) || die "npm install failed: ${app}"; }

    # setsid: Vite spawns children, and killing only the parent on Ctrl-C leaves
    # them holding the port — the next run then fails on a port that "nothing" uses.
    setsid env VITE_API_BASE=/api VITE_MOCK_MODE=false \
      VITE_DEV_PROXY="$(backend_url "${org}")" \
      bash -c "cd '${dir}' && exec npm run dev" &
    pids+=($!)
    ok "${app} → hot reload  [api → $(backend_url "${org}")]  (pid $!)"
  done
  info "Ctrl-C stops them all."
  wait
}

_org_exists() { local o; for o in $(topo_orgs); do [ "${o}" = "$1" ] && return 0; done; return 1; }

_dev_registry_token() {
  local f="${DEPLOY_DIR}/env/${MODE}/$1.env"
  [ -f "${f}" ] && sed -n 's/^REGISTRY_TOKEN=//p' "${f}" | tail -1 | sed "s/^'//; s/'$//"
}

# The portal list comes from topology.conf plus the two citizen-facing extras,
# so adding an org does not need this file edited.
_dev_all_portals() {
  local o
  for o in $(topo_orgs); do
    [ "$(topo_portal "${o}")" = "-" ] || echo "${o}"
  done
  echo farmer
  echo taxisnet
}
_dev_portal_dir() {
  case "$1" in
    farmer)   echo farmer-portal ;;
    taxisnet) echo taxisnet-mock-portal ;;
    *)        topo_portal "$1" ;;
  esac
}
_dev_portal_org() {
  case "$1" in
    farmer)   topo_orchestrator ;;
    taxisnet) echo aade ;;
    *)        echo "$1" ;;
  esac
}

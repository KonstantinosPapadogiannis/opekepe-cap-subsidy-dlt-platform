#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# ΒΗΜΑ: platform — ό,τι πρέπει να υπάρχει πριν σηκωθεί οτιδήποτε άλλο.
#
#   docker · τα Fabric binaries · το κοινό δίκτυο fabric-public · /etc/hosts
#   (prod) το overlay WireGuard να κρατά τη διεύθυνση αυτού του φορέα
#
# Δεν σηκώνει καμία υπηρεσία. Απαντά στο ερώτημα «μπορεί καν να ξεκινήσει κάτι
# εδώ;» — και το απαντά ΤΩΡΑ, όχι σε τρία βήματα από εδώ, όταν το σφάλμα θα
# δείχνει προς τη λάθος κατεύθυνση.
# ═══════════════════════════════════════════════════════════════════════════════

# Read by deploy/ctl once this file is sourced (it lists and describes the
# steps). shellcheck cannot follow that indirection.
# shellcheck disable=SC2034
STEP_DESC="docker, Fabric CLI, shared network, hostnames"

step_platform_up() {
  require_cmd docker
  wait_docker 30 || { gate_fail; die "the docker daemon is not responding"; }

  # The Fabric CLIs (peer/osnadmin/configtxgen/fabric-ca-client) run on the HOST,
  # not in a container, so their absence is a platform fault and belongs here.
  checkBinaries

  # fabric-public is declared `external: true` in every org's compose file, so it
  # must exist before any org starts. It is the ONLY network orgs share.
  if ! docker network inspect fabric-public >/dev/null 2>&1; then
    info "creating the shared consortium network 'fabric-public'"
    docker network create fabric-public >/dev/null
  fi

  _env_dev_ready

  if [ "${MODE}" = prod ]; then
    # Everything else in production is meaningless if the overlay is down: this
    # machine would not hold its own consortium address, so no other org could
    # reach it and its own name resolution would point at nothing.
    local ip; ip="$(topo_ip "$(step_orgs)")"
    wait_mesh "${ip}" 20 || {
      gate_fail
      die "this machine does not hold ${ip} on wg0 — run deploy/infra/wg/join-mesh.sh first"
    }
    ok "overlay address ${ip} is held on wg0"
    _hosts_prod
    _monitoring_prod
  else
    _hosts_dev
  fi
  ok "platform ready"
}

# _monitoring_prod — Prometheus + Grafana ΠΡΙΝ από οτιδήποτε άλλο.
#
# ΓΙΑΤΙ ΕΔΩ ΚΑΙ ΟΧΙ ΣΤΟ ΤΕΛΟΣ. Το βήμα `portals` κάνει `up -d --build` ολόκληρο
# το project, οπότε χωρίς αυτή τη γραμμή το ταμπλό θα σηκωνόταν μόνο του — αλλά
# προτελευταίο, αφού έχουν ήδη ξεκινήσει CA, orderers, peers και chaincodes. Θα
# έχανε δηλαδή ακριβώς το κομμάτι που αξίζει να μετρηθεί: την ίδια την εκκίνηση.
# Ο παρατηρητής μπαίνει στο δωμάτιο πριν αρχίσει το πείραμα, όχι μετά.
#
# ΓΙΑΤΙ ΠΡΟΕΙΔΟΠΟΙΕΙ ΚΑΙ ΔΕΝ ΣΤΑΜΑΤΑ. Είναι το ΠΡΩΤΟ βήμα ολόκληρου του
# bootstrap. Ένα ταμπλό που δεν σηκώνεται —συνήθως επειδή η εικόνα λείπει από
# αυτό το μηχάνημα και ο resolver δεν έχει έρθει ακόμη μετά το reboot— δεν είναι
# λόγος να μη σηκωθεί η κοινοπραξία. Η παρατηρησιμότητα είναι το πρώτο πράγμα
# που ξεκινά και το τελευταίο που επιτρέπεται να μπλοκάρει.
_monitoring_prod() {
  local org; org="$(step_orgs)"
  topo_is_citizen "${org}" && return 0
  has_service "${org}" prometheus || return 0

  # Ο κωδικός του Grafana δεν έχει —σκόπιμα— default στο compose: ένας κοινός
  # κωδικός σε έξι μηχανήματα είναι admin/admin με άλλο όνομα. Λείπει ακριβώς σε
  # ένα μηχάνημα που δεν ξανάτρεξε `org.sh init` μετά την προσθήκη του ταμπλό.
  # Σηκώνοντάς το έτσι θα έδινε ένα Grafana με τον προεπιλεγμένο κωδικό του, και
  # κανείς δεν θα το μάθαινε — γι' αυτό σταματά εδώ και λέει τι λείπει.
  if [ -z "${GRAFANA_ADMIN_PASS:-}" ]; then
    warn "GRAFANA_ADMIN_PASS δεν υπάρχει στο env/prod/${org}.env — το ταμπλό ΔΕΝ σηκώνεται"
    warn "  το env αυτού του μηχανήματος είναι από πριν την προσθήκη της παρατηρησιμότητας"
    warn "  fix:  ./deploy/org/org.sh init ${org}   (idempotent — κρατά ταυτότητα και μυστικά)"
    return 0
  fi

  # Λίγες προσπάθειες και ΠΟΤΕ τερματισμός: το ensureImages τελειώνει με die, που
  # εδώ μένει κλειδωμένο μέσα στο subshell. Είναι η ίδια απόφαση με το warn από
  # κάτω — η παρατηρησιμότητα ξεκινά πρώτη και δεν της επιτρέπεται να σταματήσει
  # την κοινοπραξία επειδή λείπει μια εικόνα ταμπλό.
  ( PULL_TRIES="${PULL_TRIES:-2}" ensureServiceImages "${org}" prometheus grafana ) || true

  if dc "${org}" up -d prometheus grafana >/dev/null 2>&1; then
    ok "observability up — Prometheus 127.0.0.1:${PROMETHEUS_PORT} · Grafana 127.0.0.1:${GRAFANA_PORT}"
  else
    warn "Prometheus/Grafana did not start — the stack comes up WITHOUT metrics"
    warn "  συνήθης αιτία μετά από reboot: λείπει η εικόνα και δεν απαντά ακόμη ο resolver"
    warn "  check:  ./deploy/ctl logs ${org} prometheus"
  fi
}

step_platform_gate() {
  wait_docker 5 || return 1
  wait_public_net 3 || return 1
  [ -f "$(_envFileFor "$(step_orgs | head -1)")" ] || return 1
  [ "${MODE}" != prod ] || wait_mesh "$(topo_ip "$(step_orgs)")" 5 || return 1
  return 0
}

step_platform_down() {
  # Deliberately does NOT remove fabric-public: other orgs on this host may still
  # be using it, and it is recreated for free. Removing shared infrastructure on
  # the way down is how one org's teardown breaks another's running stack.
  info "platform teardown is a no-op (the shared network is left in place)"
}

# _env_dev_ready — render env/dev/*.env when they are missing.
#
# A fresh clone has no rendered env at all, and every compose call passes
# `--env-file env/<mode>/<org>.env`. Without this, the first `ctl up` on a new
# machine died inside docker compose with a missing-file error three steps later —
# a platform fault reported as an application one.
#
# DEV ONLY, and the asymmetry is deliberate. env/dev/* is DERIVED from
# topology.conf: regenerating it is free and always produces the same bytes.
# env/prod/<org>.env is this machine's IDENTITY — which org it is, its secrets,
# its published ports. It is written once by `org.sh init` and regenerating it
# behind the operator's back would silently change who this machine claims to be.
_env_dev_ready() {
  [ "${MODE}" = prod ] && return 0
  local org; org="$(step_orgs | head -1)"
  [ -f "$(_envFileFor "${org}")" ] && return 0
  info "no rendered dev env yet — generating env/dev/*.env from topology.conf"
  "${DEPLOY_DIR}/gen/env.sh" >/dev/null || die "could not render env/dev/*.env"
  ok "env/dev/*.env rendered"
}

# _hosts_dev — the browser must resolve 'keycloak' for the OIDC login redirect.
_hosts_dev() {
  grep -qF "keycloak" /etc/hosts && return 0
  info "adding '127.0.0.1 keycloak' to /etc/hosts (needed for browser OIDC login)"
  echo "127.0.0.1 keycloak" | sudo tee -a /etc/hosts >/dev/null \
    && ok "/etc/hosts updated" \
    || warn "could not update /etc/hosts — add '127.0.0.1 keycloak' by hand"
}

# _hosts_prod — every consortium FQDN must resolve to its org's mesh IP, or the
# cross-host gRPC TLS handshake fails on the NAME rather than the address.
_hosts_prod() {
  local frag="${DEPLOY_DIR}/org/hosts.fragment"
  [ -f "${frag}" ] || { warn "no hosts fragment yet — run './org.sh hosts'"; return 0; }
  local missing=0 name
  while read -r _ name _; do
    [ -n "${name}" ] && ! getent hosts "${name}" >/dev/null 2>&1 && missing=1
  done < <(grep -vE '^\s*(#|$)' "${frag}")
  [ "${missing}" -eq 0 ] && { ok "consortium hostnames resolve"; return 0; }
  warn "some consortium hostnames do not resolve — run 'sudo ./org.sh hosts'"
}

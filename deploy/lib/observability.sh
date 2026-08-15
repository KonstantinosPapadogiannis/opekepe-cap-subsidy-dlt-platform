#!/usr/bin/env bash
# ═══════════════════════════════════════════════════════════════════════════════
# deploy/lib/observability.sh — dev inspection: status, topology, logs.
# Sourced by deploy/ctl (`ctl inspect`). Requires utils.sh sourced + a `dc_org` helper
# (defined by the driver) in scope.
#
# In the unified tree every org is its own compose project (name: <org>) on its
# own <org>-net, with GENERIC service names (ca · couchdb · peer0 · orderer0 ·
# entitlement-cc · subsidy-cc · policy-cc · backend · portal) that carry the FQDN
# as a network alias. The shared inter-org bus is fabric-public.
# ═══════════════════════════════════════════════════════════════════════════════

networkStatus() {
  section "Container status (per-org projects)"
  local org
  for org in $(topo_orgs); do
    echo -e "\n  ${_C_YLW}${org}${_C_RST}:"
    dc_org "${org}" ps
  done

  section "Docker networks"
  local net count
  for org in $(topo_orgs); do
    net="${org}-net"
    if docker network inspect "${net}" >/dev/null 2>&1; then
      count=$(docker network inspect "${net}" --format '{{len .Containers}}')
      echo -e "  ${_C_CYN}${net}${_C_RST} — ${count} containers"
    fi
  done
  if docker network inspect fabric-public >/dev/null 2>&1; then
    count=$(docker network inspect fabric-public --format '{{len .Containers}}')
    echo -e "  ${_C_CYN}fabric-public${_C_RST} — ${count} containers (peers + orderers + backends + keycloak)"
  else
    echo -e "  ${_C_RED}fabric-public${_C_RST} — not found (network not up?)"
  fi
}

networkInspect() {
  section "fabric-public — inter-org traffic (peers, orderers, backends)"
  docker network inspect fabric-public \
    --format '{{range .Containers}}  {{printf "%-42s %s\n" .Name .IPv4Address}}{{end}}' \
    2>/dev/null | sort

  section "Per-org internal networks"
  local org net
  for org in $(topo_orgs); do
    net="${org}-net"
    echo -e "\n  ${_C_CYN}${net}${_C_RST}:"
    docker network inspect "${net}" \
      --format '{{range .Containers}}    {{printf "%-42s %s\n" .Name .IPv4Address}}{{end}}' \
      2>/dev/null | sort
  done

  section "Isolation check — CA, CouchDB, chaincode stay OFF fabric-public"
  docker network inspect fabric-public \
    --format '{{range .Containers}}{{.Name}}{{"\n"}}{{end}}' 2>/dev/null \
    | grep -Ei 'ca\.|couchdb|(-cc)\b' \
    && warn "  ^ these should NOT be on fabric-public" \
    || ok "  none of CA/CouchDB/chaincode are on fabric-public"
}

# networkLogs <org> <service> — tail one service's logs (service = generic name,
# e.g. peer0, ca, orderer0, entitlement-cc, backend, portal).
networkLogs() {
  local org="${1:-}" svc="${2:-}"
  if [ -z "${org}" ] || [ -z "${svc}" ]; then
    cat >&2 <<EOF

  Usage: network.sh logs <org> <service>

  <org>     : $(topo_orgs | tr '\n' ' ')
  <service> : ca | couchdb | peer0 | orderer0 |
              entitlement-cc | subsidy-cc | policy-cc | backend | portal

  Example:  network.sh logs opekepe peer0
EOF
    exit 1
  fi
  dc_org "${org}" logs -f --tail=60 "${svc}"
}
